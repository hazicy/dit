package diagnostics

import (
	"sync"
	"time"
)

type Level string

const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

type Entry struct {
	Time    time.Time `json:"time"`
	Level   Level     `json:"level"`
	Message string    `json:"message"`
}

// Logger keeps a bounded in-memory ring of diagnostic log entries and supports
// non-blocking live subscriptions.
type Logger struct {
	mu      sync.Mutex
	limit   int
	entries []Entry
	nextID  uint64
	subs    map[uint64]chan Entry
}

func NewLogger(limit int) *Logger {
	if limit <= 0 {
		limit = 200
	}
	return &Logger{limit: limit}
}

func (l *Logger) Log(level Level, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := Entry{
		Time:    time.Now(),
		Level:   level,
		Message: msg,
	}
	l.entries = append(l.entries, entry)
	if len(l.entries) > l.limit {
		l.entries = l.entries[len(l.entries)-l.limit:]
	}
	for _, ch := range l.subs {
		select {
		case ch <- entry:
		default:
		}
	}
}

func (l *Logger) Info(msg string)  { l.Log(LevelInfo, msg) }
func (l *Logger) Warn(msg string)  { l.Log(LevelWarn, msg) }
func (l *Logger) Error(msg string) { l.Log(LevelError, msg) }

func (l *Logger) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Entry, len(l.entries))
	copy(out, l.entries)
	return out
}

// Subscribe atomically returns the current buffered entries and a live stream
// of subsequent entries. Call cancel to unsubscribe and release resources.
func (l *Logger) Subscribe() ([]Entry, <-chan Entry, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	snapshot := make([]Entry, len(l.entries))
	copy(snapshot, l.entries)
	if l.subs == nil {
		l.subs = make(map[uint64]chan Entry)
	}
	l.nextID++
	id := l.nextID
	ch := make(chan Entry, 128)
	l.subs[id] = ch
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			l.mu.Lock()
			if c, ok := l.subs[id]; ok {
				delete(l.subs, id)
				close(c)
			}
			l.mu.Unlock()
		})
	}
	return snapshot, ch, cancel
}

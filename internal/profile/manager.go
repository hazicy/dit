package profile

import (
	"dit/internal/model"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Manager manages raw local profile JSON files under Root.
type Manager struct {
	Root string
}

func NewManager(root string) *Manager {
	return &Manager{Root: root}
}

func (m *Manager) List() ([]string, error) {
	entries, err := os.ReadDir(m.Root)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		id, ok := strings.CutPrefix(entry.Name(), "profile-")
		if !ok || !entry.Type().IsRegular() {
			continue
		}
		id, ok = strings.CutSuffix(id, ".json")
		if ok && model.ValidID(id) {
			names = append(names, id)
		}
	}
	slices.Sort(names)
	return names, nil
}

func (m *Manager) Path(id string) (string, error) {
	if !model.ValidID(id) {
		return "", errors.New("invalid profile id")
	}
	return filepath.Join(m.Root, "profile-"+id+".json"), nil
}

// Import validates data using validate (if non-nil) and atomically links it as profile-<id>.json.
func (m *Manager) Import(id string, data []byte, validate func(path string) error) error {
	target, err := m.Path(id)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(m.Root, "dit-*.json")
	if err != nil {
		return err
	}
	tempPath := f.Name()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tempPath)
		return err
	}
	defer os.Remove(tempPath)
	if validate != nil {
		if err = validate(tempPath); err != nil {
			return err
		}
	}
	return os.Link(tempPath, target)
}

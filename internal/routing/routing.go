package routing

import "errors"

type Mode string

const (
	ModeGlobal Mode = "global"
	ModeRule   Mode = "rule"
	ModeDirect Mode = "direct"
)

// ParseMode validates and converts a string into a routing Mode.
func ParseMode(s string) (Mode, error) {
	switch Mode(s) {
	case ModeGlobal, ModeRule, ModeDirect:
		return Mode(s), nil
	default:
		return "", errors.New("invalid routing mode")
	}
}

// Config describes high-level routing behavior independent of any proxy kernel.
type Config struct {
	Mode  Mode
	Final string
}

func Default() Config {
	return Config{
		Mode:  ModeGlobal,
		Final: "proxy",
	}
}

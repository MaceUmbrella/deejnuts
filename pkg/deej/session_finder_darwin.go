package deej

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"go.uber.org/zap"
)

// macOS has no per-app volume API, so deej controls the system output ("master") and
// input ("mic") volume through AppleScript. app names in slider_mapping are ignored on macOS

type darwinSessionFinder struct {
	logger        *zap.SugaredLogger
	sessionLogger *zap.SugaredLogger
}

func newSessionFinder(logger *zap.SugaredLogger) (SessionFinder, error) {
	if _, err := exec.LookPath("osascript"); err != nil {
		return nil, fmt.Errorf("find osascript: %w", err)
	}
	return &darwinSessionFinder{
		logger:        logger.Named("session_finder"),
		sessionLogger: logger.Named("sessions"),
	}, nil
}

func (sf *darwinSessionFinder) GetAllSessions() ([]Session, error) {
	return []Session{
		newDarwinSession(sf.sessionLogger, masterSessionName, "output volume"),
		newDarwinSession(sf.sessionLogger, inputSessionName, "input volume"),
	}, nil
}

func (sf *darwinSessionFinder) Release() error { return nil }

type darwinSession struct {
	baseSession
	property string // "output volume" or "input volume"
}

func newDarwinSession(logger *zap.SugaredLogger, key, property string) *darwinSession {
	s := &darwinSession{property: property}
	s.master = true
	s.name = key
	s.humanReadableDesc = key
	s.logger = logger.Named(key)
	return s
}

func (s *darwinSession) GetVolume() float32 {
	out, err := exec.Command("osascript", "-e", fmt.Sprintf("%s of (get volume settings)", s.property)).Output()
	if err != nil {
		s.logger.Warnw("Failed to get volume", "error", err)
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0
	}
	return float32(v) / 100
}

func (s *darwinSession) SetVolume(v float32) error {
	pct := int(v*100 + 0.5)
	if err := exec.Command("osascript", "-e", fmt.Sprintf("set volume %s %d", s.property, pct)).Run(); err != nil {
		return fmt.Errorf("set volume: %w", err)
	}
	s.logger.Debugw("Adjusting session volume", "to", fmt.Sprintf("%.2f", v))
	return nil
}

func (s *darwinSession) Release() {}

func (s *darwinSession) String() string {
	return fmt.Sprintf(sessionStringFormat, s.humanReadableDesc, s.GetVolume())
}

package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/KurobaRemu/Runa/internal/shell"
)

// Session is the serializable window/tab topology restored at launch. It
// never embeds document bytes; payloads live in DraftStore.
type Session struct {
	Windows        []*shell.WindowState `json:"windows"`
	ActiveWindowID string               `json:"activeWindowId"`
}

// SessionStore reads and writes session.json.
type SessionStore struct {
	mu      sync.Mutex
	baseDir string
}

// NewSessionStore returns a session store under baseDir.
func NewSessionStore(baseDir string) *SessionStore {
	if baseDir == "" {
		baseDir = DefaultBaseDir()
	}
	return &SessionStore{baseDir: filepath.Clean(baseDir)}
}

// BaseDir returns the store root.
func (s *SessionStore) BaseDir() string { return s.baseDir }

// Path returns the session file path.
func (s *SessionStore) Path() string { return filepath.Join(s.baseDir, "session.json") }

// Save writes the session atomically.
func (s *SessionStore) Save(session Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode session: %w", err)
	}
	data = append(data, '\n')
	return atomicWrite(s.Path(), data)
}

// Load restores a session. Every tab is marked unhydrated, so launch reads
// only the active tab's documents. A missing file is an empty session.
func (s *SessionStore) Load() (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return Session{}, nil
	}
	if err != nil {
		return Session{}, fmt.Errorf("settings: read session: %w", err)
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, fmt.Errorf("settings: corrupt session at %s: %w", s.Path(), err)
	}
	for _, win := range session.Windows {
		if win == nil {
			continue
		}
		for _, tab := range win.Tabs {
			if tab == nil {
				continue
			}
			tab.Hydrated = false
		}
		for _, closed := range win.ReopenStack {
			if closed != nil && closed.Tab != nil {
				closed.Tab.Hydrated = false
			}
		}
		shell.NormalizeWindow(win)
	}
	return session, nil
}

package settings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// DraftCursor is the saved caret/selection for a recovered draft.
type DraftCursor struct {
	Anchor int `json:"anchor"`
	Caret  int `json:"caret"`
}

// Draft is one Hot Exit snapshot: unsaved content plus the metadata needed to
// restore it into a pane. AssetDir tracks an Untitled document's temporary
// image folder under Runa's application support, never the user workspace.
type Draft struct {
	Key               string      `json:"key"`
	Path              string      `json:"path,omitempty"`
	BaseDir           string      `json:"baseDir,omitempty"`
	Content           []byte      `json:"content"`
	Dirty             bool        `json:"dirty"`
	ExternallyDeleted bool        `json:"externallyDeleted"`
	Untitled          bool        `json:"untitled"`
	Cursor            DraftCursor `json:"cursor"`
	Scroll            float64     `json:"scroll,omitempty"`
	AssetDir          string      `json:"assetDir,omitempty"`
	SavedAt           time.Time   `json:"savedAt"`
}

// DraftStore snapshots unsaved documents under baseDir/drafts.
type DraftStore struct {
	mu      sync.Mutex
	baseDir string
}

// NewDraftStore returns a draft store under baseDir.
func NewDraftStore(baseDir string) *DraftStore {
	if baseDir == "" {
		baseDir = DefaultBaseDir()
	}
	return &DraftStore{baseDir: filepath.Clean(baseDir)}
}

// BaseDir returns the store root.
func (s *DraftStore) BaseDir() string { return s.baseDir }

// DraftsDir returns the folder holding draft JSON files.
func (s *DraftStore) DraftsDir() string { return filepath.Join(s.baseDir, "drafts") }

// AssetDir returns (and creates) the draft-assets folder for a draft key.
func (s *DraftStore) AssetDir(key string) (string, error) {
	if err := validateDraftKey(key); err != nil {
		return "", err
	}
	dir := filepath.Join(s.baseDir, "draft-assets", s.fileID(key))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("settings: draft assets: %w", err)
	}
	return dir, nil
}

// Save writes one draft atomically. Untitled drafts get a tracked asset
// folder path even before the first image is pasted.
func (s *DraftStore) Save(draft Draft) error {
	if err := validateDraftKey(draft.Key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if draft.SavedAt.IsZero() {
		draft.SavedAt = time.Now()
	}
	if draft.Untitled && draft.AssetDir == "" {
		draft.AssetDir = filepath.Join(s.baseDir, "draft-assets", s.fileID(draft.Key))
	}
	data, err := json.MarshalIndent(draft, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode draft: %w", err)
	}
	data = append(data, '\n')
	return atomicWrite(s.draftPathLocked(draft.Key), data)
}

// Load reads one draft by key.
func (s *DraftStore) Load(key string) (Draft, error) {
	if err := validateDraftKey(key); err != nil {
		return Draft{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.draftPathLocked(key))
	if err != nil {
		return Draft{}, fmt.Errorf("settings: read draft %s: %w", key, err)
	}
	var draft Draft
	if err := json.Unmarshal(data, &draft); err != nil {
		return Draft{}, fmt.Errorf("settings: corrupt draft %s: %w", key, err)
	}
	return draft, nil
}

// List returns every readable draft, newest first. A corrupt draft file is
// skipped so one bad snapshot cannot block startup.
func (s *DraftStore) List() ([]Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.DraftsDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("settings: list drafts: %w", err)
	}
	var drafts []Draft
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.DraftsDir(), entry.Name()))
		if err != nil {
			continue
		}
		var draft Draft
		if err := json.Unmarshal(data, &draft); err != nil || draft.Key == "" {
			continue
		}
		drafts = append(drafts, draft)
	}
	sort.SliceStable(drafts, func(i, j int) bool {
		return drafts[i].SavedAt.After(drafts[j].SavedAt)
	})
	return drafts, nil
}

// Delete removes a draft snapshot and its tracked asset folder.
func (s *DraftStore) Delete(key string) error {
	if err := validateDraftKey(key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.draftPathLocked(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("settings: delete draft %s: %w", key, err)
	}
	assets := filepath.Join(s.baseDir, "draft-assets", s.fileID(key))
	if err := os.RemoveAll(assets); err != nil {
		return fmt.Errorf("settings: delete draft assets: %w", err)
	}
	return nil
}

func (s *DraftStore) draftPathLocked(key string) string {
	return filepath.Join(s.DraftsDir(), s.fileID(key)+".json")
}

func (s *DraftStore) fileID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16])
}

func validateDraftKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("settings: draft needs a key")
	}
	return nil
}

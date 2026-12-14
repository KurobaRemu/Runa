// Package settings persists Runa's preferences, the multi-window session and
// Hot Exit draft snapshots under Application Support. Writes are atomic; a
// corrupt preferences file degrades to defaults with a warning.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Appearance selects the light/dark appearance.
type Appearance string

const (
	AppearanceSystem Appearance = "system"
	AppearanceLight  Appearance = "light"
	AppearanceDark   Appearance = "dark"
)

// FontPreset selects the body font family.
type FontPreset string

const (
	FontSans   FontPreset = "sans"
	FontSerif  FontPreset = "serif"
	FontCustom FontPreset = "custom"
)

// ImageAssetPolicy is Typora's image placement policy.
type ImageAssetPolicy string

const (
	ImageAssets       ImageAssetPolicy = "./assets"
	ImageDocAssets    ImageAssetPolicy = "./${filename}.assets"
	ImageKeepOriginal ImageAssetPolicy = "keep"
)

// PDFPaperSize is the export paper size.
type PDFPaperSize string

const (
	PaperA4     PDFPaperSize = "A4"
	PaperLetter PDFPaperSize = "Letter"
)

// Language selects the UI language, or follows the system.
type Language string

const (
	LanguageSystem Language = "system"
	LanguageZH     Language = "zh-Hans"
	LanguageEN     Language = "en"
)

// Settings is persisted to settings.json.
type Settings struct {
	Appearance       Appearance       `json:"appearance"`
	LightTheme       string           `json:"lightTheme"`
	DarkTheme        string           `json:"darkTheme"`
	FontPreset       FontPreset       `json:"fontPreset"`
	CustomFontFamily string           `json:"customFontFamily"`
	CodeFont         string           `json:"codeFont"`
	FontSize         float64          `json:"fontSize"`
	LineHeight       float64          `json:"lineHeight"`
	MaxContentWidth  float64          `json:"maxContentWidth"`
	AutoSave         bool             `json:"autoSave"`
	HotExit          bool             `json:"hotExit"`
	HideSingleTabBar bool             `json:"hideSingleTabBar"`
	VibrancySidebar  bool             `json:"vibrancySidebar"`
	TypewriterMode   bool             `json:"typewriterMode"`
	FocusMode        bool             `json:"focusMode"`
	MarginTickRail   bool             `json:"marginTickRail"`
	SpellCheck       bool             `json:"spellCheck"`
	GrammarCheck     bool             `json:"grammarCheck"`
	ImageAssetPolicy ImageAssetPolicy `json:"imageAssetPolicy"`
	PDFPaperSize     PDFPaperSize     `json:"pdfPaperSize"`
	Language         Language         `json:"language"`
}

// DefaultSettings returns the approved M9 defaults.
func DefaultSettings() Settings {
	return Settings{
		Appearance:       AppearanceSystem,
		LightTheme:       "runa-paper",
		DarkTheme:        "runa-ink",
		FontPreset:       FontSerif,
		CustomFontFamily: "",
		CodeFont:         "SF Mono",
		FontSize:         16,
		LineHeight:       1.65,
		MaxContentWidth:  720,
		AutoSave:         false,
		HotExit:          true,
		HideSingleTabBar: true,
		VibrancySidebar:  true,
		TypewriterMode:   false,
		FocusMode:        false,
		MarginTickRail:   true,
		SpellCheck:       true,
		GrammarCheck:     false,
		ImageAssetPolicy: ImageAssets,
		PDFPaperSize:     PaperA4,
		Language:         LanguageSystem,
	}
}

func (s *Settings) normalize() {
	defaults := DefaultSettings()
	switch s.Appearance {
	case AppearanceSystem, AppearanceLight, AppearanceDark:
	default:
		s.Appearance = defaults.Appearance
	}
	if s.LightTheme == "" {
		s.LightTheme = defaults.LightTheme
	}
	if s.DarkTheme == "" {
		s.DarkTheme = defaults.DarkTheme
	}
	switch s.FontPreset {
	case FontSans, FontSerif, FontCustom:
	default:
		s.FontPreset = defaults.FontPreset
	}
	if s.CodeFont == "" {
		s.CodeFont = defaults.CodeFont
	}
	if s.FontSize < 12 || s.FontSize > 24 {
		s.FontSize = defaults.FontSize
	}
	if s.LineHeight < 1.3 || s.LineHeight > 2.2 {
		s.LineHeight = defaults.LineHeight
	}
	if s.MaxContentWidth < 0 || (s.MaxContentWidth > 0 && s.MaxContentWidth < 320) {
		s.MaxContentWidth = defaults.MaxContentWidth
	}
	switch s.ImageAssetPolicy {
	case ImageAssets, ImageDocAssets, ImageKeepOriginal:
	default:
		s.ImageAssetPolicy = defaults.ImageAssetPolicy
	}
	switch s.PDFPaperSize {
	case PaperA4, PaperLetter:
	default:
		s.PDFPaperSize = defaults.PDFPaperSize
	}
	switch s.Language {
	case LanguageSystem, LanguageZH, LanguageEN:
	default:
		s.Language = defaults.Language
	}
}

// Store reads and writes settings.json under a configurable base directory.
type Store struct {
	mu      sync.Mutex
	baseDir string
}

// NewStore returns a store rooted at baseDir. Empty uses Runa's Application
// Support folder.
func NewStore(baseDir string) *Store {
	if baseDir == "" {
		baseDir = DefaultBaseDir()
	}
	return &Store{baseDir: filepath.Clean(baseDir)}
}

// DefaultBaseDir is ~/Library/Application Support/Runa on macOS.
func DefaultBaseDir() string {
	if config, err := os.UserConfigDir(); err == nil && config != "" {
		return filepath.Join(config, "Runa")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Library", "Application Support", "Runa")
	}
	return filepath.Join(os.TempDir(), "Runa")
}

// BaseDir returns the store root.
func (s *Store) BaseDir() string { return s.baseDir }

// Path returns the settings file path.
func (s *Store) Path() string { return filepath.Join(s.baseDir, "settings.json") }

// Load reads settings. A missing file returns defaults. A corrupt file
// returns defaults and a non-nil warning, never blocking app startup.
func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return DefaultSettings(), nil
	}
	if err != nil {
		return DefaultSettings(), fmt.Errorf("settings: read %s: %w", s.Path(), err)
	}
	value := DefaultSettings()
	if err := json.Unmarshal(data, &value); err != nil {
		return DefaultSettings(), fmt.Errorf("settings: corrupt JSON at %s: %w", s.Path(), err)
	}
	value.normalize()
	return value, nil
}

// Save writes settings atomically.
func (s *Store) Save(value Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	value.normalize()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}
	data = append(data, '\n')
	return atomicWrite(s.Path(), data)
}

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: create directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".runa-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: temp file: %w", err)
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("settings: write: %w", err)
	}
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return fmt.Errorf("settings: chmod: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("settings: sync: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("settings: close: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("settings: rename: %w", err)
	}
	return nil
}

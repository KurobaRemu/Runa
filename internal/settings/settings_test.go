package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KurobaRemu/Runa/internal/shell"
)

func TestSettingsCorruptFallbackAndRoundTrip(t *testing.T) {
	base := t.TempDir()
	store := NewStore(base)
	if store.BaseDir() != filepath.Clean(base) {
		t.Fatalf("baseDir = %q", store.BaseDir())
	}
	defaults, err := store.Load()
	if err != nil {
		t.Fatalf("missing settings should not warn: %v", err)
	}
	if defaults != DefaultSettings() {
		t.Fatalf("missing settings = %+v, want defaults", defaults)
	}
	custom := DefaultSettings()
	custom.Appearance = AppearanceDark
	custom.LightTheme = "github-light"
	custom.DarkTheme = "github-dark"
	custom.FontPreset = FontSerif
	custom.FontSize = 18
	custom.LineHeight = 1.8
	custom.MaxContentWidth = 860
	custom.AutoSave = true
	custom.HotExit = false
	custom.HideSingleTabBar = false
	custom.VibrancySidebar = false
	custom.TypewriterMode = true
	custom.FocusMode = true
	custom.MarginTickRail = false
	custom.SpellCheck = true
	custom.GrammarCheck = true
	custom.ImageAssetPolicy = ImageDocAssets
	custom.PDFPaperSize = PaperLetter
	custom.Language = LanguageZH
	if err := store.Save(custom); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded != custom {
		t.Fatalf("round trip = %+v, want %+v", loaded, custom)
	}
	if err := os.WriteFile(store.Path(), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	fallback, warning := store.Load()
	if warning == nil {
		t.Fatal("corrupt settings returned no warning")
	}
	if fallback != DefaultSettings() {
		t.Fatalf("corrupt fallback = %+v, want defaults", fallback)
	}
	if !fallback.HotExit || fallback.AutoSave {
		t.Fatalf("defaults = %+v, want HotExit true and AutoSave false", fallback)
	}
}

func TestSettingsSpellingDefaultsAndLegacyFile(t *testing.T) {
	store := NewStore(t.TempDir())
	defaults := DefaultSettings()
	if !defaults.SpellCheck || defaults.GrammarCheck {
		t.Fatalf("spelling defaults = %+v, want spell check on and grammar check off", defaults)
	}
	if err := os.MkdirAll(store.BaseDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), []byte(`{"appearance":"dark","fontSize":17}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.SpellCheck || loaded.GrammarCheck {
		t.Fatalf("omitted spelling fields = %+v, want spell check on and grammar check off", loaded)
	}
	loaded.SpellCheck, loaded.GrammarCheck = false, true
	if err := store.Save(loaded); err != nil {
		t.Fatal(err)
	}
	roundTrip, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if roundTrip.SpellCheck || !roundTrip.GrammarCheck {
		t.Fatalf("explicit spelling settings = %+v, want spell check off and grammar check on", roundTrip)
	}
}

func TestSessionRoundTrip(t *testing.T) {
	app := shell.NewAppState(nil, nil)
	win := app.NewWindow()
	first, err := app.AddTab(win.ID, "session-a", false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.AddTab(win.ID, "session-b", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.ActivateTab(win.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	pane := second.FocusedPaneID
	if _, err := app.SplitPane(win.ID, second.ID, pane, shell.SplitVertical, "session-b", shell.PaneSource); err != nil {
		t.Fatal(err)
	}
	win.Sidebar = shell.SidebarState{Visible: false, Width: 300, Panel: shell.SidebarOutline}
	session := Session{Windows: app.Snapshot(), ActiveWindowID: win.ID}

	base := t.TempDir()
	store := NewSessionStore(base)
	if store.Path() != filepath.Join(base, "session.json") {
		t.Fatalf("session path = %q", store.Path())
	}
	if err := store.Save(session); err != nil {
		t.Fatalf("Save session: %v", err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load session: %v", err)
	}
	if len(loaded.Windows) != 1 || loaded.ActiveWindowID != win.ID {
		t.Fatalf("loaded session = %+v", loaded)
	}
	restored := loaded.Windows[0]
	if restored.ID != win.ID || restored.Sidebar != win.Sidebar || restored.ActiveTabID != second.ID {
		t.Fatalf("restored window = %+v", restored)
	}
	if len(restored.Tabs) != 2 || restored.Tabs[0].ID != first.ID || restored.Tabs[1].ID != second.ID {
		t.Fatalf("restored tabs = %+v", restored.Tabs)
	}
	if restored.Tabs[1].Root.Axis != shell.SplitVertical || !restored.Tabs[1].Root.IsBranch() {
		t.Fatalf("restored split tree = %+v", restored.Tabs[1].Root)
	}
	if restored.Tabs[1].FocusedPaneID == "" {
		t.Fatal("restored focus missing")
	}
	for _, tab := range restored.Tabs {
		if tab.Hydrated {
			t.Fatalf("restored tab %s is hydrated; startup must stay lazy", tab.ID)
		}
	}
}

func TestHotExitDraftRecoveryAndAssets(t *testing.T) {
	base := t.TempDir()
	store := NewDraftStore(base)
	assets, err := store.AssetDir("draft:untitled-1")
	if err != nil {
		t.Fatalf("AssetDir: %v", err)
	}
	if !filepath.IsAbs(assets) || !strings.HasPrefix(assets, filepath.Clean(base)+string(os.PathSeparator)) {
		t.Fatalf("asset dir %q is not under %q", assets, base)
	}
	if err := os.WriteFile(filepath.Join(assets, "image.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	untitled := Draft{
		Key:      "draft:untitled-1",
		Content:  []byte("# unsaved\n\ntext"),
		Dirty:    true,
		Untitled: true,
		Cursor:   DraftCursor{Anchor: 2, Caret: 7},
		Scroll:   12.5,
		SavedAt:  now,
		AssetDir: assets,
	}
	if err := store.Save(untitled); err != nil {
		t.Fatalf("Save untitled: %v", err)
	}
	named := Draft{
		Key:     "/tmp/example.md",
		Path:    "/tmp/example.md",
		BaseDir: "/tmp",
		Content: []byte("# named\n"),
		Dirty:   true,
		SavedAt: now.Add(time.Second),
	}
	if err := store.Save(named); err != nil {
		t.Fatalf("Save named: %v", err)
	}
	drafts, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(drafts) != 2 {
		t.Fatalf("drafts = %d, want 2", len(drafts))
	}
	if drafts[0].Key != named.Key {
		t.Fatalf("List order = %s, want newest %s", drafts[0].Key, named.Key)
	}
	recovered, err := store.Load(untitled.Key)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if string(recovered.Content) != string(untitled.Content) {
		t.Fatalf("content = %q, want %q", recovered.Content, untitled.Content)
	}
	if !recovered.Dirty || !recovered.Untitled || recovered.Cursor != untitled.Cursor {
		t.Fatalf("metadata = %+v", recovered)
	}
	if recovered.AssetDir != assets {
		t.Fatalf("asset dir = %q, want %q", recovered.AssetDir, assets)
	}
	if err := store.Delete(untitled.Key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Load(untitled.Key); err == nil {
		t.Fatal("deleted draft still loads")
	}
	if _, err := os.Stat(assets); !os.IsNotExist(err) {
		t.Fatalf("draft assets were not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "drafts")); err != nil {
		t.Fatalf("drafts directory missing: %v", err)
	}
}

func TestSettingsMaxContentWidthAllowsFullWidthZero(t *testing.T) {
	base := t.TempDir()
	store := NewStore(base)
	fullWidth := DefaultSettings()
	fullWidth.MaxContentWidth = 0
	if err := store.Save(fullWidth); err != nil {
		t.Fatalf("Save full width: %v", err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load full width: %v", err)
	}
	if loaded.MaxContentWidth != 0 {
		t.Fatalf("full-width max = %v, want 0", loaded.MaxContentWidth)
	}
	for _, invalid := range []float64{-1, 1, 319} {
		value := DefaultSettings()
		value.MaxContentWidth = invalid
		if err := store.Save(value); err != nil {
			t.Fatalf("Save invalid width %v: %v", invalid, err)
		}
		loaded, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if loaded.MaxContentWidth != 720 {
			t.Fatalf("invalid width %v normalized to %v, want 720", invalid, loaded.MaxContentWidth)
		}
	}
	for _, valid := range []float64{320, 860, 5000} {
		value := DefaultSettings()
		value.MaxContentWidth = valid
		if err := store.Save(value); err != nil {
			t.Fatalf("Save valid width %v: %v", valid, err)
		}
		loaded, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if loaded.MaxContentWidth != valid {
			t.Fatalf("valid width %v normalized to %v", valid, loaded.MaxContentWidth)
		}
	}
}

func TestSettingsNewsprintDefaultsAndLineHeightNormalize(t *testing.T) {
	defaults := DefaultSettings()
	if defaults.FontPreset != FontSerif || defaults.FontSize != 16 || defaults.LineHeight != 1.65 || defaults.MaxContentWidth != 720 {
		t.Fatalf("newsprint defaults = %+v, want serif/16/1.65/720", defaults)
	}
	store := NewStore(t.TempDir())
	for _, tc := range []struct {
		in   float64
		want float64
	}{
		{1.3, 1.3},
		{1.65, 1.65},
		{2.2, 2.2},
		{1.29, 1.65},
		{0, 1.65},
		{2.21, 1.65},
		{3.0, 1.65},
	} {
		value := defaults
		value.LineHeight = tc.in
		if err := store.Save(value); err != nil {
			t.Fatalf("Save line height %v: %v", tc.in, err)
		}
		loaded, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		if loaded.LineHeight != tc.want {
			t.Fatalf("line height %v normalized to %v, want %v", tc.in, loaded.LineHeight, tc.want)
		}
	}
}

func TestHotExitDraftRecoveryRejectsBlankKeys(t *testing.T) {
	store := NewDraftStore(t.TempDir())
	for _, key := range []string{"", "   ", "\t\n"} {
		if _, err := store.AssetDir(key); err == nil {
			t.Fatalf("AssetDir(%q) accepted a blank key", key)
		}
		if _, err := store.Load(key); err == nil {
			t.Fatalf("Load(%q) accepted a blank key", key)
		}
		if err := store.Delete(key); err == nil {
			t.Fatalf("Delete(%q) accepted a blank key", key)
		}
		if err := store.Save(Draft{Key: key}); err == nil {
			t.Fatalf("Save(%q) accepted a blank key", key)
		}
	}
}

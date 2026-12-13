package tour

import (
	"strings"
	"testing"

	"github.com/KurobaRemu/Runa/internal/i18n"
)

func TestTourBilingualAndMultiLevel(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.LangEN, i18n.LangZH} {
		title, body := Content(lang)
		if strings.TrimSpace(title) == "" || strings.TrimSpace(body) == "" {
			t.Fatalf("tour %s is empty", lang)
		}
		for _, prefix := range []string{"# ", "## ", "### "} {
			if !strings.Contains(body, prefix) {
				t.Errorf("tour %s lacks %q heading", lang, strings.TrimSpace(prefix))
			}
		}
		if !strings.Contains(body, "Runa") {
			t.Errorf("tour %s does not mention Runa", lang)
		}
	}
}

func TestTourCoversCoreGestures(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.LangEN, i18n.LangZH} {
		_, body := Content(lang)
		for _, gesture := range []string{"⌘⌥/", "⌘P", "⌘⇧P", "⌘⇧F", "⌘,"} {
			if !strings.Contains(body, gesture) {
				t.Errorf("tour %s lacks %s", lang, gesture)
			}
		}
	}
}

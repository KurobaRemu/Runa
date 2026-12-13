// Package tour holds Runa's built-in, bilingual interaction guides.
package tour

import (
	_ "embed"
	"strings"

	"github.com/KurobaRemu/Runa/internal/i18n"
)

//go:embed guides/en.md
var english string
//go:embed guides/zh.md
var chinese string

// Content returns the localized title and Markdown body of the Runa Tour.
func Content(lang i18n.Lang) (title, markdown string) {
	if i18n.Resolve(lang) == i18n.LangZH {
		return "Runa 交互指南", strings.TrimSpace(chinese)
	}
	return "Runa Interaction Guide", strings.TrimSpace(english)
}

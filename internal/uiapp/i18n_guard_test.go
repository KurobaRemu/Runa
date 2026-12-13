package uiapp

import (
	"testing"

	"github.com/KurobaRemu/Runa/internal/i18n"
)

func TestNoHardcodedUIWords(t *testing.T) {
	violations, err := i18n.CheckNoHardcodedUIWords(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
	if len(violations) != 0 {
		t.Fatalf("hardcoded UI words: %d violation(s)", len(violations))
	}
}

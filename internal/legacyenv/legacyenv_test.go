package legacyenv

import (
	"slices"
	"testing"
)

func TestGetenvFallsBackToLegacyName(t *testing.T) {
	t.Setenv("DOTGAN_LEGACYENV_A", "old")
	if got := Getenv("KREMISTRY_LEGACYENV_A"); got != "old" {
		t.Fatalf("legacy value: got %q", got)
	}
	if !slices.Contains(InUse(), "DOTGAN_LEGACYENV_A") {
		t.Fatal("legacy name in effect is not reported")
	}
	t.Setenv("KREMISTRY_LEGACYENV_A", "new")
	if got := Getenv("KREMISTRY_LEGACYENV_A"); got != "new" {
		t.Fatalf("new name must win: got %q", got)
	}
	if slices.Contains(InUse(), "DOTGAN_LEGACYENV_A") {
		t.Fatal("overridden legacy name must not be reported")
	}
	t.Setenv("KREMISTRY_LEGACYENV_A", "")
	if got := Getenv("KREMISTRY_LEGACYENV_A"); got != "" {
		t.Fatalf("explicit empty value must win: got %q", got)
	}
	if got := Getenv("LEGACYENV_UNSET"); got != "" {
		t.Fatalf("unrelated key: got %q", got)
	}
}

package project

import "testing"

func TestSceneDisplayNamesAndFileStems(t *testing.T) {
	for _, n := range []string{`You are a - what?`, `Magic Doesn't "Sizzle!"`, "I probably shouldn't have..."} {
		if err := ValidateDisplayName(n); err != nil {
			t.Errorf("display name %q should be allowed: %v", n, err)
		}
	}
	for _, n := range []string{"", "   ", "two\nlines"} {
		if ValidateDisplayName(n) == nil {
			t.Errorf("display name %q should be refused", n)
		}
	}
	stems := map[string]string{
		`You are a - what?`:       "You are a - what",
		`Magic Doesn't "Sizzle!"`: "Magic Doesn't Sizzle!",
		"  spaced   out  ":        "spaced out",
		"???":                     "Scene",
		"CON":                     "CON_",
		"I probably shouldn't...": "I probably shouldn't...",
	}
	for name, want := range stems {
		got := FileStem(name)
		if got != want {
			t.Errorf("FileStem(%q) = %q, want %q", name, got, want)
		}
		if err := ValidateSceneFile(got); err != nil {
			t.Errorf("FileStem(%q) = %q is not a valid scene file: %v", name, got, err)
		}
	}
	if ValidateSceneFile("what?") == nil {
		t.Error("? must not be allowed in a scene file name")
	}
	if ValidateName("What?") == nil {
		t.Error("chapter names must stay file-safe")
	}
}

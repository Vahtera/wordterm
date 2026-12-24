// Package project defines the project format: metadata, validation and creation.
package project

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

var reserved = map[string]bool{"con": true, "prn": true, "aux": true, "nul": true}

func init() {
	for i := '1'; i <= '9'; i++ {
		reserved["com"+string(i)] = true
		reserved["lpt"+string(i)] = true
	}
}

// ValidateName checks that name is safe as a file or directory name on
// Linux, Windows and macOS.
func ValidateName(n string) error {
	switch {
	case n == "" || strings.TrimSpace(n) != n:
		return fmt.Errorf("name %q must not be empty or start/end with spaces", n)
	case n == "." || n == "..":
		return fmt.Errorf("name %q is not allowed", n)
	case utf8.RuneCountInString(n) > 100:
		return fmt.Errorf("name is longer than 100 characters")
	case strings.HasSuffix(n, "."):
		return fmt.Errorf("name %q must not end with a dot", n)
	}
	for _, r := range n {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return fmt.Errorf("name %q contains the character %q, which is not allowed", n, r)
		}
	}
	if reserved[strings.ToLower(strings.SplitN(n, ".", 2)[0])] {
		return fmt.Errorf("name %q is reserved on Windows", n)
	}
	return nil
}

// ValidateDisplayName checks the name of a scene. It is only ever shown, never
// used as a file name (the scene's file field does that), so any printable text
// will do: it must not be empty and must not contain control characters.
func ValidateDisplayName(n string) error {
	switch {
	case strings.TrimSpace(n) == "":
		return fmt.Errorf("name must not be empty")
	case utf8.RuneCountInString(n) > 200:
		return fmt.Errorf("name is longer than 200 characters")
	}
	for _, r := range n {
		if r < 32 || r == 0x7f {
			return fmt.Errorf("name %q contains a control character or line break", n)
		}
	}
	return nil
}

// ValidateChapterName checks a chapter's display name. Unlike a folder name,
// it may contain printable characters such as ? and ", but not "/" because
// slash separates logical chapter paths.
func ValidateChapterName(n string) error {
	if err := ValidateDisplayName(n); err != nil {
		return err
	}
	if strings.Contains(n, "/") {
		return fmt.Errorf("a chapter name must not contain \"/\"")
	}
	return nil
}

// FolderNameFor derives a portable physical folder name from a chapter display
// name. It removes characters forbidden by common filesystems.
func FolderNameFor(displayName string) string {
	var b strings.Builder
	for _, r := range displayName {
		if r < 32 || r == 0x7f || strings.ContainsRune(`<>:"/\\|?*`, r) {
			continue
		}
		b.WriteRune(r)
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	if utf8.RuneCountInString(s) > 100 {
		s = string([]rune(s)[:100])
	}
	s = strings.TrimRight(s, ". ")
	if s == "" || s == "." || s == ".." {
		s = "Chapter"
	}
	if reserved[strings.ToLower(strings.SplitN(s, ".", 2)[0])] {
		s += "_"
	}
	return s
}

// ValidateSceneFile checks the file name stem of a scene (".txt" is added to
// it). Like ValidateName, except that trailing dots are fine.
func ValidateSceneFile(n string) error {
	switch {
	case n == "" || strings.TrimSpace(n) != n:
		return fmt.Errorf("scene file name %q must not be empty or start/end with spaces", n)
	case n == "." || n == "..":
		return fmt.Errorf("scene file name %q is not allowed", n)
	case utf8.RuneCountInString(n) > 100:
		return fmt.Errorf("scene file name is longer than 100 characters")
	}
	for _, r := range n {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return fmt.Errorf("scene file name %q contains the character %q, which is not allowed", n, r)
		}
	}
	if reserved[strings.ToLower(strings.SplitN(n, ".", 2)[0])] {
		return fmt.Errorf("scene file name %q is reserved on Windows", n)
	}
	return nil
}

// FileStem returns a file name stem for a scene called displayName: the
// characters that file names cannot contain are dropped ("What?" -> "What").
// The result always passes ValidateSceneFile.
func FileStem(displayName string) string {
	var b strings.Builder
	for _, r := range displayName {
		if r < 32 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			continue
		}
		b.WriteRune(r)
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	if utf8.RuneCountInString(s) > 100 {
		s = strings.TrimSpace(string([]rune(s)[:100]))
	}
	if s == "" || s == "." || s == ".." {
		s = "Scene"
	}
	if reserved[strings.ToLower(strings.SplitN(s, ".", 2)[0])] {
		s += "_"
	}
	return s
}

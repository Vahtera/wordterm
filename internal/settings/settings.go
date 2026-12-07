// Package settings holds user preferences (TOML) and the key bindings.
package settings

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/Vahtera/wordterm/internal/storage"
)

// Action is a rebindable command. NavOnly actions only fire while the
// Navigator has focus, so they may use printable keys such as "+".
type Action struct {
	ID, Label, Default string
	NavOnly            bool
}

var Actions = []Action{
	{"help", "Help overlay", "ctrl+h", false},
	{"switch_pane", "Switch pane", "tab", false},
	{"screenwriter", "Screenwriter mode", "ctrl+0", false},
	{"save", "Save project", "ctrl+s", false},
	{"quit", "Quit", "ctrl+q", false},
	{"rename", "Rename item", "ctrl+r", true},
	{"move_up", "Move item up", "ctrl+up", true},
	{"move_down", "Move item down", "ctrl+down", true},
	{"indent", "Indent item", "ctrl+right", true},
	{"outdent", "Outdent item", "ctrl+left", true},
	{"add_scene", "Add scene", "ctrl++", true},
	{"add_chapter", "Add chapter", "ctrl+shift++", true},
	{"delete", "Delete item", "ctrl+-", true},
}

// Defaults of earlier versions. A stored binding that still equals one of them
// was never customised, so it moves to the new default instead of being kept.
var legacyDefaults = map[string]string{
	"help": "f1", "switch_pane": "f3", "screenwriter": "f11", "save": "f10", "rename": "f2",
	"move_up": "f5", "move_down": "f6", "add_scene": "+", "delete": "-",
}

// Keys that always keep their editing/navigation meaning.
var reserved = map[string]bool{"up": true, "down": true, "left": true, "right": true, "enter": true,
	"backspace": true, "delete": true, "home": true, "end": true, "pgup": true, "pgdown": true,
	"shift+tab": true, "ctrl+z": true, "ctrl+y": true,
	"ctrl+a": true, "ctrl+c": true, "ctrl+x": true, "ctrl+v": true,
	"shift+left": true, "shift+right": true, "shift+up": true, "shift+down": true,
	"shift+home": true, "shift+end": true, "shift+pgup": true, "shift+pgdown": true,
	"ctrl+shift+left": true, "ctrl+shift+right": true}

// ThemeColors names a color for each part of the screen: a palette name such as
// "dark_blue", a hex value such as "#336699", or "default" for the terminal's own color.
type ThemeColors struct {
	EditorBackground    string `toml:"editor_background,omitempty"`
	NavigatorBackground string `toml:"navigator_background,omitempty"`
	OverlayBackground   string `toml:"overlay_background,omitempty"`
	NavigatorForeground string `toml:"navigator_foreground,omitempty"`
	EditorForeground    string `toml:"editor_foreground,omitempty"`
	OverlayForeground   string `toml:"overlay_foreground,omitempty"`
	TitleForeground     string `toml:"title_foreground,omitempty"`
	FrameForeground     string `toml:"frame_foreground,omitempty"`
}

type Settings struct {
	NavigatorWidth   int               `toml:"navigator_width"`   // 0 = default (16)
	WriteSize        int               `toml:"write_size"`        // 0 = same as editor width
	WordWrap         bool              `toml:"word_wrap"`
	Autosave         bool              `toml:"autosave"`
	AutosaveInterval int               `toml:"autosave_interval"` // seconds, minimum 5
	DefaultSavePath  string            `toml:"default_save_path"` // parent folder for new projects
	AuthorName       string            `toml:"author_name"`       // author of new projects
	Theme            string            `toml:"theme"` // default, high-contrast, pastel, sakura, ocean or user
	// Themes optionally overrides single colors of a built-in theme, e.g. [themes.ocean].
	Themes map[string]ThemeColors `toml:"themes,omitempty"`
	Keys   map[string]string      `toml:"keys"`
}

func find(id string) (Action, bool) {
	for _, a := range Actions {
		if a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

func NavOnly(id string) bool { a, ok := find(id); return ok && a.NavOnly }

func Default() Settings {
	s := Settings{WordWrap: true, AutosaveInterval: 60, Theme: "default", Keys: map[string]string{}}
	for _, a := range Actions {
		s.Keys[a.ID] = a.Default
	}
	return s
}

// ExpandPath replaces a leading ~ with the home directory.
func ExpandPath(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "wordterm", "config.toml"), nil
}

// Load reads the config file. It never fails: a missing file gives defaults,
// and an unreadable one is moved aside (config.toml.broken) so it is not overwritten.
func Load() (Settings, string) {
	s := Default()
	path, err := Path()
	if err != nil {
		return s, ""
	}
	if _, err := os.Stat(path); err != nil {
		return s, ""
	}
	in := Settings{WordWrap: true, AutosaveInterval: 60, Theme: "default"}
	if _, err := toml.DecodeFile(path, &in); err != nil {
		os.Rename(path, path+".broken")
		return s, "Invalid config moved to config.toml.broken; using defaults"
	}
	s.NavigatorWidth, s.WriteSize = max(in.NavigatorWidth, 0), max(in.WriteSize, 0)
	s.WordWrap, s.Autosave = in.WordWrap, in.Autosave
	s.AutosaveInterval = max(in.AutosaveInterval, 5)
	s.DefaultSavePath, s.AuthorName = in.DefaultSavePath, in.AuthorName
	s.Theme, s.Themes = in.Theme, in.Themes
	if k, ok := in.Keys["add"]; ok { // the old "Add item" key is now "Add scene"
		if _, has := in.Keys["add_scene"]; !has {
			if in.Keys == nil {
				in.Keys = map[string]string{}
			}
			in.Keys["add_scene"] = k
		}
	}
	note := ""
	for _, a := range Actions {
		if k, ok := in.Keys[a.ID]; ok && k != a.Default && k != legacyDefaults[a.ID] {
			if err := s.SetKey(a.ID, k); err != nil {
				note = "Ignored key binding for " + a.Label + ": " + err.Error()
			}
		}
	}
	return s, note
}

func (s Settings) Save() error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(s); err != nil {
		return err
	}
	return storage.WriteFileAtomic(path, buf.Bytes(), 0o644)
}

// ActionFor returns the action bound to key, or "".
func (s Settings) ActionFor(key string) string {
	for id, k := range s.Keys {
		if k == key {
			return id
		}
	}
	return ""
}

func isPrintable(key string) bool { return key == "space" || utf8.RuneCountInString(key) == 1 }

// SetKey binds key to the action, rejecting Esc, reserved keys, conflicts and
// (for global actions) plain printable keys that would block typing.
func (s *Settings) SetKey(id, key string) error {
	a, ok := find(id)
	switch {
	case !ok:
		return fmt.Errorf("unknown action %q", id)
	case key == "esc":
		return fmt.Errorf("Esc is reserved for the main menu")
	case key == "" || reserved[key]:
		return fmt.Errorf("%q cannot be used: it is needed for editing and navigation", key)
	case !a.NavOnly && isPrintable(key):
		return fmt.Errorf("%q would block typing; use a function key or a Ctrl/Alt combination", key)
	}
	for _, o := range Actions {
		if o.ID != id && s.Keys[o.ID] == key {
			return fmt.Errorf("%s is already used by %q", key, o.Label)
		}
	}
	s.Keys[id] = key
	return nil
}

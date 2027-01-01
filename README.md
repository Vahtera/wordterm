# Wordterm

A distraction-free terminal writing app for chapter-based projects such as novels.
Plain-text files, no lock-in, one standalone executable per platform.

Written in Go with Bubble Tea v2, Lip Gloss and Bubbles-era Charm libraries.

![wordterm default window](https://github.com/Vahtera/wordterm/blob/main/default_screen.png?raw=true)

## Install / build

>[!TIP]
>Download ready-made binaries for Mac/Win/Linux from Releases.

>[!NOTE]
>macOS has stricter security. If you don't want to go through all the dialogs to grant access, run:
>
>`codesign --force --deep --sign - /path/to/wordterm`
>
>to locally sign the binary and allow macOS to run it without prompts.


You need Go (the version in `go.mod`).

    go install github.com/Vahtera/wordterm@latest     # installs the `wordterm` command

(Installed this way the About dialog shows the development version; use `build.sh` with `VERSION=...` for release builds.)

From a checkout:

    go mod tidy                 # first time: fetches dependencies and writes go.sum
    go run .                    # try it
    ./build.sh                  # vet + test + build all targets into dist/
    ./build.sh --native         # only this machine
    .\build.ps1                 # same as build.sh, for PowerShell

`dist/` then holds `wordterm-{linux,windows,darwin}-{amd64,arm64}[.exe]`, `wordterm-linux-{386,arm}`, and `SHA256SUMS`. Copy the file for your system anywhere on your `PATH`. No other files are needed. `VERSION=1.2.3 ./build.sh` stamps the version shown in **Help > About**.

> **Mobile & Legacy Hardware:**
> - **Android (Termux):** Use `wordterm-linux-arm64` (or `wordterm-linux-arm` on older 32-bit devices).
> - **iOS / iPadOS (iSH):** Use `wordterm-linux-386`.
> - **32-bit Linux (e.g., antiX / Pentium+):** `wordterm-linux-386` is compiled with `GO386=softfloat` and runs without SSE2.
> - Best used in landscape mode with a hardware keyboard; rebind any `Ctrl+` chords your terminal intercepts in **Settings > Rebind Keys**.


Dependencies: bubbletea v2, lipgloss v2, charmbracelet/x/ansi, rivo/uniseg, BurntSushi/toml.
If you start from a fresh checkout without `go.mod`: `go mod init github.com/Vahtera/wordterm`, then
`go get charm.land/bubbletea/v2 charm.land/lipgloss/v2 github.com/charmbracelet/x/ansi github.com/rivo/uniseg github.com/BurntSushi/toml` and `go mod tidy`.

## Usage

    wordterm                                    built-in read-only help (chapter Help, scene Keys)
    wordterm <project-dir>                      open a project
    wordterm <name>                             open a project by name: Default Save Path first, then ./<name>
    wordterm new <name> [-path DIR] [-author NAME]
                                                create a project and open it (DIR and author default to Settings)

Without arguments you get a read-only copy of the key list. Press Esc > File > New Project to start writing.

### Keys (defaults; all except Esc can be rebound in Settings > Rebind Keys)

| Key | Action |
|---|---|
| Esc | Main menu (fixed) |
| Ctrl+H | Help (current bindings) |
| Tab | Switch pane (Navigator / Editor) |
| Ctrl+0 | Screenwriter Mode on/off |
| Ctrl+S | Save project (asks first) |
| Ctrl+Q | Quit (asks Save / Discard / Cancel if there are unsaved changes) |
| Ctrl+Z / Ctrl+Y | Undo / redo (per open scene) |
| Navigator: arrows, Enter | Move, collapse/expand, open scene |
| Navigator: Ctrl++ | Add scene (inside the selected chapter, or after the selected scene) |
| Navigator: Ctrl+Shift++ | Add chapter (beside the selected item; use Indent to nest it) |
| Navigator: Ctrl+- | Delete item (a chapter must be empty before it can be deleted) |
| Navigator: Ctrl+R | Rename |
| Navigator: Ctrl+Up / Ctrl+Down | Move up / down (a scene at the edge of its chapter hops into the neighbouring chapter; the file moves too) |
| Navigator: Ctrl+Right / Ctrl+Left | Indent / outdent (into the chapter above / out of the current chapter) |
| Shift + arrows / Home / End / PgUp / PgDn | Select text |
| Ctrl+Left / Ctrl+Right | Move by word (Ctrl+Shift+Left/Right selects by word) |
| Ctrl+A | Select all |
| Ctrl+C / Ctrl+X / Ctrl+V | Copy / cut / paste |
| Backspace / Delete / typing / Enter | Replace or delete the selection |

All of these except Esc can be rebound in Settings > Rebind Keys. Ctrl+0, Ctrl++, Ctrl+Shift++ and the
Ctrl+arrow keys need a terminal that reports modified keys (Kitty, WezTerm, foot, Windows Terminal, iTerm2 with
"report modifiers", ...). On a US keyboard Ctrl++ is Ctrl+Shift+=; rebind Add chapter there.
In some terminals Backspace sends the same code as Ctrl+H; rebind Help if Backspace opens it.

Plain Left/Right with a selection jump to its start/end; any other movement clears it.
Ctrl+Z / Ctrl+Y undo and redo selection edits (a replace is one undo step).

Removed: the "Reload project" action (use File > Open Project...).

### Clipboard

Copy and cut fill Wordterm's own clipboard, so Ctrl+V pastes between scenes and projects, and they also send the
text to the system clipboard through the terminal (OSC 52). Kitty, WezTerm, foot and Windows Terminal accept that;
iTerm2 needs "Applications in terminal may access clipboard" enabled; macOS Terminal.app does not support it; inside
tmux you need `set -g set-clipboard on`. Terminals do not let programs read the system clipboard, so to paste text
from other programs use your terminal's own paste shortcut (Ctrl+Shift+V, or Cmd+V on macOS). That text replaces
the selection like any other paste.

The built-in help project is read-only, but you can select and copy from it.


### Menus

File: New Project..., Open Project..., Save, Save As..., Project Info..., Import, Export, Quit.
Settings: Navigator Size, Write Size, Screenwriter Mode, Rebind Keys, Word Wrap, Autosave, Change Theme..., Default Save Path..., Author Name...
Help: About..., Keys.

File → Project Info... edits the author and author info of the open project. Author Name in Settings only sets the default for new and imported projects.

## Import and export

### File > Import

Pick the source in the file browser. Wordterm makes a **new** project in the Default Save Path (it asks for a
folder if none is set), shows the number of chapters, scenes and words, lets you change the name, and opens it.
The source is only read, and an existing project is never overwritten. Text is imported without formatting.

- **Scrivener** (`.scriv` folder, Enter chooses it): the Manuscript folder only. Folders become chapters,
  documents become scenes. Notes, synopses, research and trash are left out.
- **Markdown**: `#` is the project, `##` a chapter, `###` a scene. Text directly below `##` becomes a scene called
  `contents`; headings of level 4 and deeper are ordinary text. Names are joined with underscores
  (`Story Catalogue (v15)` becomes `Story_Catalogue_v15`). Several `#` headings make several projects. If the file
  has references such as `[4, 6]`, you are asked whether to remove them.
- **ePub** (2 or 3, without DRM): the table of contents gives the structure. A top-level entry is a chapter, an entry
  with entries below it a sub-chapter, any other a scene. Pages before the first entry are left out.

### File > Export

The whole project, or the selected chapter, as **Markdown** or **ePub** (EPUB 3). In an ePub, each line of a scene
is a paragraph, `*word*` is italic, `**word**` bold, and a line such as `***` a centred scene break. The book's
language comes from `language` in the settings file. An existing file of the same name is overwritten.

An ePub made by Wordterm imports back with the same chapters, scenes and names (extra blank lines are not kept).
Markdown export does **not** round-trip fully: import reads headings below `###` as ordinary text and joins names
with underscores.

## Projects

Chapters can contain scenes and other chapters (up to 5 levels):

    Example/
    ├── Example.json
    ├── Chapter 1/
    │   ├── Scene 1.txt
    │   └── Chapter 1.1/
    │       └── Scene A.txt
    └── Chapter 2/
        └── Scene B.txt


![wordterm Example Project](https://github.com/Vahtera/wordterm/blob/main/example_project.png?raw=true)

Chapters are folders, scenes are `.txt` files; the order of everything is kept in the JSON. A project that uses no
nesting is saved in the original layout (`"format_version": 1`, chapters with a `"scenes"` list), so older builds can
still open it. Once a chapter contains a chapter, the project is saved as `"format_version": 2` and every chapter has
a `"children"` list of scenes and chapters in order:

    {"format_version": 2, "name": "Example", "chapters": [
      {"name": "Chapter 1", "children": [
          "Scene 1",
          {"name": "Chapter 1.1", "children": ["Scene A"]}]},
      {"name": "Chapter 2", "children": ["Scene B"]}]}

A scene is a plain string, or `{"name": "Scene 1", "file": "Scene 1_2"}` when its file name had to differ.
Older Wordterm builds refuse version 2 projects instead of opening them and losing the nesting.
Paths (shown in `last_opened_scene`) join chapter names with `/`. Deep nesting plus long names can hit the
260-character path limit on Windows.

### Working copy and saving

Opening a project copies it to a temporary working copy (`<temp dir>/wordterm/session-*`).
Everything you do happens in that copy. **The original is only written by Save, Save As and Autosave.**
Switching scenes or chapters never discards edits. If the original was changed outside Wordterm since you
opened it, Save asks before overwriting it, and autosave pauses instead of overwriting.

If Wordterm is killed or crashes, the working copy stays. The next start offers to **R**ecover,
**D**iscard or **S**kip each leftover copy. Edits are written to the working copy every 2 seconds, so at most
the last couple of seconds of typing can be lost. After recovering, the first Save asks once before overwriting
the original.

### Themes

![Sakura Theme](https://github.com/Vahtera/wordterm/blob/main/theme_sakura.png?raw=true)

Settings > Change Theme... previews each theme as you move through the list (Enter keeps it, Esc cancels).
Built in: **Default** (your terminal's own colors, exactly as without theming), **High-contrast**, **Pastel**,
**Sakura**, **Ocean**, and **User Theme**.

A theme sets eight colors: editor / navigator / overlay (menus and dialogs) background, editor / navigator /
overlay foreground (text), title foreground ("Wordterm", "Navigator", "Editor") and frame foreground (the lines).
The navigator background also fills the frame and status bar. Themes use 24-bit color; terminals with fewer
colors get the nearest match.

**User Theme** reads `theme.conf` from the config folder (next to `config.toml`). It is created at launch if it
is missing, with every color set to `default`, which means no theme. The file starts with a `[colors]` list of
named colors (`dark_blue`, `light_green`, ... you can edit it or add your own as `my_color = "#rrggbb"`), followed
by a `[theme]` section where each of the eight parts gets a name from the list, a hex value, or `default`.

Built-in themes can be tweaked in `config.toml`, for example:

    theme = "ocean"

    [themes.ocean]
    editor_foreground = "light_green"   # any palette name or "#rrggbb"
    title_foreground  = "#ffcc00"

![Ocean Theme](https://github.com/Vahtera/wordterm/blob/main/theme_ocean.png?raw=true)    

### Screenwriter Mode

![wordterm with Screenwriter Mode enabled.](https://github.com/Vahtera/wordterm/blob/main/screenwriter_mode.png?raw=true)

Shows only the writing column (width = Write Size), centred, with the cursor line kept in the vertical middle.
Prompts and messages appear on the bottom row only when needed.

## Settings file

Created on first change; plain TOML. Location: `~/.config/wordterm/config.toml` (Linux),
`~/Library/Application Support/wordterm/config.toml` (macOS), `%AppData%\wordterm\config.toml` (Windows).

    navigator_width = 0         # 0 = default (16 columns); the editor gets the rest
    write_size = 0              # 0 = same as the editor width
    word_wrap = true
    autosave = false            # off by default
    autosave_interval = 60      # seconds, minimum 5
    default_save_path = ""
    author_name = ""
    language = "en"             # language of exported ePubs, e.g. "fi"
    theme = "default"           # default | high-contrast | pastel | sakura | ocean | user

    [keys]
    save = "f10"                # one entry per action; see Settings > Rebind Keys

A config file that cannot be parsed is renamed to `config.toml.broken` and defaults are used.

## Known limitations

- Undo history is kept per open scene and is reset when you switch scenes.
- No selection, cut or copy inside the editor (paste from the terminal works).
- Text widths follow Unicode rules; a few terminals disagree on emoji or ambiguous-width characters, which
  can shift the cursor on those lines.
- Open Project cannot switch between drive letters on Windows.
- Autosave interval is set in the config file, not in a menu.
- Developed and tested on Fedora and PikaOS (KDE) with Kitty. Other systems and terminals follow the checklist in TESTING.md.

## Development

    go vet ./... && go test ./...

Layout: `internal/app` (model, menus, dialogs), `editor` (text buffer), `navigator` (tree), `project`
(format, operations, export), `importer` (Scrivener, Markdown, ePub), `storage` (working copy, atomic writes, recovery), `settings` (TOML, key bindings),
`ui` (layout and drawing helpers). Rule: the app only ever touches the working copy; only `storage.Session`
writes to the original.

## License

GPLv3, see LICENSE.

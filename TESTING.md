# Cross-platform test checklist

Automated: `go vet ./... && go test ./...` (run by CI on Linux x86-64/ARM64, macOS ARM64, Windows x86-64;
`./build.sh` cross-compiles all six targets). The items below need a person at a real terminal.
Record the result per system/terminal; "tested by the author" so far: Fedora 44 KDE, Kitty.

## Per system (Linux, Windows, macOS; x86-64 and ARM64 where you have the hardware)
- [ ] `wordterm` starts, shows the read-only help project; typing offers "create a new project".
- [ ] New Project creates the folder and opens it; the original folder is untouched until Save.
- [ ] Type in two scenes, switch back and forth: nothing is lost; Save writes both; reopen shows them.
- [ ] Quit with unsaved changes: Save / Discard / Cancel each behave correctly.
- [ ] Kill the process (`kill -9`, or close the terminal window / Task Manager): restart offers recovery; Recover restores the text.
- [ ] Resize the window to the minimum: "Terminal Size too Small" appears, any key quits, terminal is restored.
- [ ] Rename, move (including across chapters), add, delete chapters and scenes; check the files on disk match.
- [ ] Settings persist after restart (editor width, write size, word wrap, autosave, key rebinding).
- [ ] Open Project browses folders and opens a project; Save As creates a complete copy.
- [ ] F11 Screenwriter Mode: cursor line stays centred; leaving restores the layout.
- [ ] The exit leaves the terminal normal (cursor visible, no stray colours or alt-screen).

## Per terminal emulator
Suggested: Kitty, GNOME Terminal / Konsole, Alacritty, WezTerm, Windows Terminal (PowerShell and cmd), iTerm2, Terminal.app, tmux inside any of them.
- [ ] Box-drawing characters and `▾ ▸ ◂ █` render; selected row is clearly inverted.
- [ ] F1-F11 reach the program (some terminals or desktops use F11 for fullscreen; if so rebind it or use the menu).
- [ ] Paste of several lines works (bracketed paste).
- [ ] Alt/Ctrl combinations used for bindings are not intercepted.

## Themes
- [ ] Settings > Change Theme...: each built-in theme previews live; Esc restores the old one; Enter keeps it after restart.
- [ ] Default looks exactly like before themes existed (terminal colors, no background painted).
- [ ] With a theme, menus and dialogs drawn over the panes show no color glitches at their right edge.
- [ ] Cursor, selected navigator row and focused pane title are clearly visible in every theme.
- [ ] User Theme: edit `theme.conf` (for example `editor_foreground = "light_green"`), reselect User Theme, and the change shows; a typo shows a message and falls back to terminal colors.
- [ ] 256-color and 16-color terminals still look acceptable (nearest colors).

## Unicode and layouts
- [ ] Type and edit: å ä ö, é with combining accent, CJK (日本語), an emoji, right-to-left text (display order is not reordered; note any problems).
- [ ] Cursor movement and Backspace treat each of these as one character; wrapping does not split them.
- [ ] Non-US keyboard layout: letters, AltGr characters, and the `+` / `-` navigator keys work (rebind if your layout makes them awkward).
- [ ] Word counts match a reference count for text in several languages.

- [ ] Add chapters and scenes with Ctrl+Shift++ / Ctrl++; indent and outdent chapters and scenes with Ctrl+Right / Ctrl+Left; the folders on disk match the tree.
- [ ] Rename a chapter that contains the open scene: typing continues, Save writes into the renamed folder.
- [ ] Move (Ctrl+Up/Down) scenes and chapters, including past the edge of a chapter.
- [ ] Open a nested project from before this change (flat) and a nested one; both load; a flat project is still readable by the previous release.
- [ ] Tab switches panes; Ctrl+H, Ctrl+S, Ctrl+Q, Ctrl+R, Ctrl+0 work in your terminal.
- [ ] Narrow navigator: deep names end in an ellipsis; widening it in Settings shows more.
- [ ] Shift+arrows select across wrapped lines and line breaks; the cursor stays visible (underlined) inside/next to the selection; plain arrows clear it.
- [ ] Typing, Enter, Backspace, Delete and paste replace/delete a selection; Ctrl+Z restores it in one step.
- [ ] Ctrl+C / Ctrl+X / Ctrl+V work inside Wordterm; the copied text can be pasted into another program (if the terminal supports OSC 52).
- [ ] Ctrl+Shift+V / Cmd+V pastes system clipboard text over a selection.
- [ ] Ctrl+Left/Right and Ctrl+Shift+Left/Right behave in your terminal; Ctrl+A selects everything.
- [ ] Selections render correctly with word wrap off (long lines scrolling sideways), in Screenwriter Mode and in every theme.
- [ ] Ctrl+C no longer quits; Ctrl+Q still does.

## Import and export
- [ ] File > Import > Scrivener / Markdown / ePub: the browser lists only folders and matching sources; the new project opens.
- [ ] Importing under a name that already exists asks for another and leaves the old project alone.
- [ ] File > Export > ePub and Chapter to ePub: the book opens in your reader (Calibre, Apple Books, Kobo...) with a working table of contents.
- [ ] Import an ePub you did not make with Wordterm and check the chapter structure.

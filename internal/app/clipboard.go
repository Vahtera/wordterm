package app

import tea "charm.land/bubbletea/v2"

// clipboardCmd copies text to the system clipboard through the terminal (OSC 52).
// Not every terminal allows that; Wordterm's own clipboard (Ctrl+V) works regardless.
// If this does not compile with your Bubble Tea version, make it return nil.
func clipboardCmd(text string) tea.Cmd { return tea.SetClipboard(text) }

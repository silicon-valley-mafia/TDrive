# Feature requests

Features asked for on this branch that are not built yet. Each entry says what the user expects and where the work would go. Move an entry to [FEATURES.md](FEATURES.md) once it lands.

## 1. Jump to a file by typing its first letter

Requested by Deepesh on 2026-12-20. Not implemented yet.

### What the user wants

When a file is selected in the file list and the user presses a letter key, the selection should move to the next file whose name starts with that letter, the same way Windows File Explorer behaves.

### Expected behaviour (matching Windows File Explorer)

- Pressing a letter or digit moves the focus and selection to the next item after the current one whose name starts with that character. Matching ignores case.
- If no later item matches, the search wraps around to the top of the list. If nothing in the folder matches, nothing changes.
- Pressing the same letter again moves to the following match, so repeated presses cycle through every item that starts with that letter.
- Typing several characters quickly (within about one second of each other) matches the whole typed prefix. For example, typing `rep` jumps to `report.pdf` even when `readme.txt` comes first. After the pause the typed text resets and the next key starts a new search.
- Folders and files are both included, in the order the list currently shows them (the active sort applies).
- The jump selects only the matched row (like a plain click), scrolls it into view and makes it the keyboard-active row, so Arrow keys, Enter and Shift+Arrow continue from there.
- Keys typed while a text box, rename field, search box or dialog has focus are not affected.
- Keys with Ctrl, Alt or Cmd held keep their current shortcuts (for example Ctrl+A).

### Where it would go

- `frontend/src/modules/file-list.ts`, `handleListKeyDown`: the list already handles ArrowUp/ArrowDown, PageUp/PageDown, Home/End, Space, Enter and Ctrl+A here, and already skips inputs and modified keys. Add a type-ahead branch for single printable characters next to these cases.
- The search has to run over `getInteractiveFileListRows()` (the logical rows), not the rendered rows, because the list is virtualised and the match may be outside the visible window.
- Space currently toggles selection. Keep that when no type-ahead text is pending, and treat Space as part of the name only while a multi-character prefix is being typed.
- Tests: extend `frontend/src/modules/file-list.desktop.dom.test.ts` (next match, wrap-around, repeated letter cycles, multi-character prefix, timeout reset, no match, input focus ignored, trash view).
- Update the matching note in `docs/architecture/` when the behaviour lands.

### Open questions

- Should the trash view support it too? It allows focus but not selection today, so the jump would move focus only.
- On Android and iOS there is usually no hardware keyboard, so this is a desktop feature; confirm no mobile change is wanted.

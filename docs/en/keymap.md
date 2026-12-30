English | [Deutsch](../de/keymap.md)

# Custom keys and clicks

You can bind your own keys and mouse clicks, either on the “Keyboard” and “Mouse” pages of the “Settings” panel or in the file `keymap.json`. The default bindings are listed in [Keys and mouse](keyboard.md#default-bindings), the commands you can bind in [Commands](commands.md#commands).

## The Keyboard and Mouse pages

**Ctrl+K** (command `Keymap`) opens the “Settings” panel on the last shown of the two pages, with the focus in the table.

- **“Keyboard”** lists the keys, **“Mouse”** the clicks. Ctrl+Tab / Ctrl+Shift+Tab or a click in the page list switch pages.
- The header shows the path of `keymap.json` (“(not created yet)” while the file does not exist).
- The **table** has the columns Area, Key (or Click), Command and Source. Area is List, Tree, Keys (the keys of these pages) or Menus (the keys of the “Toolbars”, “Context menu” and “Favorites” pages); on the “Mouse” page it is the target, such as “List entry” or “Favorites ★”. Source is:
  - `default`: the default binding
  - `keymap.json`: your own or a changed binding
  - `removed` (dimmed): a default binding you removed
  - `error` (red): an entry that was skipped, with the reason
- **Typing** filters all columns, ignoring case, by the text shown and the English one. A click on a column header sorts.
- **Keys and clicks** are named here as in the menus, in the [language](language.md) of the interface. `keymap.json` always contains the English names.
- **Tab / Shift+Tab** move between page list, filter and table. ↑ ↓ PgUp PgDn Home End move the cursor, also from the filter. **Esc** first clears the filter, then closes the panel.

### Changing keys

The buttons at the bottom, the context menu (right click on a row, or Shift+F10) and these keys act on the row at the cursor. Every change takes effect at once and is saved to `keymap.json` in the background.

| Key | Button | Effect |
|---|---|---|
| Enter | Change key | Records the next key and moves the command to it; the old key becomes free |
| F2, double click | Edit | Edits the row: Area, Key and Command |
| Ins | Add | Records a key for the area of the cursor row, then opens the row for editing; Esc creates nothing |
| Del | Remove | Removes the key (a default key becomes `null` in the file) |
| Ctrl+R | Reset | Restores the default binding of the key |
| Ctrl+Tab, Ctrl+Shift+Tab | – | Next / previous page of the “Settings” panel |
| Ctrl+F | – | Focus in the search of the “Settings” panel |

The keys in this table can themselves be rebound (area “Keys”); the buttons, the right click and the double click always stay, so you cannot lock yourself out. Actions that are not possible are greyed out.

**Recording a key:** the panel asks for a key; modifiers alone do not count and Esc cancels. A key that cannot be bound shows the reason, and recording continues. If the key is already bound in the same area, DuxNav names the command: Enter replaces it, Esc cancels, another key tries that one instead. Esc itself cannot be recorded; bind it in the file.

**Editing a row (F2):**
- **Command** suggests names, flags, values, placeholders and paths as you type, like the [command line](commands.md#suggestions), including the options of settings and the names of presets, filters, tab groups and toolbars after `KEY=`. The syntax of the command is shown at the bottom left.
- **Key** is the key as text, as in `keymap.json`, for example `Ctrl+Alt+J`. In another language its key names work as well as the English ones.
- **Area** is a choice: Space, Alt+↓ or a click opens it; L, T, K and M choose directly.
- Tab / Shift+Tab move between the cells. Enter, ↑ ↓ or a click outside the cells accept the row; Esc discards it.
- An error is shown at the cell and the row stays open. If the new key is already bound, DuxNav names the command; a second Enter replaces it.

If a key gets its default command back, its entry disappears from the file and the row shows `default` again.

### Changing clicks

The “Mouse” page works the same way; the first button is “Change click”.

- **Recording a click (Enter):** a framed area “Click here” appears. Only clicks into it count, together with the Ctrl, Alt and Shift keys you hold. Middle click, right click and mouse buttons 4/5 count at once; a left click waits for the double-click time, so a second click makes a double click.
- A click that is fixed on this target (for example a click on an entry, which selects it) shows the reason and recording continues.
- **Add (Ins)** first asks for the target, then records the click.

## keymap.json

`keymap.json` in the [configuration folder](configuration.md) holds your changes, not the whole keymap. The “Keyboard” and “Mouse” pages write it; you can also edit it yourself. DuxNav reads it at start and again whenever it changes. Without the file the default bindings apply. If you delete it, DuxNav writes it again with the bindings in effect.

```jsonc
{
  "$schema": "./schemas/keymap.schema.json",
  "version": 1,
  "list": {
    "Ctrl+E": "Set TREE=toggle",                       // new key
    "F8": null,                                        // remove a default binding
    "F5": "Go UP",                                     // rebind a key
    "Ctrl+Shift+N": "CreateFolder NAME={prompt:Name}"
  },
  "tree": {
    "Ctrl+R": "Tree REFRESH"
  },
  "keys": {
    "F2": null,
    "Ctrl+E": "Keymap EDIT"
  },
  "menus": {
    "Ctrl+D": "Toolbars DUPLICATE"
  },
  "mouse": {
    "ListEntry": { "Ctrl+MiddleClick": "Open NEWTAB BACKGROUND" },
    "Favorites": { "MiddleClick": "Favorite TOGGLE" },
    "Tab":       { "MiddleClick": null }
  }
}
```

### Sections

| Section | Keys of |
|---|---|
| `list` | The listers |
| `tree` | The folder tree |
| `keys` | The “Keyboard” and “Mouse” pages; only `Keymap`, `Toolbars` and `Settings` commands |
| `menus` | The “Toolbars”, “Context menu” and “Favorites” pages; only `Keymap`, `Toolbars` and `Settings` commands |
| `mouse` | Mouse clicks, one object per target |

Each entry maps a key (or click) to a [command line](commands.md#syntax) with placeholders; `null` removes the binding.

- An entry replaces the default binding of exactly this key with exactly these modifiers.
- Other keys that run the same command stay: `"Ctrl+Shift+C": "Clipboard COPY"` keeps Ctrl+C.
- Menus show your own key before the default key.

### Key names

- The file knows only the English names, in every language of the interface. Modifiers `Ctrl`, `Alt`, `Shift` joined with `+`, in any order and case, then the key: `Ctrl+Shift+P`, `Alt+Up`, `Ctrl+Plus` or `Ctrl++`.
- Keys: letters and digits, characters such as `,` `.` `/`, `F1`–`F12`, `Up`, `Down`, `Left`, `Right`, `Home`, `End`, `PgUp`/`PageUp`, `PgDn`/`PageDown`, `Enter`/`Return`, `Esc`/`Escape`, `Tab`, `Space`, `Backspace`, `Del`/`Delete`, `Ins`/`Insert`, `Plus`, `Minus`, `Back` (browser back key).
- `Enter` means both Enter keys. Numpad keys act like the main keys and cannot be bound separately.

**Cannot be bound:**
- Keys that type text (letters, digits, characters, Space) without Ctrl or Alt, also with Shift: they filter or jump.
- Esc in the lister: it clears the filter and the selection and cancels folder sizes. In the tree Esc can be bound.
- Backspace can be bound, but first shortens an active filter.
- In `keys` and `menus`: ↑ ↓ PgUp PgDn Home End and Esc without modifiers.

### Click names and targets

Clicks are `Click`, `DoubleClick`, `MiddleClick`, `RightClick`, `Button4` and `Button5`, with modifiers like keys: `Ctrl+MiddleClick`. The targets and their default clicks are listed in [Keys and mouse](keyboard.md#mouse); clicks marked there as fixed cannot be rebound.

### Errors

At start, the “Configuration” dialog lists every faulty entry; the rest apply. After a change from outside, a “Keys” dialog lists them once. Errors are:
- an unknown key, target or click
- a key that cannot be bound, or a click that is fixed or not possible on this target
- a key in `mouse`, or a click in another section
- two spellings of the same key (both are skipped)
- a command line with a syntax error, an unknown command, argument or placeholder, an invalid value, or arguments that exclude each other (`Go UP NEWTAB`)
- an unknown section

What can only be checked when the command runs (a value from a placeholder, for example) is reported when you press the key. If the file is not valid JSON or its version is newer than the program, the default bindings apply.

### Good to know

- The pages save the file as plain JSON; comments and trailing commas are lost on the first save. The panel warns you before that.
- If `keymap.json` cannot be read, editing on the pages is locked and the file stays untouched.
- The file points to `schemas/keymap.schema.json`; editors such as VS Code then suggest keys, clicks and commands. See [Configuration](configuration.md).

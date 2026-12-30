English | [Deutsch](../de/toolbars.md)

# Toolbars

The toolbars sit above the folder tree and the listers, or at the bottom of the window. You change them on the window itself, on the page “Toolbars” of the [Settings panel](settings.md#the-settings-panel) (Ctrl+Shift+B), or in `toolbars.json`. The commands `Toolbar`, `Toolbars` and `Set TOOLBAR` are in [Commands](commands.md#toolbars).

## Using toolbars

- A click on a button runs its command in the active lister, like a key: errors appear as a dialog, `{prompt:…}` asks for input.
- A button is greyed out when its command has nothing to do there (Delete without entries, Undo without history).
- A button whose command already holds is shown as pressed, for example “Folder tree” while the tree is visible; menu entries show a check mark. See [Check marks and pressed buttons](#check-marks-and-pressed-buttons).
- The tooltip names the key bound to the command, for example “Rename (F2)”.
- While a [new version](updates.md#a-new-version-is-found) is waiting, a small dot marks the buttons and menu items whose command leads to it (`About`, `Update …`, `Settings PAGE=updates`), in the default toolbar the gear; the tooltip names the version.
- A **split button** has a command and a menu: the main part runs the command, the arrow opens the menu. A **menu button** opens its menu wherever you click.
- If the buttons do not fit, `»` at the end shows the rest as a menu.
- `Set TOOLBAR=off` hides all toolbars.

### Right click on a toolbar

A right click on a button, on free space or on `»` opens a menu:
- All toolbars, with a check mark on the visible ones; a click shows or hides one.
- “Position” (Top / Bottom), “Same row” and “Align” (Left / Right) for the toolbar you clicked.
- On a button also “Edit...” (opens the Toolbars page and starts editing the button) and “Remove” (after a question).
- “Toolbars...” opens the [Toolbars page](#the-toolbars-page).

### Arranging with the mouse

- **Moving a button:** drag it with **Alt** held down. A line shows where it lands, also on another toolbar. Esc cancels. Without Alt, a drag stays a click.
- **Moving a whole toolbar:** with Alt held down, each toolbar shows a grip at its first button. Drag the grip with Alt:
  - onto the edge of another toolbar: directly before or after it;
  - into free space of a row: the toolbar stays exactly where you dropped it;
  - into the top or bottom quarter of a row: into a row of its own before or after it.
  Moving works between top and bottom as well.
- **A file or folder as a button:** drag a single file or folder from Explorer or the lister onto a toolbar with **Alt** held down. The new button is named after the file, shows its icon and opens it (`Open PATH=…`, for folders `Go PATH=…`).

## Default toolbars

Without `toolbars.json` there are three toolbars in one row. Only Copy, Move, Rename, New Folder and Delete have text; the other buttons are icons and are named here after their tooltip. A `|` marks a separator.

DuxNav shows these buttons, their tooltips and menus in the chosen [language](language.md). In `toolbars.json` and on the page “Toolbars” their texts are always in English; the filter of the page and the search of the settings also find them by the text shown. The names “Files”, “View” and “Tools” are the same in every language, because commands use them too. A text or tooltip is translated only as long as it and the command of the button are those of the default; your own texts appear as they are written in the file.

**“Files”** (left)

| Button | Command | Menu |
|---|---|---|
| Copy | `Copy` | Copy to… |
| Move | `Move` | Move to… |
| Rename | `Rename` | “Rename” panel, also with subfolders |
| New Folder | `CreateFolder` | – |
| Delete | `Delete` | Delete permanently, restore from the Recycle Bin, also into the other lister, open and empty the Recycle Bin |
| \| Cut | `Clipboard CUT` | – |
| Copy to the clipboard | `Clipboard COPY` | Copy paths or names |
| Paste | `Clipboard PASTE` | Paste as shortcuts |
| \| Undo | `Undo` | – |

**“View”** (next to it)

| Button | Command | Menu |
|---|---|---|
| Search this folder and below | `Search PANEL` | Stop the search |
| Filter | `Filter PANEL` | Clear the filter, save as a named filter |
| Select | – | All, none, invert, by pattern, same as in the other lister |
| View | – | Views (also Extra large and Huge icons), “Sort by”, “Columns”, “Show hidden files”, “Show system files”, save as preset |
| Calculate folder sizes | `Sizes` | Cancel, “Automatic” |
| \| Folder tree | `Set TREE=toggle` | – |
| Second lister | `Set DUAL=toggle` | Side by side or “Stacked”, this folder in the other lister and back, copy or move the tab, submenu “Viewer position” with the five [places of the viewer](viewer.md#place) |
| Viewer | `Set VIEWER=toggle` | – |
| Tabs | – | New, duplicate, close others, “Lock”, save a tab group |

**“Tools”** (right)

| Button | Command | Menu |
|---|---|---|
| Go to | – | This PC, Recycle Bin, Home, AppData, Temp, ProgramData, Program Files, Windows, favorites |
| PowerShell here | PowerShell in the lister's folder | Windows Terminal, command prompt, PowerShell and command prompt as administrator, Explorer, Notepad |
| Command line | `CommandLine` | – |
| Settings | `Settings` | Pages “Keyboard”/“Mouse”, “Toolbars” and “Context menu”, dark or light, About |

Buttons and menu entries show their state, see [Check marks and pressed buttons](#check-marks-and-pressed-buttons). When a new version of DuxNav brings new default buttons or menu entries, they appear by themselves, also on a toolbar you moved, hid or renamed, as long as its buttons are unchanged (see [Default toolbars in the file](#default-toolbars-in-the-file)). A toolbar whose buttons you changed stays as it is; “Reset to default” on the Toolbars page brings the default buttons back and keeps its place.

### Check marks and pressed buttons

A menu entry with exactly one command line that already holds shows a check mark. A button with such a line is shown as pressed while it holds; for a split button only the main part, a greyed-out button never. This also applies to your own entries and to the [context menu](contextmenu.md).

- **Switches** (`on`, `off`, `toggle`): `on` and `toggle` hold when the switch is on, `off` when it is off. Examples: `Set HIDDEN=toggle` while hidden files are shown, `Set TREE=toggle` while the folder tree is visible, `Set SORTORDER=toggle` for a descending sort.
- **Values** hold when they apply: `Set VIEW=…`, `Set SORT=…`, `Set THEN=…` (the column is a further sort level), `Set SORTORDER=asc|desc`, `Set GROUP=…`, `Set VIEWERMODE=…`, `Tab LOCK=…`, `Filter PRESET=…` (without further arguments), `Settings <path>=<value>`.
- **Columns:** `Column SHOW=…` and `TOGGLE=…` while the column is visible, `HIDE=…` while it is hidden, `FILL=…` while this column (`none`: no column) fills.
- **Several arguments** on one line hold only if all of them do.
- **Never** checked: command sequences, `next`, `prev`, `cycle`, `larger` and `smaller`, lists with `Settings`, lines with `{prompt:…}`, and all actions (copy, go, `Column RESET` and so on).
- For this the default entries are called “Show hidden files”, “Show system files”, “Automatic” (folder sizes) and “Stacked”. Toolbars with changed buttons keep their texts; “Reset to default” brings the new ones.

## toolbars.json

The toolbars are stored in `toolbars.json` in the [configuration folder](configuration.md). The Toolbars page and the actions above write it; you can also edit it yourself, and DuxNav applies changes at once. Comments and trailing commas are allowed, but get lost when DuxNav saves the file.

```jsonc
{
  "$schema": "./schemas/toolbars.schema.json",
  "version": 2,
  "toolbars": [
    { "name": "Main", "buttons": [
      { "text": "Copy", "icon": "tabler:copy", "tip": "Copy to the other lister", "command": "Copy" },
      { "separator": true },
      { "icon": "C:\\Tools\\app.exe,0", "tip": "App", "command": "Go PATH=C:\\Tools" }
    ] },
    { "name": "Tools", "row": "same", "align": "right", "buttons": [ … ] }
  ]
}
```

**Fields of a toolbar:**

| Field | Meaning |
|---|---|
| `name` | Name, used by `Toolbar NAME=…` and in the right-click menu |
| `buttons` | The buttons |
| `default` | `"files"`, `"view"` or `"tools"` instead of `buttons`: the buttons of that [default toolbar](#default-toolbars-in-the-file) |
| `hidden` | `true` hides the toolbar; it stays in the file and on the Toolbars page |
| `position` | `"bottom"` puts it at the bottom of the window; default top |
| `row` | `"same"` puts it into the row of the previous toolbar in the file (at the same position); default a row of its own |
| `align` | `"right"` puts it at the right edge of its row; default left |
| `offset` | A fixed distance in dp from the edge of its side (0 to 10000), set by dragging the grip. Without it, toolbars line up next to each other |

If a row is too narrow, the gaps shrink first; then each toolbar gets a share and shows the rest in its own `»`. `"toolbars": []` hides the toolbar area entirely.

**Fields of a button:**

| Field | Meaning |
|---|---|
| `command` | A command line, or a list of command lines (see [Command sequences](#command-sequences)) |
| `menu` | The entries of a dropdown menu (see [Dropdown buttons](#dropdown-buttons)) |
| `text` | Text on the button; without it the button shows only its icon |
| `icon` | `tabler:<name>` for a built-in [Tabler](https://tabler.io/icons) icon, `<file>,<index>` for an icon from an `.ico`, `.exe` or `.dll` file (`%SystemRoot%` allowed), or `shell:<path>` for the icon the lister shows for that file or folder |
| `tip` | Tooltip; without it the text or the command line |

`command` or `menu` is required; both together make a split button. A separator is `{"separator": true}`.

### Default toolbars in the file

```jsonc
{ "name": "View", "default": "view", "row": "same", "offset": 737 }
```

- DuxNav saves a default toolbar this way as long as its buttons are unchanged, also if it was moved, hidden or renamed. It then gets the buttons of the DuxNav version that is running; name, visibility and place come from the file.
- Once you change, add or remove a button, the file holds all buttons of the toolbar, and it no longer follows new versions. If the buttons are the default ones again, by hand or with [“Reset to default”](#the-toolbars-page), it follows them again.
- `default` together with `buttons`, or any other value, makes the toolbar faulty.
- **Files from versions up to `Alpha-2026-12-26.01`** (`"version": 1`) hold a copy of the buttons. If the copy is unchanged and not older than December 15, 2026, the toolbar follows the default from the first start on. If you had removed only “Power” from the toolbar “View”, it comes back once.
- The old file is kept as `toolbars.json.v1.bak`. Older DuxNav versions cannot read the file any more once DuxNav has saved it after a change to the toolbars; to go back to such a version, rename the copy to `toolbars.json`.

### Command sequences

A button whose `command` is a list runs the lines one after another:

```jsonc
{ "text": "Temp tab", "icon": "tabler:folder", "command": ["Tab NEW", "Go PATH=C:\\Temp"] }
```

- Each line waits until the previous one is completely done: its prompts, any dialog, menu or input it opened, and the jobs it started. `["Copy", "Delete"]` therefore deletes only after copying has finished.
- Each line acts in the lister that is active at that moment: after `Tab NEW` the following lines work in the new tab.
- An error ends the sequence with a “Command failed” dialog naming the line. A line with nothing to do, a cancelled prompt, a dialog closed without a job, or a job that was cancelled or had errors end it without a message.
- The button is greyed out while its sequence runs. Other buttons, keys and menus stay free.

### Dropdown buttons

A button with `menu` opens a menu below itself:

```jsonc
{ "text": "Copy", "icon": "tabler:copy", "command": "Copy", "menu": [
    { "text": "Copy to…", "command": "Copy TO={prompt:Target}" },
    { "text": "Copy and delete", "command": ["Copy", "Delete"] } ] },
{ "text": "Go", "icon": "tabler:folder", "menu": [
    { "text": "Windows", "command": "Go PATH=C:\\Windows" },
    { "separator": true },
    { "text": "More", "menu": [ { "text": "Temp", "command": "Go PATH=C:\\Temp NEWTAB" } ] } ] }
```

- Menu entries have `text` (required), optionally `icon` and `tip`, and exactly one of `command` (one line or a list) or `menu` (a submenu, any depth). A separator is `{"separator": true}`.
- Entries are greyed out when they have nothing to do, and show the key of their command.
- In the `»` menu a menu button appears as a submenu; a split button as a submenu with its own command first.

### Errors

Errors in the file are listed in the “Configuration” dialog at start and in a “Toolbars” dialog after a change from outside, with the path to the entry, for example `button 3 (Go): item 2 (More): item 1 (Temp): unknown command …`. Faulty buttons are left out, the rest appear. If the whole file cannot be read, the default toolbars apply at start (after a change from outside the previous toolbars stay), editing is locked and the file is left untouched.

## The Toolbars page

**Ctrl+Shift+B** (command `Toolbars`) opens the page “Toolbars” of the Settings panel, with the focus in the table.

- The **table** shows the toolbars as an indented tree, in the order of the file: each toolbar, its buttons, their menu entries and submenus. Columns: Name, Kind (Toolbar, Button, Menu button, Split button, Item, Submenu, Separator, Error), Command and Icon. Hidden toolbars are grey, faulty entries red.
- **Details** below the table show all fields of the cursor row and, for errors, the reason. For a default toolbar, “Buttons” says whether it follows new versions (“default (View), follows updates of DuxNav”) or has other buttons (“changed; Reset to default brings back the default buttons”).
- **Typing** filters by name and command lines; matches stay visible with their parents, also from collapsed rows. Esc first clears the filter, then closes the panel.
- Every change applies to the toolbars at once and is saved in the background.

### Collapsing

Every row with entries below it has a ▸ (collapsed) or ▾ (expanded) at its start; a click on it collapses or expands the row without moving the cursor.

- **→** expands the cursor row or goes to its first entry, **←** collapses it or goes to its parent row. In the filter field ← and → move the text cursor.
- The context menu of a row has “Collapse” or “Expand”, “Collapse all” and “Expand all”; that of the free area the last two. `Toolbars FOLD=collapse|expand|toggle|all|none` does the same (`all` collapses all rows, `none` expands all).
- When the panel opens, the toolbars are collapsed, the menus inside them expanded. The state stays when you switch pages and ends when the panel closes.
- A new entry, moving, dragging, resetting and “Edit...” on a toolbar expand what would hide the entry.
- While the filter has text, there are no arrows, and “Collapse”/“Expand” are greyed out.
- ← and → in the table are fixed on this page and the page “Context menu” and cannot be rebound there.

| Key | Command | Effect |
|---|---|---|
| F2, Enter, double click | `Toolbars EDIT` | Edit the fields of the cursor row |
| Ins | `Toolbars ADD` | Menu “New”: Toolbar, Button, Menu button, Separator, Item, Submenu, and the default toolbars |
| Del | `Toolbars REMOVE` | Remove the row with everything below it (asks if there is content) |
| Alt+↑, Alt+↓ | `Toolbars UP`, `DOWN` | Move the row among its siblings |
| Shift+F10, right click | `Toolbars MENU` | Context menu |
| Ctrl+L | `Toolbars COMMANDS` | Show or hide the [command list](#command-list) |

These keys are in the area “Menus” and can be rebound (see [Custom keys and clicks](keymap.md)); they also apply on the pages “Context menu” and “Favorites”.

**Editing:**
- The fields are Name for a toolbar; Text, Icon, Tip and Command for buttons and menu entries; Text and Icon for submenus.
- **Command** has one command line per line; Enter starts a new line, an empty field removes the command. Suggestions work as in the [command line](commands.md#suggestions), including values and names after `KEY=`.
- **Icon:** “...” next to the field or Ctrl+Space opens the icon panel. A click, Enter or Space takes an icon at once; “Default” clears it, “Undo” restores the previous one.
- Enter (Ctrl+Enter in Command) accepts the field, Tab / Shift+Tab accept and move to the next or previous field, Esc discards the open field. An invalid value stays in the field with the reason below it.

**New entries** start as a draft and are edited right away; they reach the toolbar once they are valid (Enter). Esc discards the draft. Where a new entry goes depends on the cursor row: into it if it can hold the entry, otherwise after it.

**Dragging rows** with the mouse moves entries, also into and out of menus. A line marks the place before or after a row, a frame means into it. A button dragged into a menu becomes a menu entry and vice versa. Where something cannot go, the status line says why.

**Context menu** of a row: “New”, “Edit”, “Move up”, “Move down”, “Remove”, “Duplicate”, “Shown”, “Position”, “Same row”, “Align”, “Reset to default”, “Reset all toolbars…”, “Collapse” or “Expand”, “Collapse all”, “Expand all” and “Commands”.

**Resetting:**
- “Reset to default” (`Toolbars RESET`) gives the toolbar of the cursor row its default buttons again. Name, visibility and place stay as they are. This works for toolbars named “Files”, “View” or “Tools”.
- “Reset all toolbars…” (`Toolbars RESETALL`) replaces all toolbars with the three default toolbars in their default places, after a question. This also works when the file cannot be read.
- “New” ▸ “Default toolbar” (`Toolbars RESTORE=files|view|tools`) adds a default toolbar that you have deleted.

There is no undo on this page: what you remove is gone once the file is written.

### Command list

**Ctrl+L** shows the list of all commands on the right side of the page. Under each command it lists its variants, for example `Go BACK` or `Set VIEW=details`.

- Typing filters the list. Esc first clears the filter, then closes the list.
- Enter or a double click adds the line as a new button at the cursor row of the table; the focus stays in the list, so you can add several in a row.
- Drag a line into the table or directly onto a toolbar (no Alt needed).
- The new button has the command as text and no icon; F2 renames it.
- A command that needs an argument is only a heading; take one of the lines below it.

English | [Deutsch](../de/keyboard.md)

# Keys and mouse

The default keys and mouse clicks. Most of them run a command; the [default bindings](#default-bindings) below list which. Keys of the lister and the folder tree and most clicks can be changed in `keymap.json` or on the pages “Keyboard” and “Mouse” of the panel “Settings” (Ctrl+K), see [Custom keys and clicks](keymap.md). The commands themselves are described in [Commands](commands.md).

Keys inside the panels (Settings, Rename, Filter, Search, Toolbars) are described on the pages of those panels.

Menus, tooltips and the page “Keyboard” name keys in the [language](language.md) of the interface, in German for example “Strg+Umschalt+V”. In `keymap.json` they always have their English names (`Ctrl+Shift+V`).

## Lister

| Key / mouse | Action |
|---|---|
| ↑ ↓ PgUp PgDn Home End | Move the cursor; with Shift select a range, with Ctrl move only the cursor |
| ← →, Shift+mouse wheel | Scroll columns sideways if they do not fit; in List and the icon views, one column or tile further |
| Enter, double click | Open a folder, or a file with its default program |
| Backspace, Alt+↑ | Parent folder |
| Alt+←, Alt+→, mouse buttons 4/5 | Back / forward |
| F5 | Reload |
| Typing | Quick filter (or jump to the next name, see [Quick filter](interface.md#quick-filter)) |
| Esc | One step at a time: stop a running search (the results stay); clear the quick filter; cancel running folder sizes; close the Search or Filter panel; clear the selection |
| Ctrl+A, Ctrl+I, Ctrl+Space | Select all, invert the selection, toggle the cursor row |
| Ctrl+Plus, Ctrl+Minus | Select / deselect by pattern; if the pattern is invalid, the reason appears below the field |
| Ctrl+Shift+S | Select the same names as in the other lister |
| Ctrl+Shift+6, 5, 4, 3, 2, 1 | View Details, List, Power, Medium icons, Large icons, Extra large icons |
| Ctrl+mouse wheel | Next larger / smaller view (up to Huge icons, down to Details), `Set VIEW=larger` / `smaller` |
| F3 | [Viewer](viewer.md) on/off |
| Shift+F3 | Next [mode of the viewer](viewer.md#modes): Auto, Text, Hex |
| Ctrl+H, Ctrl+Shift+H | Show hidden / system files on or off |
| Ctrl+Alt+S | Calculate the size of the selected folders |
| Ctrl+F | Panel [“Search”](search.md#the-search-panel) below the list |
| Ctrl+Shift+F | Panel [“Filter”](filter.md#the-filter-panel) below the list |
| Ctrl+C, Ctrl+X, Ctrl+V | Copy, cut, paste (files, text or an image) |
| Ctrl+Ins, Shift+Ins | Copy, paste |
| Ctrl+Shift+V | Paste as shortcuts |
| Del, Shift+Del | Move to the recycle bin / delete permanently (with a question); in the Recycle Bin both delete permanently |
| F2 | Rename |
| Shift+F2 | Panel [“Rename”](rename.md#the-rename-panel) for the selection |
| Slow double click on a selected name | Rename |
| Ctrl+N | New folder |
| Ctrl+Z | Undo |
| Ctrl+J, click on the jobs in the status bar | Show the [job windows](file-operations.md#job-window): reopen closed ones, bring all to the front |
| Shift+F10, right click | Context menu of the entry; on the free area, the menu of the folder. With Shift: extended shell entries |
| Ctrl+Shift+P | Command line |
| Ctrl+, | Panel “Settings” |
| Ctrl+K | Panel “Settings”, pages “Keyboard” and “Mouse” |
| Ctrl+Shift+B | Panel “Settings”, page “Toolbars” |
| F1 | Dialog “About DuxNav” |

### Columns

| Mouse | Action |
|---|---|
| Click on a column header | Sort; click again to reverse |
| Shift+click on a column header | Add a sort level (up to three) or reverse it (`Set THEN=<column>`) |
| Right click on a column header | Choose columns, “Group by this column”, “Fill width”, “Size column to fit”, “Size all columns to fit”, “Reset columns” |
| Drag a column header | Move the column (Name stays first) |
| Drag the edge of a header | Change the width |
| Double click on the edge of a header | Fit this column to its content (`Column FIT=<column>`) |
| Ctrl+double click on the edge of a header | Fit all columns to their content (`Column FIT=all`) |
| Drag outside the Name column | Rubber band selection; Shift adds, Ctrl inverts |

### Groups

| Mouse | Action |
|---|---|
| Click on a group header | [Collapse or expand](grouping.md#collapsing-and-expanding) the group; by key with the command `Group`, which has no default key |
| Right click on a group header | Menu: collapse or expand this group or all, “Group by” |

## Tabs and layout

| Key / mouse | Action |
|---|---|
| Tab | Other lister |
| Ctrl+T, Ctrl+W | Copy of the current tab / close the tab |
| Ctrl+Tab, Ctrl+Shift+Tab | Next / previous tab |
| Alt+Shift+←, Alt+Shift+→ | Move the tab to the left / right in its tab bar (in the list) |
| Ctrl+Shift+Q | Next tab with a question |
| Middle click on a folder / on a tab | Open in a background tab / close the tab |
| Double click on the free tab bar | New tab |
| Mouse wheel over the tab bar | Scroll a tab bar that overflows |
| Drag a tab into the other lister | Move it there; with Ctrl copy it; Esc cancels |
| Click on the current tab | Locked tab with changes allowed: back to its folder |
| F9, Ctrl+F9 | Second lister on/off, side by side / one above the other |
| F8 | Folder tree on/off |
| Ctrl+Shift+E | Focus into the folder tree |

## Viewer

| Key / mouse | Action |
|---|---|
| F3 | [Viewer](viewer.md) on/off (also in the folder tree) |
| Shift+F3 | Next mode: Auto, Text, Hex (also in the folder tree) |
| Mouse wheel / Shift+mouse wheel over the viewer | Scroll text and hex up and down / sideways (sideways only without wrapping, also with a horizontal wheel) |
| Click on “Auto”, “Text”, “Hex” at the bottom of the viewer | Choose the mode; the list keeps the focus |
| Drag the divider of the viewer | Change its size; with “Between the lists” the divider before the viewer moves it |

## Path bar and favorites

| Key / mouse | Action |
|---|---|
| Ctrl+L, F4, click on the free path bar | Edit the path |
| ↓ ↑, Tab or →, Enter, Esc | In the path editor: choose a suggestion, accept it, go there, close |
| Click on ❯ | Subfolders of this segment (middle click on one: background tab) |
| Right click on ← → | History |
| Click on ★ | Favorites menu |
| Right click on ★, Ctrl+D | Add the current folder to the favorites or remove it |

## Folder tree

| Key / mouse | Action |
|---|---|
| Click | Open the folder in the active lister |
| Double click, click on ▸ | Expand / collapse |
| Middle click | Open in a background tab |
| ↑ ↓ ← →, Enter | Move, collapse / expand, open |
| Typing | Jump to the next matching name |
| F2 | Rename a favorite or folder (not drives, servers or shares) |
| Del, Shift+Del | Remove a favorite; remove a visited server from “Network”; delete a folder (recycle bin / permanently) |
| Drag | Copy, move or link a folder (drives can only be linked) |
| F5 | Reload the node |
| Ctrl+D | Add the folder to the favorites or remove it |
| Ctrl+J | Show the job windows |
| Shift+F10, right click | Context menu of the node |
| Esc, Tab, Ctrl+Shift+E | Focus back to the list |

## Toolbars

See also [Toolbars](toolbars.md#using-toolbars).

| Mouse | Action |
|---|---|
| Click on a button | Run its command in the active lister; a menu button or the arrow of a split button opens its menu; `»` shows the buttons that do not fit |
| Right click on a toolbar | Show or hide toolbars, position, edit or remove a button |
| Alt+drag a button | Move it, also to another toolbar |
| Alt+drag the handle of a toolbar | Move the whole toolbar |
| Alt+drag a file or folder onto a toolbar | New button that opens it |

## Job window

| Key | Action |
|---|---|
| ← → or Tab, Shift+Tab | Choose a button at the bottom |
| Enter, Space | Press the chosen button |
| Esc | Close the window (the job continues) |
| Ctrl+Tab, Ctrl+Shift+Tab | Pages Progress, Errors, Queue |
| ↑ ↓ PgUp PgDn Home End | Scroll the error list; choose a job in the queue |
| Ctrl+↑, Ctrl+↓ (Queue) | Move the chosen job up / down |
| Ctrl+Enter, Del (Queue) | Start the chosen job now / cancel it |

## Menus

Applies to all menus, including the context menu with the Windows entries. Menus have no letter keys.

| Key | Action |
|---|---|
| ↑ ↓, Home End | Choose an entry |
| Enter | Run the entry or open its submenu |
| → | Open the submenu |
| ←, Esc | Close the submenu; Esc in the top menu closes the menu |

## Text fields

Applies to all text fields: path bar, filter field, command line, dialogs, renaming in the list and the tree, tables in the settings. A text consists of parts: runs of letters and digits, or runs of other characters; spaces only separate. In `my-file_v2.txt` the cursor stops before `-`, `file`, `_`, `v2`, `.` and `txt`, in the path bar at `\`.

| Key / mouse | Action |
|---|---|
| Ctrl+← / Ctrl+→ | To the start of the current or previous / of the next part; with Shift, select |
| Ctrl+Backspace / Ctrl+Del | Delete up to the previous / next stop; a selection alone |
| Ctrl+Insert / Shift+Insert / Shift+Del | Copy / paste / cut, as Ctrl+C, Ctrl+V and Ctrl+X |
| End (when renaming) | First before the extension, a second End to the end; with Shift, select |
| Home (when renaming) | Inside the extension first to its start, a second Home to the start of the name; with Shift, select |
| Double click (when renaming in the list) | Select the part of the name under the mouse pointer |

## Checkboxes in dialogs

| Key | Checkbox |
|---|---|
| Alt+M | “Multiple folders, one per line” in “New folders” |
| Alt+A | “Do this for all further conflicts of this job” in “File already exists” |
| Alt+V, Alt+C, Alt+S, Alt+G | “View”, “Columns”, “Sort”, “Group” in “Save as preset” |
| Alt+A, Space | “Everything in the backup” in “Restore settings”; for the keys of the single parts see [Backup](backup.md#parts) |

## Default bindings

### Keys in the lister

These keys run commands. Fixed and not changeable: Esc, Backspace while a filter is active, and typing.

| Key | Command |
|---|---|
| ↑ ↓ ← → PgUp PgDn Home End | `Cursor UP`, `DOWN`, `LEFT`, `RIGHT`, `PAGEUP`, `PAGEDOWN`, `HOME`, `END`; with Shift add `EXTEND`, with Ctrl `KEEPSEL` |
| Alt+↑, Backspace | `Go UP` |
| Alt+←, browser back key | `Go BACK` |
| Alt+→ | `Go FORWARD` |
| F5 | `Go REFRESH` |
| Ctrl+A | `Select ALL` |
| Ctrl+I | `Select INVERT` |
| Ctrl+Space | `Select TOGGLE` |
| Ctrl+Shift+S | `Select SAMEASOTHER` |
| Ctrl+Plus | `Select PROMPT` |
| Ctrl+Minus | `Select PROMPT DESELECT` |
| Ctrl+F | `Search PANEL` |
| Ctrl+Shift+F | `Filter PANEL` |
| Ctrl+Shift+1, 2, 3, 4, 5, 6 | `Set VIEW=xlarge`, `large`, `medium`, `power`, `list`, `details` (`huge` has no default key) |
| F3 | `Set VIEWER=toggle` |
| Shift+F3 | `Set VIEWERMODE=cycle` |
| Ctrl+H | `Set HIDDEN=toggle` |
| Ctrl+Shift+H | `Set SYSTEM=toggle` |
| F9 | `Set DUAL=toggle` |
| Ctrl+F9 | `Set HORIZONTAL=toggle` |
| F8 | `Set TREE=toggle` |
| Tab | `Focus OTHER` |
| Ctrl+Shift+E | `Focus TREE` |
| F4, Ctrl+L | `Focus PATH` |
| Ctrl+Alt+S | `Sizes` |
| Ctrl+Shift+P | `CommandLine` |
| Enter | `Open` |
| Ctrl+C, Ctrl+Ins | `Clipboard COPY` |
| Ctrl+X | `Clipboard CUT` |
| Ctrl+V, Shift+Ins | `Clipboard PASTE` |
| Ctrl+Shift+V | `Clipboard PASTELINK` |
| Del | `Delete` |
| Shift+Del | `Delete PERMANENT` |
| F2 | `Rename` |
| Shift+F2 | `Rename PANEL` |
| Ctrl+N | `CreateFolder` |
| Ctrl+Z | `Undo` |
| Ctrl+T | `Tab DUPLICATE` |
| Ctrl+W | `Tab CLOSE` |
| Ctrl+Tab, Ctrl+Shift+Tab | `Tab NEXT`, `Tab PREV` |
| Alt+Shift+←, Alt+Shift+→ | `Tab MOVE=left`, `Tab MOVE=right` |
| Ctrl+Shift+Q | `Tab QUESTION` |
| Ctrl+D | `Favorite TOGGLE` |
| Ctrl+J | `Jobs` |
| Ctrl+K | `Keymap` |
| Ctrl+Shift+B | `Toolbars` |
| Ctrl+, | `Settings` |
| F1 | `About` |
| Shift+F10 | `ContextMenu` |

`Restore` (from the Recycle Bin) and `Delete RECYCLEBIN` (empty it) have no default key.

### Keys in the folder tree

They act on the node at the cursor. Typing to jump is fixed.

| Key | Command |
|---|---|
| ↑ ↓ ← → PgUp PgDn Home End | `Cursor UP`, `DOWN`, `LEFT`, `RIGHT`, `PAGEUP`, `PAGEDOWN`, `HOME`, `END` |
| Enter | `Tree OPEN` |
| Esc, Tab, Ctrl+Shift+E | `Focus LIST` |
| F2 | `Tree RENAME` |
| F5 | `Tree REFRESH` |
| F8 | `Set TREE=toggle` |
| F3 | `Set VIEWER=toggle` |
| Shift+F3 | `Set VIEWERMODE=cycle` |
| Shift+F10 | `ContextMenu` |
| Del | `Tree DELETE` |
| Shift+Del | `Tree DELETE PERMANENT` |
| Ctrl+D | `Favorite TOGGLE` |
| Ctrl+J | `Jobs` |
| Ctrl+K | `Keymap` |
| Ctrl+Shift+B | `Toolbars` |
| Ctrl+, | `Settings` |
| F1 | `About` |

### Mouse

Clicks act on the entry, tab or folder clicked, not on the cursor. The name in `keymap.json` is the first column; the page “Mouse” shows the second.

| Target | On the page “Mouse” | Click | Command |
|---|---|---|---|
| `Lister` (anywhere over a lister) | Lister | `Button4`, `Button5` | `Go BACK`, `Go FORWARD` |
| `ListEntry` | List entry | `DoubleClick` | `Open` |
| | | `MiddleClick` (on a folder) | `Open NEWTAB BACKGROUND` |
| | | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `ListBackground` (free area of the list) | List background | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` (menu of the folder) |
| `TreeFolder` | Tree folder | `Click` | `Tree OPEN` |
| | | `DoubleClick` | `Tree TOGGLE` |
| | | `MiddleClick` | `Tree OPEN NEWTAB BACKGROUND` |
| | | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `TreeBackground` | Tree background | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `Tab` | Tab | `MiddleClick` | `Tab CLOSE` |
| | | `RightClick` | `ContextMenu TAB` |
| `TabBar` (free area of the tab bar) | Tab bar | `DoubleClick` | `Tab NEW` |
| | | `RightClick` | `ContextMenu TAB` |
| `Back`, `Forward` | Back ←, Forward → | `Click` | `Go BACK`, `Go FORWARD` |
| | | `RightClick` | `Go BACK MENU`, `Go FORWARD MENU` (history) |
| `Up`, `Refresh` | Up ↑, Refresh ⟳ | `Click` | `Go UP`, `Go REFRESH` |
| `Favorites` (★) | Favorites ★ | `Click` | `Favorite MENU` |
| | | `RightClick` | `Favorite TOGGLE` |

Clicks without a command in this table can be bound as well, as can `Button4` and `Button5` on every target. The defaults apply with any modifier, except the double click on an entry (Ctrl and Shift change the selection there) and the right click in the list and the tree (Shift shows the extended menu).

**Fixed** and not changeable:
- A click on an entry, also with Ctrl or Shift (selection), and a click or drag on the free area of the list (selection, rubber band).
- A click and a right click on a group header.
- A click on a tab (choose, drag), on × and +, and on ▸ in the tree.
- Dragging, the drop menu, the column headers, the mouse wheel, and renaming with a slow double click.
- The path bar, the status bar and the toolbars.

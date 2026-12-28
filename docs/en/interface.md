English | [Deutsch](../de/interface.md)

# The interface

DuxNav's window has, from top to bottom: the toolbars, then the folder tree on the left and one or two listers on the right, each lister with its tab bar, path bar, file list and status bar. The [viewer](viewer.md) (F3) can be added below, between or beside the listers. All keys and clicks are listed in [Keys and mouse](keyboard.md).

![Folder tree and a single lister in Details view](../images/single-lister.png)

## Listers

A lister shows one folder. DuxNav has two of them:
- **F9** shows or hides the second lister, **Ctrl+F9** switches between side by side and one above the other.
- **Tab** moves the focus to the other lister. Commands such as copy and move use the active lister as source and the other one as destination.
- The divider between the listers can be dragged.

![Two listers one above the other](../images/layout-stacked.png)

### Tabs

Each lister has its own tabs.
- **Ctrl+T** opens a copy of the current tab, **Ctrl+W** closes it, **Ctrl+Tab** and **Ctrl+Shift+Tab** switch tabs. A double click on the free part of the tab bar opens a new tab, a middle click on a tab closes it.
- A middle click on a folder opens it in a background tab; “Open in new tab” in its context menu opens it in a tab in front.
- Drag a tab to reorder it, or move the current tab with **Alt+Shift+←** and **Alt+Shift+→** (`Tab MOVE`). Drag it onto the other lister's tab bar or list to move it there, with its history, view and columns; hold Ctrl to copy it instead. The last tab of a lister is always copied. Esc cancels the drag. “Move to other lister” in the tab context menu does the same.
- The mouse wheel scrolls a tab bar that has more tabs than fit.
- Whether a tab shows its close button ×, and whether a tab name includes the drive, can be set in the panel “Settings”.

**Locking a tab** (tab context menu “Lock”):
- **Locked:** navigating opens a new tab; the locked tab keeps its folder.
- **Locked, changes allowed:** you can navigate, but when you leave the tab or click it again, it returns to its folder.
- “Close others” leaves locked tabs open. With the setting “Closing a locked tab” set to “Ask first” (page “Tabs” in [Settings](settings.md#tabs)), ×, middle click, Ctrl+W and “Close” ask before closing a locked tab.

**Tab groups** (tab context menu “Groups”) save the tabs of one or both listers under a name. Loading a group replaces the current tabs; DuxNav first offers to save the current tabs as a group. Groups can be renamed and deleted from the same menu. They are stored in `tabgroups.json`; while that file [cannot be read](configuration.md#files-that-cannot-be-read), groups can only be loaded.

### Session

On exit DuxNav saves the tabs, layout, window position and tree width, and restores them on the next start (see [Getting started](getting-started.md)).

## The file list

### Views

Seven views, set per tab:

| View | Key | Shows |
|---|---|---|
| Details | Ctrl+Shift+6 | One row per entry with columns |
| Power | Ctrl+Shift+4 | Like Details, with 48 dp icons or [thumbnails](#thumbnails) in higher rows |
| List | Ctrl+Shift+5 | Names in columns from top to bottom, scrolled sideways |
| Medium icons | Ctrl+Shift+3 | Tiles with a 48 dp icon and a two-line name |
| Large icons | Ctrl+Shift+2 | Tiles with a 96 dp icon |
| Extra large icons | Ctrl+Shift+1 | Tiles with a 192 dp icon |
| Huge icons | – | Tiles with a 256 dp icon |

Ctrl+mouse wheel steps through the views, from Details up to Huge icons. “View” in the tab context menu, the context menu of the free area or the default toolbar “View” also switches them, and “Sort by” there sorts even without column headers.

What is said about Details in this documentation also holds for Power: columns, sorting by the column headers, and the settings “Selection in Details view” and “Right click in Details view”.

The tiles fill the width of the list: as many as fit go into a row, and the space left over is spread evenly. A name that does not fit into two lines shows “…” and its end in the second line, for example the number and the extension.

Entries appear while a folder is still being read, and lists with hundreds of thousands of entries scroll smoothly. Icons are loaded in the background, visible rows first. The list updates by itself when files change, also on network drives.

### Names that are cut off

If the mouse rests on a text that is cut off, the full text appears over it after half a second: in every view of the lister, in Details in every column, and in the [folder tree](#folder-tree). On a [tab](#tabs) the full name appears above the tab, so that its × stays free. Clicks, dragging and the mouse wheel act on the entry below; after a click the text stays away until the mouse moves to another one. While a visible lister shows the suggestions of its path bar or a [question in the tab](#questions-in-a-tab), no such text appears.

### Spaces in names

Spaces at the edge of a name are easily overlooked, and many programs cannot open names that end with one. DuxNav marks each of them with a small bracket (like `␣`) in the accent color:
- **At the start or end of a name:** in the listers, the folder tree, the preview of the panel [“Rename”](rename.md#the-rename-panel), and while you type a name: with F2, in that panel and in the dialog “New folders”. Other blanks count too, such as the no-break space. If a name ends with a dot, the spaces before it are marked as well (`name .`, `name .txt.`).
- **In paths and filters:** in the columns “Folder” (search results) and “Original location” (Recycle Bin) at the edges of each folder name, and at the start and end of the text in the [quick filter](#quick-filter) and in the bar for selecting by pattern (“Select:”, “Deselect:”), where a space counts too.
- **Before the extension** of a file (`name .txt`): in the listers, while you rename there with F2, and in the preview of the panel “Rename”. Only the last dot counts, so `a .tar.gz` has no bracket.

Two [settings](settings.md#lister) switch the brackets off: one those before the extension, the other all the rest. The name itself never contains them. Tabs, the path bar and the job window show none.

### Thumbnails

In the tile views and in Power, images (JPEG, PNG, GIF, BMP, TIFF, WebP) show a thumbnail instead of the icon of their type, in folders and in search results.
- The visible entries come first; until its thumbnail is ready, an entry shows the icon. Photos from phones are turned the right way up.
- Each row of tiles is only as high as its tallest picture: rows of landscape pictures are flatter. The pictures of a row stand on one line at the bottom, the names directly below. A click hits only the picture and its name. In Power all rows are equally high.
- Not for folders, not in the Recycle Bin and in This PC, and not for files that are only online (OneDrive): reading them would download them. A file that cannot be read keeps its icon.
- Thumbnails are cached on disk and are there at once the next time; a changed file gets a new one. Switch them off, choose the cache folder and its size in the [settings](settings.md#thumbnails).

### Columns and sorting

- Click a column header to sort, click again to reverse. **Shift+click** adds a second and third sort level; by command, for example `Set SORT=type THEN=size`.
- Folders always come first, in a [grouped](#grouping) list within their group. Names are sorted by the rules of a language (by default the system language; selectable in the panel “Settings”), with numbers by value: `file2` before `file10`.
- Right-click a header to choose columns: Name, Size, Type, Modified, Created, Extension, Attributes, Hard links (column “Links”, see [Links](links.md#recognizing-hard-links)). “Reset columns” restores the defaults. The Recycle Bin, search results and This PC have columns of their own, shared by all tabs there.
- Drag a header to move the column (Name stays first), drag the edge of a header to change the width. A double click on the edge fits that column to its content, Ctrl+double click fits all columns (also “Size all columns to fit” in the header menu).
- **Fill column:** one column fills the width of the list, Name by default. It grows and shrinks with the window, but never below its own width; below that the list scrolls sideways. “Fill width” in the header menu chooses the column; chosen again, no column fills.
- Dates can be shown as “Today”, “Yesterday” and “2 days ago” (panel “Settings”).

### Grouping

“Group by” in the tab context menu or the menu of the free area, or “Group by this column” on a column header, shows the entries in groups, for example by type, size or date (“Today”, “Yesterday”, “Last week” …). A click on a group header collapses or expands the group. Groups appear in all views except List. More under [Grouping](grouping.md).

### Selecting

- As in Explorer: click, Ctrl+click, Shift+click, and the cursor keys with Shift.
- **Rubber band:** drag outside the Name column (in the other views, next to icon and name). Shift adds, Ctrl inverts; the list scrolls at its edge.
- **Ctrl+A** selects all, **Ctrl+I** inverts, **Ctrl+Space** toggles the cursor row.
- **Ctrl+Plus** and **Ctrl+Minus** select and deselect by pattern: a wildcard such as `*.txt`, or `re:` followed by a regular expression. If the pattern is invalid, the reason appears below the field, which stays open.
- **Ctrl+Shift+S** selects the same names as in the other lister.

In Details view, the whole row belongs to the entry by default. With “Selection in Details view” set to “Only the icon and the name”, the area next to them is free space: a click there clears the selection, a drag starts a rubber band, a right click opens the folder's menu.

### Quick filter

Just start typing: a field “Filter:” opens below the list and the list shows only matching names. ↑, ↓ and Enter still work in the list, Tab returns to the list, Esc clears the filter. If you prefer jumping to the next matching name, as in Explorer, set “Typing in a list” to “Jump to the next name” in the panel “Settings”.

For filters by size, date or attributes see the panel [“Filter”](filter.md) (Ctrl+Shift+F).

### Hidden files, folder sizes

- **Ctrl+H** shows or hides hidden files, **Ctrl+Shift+H** system files.
- **Ctrl+Alt+S** (or “Calculate size” in the context menu) calculates the size of the selected folders in the background; the size grows while it is counted. Sizes count when sorting by size and in the totals and stay until something in the folder changes or you press F5.
- The switch “Folder sizes” in the tab context menu makes a tab calculate all its folder sizes by itself, visible ones first. This works on local drives only; new tabs inherit the switch. If a drive letter is assigned anew or connected later, the switch follows without a restart.

### Network drives that do not answer

Windows can take a long time to give up on a drive that does not answer. Meanwhile the viewer, folder sizes and thumbnails keep working on other drives; only requests to the same drive or share wait. In the folder tree, pressing F5 repeatedly on such a folder starts no further attempts; once it answers, DuxNav reads it again.

A local path that leads to a network drive through a junction or symbolic link counts as local here and can hold up the local drive.

### Special places

- **This PC** lists all drives with label and type, and the columns Total size, Free space, Used (with percent) and File system. Drives that are not ready have empty cells. Free and used space follow other programs, as in the [status bar](#status-bar); sorted by them, the list reorders itself and the cursor stays on its drive.
- **`\\server`** lists the shares of a server; `\\wsl.localhost` and `\\wsl$` list the WSL distributions.
- **Recycle Bin** shows the deleted entries with their original location and the date they were deleted. Open it from the folder tree, with `Go RECYCLEBIN`, or by typing “Recycle Bin” in the path bar. See [File operations](file-operations.md#recycle-bin).

Shortcuts (`.lnk`) to folders open the folder; files open with their default program.

### Folders without access

If your rights are not enough for a folder, the list shows a lock, “Access denied” and the path. The tab stays on this path, also after a restart; Back leads to the previous folder. The buttons:

- **Open as admin** (`Go ADMIN`) shows the folder with administrator rights after the Windows UAC prompt. Its access rights stay as they are.
  - It also applies to the subfolders, to F5, back and forward, until the tab leaves the folder or is closed. The status bar shows “as admin”. Changes by other programs appear by themselves, as long as the [helper process](admin.md#limits) runs.
  - If the path was that of a file, the folder of the file opens with the cursor on it.
  - DuxNav never does this on its own, not at start and not with F5. A new tab shows the notice again.
  - The [viewer](viewer.md) works there. Folder tree, folder sizes, search and thumbnails keep using your normal rights.
  - Copying, moving and deleting there ask with [Retry as admin](file-operations.md#retry-as-admin).
  - If a policy of your organization blocks administrator rights for DuxNav, the notice says so after the attempt.
- **Grant access…** (`Go GRANT`) permanently gives your account the right to read the folder and everything that inherits its access rights, and to run programs there, after a question. All programs you run get this right too, so for folders of Windows “Open as admin” is the better choice.
  - At the root of a drive or network share, the right holds for the whole drive or share; the question warns of this.
  - If the path leads through a junction or link, the question also names the place where the folder really lies. Only this folder is changed; if another one has taken its place, the job reports an error.
  - UAC asks only if your account may not change the access rights itself. If access is still denied afterwards, by another entry, a folder above or the network share, DuxNav takes the new right back and says so.
  - [Undo](file-operations.md#undo) takes the right back while DuxNav is running and the job is among the last 20, later the page “Security” of the Windows properties does.
  - Some folders, such as `WindowsApps`, do not let administrators change their rights either. DuxNav does not take ownership of a folder.
- **Retry**, **Go up** and **Close tab**.

How the administrator rights are limited is described in [Administrator rights](admin.md).

### Opening files there

In a folder opened as admin, your normal programs cannot read the files. A double click, Enter or `Open` therefore asks first:

- **Open as administrator** starts the program of the file with administrator rights, on the original. UAC asks every time. The question names the program with its full path, and parameters its file type adds. If the program runs the file, for example a script, the question says so and warns of files from the internet. If this way is not possible, for example for store apps, the question says why.
- **Open a copy** opens a read-only copy in the temp folder with your normal rights. It is there only with the setting “Offer copies of files opened as admin” (page “Lister” in [Settings](settings.md#lister)), because all programs of your account can read the copy until DuxNav exits, or until its next start if a program still holds the copy open then. More under [Administrator rights](admin.md#a-copy-with-open-a-copy).
- **Programs** (`.exe`, `.com`, `.bat`, `.cmd`) start only as administrator. If the program lies somewhere else than the tab shows, the question names the real place. If another file has taken its place after the question, nothing starts. Batch files with a `%` in their path, and programs on drives such as FAT where Windows cannot identify a file reliably, cannot be started this way; a message says why. The same goes for programs whose name ends with a dot or a space, such as `p.exe.`.
- **Shortcuts** are followed without a question: folders open in the tab, everything else starts with your normal rights. If a shortcut itself asks for administrator rights, a question shows its target and parameters first. Those downloaded from the internet lead only to folders.

A program that is already running with normal rights and allows only one instance may take over the file and then fail to open it. Close the program first.

## Status bar

Below each list: the number of folders and files, the total size, and the free space of the drive. The free space is read again every 10 seconds, on network drives every 30 seconds; two [settings](settings.md#lister) change that. Running jobs show their progress and throughput there; a click or Ctrl+J opens the job window. An active advanced filter shows as “Filter: … ▾”, with a menu to edit, save or clear it.

Errors never appear in the status bar: they come as a dialog.

## Folder tree

The tree on the left has the groups Favorites, User Folders, This PC and Network. It follows the active lister.
- A click opens a folder in the active lister, a double click or a click on ▸ expands it, a middle click opens it in a background tab.
- The header above the tree collapses everything, switches following on and off, and hides the tree. **F8** shows or hides the tree, **Ctrl+Shift+E** moves the focus into it.
- In the panel “Settings” you choose which groups appear and in which order, whether hidden and system folders show, and where the Recycle Bin appears.
- F2 renames a folder or favorite, Del and Shift+Del delete a folder or remove a favorite. Favorites [follow](favorites.md#renamed-and-moved-folders) folders that DuxNav renames or moves.

## Path bar

- Each segment of the path can be clicked. The ❯ after a segment opens a menu of its subfolders.
- **Ctrl+L**, **F4** or a click on the free part of the path bar edits the path. Suggestions appear while you type; ↓ ↑ choose, Tab or → accept, Enter goes there, Esc closes. `%VAR%` and `~` are resolved, except in the part that already names the current folder. A file path opens the file's folder with the cursor on the file; nothing is run.
- A relative path such as `sub` or `..\other` starts at the lister's folder, `\x` at the root of its drive (see [Relative paths](commands.md#relative-paths)).
- ← → ↑ ⟳ go back, forward, up and reload. A right click on ← or → shows the history. The mouse buttons 4 and 5 also go back and forward.
- Back and forward put the cursor on the entry it was on and the list where it stood, also in the icon views. Up does the same when you came down from the parent folder through this folder; otherwise the cursor goes to the folder you came from.
- ★ opens the favorites menu; a right click on ★ or **Ctrl+D** adds the current folder to the favorites or removes it (see [Favorites](favorites.md)).

## Menus

DuxNav draws its own menus. The context menu of files and folders combines DuxNav's entries with the real Windows shell menu (Send to, Open with, New, and third-party extensions). Shift+right click shows the extended shell entries. Menus have no letter keys; use the cursor keys and Enter.

If a shell extension of another program hangs, usually only its own entries are missing (“… is not responding…”). If it holds up the whole Windows part, the menu shows “Shell extensions are not responding…” next to DuxNav's entries; close it, and once the query has hung for 10 seconds, the next menu asks Windows afresh. The same applies if an extension hangs in a submenu or while a menu closes. With four such queries still hanging, menus show that line at once.

## Questions in a tab

Confirmations and messages that come from one tab (deleting, emptying the Recycle Bin, a failed navigation, a conflict in a job without job window) appear over that tab only. The other lister and the other tabs stay usable.
- A tab with an open question shows a yellow “?” and a yellow line. If it is scrolled out of view, the arrow on its side of the tab bar turns yellow.
- **Ctrl+Shift+Q** jumps to the next tab with a question.
- Enter, ←/→ and Esc work as in any dialog; the tab keys (Tab, Ctrl+Tab, Ctrl+W) still work, so you can leave the tab without the mouse.
- Closing the tab cancels its questions. A question of a running job then moves to a window dialog, and the job continues.

Questions from the folder tree, and those whose tab no longer exists, appear as a window dialog.

## Rows in use

While a copy or move is working on entries, their rows are faded and locked: they cannot be selected, and commands, dragging and renaming skip them. Locked folders can still be opened.

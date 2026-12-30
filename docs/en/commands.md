English | [Deutsch](../de/commands.md)

# Commands

Almost everything DuxNav does is a **command**: a line such as `Go UP` or `Copy TO=D:\Backup`. Keys, mouse clicks, menus and toolbar buttons all run commands, and you can type them yourself in the command line.

This page is the reference: the command line, the syntax, placeholders and all commands. Which key runs which command is in [Keys and mouse](keyboard.md#default-bindings); how to bind your own keys is in [Custom keys and clicks](keymap.md); settings are in [Settings](settings.md). How folders from Windows and Win+E open in DuxNav is in [Replacing the Explorer](explorer.md).

## Command line

**Ctrl+Shift+P** opens an input bar below the file list.

- **Enter** runs the command. On success the bar closes; on an error it stays open and shows the reason below.
- Below the bar you see the **syntax** of the command you are typing, for example `Favorite [TOGGLE] … [MOVE=up|down] [PATH=<path>]`.
- **↑ / ↓** (with no suggestion list open) bring back the last 20 commands.
- **Esc** first closes the suggestion list, then the bar.
- **While a command waits** for a drive that is slow to answer, the bar shows “Running… Esc cancels”. Enter does nothing until then, and Esc drops the command without a message; programs already started by `Run` or `Open` keep running. If the bar only loses the focus, it closes and the command goes on (see [below](#when-a-command-has-to-wait)).

### Suggestions

While you type, a list above the bar suggests command names, the flags and `KEY=` arguments not used yet, and after `KEY=` the allowed values. Case does not matter.

- **↓ / ↑** choose, **Tab** takes the chosen (or first) suggestion, **→** or a click takes the chosen one. **Enter** on a chosen suggestion takes it and runs the line.
- **Ctrl+Space** opens the list without typing; on an empty line it lists all commands.
- **Paths:** for path arguments (`PATH=`, `TO=`, `FILES=` and bare paths such as `Go C:\Us`) the list shows the entries of the folder typed so far. Without `\` it starts in the lister's folder, followed by drives and known folders. `\x\` means the drive of the lister's folder. `%VAR%` and `~` are expanded. Folders are inserted with a trailing `\` so you can keep going; paths with spaces are quoted automatically.
- After `{source}` or `{dest}` the list shows the entries of the active or the other lister, for example `Go {dest}"\My Docs\"`.
- **Values and names:** after `KEY=` the list also offers
  - for `Settings <path>=` the options of that setting, plus `next`, `prev` and `cycle`; for yes/no settings also `on`, `off` and `toggle`;
  - your own names for `Preset APPLY=`, `RENAME=`, `DELETE=`, `Filter PRESET=`, `FilterPreset RENAME=`, `DELETE=`, `Rename PRESET=`, `RenamePreset RENAME=`, `DELETE=`, `TabGroup LOAD=`, `RENAME=`, `DELETE=` and `Toolbar NAME=`;
  - the jobs for `Jobs … ID=`;
  - `all`, `files` and `folders` for `SHOW=` of `Filter` and `Search`.
  - Names with spaces, `"`, `{`, `}` or `=` are inserted in quotes, for example `Preset APPLY="Wide view"`. Free values (patterns, criteria such as `SIZE=`, the folder of `Settings thumbnails.cacheDir=` and `backup.dir=`, the parts of `Backup RESTORE ONLY=`) have no suggestions.
- **Placeholders:** typing `{` in a value lists the [placeholders](#placeholders) with a short description.
- The same suggestions appear in the “Command” column of the [Keyboard and Mouse pages](keymap.md#the-keyboard-and-mouse-pages) and in the toolbar editor.

## Syntax

```
Go PATH="C:\Program Files" NEWTAB
Select PATTERN=*.go
Set VIEW=list HIDDEN=on
```

- The first word is the command. After it, in any order: arguments `KEY=value`, flags without a value (`NEWTAB`) and plain values.
- The main plain argument of a command (for example `PATH` for `Open`, `ARGS` for `Run`) can also be written with its name. Every other argument may appear only once.
- A plain value that looks like `name=value` needs quotes: `"out=foo"`.
- Case does not matter, neither in commands nor in arguments.
- Quotes allow spaces; `""` inside quotes is a literal quote. A backslash has no special meaning.
- A flag is a bare word; `"UP"` in quotes is a value.
- Errors name the column, for example `unknown command "Selct" at 1`.

## Placeholders

| Placeholder | Value |
|---|---|
| `{source}` | Folder of the active lister |
| `{dest}` | Folder of the other lister (an error if only one lister is open) |
| `{selpaths}` | Selected entries as full paths; without a selection the entry at the cursor |
| `{sel}` | The same as names |
| `{file}` | Full path of the first entry |
| `{name}` | Its name without extension |
| `{ext}` | Its extension without the dot |
| `{dir}` | Its folder |
| `{prompt:Label}`, `{prompt:Label\|Default}` | Asks for the value when the command runs, for example `CreateFolder NAME={prompt:Folder name}` or `Move TO={prompt:New name\|{name}.{ext}}` |

- Placeholders are replaced after the line has been split, value by value. A path with spaces therefore stays one value without extra quotes.
- `{sel}` and `{selpaths}` must stand alone as a plain value; they become several values.
- `{{` is a literal `{`, `{%}` a literal `%`.
- **Names such as `%TEMP%.txt`:** in paths, what a placeholder inserts is taken literally; `%VAR%` and `~` are expanded only in what you typed. `Open {file}` therefore opens exactly that file, and `Go {dest}\%USERNAME%` expands only `%USERNAME%`.
  - To type such a name yourself, write `{%}`: `Open {%}TEMP{%}.txt`. DuxNav does so in lines it creates, for example for a button for such a folder.
  - The answer to `{prompt:…}` counts as typed; a default with placeholders that you accept unchanged is taken literally.
- In the Recycle Bin, `{source}` and the entry placeholders fail, because they would name Windows' internal files. In search results the entry placeholders name the hits and `{dir}` the hit's folder; `{source}` fails there.
- With `Run … EACH` the line is filled in once per entry, so `{file}`, `{name}` and so on stand for that one entry.

### Prompts

- A prompt appears as a bar in the lister, where the command line is. Enter accepts, Esc quietly cancels the whole command, also while it waits for a drive after the last answer.
- Several prompts in one line come one after another; a label that appears twice is asked only once.
- The default is preselected in the input. Placeholders in it are filled in, except `{sel}`, `{selpaths}` and another prompt.
- If the command fails after you answer, the reason appears below the input, which stays open.
- A menu entry with a prompt is never greyed out, because only your answer decides whether there is anything to do.

## Relative paths

`Go`, `Open`, `Run`, `Search FROM=`, `Backup FROM=`, `Favorite PATH=`, `TO=`, the files of `Copy`, `Move`, `Delete` and `Clipboard COPY` or `CUT`, and the [path bar](interface.md#path-bar) take a path that is not complete in the same way:

| Path | Meaning |
|---|---|
| `sub`, `..\other` | From the lister's folder; in a tab with search results from the folder the search started in |
| `\x` | From the root of the drive or share the lister shows |
| `C:` | The root of the drive |
| `C:x` | An error (“… is not a full path”), because Windows would take it from a folder you cannot see |

- In This PC and in the Recycle Bin there is no folder to start from, so a relative path is an error there too. Only `Restore TO=` starts at the folder of the other lister; if that one shows no folder, `TO` needs a full path.
- **A space at the start** belongs to the name in `Go`, `Search FROM=` and the path bar: ` foo` is the folder with the space. Before a full path, a path from the root such as `\x`, a drive, a quotation mark or a name such as “This PC” it does not count.
- **Files of `Copy`, `Move`, `Delete` and `Clipboard COPY` or `CUT`**, for example `Delete a.txt`:
  - In a tab with search results, in the folder tree and in the menu of the path bar they need a full path (`{file}`, `{selpaths}`); `Delete {sel}` is an error there. The entries lie in other folders, so a bare name could hit the wrong file.
  - `%VAR%` and `~` are expanded only in paths that contain a `\` and are not already full (`%TEMP%\a.txt`, `~\a.txt`). A bare name and a full path are taken literally.
  - If one of several paths is invalid, nothing runs.
- If a path in `Go`, `Favorite PATH=`, `Search FROM=`, the field “From” or the path bar begins with the lister's folder, that part is taken literally, even if it looks like a variable.
- `Go … OTHER` takes a relative path from the lister the command runs in, not from the other one.
- **Names of places:** “This PC” and “Recycle Bin” work in the path bar and in paths such as `Go PATH=`, ignoring case. In another [language](language.md) their names in that language work as well. A folder that has such a name itself needs `.\Recycle Bin` or the full path.
- For a bare program name in `Run` see [Programs](#programs).

## When a command has nothing to do

- A command with nothing to do reports `not available here`, for example Paste with an empty clipboard, `Undo` with no history or `Tab CLOSE` on the last tab. The command line shows this; a key stays silent.
- Menu entries are greyed out when their command has nothing to do. The key shown next to an entry is its default key.
- While a tab is waiting for an answer to a [question](interface.md#questions-in-a-tab), commands that act on its folder or entries do nothing for that tab; commands such as `Tab`, `Focus`, `Jobs`, `Settings` or `Undo` still work, as do `Set DUAL`, `Set VIEWER` and `Set VIEWERMODE` without further arguments and `Search`, `Filter` and `Rename` with `PANEL CLOSE`.
- If a command from a key, menu or toolbar fails, a “Command failed” message appears in the tab it was meant for, until you press “OK”; from a button in the panel “Settings”, it appears in the window.

## When a command has to wait

- A command from a key, button or menu that waits for a drive shows the bar above the list and a mark on the tab, after 2 seconds also the text “Running …”. The list stays usable. Such a command cannot be cancelled; only Esc in the [command line](#command-line) or a [prompt](#prompts) does that.
- The same command with the same files and folders does not start a second time in the tab while it waits. `Run` and opening files are excepted.
- A command that first has to check a drive or folder waits at most 30 seconds. After that it fails with “no answer after 30 s”, and a late answer starts nothing any more. If you close the tab meanwhile, the command is dropped. `Open`, `Diagnostics PPROF`, `Diagnostics LOG` and `Delete RECYCLEBIN` have no such limit.

## `Set` or `Settings`

- `Set` changes the state of the tab and the window: view, sort, grouping, second lister, folder tree, viewer. It is stored in the session and in presets.
- `Settings <path>=<value>` changes `settings.json`, like the [Settings panel](settings.md#the-settings-panel); `Settings` without a path opens that panel.
- Until version `Alpha-2026-12-13.02` the command with paths was called `Setting`. In your own `keymap.json`, `toolbars.json` and `contextmenu.json`, replace `Setting` with `Settings`; old lines report “unknown command” when loaded.

## `next`, `prev` and `cycle`

- `next` and `prev` go to the next or previous option and stop at the end; there the command is greyed out.
- `cycle` goes round: after the last option it starts again with the first. It suits toolbar buttons and keys.
- `Settings <path>=` knows all three; `Set VIEW`, `Set VIEWERMODE` and `Tab LOCK` know only `cycle`. For single steps `Set VIEW` has `larger` and `smaller`. Until `Alpha-2026-12-13.02` these three went round with `next`; such lines in your own files now report an error when loaded, replace `next` with `cycle`.

## Commands

### Navigation

| Command | Effect |
|---|---|
| `Go UP`, `Go BACK`, `Go FORWARD`, `Go REFRESH` | Parent folder, back, forward, reload |
| `Go BACK COUNT=<n>`, `Go FORWARD COUNT=<n>` | n steps back or forward |
| `Go BACK MENU`, `Go FORWARD MENU` | History menu; add `OTHER` for the other lister's history |
| `Go PATH=<path>` or `Go <path>` | Open a folder; `%VAR%` and `~` are expanded, [relative paths](#relative-paths) start at the lister's folder. A file path opens its folder with the cursor on the file |
| `Go ADMIN` | Open a [folder without access](interface.md#folders-without-access) as administrator, like the button “Open as admin”. Asks through UAC unless the elevated helper is still running. Greyed out elsewhere, and if administrator rights were not enough |
| `Go GRANT` | Permanently give your account the [right “Read & execute”](admin.md#permanent-access-with-grant-access) for a folder without access, like the button “Grant access…”; asks first. `Undo` takes it back while the job is among the last 20. Greyed out elsewhere |
| `Go THISPC`, `Go RECYCLEBIN` | Open “This PC” or the Recycle Bin |
| … `NEWTAB` | In a new tab (with a path, `THISPC` or `RECYCLEBIN`) |
| … `NEWTAB BACKGROUND` | In a new background tab |
| … `OTHER` | In the other lister (also with `UP`, `BACK`, `FORWARD`, `REFRESH`) |
| `Open` | Open the entry at the cursor: enter a folder, open a file with its default program. In a folder opened with `Go ADMIN` it [asks](interface.md#opening-files-there) how to open a file |
| `Open PATH=<path>` or `Open <path>` | Open a file with its default program, or show a folder (or a shortcut to a folder) in the lister. [Relative paths](#relative-paths) start at the lister's folder. Files whose name [ends with a dot or a space](file-operations.md#opening-them-anyway) open only if the settings allow it |
| `Open NEWTAB [BACKGROUND]`, `Open OTHER`, `Open NEWTAB [BACKGROUND] OTHER` | The folder at the cursor in a new tab, in the other lister, or in a new tab there. The new tab comes to the front; with `BACKGROUND` the current tab stays in front (as with `Go` and `Tree OPEN`) |
| `Open CONTAINING [PATH=<path>] [NEWTAB [BACKGROUND]] [OTHER]` | Show the folder of `<path>` (relative to the tab's folder) with the cursor on it; without `PATH`, in search results, the folder of the hit at the cursor. The entries of [“Other hard links”](links.md#jumping) use it |
| `Open LINKTARGET [NEWTAB [BACKGROUND]] [OTHER]` | Go to the target of the symbolic link or junction at the cursor: a folder is opened, a file shown in its folder with the cursor on it (“Go to link target”, see [Links](links.md#jumping)). A missing target is an error |
| `Focus OTHER`, `TREE`, `PATH`, `LIST` | Other lister, folder tree, edit the path, file list |

### Cursor and selection

| Command | Effect |
|---|---|
| `Cursor UP\|DOWN\|LEFT\|RIGHT\|PAGEUP\|PAGEDOWN\|HOME\|END [EXTEND] [KEEPSEL]` | Move the cursor. `EXTEND` selects a range, `KEEPSEL` keeps the selection. The step depends on the view; in Details, `LEFT`/`RIGHT` scroll the columns. In the folder tree `LEFT`/`RIGHT` collapse and expand |
| `Select ALL`, `INVERT`, `NONE`, `TOGGLE` | Select all, invert, clear, toggle the cursor row |
| `Select SAMEASOTHER` | Select the names that are selected in the other lister |
| `Select PATTERN=<pattern> [DESELECT]` | Select or deselect by pattern (wildcards, or `re:` for a regular expression) |
| `Select PROMPT [DESELECT]` | Open the pattern bar; Enter runs `Select PATTERN=…`. If the pattern is invalid, the reason appears below the field, which stays open |

### View

| Command | Effect |
|---|---|
| `Set VIEW=details\|power\|list\|medium\|large\|xlarge\|huge\|cycle\|larger\|smaller` | View of the tab. `power` is Details with icons of 48 dp. The tiles from `medium` to `huge` have icons of 48, 96, 192 and 256 dp. `cycle` takes the next view in this order, after `huge` again `details`. `larger` and `smaller` go one step like Ctrl+mouse wheel and stop at `huge` and `details` |
| `Set HIDDEN=…`, `SYSTEM=…` | Hidden or system files: `toggle`, `on` or `off` |
| `Set SORT=name\|size\|type\|modified\|created\|ext\|attr\|origin\|deleted\|folder\|free\|used\|fs` | Sort by this column; the direction stays, further sort levels are dropped. `origin` and `deleted` only in the Recycle Bin, `folder` only in search results, `free`, `used` and `fs` only in This PC (there `size` sorts by the total size) |
| `Set THEN=…` | Further sort level, with the same columns as `SORT`. Works like Shift+click on the column header: adds the column in ascending order (at most three levels; beyond that it replaces the last one), or reverses its direction if the list is already sorted by it. Together with `SORT` the sort starts afresh: `Set SORT=type THEN=size` sorts by type and within it by size. The same column in both is an error |
| `Set SORTORDER=asc\|desc\|toggle` | Direction of the first sort level; further levels stay |
| `Set GROUP=none\|name\|size\|type\|modified\|created\|ext\|origin\|deleted\|folder\|fs` | [Group](grouping.md) the tab by this column, `none` removes the grouping; the sort stays and applies within the groups. `origin` and `deleted` only in the Recycle Bin, `folder` only in search results, `fs` only in This PC (there otherwise only `name` and `type`). Greyed out in the view `list`, which shows no groups |
| `Set FOLDERSIZES=…` | Calculate folder sizes automatically (local drives only): `toggle`, `on` or `off` |
| `Set DUAL=…`, `HORIZONTAL=…`, `TREE=…`, `VIEWER=…` | Second lister, stacked vertically, folder tree, [viewer](viewer.md): `toggle`, `on` or `off`. The place of the viewer is set by `Settings viewer.position=bottom\|between\|right\|left\|other` |
| `Set VIEWERMODE=auto\|text\|hex\|cycle` | [Mode of the viewer](viewer.md#modes): `auto` (images as image, binary files as hex, otherwise text), `text`, `hex`, or `cycle` (round). Opens the viewer if it is closed; the mode applies to all following files and stays after a restart |
| `Set TOOLBAR=…` | Show or hide all toolbars: `toggle`, `on` or `off` |
| `Group COLLAPSE`, `EXPAND`, `TOGGLE` | Collapse the [group](grouping.md#collapsing-and-expanding) at the cursor; `EXPAND` and `TOGGLE` reopen the one last collapsed this way, as long as the cursor has not moved since |
| `Group COLLAPSE ALL`, `EXPAND ALL`, `TOGGLE ALL` | Collapse or expand all groups; `TOGGLE` collapses as long as one is still open |
| `Column SHOW=<col>`, `HIDE=<col>`, `TOGGLE=<col>` | Show or hide a column: `size`, `type`, `modified`, `created`, `ext`, `attr`, `links` (only in folders, see [Links](links.md#recognizing-hard-links)); in the Recycle Bin also `origin` and `deleted`, in search results `folder`. In This PC only `type`, `total`, `free`, `used` and `fs`. `name` always stays |
| `Column FIT=<col>`, `FIT=all` | Fit one column or all columns to their content (like a double click or Ctrl+double click on the edge of a header) |
| `Column FILL=<col>`, `FILL=none` | This column fills the width of the list: it grows and shrinks with the list, never below its own width. `none`: no column fills. Default is `name`; if the fill column is hidden, `name` fills |
| `Column RESET` | Default columns; Name fills the width |
| `Sizes [CANCEL]` | Calculate the sizes of the selected folders, or cancel |

`Set` takes several settings at once: `Set VIEW=list HIDDEN=on`, `Set SORT=size SORTORDER=desc`.

### Filter and search

| Command | Effect |
|---|---|
| `Filter [NAME=…] [SIZE=…] [MODIFIED=…] [CREATED=…] [ATTR=…] [EXT=…] [SHOW=all\|files\|folders] [ADD]` | Set the tab's filter. It stays when you change folders, unlike the quick filter. Without `ADD` it replaces the filter, with `ADD` it changes only the criteria given; an empty value (`SIZE=`) removes a criterion. Values are described below |
| `Filter PRESET=<name> [criteria] [ADD]` | Apply a named filter; criteria given on the line take precedence |
| `Filter CLEAR` | Remove the filter and the quick filter of the tab |
| `Filter PANEL [CLOSE]` | Open or close the [“Filter” panel](filter.md#the-filter-panel) |
| `FilterPreset SAVE` | Save the tab's filter as a named filter (asks for the name) |
| `FilterPreset RENAME=<name>`, `DELETE=<name>` | Rename or delete a named filter |
| `Search [[NAME=]<pattern>] [FROM=<folder>] [criteria] [CONTAINS=<text> [CASE]] [NEWTAB\|HERE]` | Recursive search below `FROM` (default: the tab's folder). Pattern and criteria as for `Filter`. `CONTAINS` finds files whose content contains the text, `CASE` makes it case-sensitive. The hits open in a new tab or replace the current one, see the setting “Search results”; `NEWTAB` and `HERE` choose for one search |
| `Search PANEL [CLOSE]` | Open or close the [“Search” panel](search.md#the-search-panel) |
| `Search STOP` | Stop the running search; the hits stay |

**Filter values:**
- `NAME`: a pattern as for `Select PATTERN`. Without `*`, `?` and `re:` it also matches the name without its extension: `NAME=claude` finds `claude` and `claude.exe`, `NAME=claude.*` only names with an extension.
- `SIZE`: a comparison (`>1MB`, `>=1MB`, `<500KB`, `=0`) or a range `FROM..TO`, where one side may be missing (`1MB..`, `1MB..10MB`). Units B, KB, MB, GB, TB (1024); decimals are allowed.
- `MODIFIED`, `CREATED`: dates `YYYY-MM-DD` (the whole day, local time) or ages `12h`, `7d`, `2w`, `3m` (90 days), `1y` (365 days). As a comparison: `<7d` newer than 7 days, `>30d` older than 30 days, `>2026-01-01` after that day, `=2026-01-01` that day. As a range: `7d..` the last 7 days, `..30d` older than 30 days, `30d..7d` in between (older first).
- `ATTR=+r-h`: `r` read-only, `h` hidden, `s` system, `a` archive.
- `EXT=jpg,png`: extensions without the dot, `*` and `?` as wildcards (`jp*`, `htm?`).
- The criteria apply to files; folders stay visible unless you use `SHOW=files`. `SHOW=folders` hides files.
- An invalid value is an error and the filter stays as it was.

### Files

| Command | Effect |
|---|---|
| `Copy [TO=<target>]`, `Move [TO=<target>]` | Copy or move; without `TO` into the other lister's folder (see below) |
| `Delete [PERMANENT]` | To the Recycle Bin, or delete permanently (with a question). Where there is no recycle bin, it [asks](file-operations.md#delete) before deleting permanently. In the Recycle Bin it always deletes permanently |
| `Delete RECYCLEBIN` | Empty the Recycle Bin, from anywhere, after a question |
| `Restore [OTHER] [TO=<path>]` | Put entries from the Recycle Bin back where they came from; `OTHER` into the other lister's folder, `TO` into this folder (one entry: under a new name if `TO` is not a folder) |
| `Rename` | Rename the entry at the cursor in the list |
| `Rename PATTERN="<pattern>"`, `Rename PRESET=<name>` | Rename the selection by a rename pattern or with the steps of a rename preset; `RECURSIVE` renames the files inside selected folders instead. If the lister shows another folder before the new names are ready, nothing is renamed, and a message says so |
| `Rename PANEL [PATTERN=… \| PRESET=…] [RECURSIVE]` | Open the [“Rename” panel](rename.md#the-rename-panel) with a preview |
| `Rename PANEL CLOSE` | Close the “Rename” panel |
| `RenamePreset SAVE`, `RENAME=<name>`, `DELETE=<name>` | Save the steps of the “Rename” panel as a preset, rename or delete a preset |
| `CreateFolder [NAME=<name>]` | Without `NAME` the “New folders” dialog; with `NAME` create the folder directly (`a\b` nested) |
| `Undo` | Undo the last job; asks first for entries that changed since. See [Undo](file-operations.md#undo) |
| `Clipboard COPY`, `CUT` | Copy or cut files to the clipboard |
| `Clipboard PASTE [TO=<folder>]` | Paste files, text (`Clipboard.txt`) or an image (`Clipboard.png`); without `TO` into the current folder |
| `Clipboard PASTELINK [TYPE=shortcut\|hard\|symbolic\|junction] [RELATIVE] [TO=<folder>]` | Create shortcuts to the entries on the clipboard; with `TYPE` [hard links](links.md#creating-hard-links) (files on the same drive only), [symbolic links or junctions](links.md#creating-symbolic-links-and-junctions) (junctions to local folders only) instead. `RELATIVE`: symbolic links with a relative target where possible; only with `TYPE=symbolic` |
| `Clipboard COPYPATHS`, `COPYNAMES` | Copy full paths or names as text, one per line |

- `Copy`, `Move`, `Delete` and `Clipboard COPY`, `CUT`, `COPYPATHS`, `COPYNAMES` also take paths as plain values, for example `Copy "C:\a.txt" "C:\b.txt" TO=D:\`, `Delete {selpaths}` or, [relative](#relative-paths) to the lister's folder, `Copy a.txt TO=sub`. Otherwise they act on the selection or the entry at the cursor. `COPYPATHS` and `COPYNAMES` copy values given this way as text, without resolving them.
- `TO` for `Copy` and `Move`:
  - An existing folder receives the entries.
  - With exactly one entry, any other path is its new path: a new name in an existing folder, or an existing file that is replaced (the job asks first). `Move TO=new.txt` therefore renames the entry at the cursor.
  - A [relative path](#relative-paths) starts at the lister's folder.
  - Folders are not created. A missing target folder is an error. With `\` at the end, `TO` always means a folder: `Move TO=new\` fails if there is no folder `new`, instead of renaming the entry.
  - The path applies exactly as written, also with a [dot or a space at the end](file-operations.md#names-that-end-with-a-dot-or-a-space): `TO=C:\one.` does not mean the folder `C:\one`.
  - If Windows reports that the server or drive cannot be reached, the command fails at once with “Server not reachable” or “Drive not connected” and the reason.
  - Changing only the case of a name does not work with `Move`; use `Rename`.

### Jobs

| Command | Effect |
|---|---|
| `Jobs` | Show the [job windows](file-operations.md#job-window), like a click on the jobs in the status bar: reopens closed windows of running jobs and of jobs with errors and brings all to the front |
| `Jobs PAUSE [ID=<n>]`, `RESUME [ID=<n>]` | Pause or resume all jobs, with `ID` only one. A waiting job keeps its place in the queue and stops when its turn comes; the jobs behind it wait until it is resumed |
| `Jobs ABORT [ID=<n>]` | Cancel all jobs, with `ID` only one; what is done stays. With two or more jobs it asks first, and then cancels only the jobs that were there when it asked |
| `Jobs SKIP ID=<n>` | Like “Skip” in the job window: leave out the file the job is copying |
| `Jobs RETRY ID=<n>` | Like “Retry failed”: repeat what failed in a finished job, as a new job with a new number |
| `Jobs START ID=<n>` | Like ▶ on the page “Queue”: start a waiting job at once, next to the running one |
| `Jobs UP ID=<n>`, `DOWN ID=<n>` | Move a waiting job up or down one place in its queue |

After `ID=` the command line suggests the jobs the action applies to, with number, state and path. An unknown number is an error.

### Programs

| Command | Effect |
|---|---|
| `Run PATH=<program> [parameters …] [DIR=<folder>] [ADMIN] [DIRECT] [EACH]` | Start a program without waiting for it |

- `PATH` is required. `%VAR%` and `~` are expanded; a [relative path](#relative-paths) with a folder part starts at the lister's folder. A web address such as `https://…` opens in the browser.
- A bare name such as `notepad.exe` is looked up by Windows, **first in the working folder**: if a file of that name is there, it starts. A full path such as `%SystemRoot%\System32\cmd.exe` avoids that. A document opens with its program.
- The plain values are the parameters, each quoted on its own; `{selpaths}` gives one per file.
- `DIR` is the working folder, by default the lister's folder; in search results there is no default.
- `ADMIN` starts the program with administrator rights (after the Windows UAC prompt). PowerShell and the command prompt then start in System32. Use a full path: with a bare name, settings of your user account take part in deciding what starts. Even with a full path, only `.exe`, `.bat` and `.cmd` files start independently of the file types of your account (see [Limits](admin.md#limits)).
- `DIRECT` starts the program as a plain process, not through the Windows shell. App aliases such as `wt.exe` (Windows Terminal) need it. It cannot open documents and cannot be combined with `ADMIN`. `wt` only respects the working folder with the parameter `-d .`.
- `EACH` starts the program once per entry, one after another. From a certain number of entries DuxNav asks first (setting “Ask before starting a program for many files”, default 10). The first error stops the remaining starts.
- If the name of the program, of the target of a shortcut or of a file among the parameters [ends with a dot or a space](file-operations.md#opening-them-anyway), `Run` starts it only if the settings allow it. A folder with such a name cannot be the working folder; name another one with `DIR`.
- If a shortcut names a working folder of its own, that one applies, not `DIR`. If it leads to another shortcut, DuxNav does not check the target of that one.

Examples:

```
Run PATH=notepad.exe {file}
Run EACH PATH=magick.exe {file} {dir}\{name}.png
Run PATH="C:\Program Files\Microsoft VS Code\Code.exe" {selpaths}
Run PATH=%SystemRoot%\System32\cmd.exe DIR={source}
Run PATH=wt.exe DIRECT DIR={source} -d .
Run PATH=%SystemRoot%\regedit.exe ADMIN
```

### Tabs and layout

| Command | Effect |
|---|---|
| `Tab NEW`, `DUPLICATE` | New tab with the current folder: after the last tab, or right after the current one |
| `Tab CLOSE`, `CLOSEOTHERS` | Close the current tab, or all others (the last tab stays). `CLOSEOTHERS` leaves locked tabs open; `CLOSE` asks first on a locked tab if the setting [“Closing a locked tab”](settings.md#tabs) says so |
| `Tab NEXT`, `PREV` | Next or previous tab |
| `Tab QUESTION` | Go to the next tab with a waiting question |
| `Tab SELECT` | Activate the tab; on an already active tab locked with changes allowed: back to its folder |
| `Tab COPYTOOTHER`, `MOVETOOTHER` | Open the tab in the other lister, or move it there |
| `Tab MOVE=left\|right\|first\|last` | Move the tab within its tab bar, one place or to the start or end; the current tab stays current. Greyed out if the tab is already there |
| `Tab LOCK=off\|locked\|changes\|cycle` | Lock: off, locked, locked with changes allowed; `cycle` goes round in this order |
| `TabGroup SAVE [BOTH]` | Save the tabs of this lister (`BOTH`: of both listers) as a group; asks for the name |
| `TabGroup LOAD=<name>` | Load a group; asks first whether to save the current tabs |
| `TabGroup RENAME=<name>`, `DELETE=<name>` | Rename or delete a group. Like `SAVE`, greyed out while `tabgroups.json` [cannot be read](configuration.md#files-that-cannot-be-read); `LOAD` still works |
| `Preset APPLY=<name>` | Apply a [view preset](presets.md) to the tab: view, columns, fill column, sort and grouping, as far as the preset contains them. Only a preset for this kind of place; otherwise it says which place the preset is for |
| `Preset SAVE` | Save the tab's view, columns, sort and grouping as a preset for this kind of place; asks for the name and the parts |
| `Preset RENAME=<name>`, `DELETE=<name>` | Rename or delete a preset |

Names of groups and presets are compared without regard to case. An unknown name gives `not available here`.

### Folder tree

| Command | Effect |
|---|---|
| `Tree OPEN [NEWTAB [BACKGROUND]] [OTHER]` | Open the tree node in the active lister, in a new tab, or in the other lister |
| `Tree TOGGLE`, `REFRESH` | Expand or collapse the node, reload it |
| `Tree RENAME` | Rename a favorite or folder |
| `Tree DELETE [PERMANENT]` | Remove a favorite, remove a visited server from “Network”, or delete a folder (to the Recycle Bin, or permanently) |
| `Tree CLEARSERVERS` | Remove all visited servers from “Network” |
| `Tree COLLAPSEALL` | Collapse everything |
| `Tree FOLLOW=toggle\|on\|off` | Whether the tree follows the lister |

In the tree, commands act on the node at the cursor or the node whose menu is open. `Clipboard CUT`, `COPY`, `COPYPATHS` and `Favorite` without `PATH` take its folder.

### Favorites and menus

| Command | Effect |
|---|---|
| `Favorite TOGGLE\|ADD\|REMOVE [PATH=<folder>]` | Add or remove a folder as a favorite; without `PATH` the current one. Like `MOVE` and `ICON`, greyed out while [`favorites.json`](favorites.md#favoritesjson) cannot be read |
| `Favorite MOVE=up\|down [PATH=<folder>]` | Move a favorite up or down |
| `Favorite ICON [PATH=<folder>]` | Choose a favorite's icon |
| `Favorite MENU` | The favorites menu (★) |
| `Favorite MANAGE [PATH=<folder>]` | Open the [“Favorites” page](favorites.md#the-favorites-page) of the “Settings” panel |
| `ContextMenu [TAB] [FOLDER] [EXTENDED]` | Context menu of what the command acts on: entry, folder, tree node. `TAB`: the tab menu. `FOLDER`: always the menu of the current folder. `EXTENDED`: with the extended Windows entries |

### Toolbars

| Command | Effect |
|---|---|
| `Toolbar NAME=<name> [SHOW=toggle\|on\|off] [POSITION=top\|bottom] [ROW=same\|new] [ALIGN=left\|right]` | Show or hide the toolbars of this name, put them at the top or bottom of the window, into the row of the previous toolbar or a row of their own, aligned left or right |
| `Toolbars […]` | Open the [“Toolbars” page](toolbars.md#the-toolbars-page) of the “Settings” panel; its flags run the actions of that page (edit, add, remove, move, reset) |
| `Toolbars FOLD=collapse\|expand\|toggle\|all\|none` | On the pages “Toolbars” and “Context menu”: collapse, expand or toggle the cursor row, collapse all rows (`all`) or expand all (`none`), see [Collapsing](toolbars.md#collapsing) |

### Settings and keys

| Command | Effect |
|---|---|
| `Settings [CLOSE] [PAGE=<page>] [SEARCH=<text>]` | Open the [Settings panel](settings.md#the-settings-panel), on a page (`lister`, `tabs`, `tree`, `jobs`, `appearance`, `diagnostics`, `updates`, `system`, `backup`, `keyboard`, `mouse`, `toolbars`, `contextmenu`, `favorites`) or with a search text; `CLOSE` closes it |
| `Settings <path>=<value> …` | Change a setting without opening the panel, for example `Settings appearance.theme=dark,light` or `Settings viewer.wrap=toggle`; for buttons `toggle` or `cycle`. Not together with `PAGE`, `SEARCH` or `CLOSE`. See [Changing settings by command](settings.md#changing-settings-by-command) |
| `Keymap [CLOSE\|CHANGE\|EDIT\|ADD\|REMOVE\|RESET\|MENU] [PAGE=keyboard\|mouse\|toggle]` | Open the [Keyboard and Mouse pages](keymap.md#the-keyboard-and-mouse-pages); the flags run the page's actions on the cursor row |
| `Backup SAVE [TO=<path>]` | Back up the settings to a new ZIP file in the [folder for backups](backup.md#folder); `TO` takes an existing folder or a new file name ending in `.zip` instead. An existing file is never replaced |
| `Backup RESTORE [FROM=<path>] [ONLY=<part>,…]` | Restore the settings from the backup under the cursor or the one selected, or from `FROM`; `ONLY` preselects [parts](backup.md#parts), for example `ONLY=keymap,toolbars`. Asks first, backs up the current settings and restarts DuxNav, see [Restoring](backup.md#restoring) |
| `CommandLine` | Open the command line |

### Diagnostics and information

| Command | Effect |
|---|---|
| `Diagnostics PPROF` | Open the page of the running profiling server in the browser |
| `Diagnostics LOG` | Open `duxnav.log` with its default program |
| `Diagnostics FOLDER [SHOW=log\|dump]` | Open the configuration folder in a new tab, the cursor on the log or the newest goroutine dump |
| `Diagnostics DUMP` | Write a goroutine dump (where each part of the program currently is) into the configuration folder, see [Troubleshooting](troubleshooting.md#when-duxnav-hangs) |
| `About` | The “About DuxNav” dialog: version, Go version, platform, link to GitHub, license, and the state of the [check for new versions](updates.md) |
| `Update CHECK` | Open the dialog “About DuxNav” and check GitHub for a newer release at once, also when the check is switched off |
| `Update PAGE` | Open the page of the newer release found in the browser; before one is found, the list of all releases |
| `Update INSTALL` | Like the button “Update”: download the newer release, close DuxNav, install it and start again; if it is already downloaded, like “Restart now”. Running jobs ask first. An error if no newer release was found |

See also the [Diagnostics page](settings.md#diagnostics-page) and [Updates](updates.md). A build of your own never checks or installs.

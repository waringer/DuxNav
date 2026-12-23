English | [Deutsch](../de/search.md)

# Search

The search looks through a folder and all folders below it and shows the hits in a tab of their own. You can then work with the hits as in a folder: open, copy, move, delete, rename. The command `Search` is in [Commands](commands.md#filter-and-search); its criteria are those of the [extended filter](filter.md).

## Searching

- **Ctrl+F** opens the [Search panel](#the-search-panel); the command line takes `Search *.go`.
- **Where:** by default the folder of the active tab. `FROM=` names another folder, also relative to the tab's folder; `\x` starts at the root of the tab's drive. `%VAR%` and `~` are expanded; `C:x` without `\` is an error (see [Relative paths](commands.md#relative-paths)). A search from a results tab starts again where the shown search began.
- **Criteria:** a name pattern, plus `SIZE`, `MODIFIED`, `CREATED`, `ATTR`, `EXT` and `SHOW` as for `Filter`. Without a pattern every entry that meets the other criteria is a hit (`Search SIZE=>10MB`). Folders are hits when name, dates and attributes match; with `SHOW=files`, `SIZE` or `EXT` folders are never hits.
- **Hidden and system entries** are searched only if the tab shows them.
- **Shortcuts and junctions** to folders are not followed: they can be hits, but their content is not searched.
- On SSDs several folders are searched in parallel.

### Content search

`CONTAINS=<text>` (in the panel: “Containing”) finds files whose content contains the text, in addition to the other criteria: `Search *.go CONTAINS=registerSearch`.

- The comparison ignores case and accents (“größe” finds “GRÖSE”), unless `CASE` (“Match case”) is set. The text may span line ends.
- Only files are hits. Only files that already meet the other criteria are read, so `NAME` or `EXT` make a content search faster.
- **Encoding:** a BOM decides between UTF-8, UTF-16LE and UTF-16BE; without one UTF-8 if the start of the file is valid UTF-8, otherwise Windows-1252.
- **Not read**, and therefore never hits: files larger than the setting “Content search: largest file” (default 64 MB, see [Settings](settings.md#tabs)), binary files (a NUL byte in the first 8 KB), cloud placeholders whose content is not on disk (the search downloads nothing), and shortcuts to files.

## The Search panel

**Ctrl+F** (`Search PANEL`), “Search…” in the tab menu or the magnifier button of the [toolbar](toolbars.md#default-toolbars) “View” opens a panel below the tab's list.

- **Fields:** From (empty: the tab's folder), Containing with “Match case”, then Name, Extensions, Size, Attributes, Modified and Created as in the [Filter panel](filter.md#the-filter-panel), and Show.
- **From** suggests folders while you type, like the path bar; ↓ ↑ choose, Tab or → take a suggestion, Ctrl+Space opens the list.
- **Enter** or “Search” starts the search. An invalid field shows its reason, and nothing is searched.
- While the search runs, the button is called “Stop”.
- The panel moves with the search: it stays open in the results tab and shows that search.
- “Clear” empties all fields; Esc or × closes the panel, a running search goes on.

## The results tab

- **Where:** by default a new tab next to the current one. The setting “Search results” (page “Tabs” in [Settings](settings.md#tabs)) makes the search replace the current tab instead; `Search NEWTAB` and `Search HERE` choose for a single search.
- **While searching** the tab fills up; the status bar shows “searching… N found”, then “N found”. The tab is named after the search, for example “Search: \*.go”; tab and path bar show a magnifier instead of a folder icon.
- **Stop:** Esc in the list or `Search STOP` ends a running search; the hits found so far stay.
- **Skipped folders** that cannot be read are counted in the status bar (“N folders skipped”); a click lists them. A content search also counts files it could not read, and files that grew beyond the size limit during the search (“N skipped”).
- **Columns:** Name, Folder (relative to the start folder), Size, Type and Modified; others can be shown. By default sorted by folder, then name.
- **Filter:** a new results tab starts without the extended filter of the tab you searched from. If a results tab has an extended filter, a banner “Filter active” above the list shows it, with “Clear filter” and “Edit filter…”. The setting “Filter banner in search results” turns the banner off.
- **Search again:** the tab stores the search, not the hits. F5 searches again, as do Back and Forward to a search and a results tab restored from the session. Alt+↑ goes to the start folder.

## Working with hits

- **Open:** Enter or a double click opens a file or goes into a folder; Back returns to the search. “Open containing folder” in a hit's menu (`Open CONTAINING`) shows its folder with the cursor on it.
- **Copy, move, delete** work on the selected hits as in a folder. Ctrl+C / Ctrl+X put the hits on the clipboard with full paths. You can paste into a folder hit, but not into the results tab itself.
- **Same names:** hits from different folders can have the same name. If they land in the same target, the job asks as for any existing target.
- After a job, deleted and moved hits disappear from the list. New files and copies appear only after F5.
- **Rename:** F2 renames a hit in place. `Rename PATTERN`, `Rename PRESET` and the [Rename panel](rename.md#the-rename-panel) work across several folders: `{counter}` and “Number” count over all hits, conflicts are checked per folder. With `RECURSIVE` or “Include subfolders”, counting starts again per folder.
- **Menus:** a hit's menu has DuxNav's own entries, your [context menu entries](contextmenu.md) and the Windows context menu, also for hits from different folders.
- **Drag:** hits can be dragged out of the list, also from several folders at once.
- **Placeholders** name the hits, `{dir}` the hit's folder; `{source}` fails.

Something deleted or renamed elsewhere during a search stays in the list as it was until F5.

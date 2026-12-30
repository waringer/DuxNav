English | [Deutsch](../de/settings.md)

# Settings

Settings live in `settings.json` in the [configuration folder](configuration.md). You change them in the “Settings” panel or with the command `Settings <path>=<value>`; editing the file by hand works too, and DuxNav picks up the change at once.

## The Settings panel

**Ctrl+,** (command `Settings`) opens the panel. It takes the place of the listers until you close it; the toolbars stay, the folder tree is hidden meanwhile.

- **Header:** “Settings”, the path of `settings.json`, the button ⓘ for the “About DuxNav” dialog, and ×.
- **Left** is the list of pages, **right** the settings of the chosen page: each with a name, one line of explanation and its options. Drag the bar between them to change the width of the page list.
- **Pages:** “Lister”, “Tabs”, “Tree”, “Jobs”, “Appearance”, “Diagnostics”, “Updates”, “System”, “Backup”, then [Keyboard and Mouse](keymap.md#the-keyboard-and-mouse-pages), [Toolbars](toolbars.md#the-toolbars-page), [Context menu](contextmenu.md#the-context-menu-page) and [Favorites](favorites.md#the-favorites-page).
- **A change takes effect at once** for all listers, tab bars and the folder tree, and is saved in the background. Only the changed value is replaced in the file; unknown fields stay, comments are lost. If saving fails, a dialog says why.
- If `settings.json` cannot be read, a red line says so. At start the defaults apply, after a change from outside the previous values stay. The settings are greyed out and nothing is written, so your file is not overwritten. Once the file is readable again, it applies at once.

### Search

The field “Search:” above the page list searches all pages: page names, setting names, explanations and options, ignoring case. In another language it finds both the text shown and the English one. “swed” finds “Sort names by language”, “tree” all settings of the “Tree” page.

- While there is text in the field, the right side shows all matches grouped by page; they work as on their page. “No settings match.” means nothing was found.
- For “Keyboard”, “Mouse”, “Toolbars”, “Context menu” and “Favorites” a button such as “Show 7 keys” appears; it opens that page with the search text as its filter.
- Ctrl+F jumps into the field from anywhere in the panel. Typing in the page list continues there. Esc clears the search.
- `Settings SEARCH=<text>` opens the panel with a search text.

### Keys

| Key | Effect |
|---|---|
| Tab, Shift+Tab | Page list → settings of the page → search field → page list |
| ↑ ↓ Home End | Choose the page or the option |
| Space | Toggle a checkbox; in a list such as “Groups”: show or hide the entry |
| Alt+↑, Alt+↓ | Move the entry in “Groups” or “User folders” |
| Ctrl+Tab, Ctrl+Shift+Tab | Next / previous page |
| Ctrl+F | Into the search field |
| Esc | Clear a filter, then the search; otherwise close the panel |

Ctrl+, with the panel open puts the focus in the page list; Ctrl+K and Ctrl+Shift+B switch to their pages. Of the lister keys, only those bound to `Keymap`, `Toolbars` or `Settings` work in the panel.

Settings with many options (language, font) have a filter field above a list: type to filter, ↑ ↓ PgUp PgDn Home End move in the list, Enter or a click chooses.

## Lister

| Setting | Options | `settings.json` |
|---|---|---|
| Typing in a list | **Filter the list** / Jump to the next name. See [Quick filter](interface.md#quick-filter) | `lister.typeAhead`: `"filter"` / `"jump"` |
| Selection in Details view | **The whole row** / Only the icon and the name. With the second option the space next to the name is free area: a click there clears the selection, dragging draws a rubber band, a right click opens the folder menu | `lister.fullRowSelect`: `true` / `false` |
| Right click in Details view | **The menu of the row's entry** / The menu of the folder (only the name is the entry). Only with “The whole row” | `lister.rowRightClick`: `"row"` / `"name"` |
| Slow double click on a name | Off / Within 1 second / Within 2.5 seconds / Within 5 seconds / **No time limit (like Explorer)**: how long after the previous click on a selected entry a second click still starts renaming | `lister.slowClick`: `0` (off), milliseconds, or missing (no limit) |
| Ask before starting a program for many files | Never / From 2, 5, **10**, 25 or 100 files: from how many entries `Run … EACH` asks first | `lister.runEachAsk`: `0` (never) or a number |
| Opening names that end with a dot or a space | **Refuse** / Start directly: Windows takes `name.` for `name` and would open the wrong entry. With “Start directly”, DuxNav starts the program itself with the exact path; some programs open the wrong entry even then, without a notice. Also applies to entries in folders with such names. See [Opening them anyway](file-operations.md#opening-them-anyway) | `lister.inexactNames`: `"refuse"` / `"direct"` |
| Moving to the recycle bin | **Without asking** / Ask first. Shift+Del always asks | `lister.confirmRecycle`: `false` / `true` |
| Deleting without a recycle bin | **Ask first** / Without asking: whether Del, and undoing a copy, ask before they permanently delete what cannot go to the recycle bin, for example in WSL. Without asking, it is gone at once and cannot be restored. Shift+Del always asks. Applies from the next job. See [Delete](file-operations.md#delete) | `lister.confirmNoBin`: `true` / `false` |
| Dates in lists | **Always the date** / Today, Yesterday, 2 days ago: for the last three days the date columns show “Today 14:03” and so on. Sorting is still by time | `lister.relativeDates`: `false` / `true` |
| Spaces at the start or end of names | **Mark** / Do not mark: whether lists, the folder tree, the preview of the panel “Rename”, the fields for names, the quick filter and the bar for selecting by pattern mark such spaces with small brackets. See [Spaces in names](interface.md#spaces-in-names) | `lister.markBlanks`: `true` / `false` |
| Spaces before the extension | **Mark** / Do not mark: the same for spaces between the name of a file and its extension, as in `name .txt`, in lists, their field for a new name and the preview of the panel “Rename” | `lister.markExtBlanks`: `true` / `false` |
| Free space on local drives | Never / Every 5 seconds / **Every 10 seconds** / Every 30 seconds / Every minute / Every 5 minutes: how often the free space in the [status bar](interface.md#status-bar) and in This PC is read again, so that it follows what other programs write and delete. USB drives count as local. Only for the lists you can see, not while the window is minimized. “Never” reads it only when a folder loads, with F5 and after jobs | `lister.freeSpaceLocal`: `"never"` / `"5s"` / `"10s"` / `"30s"` / `"1m"` / `"5m"` |
| Free space on network drives | The same for network drives and shares, **Every 30 seconds**. Reading it regularly can keep a connection or a server awake; “Never” or a long interval avoids that | `lister.freeSpaceNetwork`: values as above |
| Offer copies of files opened as admin | Checkbox, **off**. In a folder opened as admin, the question before [opening a file](interface.md#opening-files-there) then also offers “Open a copy”, a read-only copy in the temp folder. All programs of your user account can read this copy until DuxNav exits, even if the original is protected from them; the box “Security risk” below the checkbox warns of this. Read-only here just prevents accidental changes. Switching it off removes the copies; one that a program still holds goes on exit or at the next start | `lister.adminCopies`: `true` / `false` |
| Sort names by language | **System language** / Neutral (Unicode order) / a language, also variants such as “German, phone book”: decides, for example, whether “ä” sorts with “a” (German) or after “z” (Swedish). Numbers in names always sort by value | `lister.sortLanguage`: a language tag such as `"sv"` or `"de-u-co-phonebk"`, `"und"` (neutral), or missing |

### Thumbnails

The section “Thumbnails” at the bottom of the page “Lister”.

| Setting | Options | `settings.json` |
|---|---|---|
| Show thumbnails in the icon and Power views | Checkbox, **on**: in the tile views (Medium to Huge icons) and in Power images show a small picture instead of the icon of their type, see [Thumbnails](interface.md#thumbnails) | `thumbnails.show`: `true` / `false` |
| Folder of the thumbnail cache | Field “Folder:”, **empty**: where the thumbnails are stored on disk. While you type, a list suggests folders as in the path bar. Empty means the folder `thumbs` in DuxNav's [cache folder](configuration.md#cache-folder); a relative path starts at the configuration folder. Below it, “In use: …” shows the folder used, or in red why none is used. A new folder applies at once; the old one stays where it is | `thumbnails.cacheDir`: a path, or missing |
| Size of the thumbnail cache | 128 / 256 / **512** / 1024 / 4096 MB: above this, DuxNav removes the oldest thumbnails; a smaller value cleans up at once | `thumbnails.cacheSize`: number in MB, 1 to 65536 |

- **Clear cache** (a button, not a setting) deletes the thumbnails on disk and in memory; the visible ones are made again. Below it, the usage, for example “12.3 MB of 512.0 MB used.”
- The thumbnails are in the subfolder `v1` of the cache folder. Other files there are neither counted nor deleted.
- With the cache, thumbnails are there at once the next time. Size and modification time of the file belong to the key: a changed file gets a new thumbnail.
- If the folder cannot be used (for example it is a file, or there is no write access), a dialog says why; the thumbnails are then made each time without cache.

### Viewer

The section “Viewer” below “Thumbnails” on the page “Lister”. What the viewer shows is described in [Viewer](viewer.md).

| Setting | Options | `settings.json` |
|---|---|---|
| Place of the viewer | **Below the lists** / Between the lists / Right of the lists / Left of the lists / Instead of the other list, see [Place](viewer.md#place) | `viewer.position`: `"bottom"` / `"between"` / `"right"` / `"left"` / `"other"` |
| Wrap lines | Checkbox, **on**: long lines of text wrap at the width of the panel. Off, they continue to the right and scroll sideways | `viewer.wrap`: `true` / `false` |
| Text read at most | 256 KB / **1 MB** / 4 MB / 16 MB: how much of a text file the viewer reads. A new limit reads the shown file again | `viewer.textLimit`: number in KB, up to 65536 |

## Tabs

| Setting | Options | `settings.json` |
|---|---|---|
| Mouse wheel over the tab bar | **Show the tabs further left** / … right | `tabs.wheelDown`: `"left"` / `"right"` |
| Drive in tab name | **Show the drive** (`F: Projects`, `share: docs`) / Only the folder name. The window title always shows the full path | `tabs.showDrive`: `true` / `false` |
| Search results | **Open in a new tab** / Replace the current tab | `tabs.searchResults`: `"newTab"` / `"current"` |
| Content search: largest file | 1 / 16 / **64** / 256 / 1024 MB: larger files are not searched for content (see [Content search](search.md#content-search)) | `tabs.searchMaxFileSize`: number in MB |
| Filter banner in search results | **Show** / Do not show: whether a search result tab with a filter shows the “Filter active” banner | `tabs.filterBanner`: `true` / `false` |
| Close button on tabs | **On hover, over the end of the name** / Always, with room of its own / Never. Middle click, Ctrl+W and “Close” in the tab menu always work | `tabs.closeButton`: `"hover"` / `"always"` / `"never"` |
| Closing a locked tab | **Without asking** / Ask first: whether closing a [locked tab](interface.md#tabs) with ×, middle click, Ctrl+W or “Close” in the tab menu asks first. A tab in the background comes to the front for the question. “Close others” leaves locked tabs open anyway | `tabs.confirmCloseLocked`: `false` / `true` |

## Tree

| Setting | Options | `settings.json` |
|---|---|---|
| Follow the lister | Checkbox, **on**; the same as the switch in the tree header and `Tree FOLLOW` | `tree.follow`: `true` / `false` |
| Show hidden folders | Checkbox, **off** | `tree.showHidden`: `true` / `false` |
| Show system folders | Checkbox; without a value of its own like “Show hidden folders” | `tree.showSystem`: `true` / `false` |
| Recycle Bin | **Under User Folders** / Under This PC, after the drives / Not shown. Even when not shown, `Go RECYCLEBIN` and the path bar open it | `tree.recycleBin`: `"userFolders"` / `"thisPC"` / `"none"` |
| Groups | “Favorites”, “User Folders”, “This PC”, “Network”, each with a checkbox, with “Move up” / “Move down”: which groups the tree shows, and in which order | `tree.groups`: list of `{"id": …, "show": …}` |
| User folders | “Desktop”, “Documents”, “Downloads”, “Pictures”, “Music”, “Videos”, “Home”, each with a checkbox: which user folders the tree shows, and in which order | `tree.userFolders`: list of `{"id": …, "show": …}` |

## Jobs

| Setting | Options | `settings.json` |
|---|---|---|
| Open job window | Never / At once / **After 1 second** / After 3 seconds / After 10 seconds: when the [window of a job](file-operations.md#job-window) opens by itself, for copying, moving, deleting, recycling, renaming, undo and restore. While a copy or move is still checking its sources, its window waits, at most until 5 seconds after the start; if the job then queues behind one whose window is open, it gets none of its own. A job that ends with errors always opens its window, also with “Never”; Ctrl+J or a click in the status bar opens it at any time | `jobs.autoOpen`: `"never"` / `"now"` / `"1s"` / `"3s"` / `"10s"` |
| Keep elevated helper after a job | End at once / **30 seconds** / 2 minutes / 10 minutes: how long the elevated helper process keeps running after the last job with [Retry as admin](file-operations.md#retry-as-admin), or after the last tab left a [folder opened as admin](interface.md#folders-without-access). While it runs, another “Retry as admin” or “Open as admin” needs no UAC prompt. It works only for DuxNav, but a program of your user account that takes control of DuxNav could use it too during that time ([Limits](admin.md#limits)). Applies from the end of the next elevated job | `jobs.elevatedIdle`: `"0s"` / `"30s"` / `"2m"` / `"10m"` |
| Keep hard links when copying | Checkbox, **off**. If a job copies several names of the same file (copying, or moving to another drive), the second and every further name become hard links to the first copy instead of copies of their own. Only for sources on local drives; applies from the next job. See [Links](links.md#keeping-hard-links-when-copying) | `jobs.keepHardLinks`: `true` / `false` |

## Appearance

| Setting | Options | `settings.json` |
|---|---|---|
| Language | **System language** / English / Deutsch, then the languages of your own files: the language of the interface. System language is the first Windows display language that DuxNav knows, otherwise English. See [Language](language.md) | `appearance.language`: `"en"`, `"de"`, the language tag of your own file such as `"fr"`, or missing (system language) |
| Theme | **System** / Dark / Light, then your own themes. System follows the Windows app mode, also when it changes | `appearance.theme`: `"system"`, `"dark"`, `"light"` or the folder name of your own theme (see [Themes and icons](theme.md)) |
| Font size | 10 to 24 pt, **13**: text in the main and job windows. Row and bar heights grow with it, icons do not | `appearance.fontSize`: a whole number from 8 to 32 |
| Font | **System default** (Segoe UI) / Go (built-in) / any installed font. Characters missing from the font come from other fonts. Newly installed fonts appear after a restart | `appearance.font`: the name of a font family such as `"Consolas"`, or missing |
| Toolbar icon size | **Small** (16 px) / Large (24 px) | `appearance.toolbarIcons`: `"small"` / `"large"` |

**Own translations** (not a setting): the button “Show folder” opens the folder `lang` for [your own language files](language.md#your-own-translations) in a new tab.

## Diagnostics

| Setting | Options | `settings.json` |
|---|---|---|
| Profiling server (pprof) | Checkbox, **off**. Starts a server on 127.0.0.1 that shows where DuxNav currently is, even when it hangs | `diagnostics.pprof`: `false` / `true` |
| Port of the profiling server | Field “Port:”, **6060**, from 1024 to 65535 | `diagnostics.pprofPort` |
| Log level | Errors only / **Normal** / Debug: what goes into `duxnav.log` | `diagnostics.logLevel`: `"errors"` / `"normal"` / `"debug"` |

Default options are in **bold**. A value in the file that is none of the options (for example 17 pt) appears as an extra option “… (settings.json)”. An unknown value counts as the default; for the font, the language and the theme a dialog at start names it.

### Diagnostics page

The page has three sections. Its buttons are not settings:

- **Profiling server:** the checkbox with the field “Port:”, the current state (“Running at http://127.0.0.1:6060/debug/pprof/”, “Not running.”), and the buttons **Open in browser** and **Copy link**.
- **Log:** the log level and the buttons **Open log** (opens `duxnav.log`) and **Show folder** (opens the configuration folder in a new tab, the cursor on the log).
- **Goroutine dump:** the buttons **Write goroutine dump** (writes a file showing where each part of the program currently is) and **Show folder**.

The page is useful when DuxNav misbehaves or hangs; the files help in a bug report. See [Troubleshooting](troubleshooting.md).

## Updates

| Setting | Options | `settings.json` |
|---|---|---|
| Check for new versions on GitHub | Checkbox. Asks GitHub 10 seconds after the start and then once a day for a newer release. Without a value, a release build asks on the first start in a bar below the toolbars. A build of your own never checks | `update.check`: missing (not asked yet) / `true` / `false` |
| Versions to look for | Pre-releases and releases / Releases only. Without a value it follows the running build: an Alpha or Beta build looks for pre-releases. A change checks again at once. See [Channel](updates.md#channel) | `update.channel`: missing / `"prerelease"` / `"release"` |
| When a new version is found | **Ask before installing** / Install at the next start: download only on “Update”, or at once in the background and install at the next start | `update.install`: `"ask"` / `"start"` |

Below them, “Status” shows the state of the check, with the buttons **Check now**, **Update** (or **Restart now**) and **What's new**. Not in the panel: `update.dismissed`, the version whose bar was closed with ×. See [Updates](updates.md).

## System

| Setting | Options | `settings.json` |
|---|---|---|
| Replace the Explorer | Checkbox, **off**. Folders and drives that Windows or other programs open, and Win+E, open in DuxNav. If only a part is registered, the checkbox is off with a red hint, and switching it on repairs it. See [Replacing the Explorer](explorer.md) | not in the file; by command `shell.replaceExplorer` |
| Start with Windows | Checkbox, **off**. DuxNav starts when you sign in to Windows; the Task Manager lists it under the startup apps. If it is disabled there, the checkbox is off with a red hint, and switching it on enables the entry again | not in the file; by command `system.autostart` |
| Start minimized | Checkbox, **off**. When Windows starts DuxNav at sign-in, the window opens minimized in the taskbar without taking the focus; restored, it has its saved size. A start by hand opens it as usual. Greyed out while “Start with Windows” is off | `system.startMinimized`: `true` / `false` |

“Replace the Explorer” and “Start with Windows” are available only on Windows, apply only to your own user account and need no administrator rights. They show what Windows has registered: DuxNav reads that in the background at start and when the page opens, and until then they are greyed out. “Start with Windows” is the entry `DuxNav` under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`; switching it off removes the entry.

## Backup

| Setting | Options | `settings.json` |
|---|---|---|
| Folder for backups | Field “Folder:”, **empty**: where [backups](backup.md) go. While you type, a list suggests folders as in the path bar. Empty means the folder `backups` in the [configuration folder](configuration.md#configuration-folder); a relative path starts there too. Below it, “In use: …” shows the folder used | `backup.dir`: a path, or missing |

Below it, not settings:

- **Back up now** (a button) writes all settings to a new ZIP file, like [`Backup SAVE`](backup.md#backing-up).
- **Restore a backup:** the list of the backups in this folder, newest first. Enter, a double click or the button **Restore…** restores the chosen one; DuxNav asks first and restarts. See [Restoring](backup.md#restoring).

## Changing settings by command

`Settings` with paths changes settings from a toolbar button, a key or the command line, without opening the panel; `Settings` without a path opens it. Paths cannot be combined with `PAGE`, `SEARCH` or `CLOSE`. The key is the path in `settings.json` (case does not matter); several settings fit on one line:

```
Settings appearance.theme=light
Settings appearance.theme=dark,light
Settings appearance.fontSize=next
Settings appearance.fontSize=16 tree.showHidden=toggle
Settings appearance.language=de
Settings viewer.position=cycle
```

Until version `Alpha-2026-12-13.02` this command was called `Setting`. In your own `keymap.json`, `toolbars.json` and `contextmenu.json`, replace `Setting` with `Settings`; old lines report “unknown command” when loaded.

- **Paths:** all settings above except the lists `tree.groups` and `tree.userFolders`. The command line suggests them, and after `=` their values.
- **Values:**
  - **Switches** (`lister.adminCopies`, `tree.follow`, `tree.showHidden`, `tree.showSystem`, `diagnostics.pprof`, `update.check`, `jobs.keepHardLinks`, `thumbnails.show`, `viewer.wrap`, `shell.replaceExplorer`, `system.autostart`, `system.startMinimized`): `toggle`, `on` or `off`. For `shell.replaceExplorer` and `system.autostart`, `on` and `off` always act: `on` registers the running program, also in place of another copy of DuxNav, and `off` also removes the rest of a partial entry.
  - **Yes/no as two options** (`lister.fullRowSelect`, `lister.confirmRecycle`, `lister.confirmNoBin`, `lister.relativeDates`, `lister.markBlanks`, `lister.markExtBlanks`, `tabs.showDrive`, `tabs.filterBanner`, `tabs.confirmCloseLocked`): `true` or `false` as in the file, and like a switch `toggle`, `on` (`true`) or `off` (`false`).
  - **Choices:** a value as `settings.json` writes it, for example `light`, `jump`, `start`, your theme's folder or a font name (`appearance.font=` for the system font, `appearance.language=` for the system language). Numbers as far as the file allows them; `lister.slowClick=nolimit` means no time limit. `thumbnails.cacheDir=` and `backup.dir=` are the default folder; a path with a comma works only in the panel.
  - **A list** `a,b,c`: if the current value is in it, the next one is chosen, after the last one the first again; otherwise the first.
  - **`next`, `prev`:** the next or previous option of the panel; they stop at the end.
  - **`cycle`:** the next option like `next`, but after the last one the first again; if the current value is none of the options, the first. Never greyed out.
- **For buttons** use `toggle` for switches and yes/no settings, and `cycle` for all others except the free fields `diagnostics.pprofPort`, `thumbnails.cacheDir` and `backup.dir`. With `next`, a button stays greyed out at the end. A button or menu entry with `Settings <path>=<value>` shows as pressed or checked while the setting has that value, see [Check marks and pressed buttons](toolbars.md#check-marks-and-pressed-buttons).
- The change takes effect at once, is saved like in the panel and shows in the open panel.
- An invalid value shows a dialog, and none of the settings on the line change.
- The command is greyed out when it would have no effect (for example `lister.rowRightClick` without whole-row selection, or `next` at the last option). If `settings.json` cannot be read, it changes nothing and says so.

With a toolbar button `Settings appearance.theme=dark,light` switches between dark and light.

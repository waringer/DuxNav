English | [Deutsch](../de/settings.md)

# Settings

Settings live in `settings.json` in the [configuration folder](configuration.md). You change them in the “Settings” panel or with the command `Setting`; editing the file by hand works too, and DuxNav picks up the change at once.

## The Settings panel

**Ctrl+,** (command `Settings`) opens the panel. It takes the place of the listers until you close it; the toolbars stay, the folder tree is hidden meanwhile.

- **Header:** “Settings”, the path of `settings.json`, the button ⓘ for the “About DuxNav” dialog, and ×.
- **Left** is the list of pages, **right** the settings of the chosen page: each with a name, one line of explanation and its options. Drag the bar between them to change the width of the page list.
- **Pages:** “Lister”, “Tabs”, “Tree”, “Jobs”, “Appearance”, “Diagnostics”, “Updates”, then [Keyboard and Mouse](keymap.md#the-keyboard-and-mouse-pages), [Toolbars](toolbars.md#the-toolbars-page), [Context menu](contextmenu.md#the-context-menu-page) and [Favorites](favorites.md#the-favorites-page).
- **A change takes effect at once** for all listers, tab bars and the folder tree, and is saved in the background. Only the changed value is replaced in the file; unknown fields stay, comments are lost. If saving fails, a dialog says why.
- If `settings.json` cannot be read, a red line says so. At start the defaults apply, after a change from outside the previous values stay. The settings are greyed out and nothing is written, so your file is not overwritten. Once the file is readable again, it applies at once.

### Search

The field “Search:” above the page list searches all pages: page names, setting names, explanations and options, ignoring case. “swed” finds “Sort names by language”, “tree” all settings of the “Tree” page.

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
| Moving to the recycle bin | **Without asking** / Ask first. Deleting permanently always asks | `lister.confirmRecycle`: `false` / `true` |
| Dates in lists | **Always the date** / Today, Yesterday, 2 days ago: for the last three days the date columns show “Today 14:03” and so on. Sorting is still by time | `lister.relativeDates`: `false` / `true` |
| Sort names by language | **System language** / Neutral (Unicode order) / a language, also variants such as “German, phone book”: decides, for example, whether “ä” sorts with “a” (German) or after “z” (Swedish). Numbers in names always sort by value | `lister.sortLanguage`: a language tag such as `"sv"` or `"de-u-co-phonebk"`, `"und"` (neutral), or missing |

## Tabs

| Setting | Options | `settings.json` |
|---|---|---|
| Mouse wheel over the tab bar | **Show the tabs further left** / … right | `tabs.wheelDown`: `"left"` / `"right"` |
| Drive in tab name | **Show the drive** (`F: Projects`, `share: docs`) / Only the folder name. The window title always shows the full path | `tabs.showDrive`: `true` / `false` |
| Search results | **Open in a new tab** / Replace the current tab | `tabs.searchResults`: `"newTab"` / `"current"` |
| Content search: largest file | 1 / 16 / **64** / 256 / 1024 MB: larger files are not searched for content (see [Content search](search.md#content-search)) | `tabs.searchMaxFileSize`: number in MB |
| Filter banner in search results | **Show** / Do not show: whether a search result tab with a filter shows the “Filter active” banner | `tabs.filterBanner`: `true` / `false` |
| Close button on tabs | **On hover, over the end of the name** / Always, with room of its own / Never. Middle click, Ctrl+W and “Close” in the tab menu always work | `tabs.closeButton`: `"hover"` / `"always"` / `"never"` |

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
| Keep hard links when copying | Checkbox, **off**. If a job copies several names of the same file (copying, or moving to another drive), the second and every further name become hard links to the first copy instead of copies of their own. Only for sources on local drives; applies from the next job. See [Links](links.md#keeping-hard-links-when-copying) | `jobs.keepHardLinks`: `true` / `false` |

## Appearance

| Setting | Options | `settings.json` |
|---|---|---|
| Theme | **System** / Dark / Light, then your own themes. System follows the Windows app mode, also when it changes | `appearance.theme`: `"system"`, `"dark"`, `"light"` or the folder name of your own theme (see [Themes and icons](theme.md)) |
| Font size | 10 to 24 pt, **13**: text in the main and job windows. Row and bar heights grow with it, icons do not | `appearance.fontSize`: a whole number from 8 to 32 |
| Font | **System default** (Segoe UI) / Go (built-in) / any installed font. Characters missing from the font come from other fonts. Newly installed fonts appear after a restart | `appearance.font`: the name of a font family such as `"Consolas"`, or missing |
| Toolbar icon size | **Small** (16 px) / Large (24 px) | `appearance.toolbarIcons`: `"small"` / `"large"` |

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

## Changing settings by command

`Setting` changes settings from a toolbar button, a key or the command line. The key is the path in `settings.json` (case does not matter); several settings fit on one line:

```
Setting appearance.theme=light
Setting appearance.theme=dark,light
Setting appearance.fontSize=next
Setting appearance.fontSize=16 tree.showHidden=toggle
```

- **Paths:** all settings above except the lists `tree.groups` and `tree.userFolders`. The command line suggests them.
- **Values:**
  - **Switches** (`tree.follow`, `tree.showHidden`, `tree.showSystem`, `diagnostics.pprof`, `update.check`): `toggle`, `on` or `off`.
  - **Choices:** a value as `settings.json` writes it, for example `light`, `jump`, `start`, your theme's folder or a font name (`appearance.font=` for the system font). Numbers as far as the file allows them; `lister.slowClick=nolimit` means no time limit.
  - **A list** `a,b,c`: if the current value is in it, the next one is chosen, after the last one the first again; otherwise the first.
  - **`next`, `prev`:** the next or previous option of the panel, without wrapping around.
- The change takes effect at once, is saved like in the panel and shows in the open panel.
- An invalid value shows a dialog, and none of the settings on the line change.
- The command is greyed out when it would have no effect (for example `lister.rowRightClick` without whole-row selection, or `next` at the last option). If `settings.json` cannot be read, it changes nothing and says so.

With a toolbar button `Setting appearance.theme=dark,light` switches between dark and light.

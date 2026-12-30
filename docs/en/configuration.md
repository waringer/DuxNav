English | [Deutsch](../de/configuration.md)

# Configuration

## Configuration folder

DuxNav keeps its files in `%APPDATA%\DuxNav`. In [portable mode](getting-started.md#portable-mode) they are in a folder `config` next to `duxnav.exe`.

You rarely need to edit the files by hand: almost everything can be changed in the panel “Settings” (Ctrl+,), and changes there take effect immediately. If you do edit them, note:
- DuxNav reads JSON with comments (`//`, `/* */`) and trailing commas.
- When DuxNav saves a file itself, it writes plain JSON, so comments in that file are lost.
- While DuxNav runs, changes to `settings.json`, `keymap.json`, `toolbars.json`, `contextmenu.json`, `presets.json`, `rename-presets.json`, `filters.json`, `favorites.json` and `tabgroups.json` apply at once, also when you put back an earlier state, for example with undo in the editor or from a backup copy.
- Every file has a `version` field. Files from older versions are upgraded when read; DuxNav first keeps the old file as `<file>.v<old version>.bak`.

## Cache folder

Data that can be made again, such as the [thumbnails](interface.md#thumbnails), goes into `%LOCALAPPDATA%\DuxNav`, in portable mode into a folder `cache` next to `duxnav.exe`. The thumbnails use its subfolder `thumbs`; the setting “Folder of the thumbnail cache” chooses another folder (see [Settings](settings.md#thumbnails)). Deleting the cache folder loses nothing but time.

## JSON schemas

On every start DuxNav writes JSON schemas for its files into the subfolder `schemas`. Files written by DuxNav point to them with `"$schema"`, so editors such as VS Code suggest values, show descriptions and mark errors.

## Files

| File | Contents |
|---|---|
| `settings.json` | Settings from the panel “Settings”, see [Settings](settings.md) |
| `session.json` | Windows, layout, tabs and folder tree; written automatically |
| `favorites.json` | Favorites, see [Favorites](favorites.md#favoritesjson) |
| `tabgroups.json` | Saved tab groups (tab context menu “Groups”) |
| `keymap.json` | Your own key and mouse bindings, see [Custom keys and clicks](keymap.md#keymapjson) |
| `toolbars.json` | Toolbars with their buttons and menus, see [Toolbars](toolbars.md#toolbarsjson) |
| `contextmenu.json` | Your own context menu entries, see [Context menu](contextmenu.md#contextmenujson) |
| `presets.json` | View presets, see [View presets](presets.md#presetsjson) |
| `filters.json` | Named filters, see [Filter](filter.md#filtersjson) |
| `rename-presets.json` | Rename presets, see [Renaming many entries](rename.md#rename-presetsjson) |
| `themes\<name>\theme.json` | Your own themes, see [Themes and icons](theme.md#theme-files); the folder `themes` is created on start |
| `lang\duxnav.pot` | Template with all texts of the interface, written by DuxNav |
| `lang\<language>.po` | Your own translations, see [Language](language.md#your-own-translations) |
| `backups\` | Backups of the settings, unless another folder is set, see [Backup](backup.md) |
| `schemas\` | JSON schemas, rewritten on every start |
| `duxnav.log` | Log of errors without a dialog of their own and, depending on the log level, notes and traces; lines with `helper:` come from the elevated helper process (“Retry as admin”, “Open as admin”) |
| `update\` | A downloaded new version waiting to be installed, see [Updates](updates.md#installing-an-update); removed after installing |

The log is renamed to `duxnav.log.1` when it grows beyond 1 MB, and a new one is started, so it takes at most about 2 MB.

## Files that cannot be read

If a file cannot be read on start (a syntax error, an invalid `version` or one newer than the program, or a file larger than 16 MiB), a dialog names the file and the reason.
- **`session.json`** is kept as `session.json.bad` and replaced by a new session. If there is such a copy already, the next one is called `session.json.2.bad`, then `.3.bad` and so on.
- **`settings.json`, `favorites.json`, `tabgroups.json`, `keymap.json` and `toolbars.json`** are left as they are. The defaults apply instead (no favorites or groups, the default keys, the default toolbar), and DuxNav does not save changes to that file, so your file is not overwritten. Toolbars and favorites cannot be edited at all, and tab groups cannot be saved, renamed or deleted, until their file can be read again. `favorites.json` without `items` and `tabgroups.json` without `groups` count as unreadable too.
- **Single bad entries** in `keymap.json` and `toolbars.json` (an unknown key, command or field) are listed in the dialog; all other entries apply. Bad toolbar entries are kept as they are when DuxNav saves the file. The same holds for `contextmenu.json`; if it cannot be read at all, there are no context menu entries of your own and the page “Context menu” cannot edit them.
- **`presets.json`, `filters.json` and `rename-presets.json`** are checked strictly: a single error makes the whole file unusable, and the dialog names the entry and the reason. There are then no presets or named filters, and DuxNav does not write the file.
- **Files that break while DuxNav runs** (because you edit them) are reported once. Until the file can be read again, the previous state stays in use and DuxNav does not write the file.

English | [Deutsch](../de/backup.md)

# Backing up the settings

DuxNav backs up its settings to a ZIP file and restores them from it, as a whole or in parts. This also helps when you move to another computer or to [portable mode](getting-started.md#portable-mode).

## Backing up

- **Settings panel**, page “Backup”, button “Back up now” (see [Settings](settings.md#backup)).
- **Command:** `Backup SAVE`, also for keys and toolbar buttons. There is no default key.

The file is called `duxnav-backup-YYYYMMDD-hhmmss.zip`; if the name is taken, `-2`, `-3` and so on is added. A backup never replaces an existing file, and DuxNav deletes no old backups. Afterwards a dialog names the path; “Show in folder” shows the file in a new tab.

DuxNav makes a backup only on a click or command and before every restore, not regularly by itself.

### Folder

- Without a setting of your own, backups go to the subfolder `backups` of the [configuration folder](configuration.md#configuration-folder).
- **Folder for backups** (`backup.dir`) sets another folder. A relative path starts at the configuration folder. If the folder is missing, DuxNav creates it when backing up. A folder on another disk also protects you if the first one fails.
- **Somewhere else once:** `Backup SAVE TO=…` takes an existing folder or a new file name ending in `.zip`, relative to the lister's folder.

### Contents

| In the ZIP file | Contents |
|---|---|
| `settings.json`, `keymap.json`, `toolbars.json`, `contextmenu.json`, `presets.json`, `rename-presets.json`, `filters.json`, `favorites.json`, `tabgroups.json` | Unchanged, with comments, even if DuxNav cannot read them. Files that do not exist are missing in the backup too |
| `session.json` | Windows, tabs and folder tree as they are at the time of the backup |
| `themes/<name>/` | `theme.json` and the SVG files of [your own themes](theme.md#theme-files), without other files and without links |
| `lang/<language>.po` | [Your own translations](language.md#your-own-translations), without the template `duxnav.pot` |
| `backup.json` | DuxNav version, platform and time |

- **Not included:** logs, goroutine dumps, JSON schemas, the thumbnail cache, `.bak` and `.bad` files and earlier backups. Of icons from files outside the configuration folder, only the path is included.
- **Not encrypted:** paths, favorites, open tabs and the commands of buttons can be read in it. Keep that in mind before you pass a backup on.
- If an existing file cannot be read, for example because a program locks it, no backup is made, and a dialog names the file and the reason.
- If the target folder does not answer, DuxNav says so after 30 seconds. The file may still be created after that.

## Restoring

- **Settings panel**, page “Backup”: the list shows the backups in the [folder for backups](#folder), newest first. Enter, a double click or the button “Restore…” takes the chosen one.
- **Command:** select the backup in the lister and run `Backup RESTORE`, or `Backup RESTORE FROM=…` with its path, relative to the lister's folder. There is no default key.

About the list:
- It contains only files with a name as DuxNav gives it. For backups you named yourself (`TO=mine.zip`), use the command.
- “Before a restore” marks backups that DuxNav made before a restore.
- If another program changes the folder, the list shows that only when you open the page again.

This is what happens:

1. DuxNav checks the whole file. It refuses another or a damaged ZIP file and a backup in a newer format, naming the reason, and nothing changes.
2. The dialog “Restore settings” names the time and DuxNav version of the backup and what to be aware of ([Notes](#notes)). Every [part](#parts) has a checkbox; at first all are on.
3. “Restore and restart” first backs up all current settings to the [folder for backups](#folder), as `duxnav-backup-…-before-restore.zip`. If that fails, nothing is restored.
4. DuxNav closes, replaces the files and starts again. If jobs are still running, it asks first, as when closing; “Keep running” cancels the restore.
5. After the start a dialog names the result and the backup of the previous settings. If a file could not be replaced, the previous settings stay in use, and the dialog names the reason.

If a downloaded new version is waiting for the next start, this restart installs it as well (see [Updates](updates.md#installing-an-update)).

**Undoing it:** restore the backup `…-before-restore.zip`. It also removes configuration files that did not exist before the restore. It always contains everything; if you have changed something else since, choose only the parts you want back.

### Parts

| Checkbox | Key | Name for `ONLY` | File |
|---|---|---|---|
| Settings | Alt+S | `settings` | `settings.json` |
| Keys and mouse | Alt+K | `keymap` | `keymap.json` |
| Toolbars | Alt+O | `toolbars` | `toolbars.json` |
| Context menu | Alt+M | `contextmenu` | `contextmenu.json` |
| Presets | Alt+P | `presets` | `presets.json` |
| Rename presets | Alt+R | `rename-presets` | `rename-presets.json` |
| Filters | Alt+F | `filters` | `filters.json` |
| Favorites | Alt+V | `favorites` | `favorites.json` |
| Tab groups | Alt+G | `tabgroups` | `tabgroups.json` |
| Own themes | Alt+H | `themes` | everything in `themes` |
| Language files | Alt+L | `languages` | the `.po` files in `lang` |
| Tabs and window layout | Alt+T | `session` | `session.json` |

- The dialog shows only what the backup contains. What is not chosen stays as it is.
- “Everything in the backup” (Alt+A or Space) switches all checkboxes on or off. Without a chosen part the dialog stays open.
- In a small window the dialog scrolls, with the mouse wheel or ↑ ↓ PgUp PgDn.
- **Preselecting:** `Backup RESTORE ONLY=keymap,toolbars` switches on only these checkboxes; DuxNav still asks. The command refuses an unknown name, and a backup that contains none of the named parts.
- Parts can refer to each other: the settings name the theme, a toolbar button perhaps a preset or a filter. DuxNav does not check whether what they name is there.
- The letters with Alt are the same in every language.

### Notes

What the dialog mentions if need be; notes about the content of a part disappear when you switch the part off:

| Text | Meaning |
|---|---|
| Named by ONLY, but not in the backup | `ONLY` names these parts, but the backup does not contain them |
| Not in the backup, stays as it is | The file of this part exists here, but not in the backup. It stays unchanged |
| Did not exist then, will be removed | Only with `…-before-restore.zip`: the file of this part did not exist then; it is deleted |
| Cannot be read by this version of DuxNav | The file is faulty or from a newer version. It is restored anyway, and DuxNav reports it on start; a session like that is left out |
| Not known to this version, left out | DuxNav does not restore these files |
| Folder in its settings that is not found here | The folder for thumbnails or backups named in the backup is missing on this computer. The setting is restored anyway |

- **Your own themes** from the backup are added or replace files of the same name. Nothing in `themes` is deleted. The same goes for language files in `lang`. Versions up to `Alpha-2026-12-28.02` do not know language files and leave them out.
- **[Replacing the Explorer](explorer.md) and “Start with Windows”** are stored in Windows, not in the backup, and stay unchanged.

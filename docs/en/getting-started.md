English | [Deutsch](../de/getting-started.md)

# Getting started

## Starting DuxNav

Start `duxnav.exe` without arguments to restore your last session: the tabs of both listers, the layout, the window position and the width of the folder tree. On the very first start both listers show your user folder.

Pass a folder to open it as a new tab in the active lister (on the very first start, both listers show it):

```powershell
duxnav.exe C:\Windows
```

Relative paths are resolved against the current directory of the shell. If a tab of the active lister already shows the folder, that tab is selected instead.

- **A file** opens its folder with the cursor on the file; it is not run.
- **Several paths** each open a tab, and the last one is active: `duxnav.exe C:\Windows C:\Temp`. Write a drive without quotes or as `D:`, because in `"D:\"` the backslash escapes the closing quote.

DuxNav can also start when you sign in to Windows ([Settings](settings.md#system)) and open the folders that Windows and other programs open ([Replacing the Explorer](explorer.md)).

## One instance at a time

Only one DuxNav runs per configuration folder. If DuxNav is already running, starting it again hands the paths (if any) to the open window and brings that window to the front. The tabs open in the lister that is active at that moment. If you start DuxNav several times in a row, the tabs come in the order of the starts and the last one is active; a drive that does not answer delays the later ones by at most 2 seconds each. If the running instance does not respond, a message says so.

Because the check is per configuration folder, a [portable copy](#portable-mode) runs alongside an installed one.

## First steps

| Key | Opens |
|---|---|
| Ctrl+Shift+P | The [command line](commands.md#command-line): type a command such as `Go C:\Users` or `Select *.txt` |
| Ctrl+, | The panel “[Settings](settings.md)”, including keys, mouse, toolbars, context menu and favorites |
| F1 | The dialog “About DuxNav” with the version |

The interface has the language of Windows if DuxNav knows it, otherwise English. You can change it in the Settings panel on the page “Appearance”, see [Language](language.md).

The operation follows Explorer and Directory Opus: double click or Enter opens, Backspace or Alt+↑ goes up, Alt+← and Alt+→ go back and forward, F5 reloads, Ctrl+T opens a copy of the current tab.

## Portable mode

Put an empty file named `duxnav.portable` next to `duxnav.exe`. DuxNav then keeps all its files in a folder `config` next to the program instead of `%APPDATA%\DuxNav`. The folder is created on the first start. Existing settings are not copied over; to keep them, make a [backup](backup.md) before and restore it in portable mode, or copy the files from `%APPDATA%\DuxNav` yourself.

See [Configuration](configuration.md) for the files in that folder.

## Version

The dialog “About DuxNav” (F1) shows the version. A download from the [releases](https://github.com/waringer/DuxNav/releases) shows its version, for example `Alpha-2026-12-09.01`. A build of your own shows `dev` with the commit and its time, plus `modified` if the build had uncommitted changes. A build from a folder without Git shows only `dev`.

Without starting DuxNav, the version of a download is also in Explorer: right-click `duxnav.exe` → Properties → Details shows it as product version (`Alpha-2026-12-09.01`) and file version (`2026.12.9.1`). A build of your own shows `dev` and `0.0.0.0` there.

On the first start a release asks in a bar below the toolbars whether it may check GitHub for new versions once a day; see [Updates](updates.md).

English | [Deutsch](../de/explorer.md)

# Replacing the Explorer

DuxNav can take the place of Windows Explorer for your user account: folders and drives that Windows or other programs open, and Win+E, then open in DuxNav. You can switch this off again at any time. It is off by default and available only on Windows.

## Switching it on and off

- **Settings panel:** the checkbox “Replace the Explorer” on the [page “System”](settings.md#system) (`Settings PAGE=system`).
- **Command:** `Settings shell.replaceExplorer=on`, `=off` or `=toggle`, also on keys and toolbar buttons (see [Changing settings by command](settings.md#changing-settings-by-command)).
- The setting is not in `settings.json`. It shows what Windows has registered; DuxNav reads that in the background at start and when the page opens. Until then the checkbox is greyed out.
- Below the checkbox stands the state: “Registered for ….” with the path of the program, in red “Only partly registered …” if a part is missing, has no command or starts another program, or in red an error while reading. If it is only partly registered, the checkbox is off, and switching it on repairs it. If switching on or off fails, a dialog says why.
- `=on` always registers the running program, also if another copy of DuxNav was registered; `=off` also removes the rest of a partial registration.
- It needs no administrator rights and applies only to your own user account.

## What DuxNav takes over

- **Folders and drives:** a double click on a folder on the desktop or a drive in “This PC”, “Open” in Explorer's context menu, and programs that ask Windows to open a folder. The folder opens as a new tab in the active lister, and the window comes to the front. If a tab of the active lister already shows the folder, that tab is selected instead. If DuxNav is not running, it starts with your last session and the folder.
- **Win+E** brings the DuxNav window to the front without opening a tab. If DuxNav is not running, it starts with your last session.
- The Windows context menu of a folder then shows “Open in DuxNav” in bold. It follows the [language](language.md) of the interface. In DuxNav itself this entry opens the folder in a new tab.

## What stays with Explorer

- Virtual places such as the Control Panel, the Recycle Bin, libraries and “This PC” itself.
- **“Show in folder”** of many programs, for example for downloads in a browser: it uses a function of Explorer that cannot be redirected.
- `explorer.exe` with a path, including DuxNav's own toolbar button “Explorer”.
- Programs that open a folder explicitly with the verb `open` or `explore`. DuxNav is only the default verb and leaves these two alone on purpose.

## Another copy of DuxNav

If the entries point to a different `duxnav.exe` than the one you just started (a second portable copy, or DuxNav was moved), DuxNav asks: “Folders and Win+E open …. Use this copy (…) instead?”

- **Use this copy** registers the running program, like the checkbox.
- **Keep** (also Esc) leaves the entries as they are. DuxNav does not ask again about that other copy; if the entries later point to a third one, it does.
- DuxNav checks this only at start. An update keeps the path and does not ask.
- The same question comes if [Start with Windows](settings.md#system) points to another copy. If both point to the same other copy, there is one question for both. An entry disabled in the Task Manager does not ask.

## Other file managers

Some file managers hook into Explorer itself (a ShellExecute hook), for example Directory Opus with its Explorer replacement (`dopuslib.dll`). Such a hook sees Win+E and the opening of folders before Windows reads DuxNav's entries. Win+E then still opens the other program, even if it is not running, and DuxNav cannot change that with entries for your own user.

- DuxNav detects such hooks. While the replacement is on, the page shows in red “Another program hooks into the Explorer and may keep Win+E: …” with the DLL of the hook.
- **What helps:** switch off the Explorer replacement in the other program, then restart Explorer or sign in again so that the DLL is gone from Explorer.
- Folders and drives usually reach DuxNav anyway, because its entries for `Directory` and `Drive` come before the more general `Folder` that other programs use.
- The hooks are registered under `…\Explorer\ShellExecuteHooks` in HKCU or HKLM. Windows loads them only if `EnableShellExecuteHooks` is set under `…\Policies\Explorer`.

## What is registered

Everything lies under `HKEY_CURRENT_USER\Software\Classes`:

- **`Directory\shell` and `Drive\shell`:** the verb `duxnav` (“Open in DuxNav”, command `"<program>" "%V"`) as the default verb. If another default verb was set there, switching off restores it.
- **`CLSID\{52205fd8-5dfb-447d-801a-d0b52f2e83e1}\shell\opennewwindow\command`:** `"<program>"` with an empty `DelegateExecute`, for Win+E. If another program had taken over Win+E there, switching off restores its command unchanged. If another program takes over Win+E later, switching off leaves its command in place. For this, DuxNav keeps the values `DuxNav`, `Command`, `PreviousCommand` and `PreviousDelegate` on the key `opennewwindow`.

Switching off removes only what DuxNav registered.

## If the program is missing

If you move or delete DuxNav without switching the replacement off first, the entries point nowhere, and a double click on a folder shows an error from Windows. Either start DuxNav from its new place and choose “Use this copy”, or run `Settings shell.replaceExplorer=on` there. To remove the entries by hand, run these lines in a command prompt:

```
reg delete "HKCU\Software\Classes\Directory\shell\duxnav" /f
reg delete "HKCU\Software\Classes\Drive\shell\duxnav" /f
reg delete "HKCU\Software\Classes\Directory\shell" /ve /f
reg delete "HKCU\Software\Classes\Drive\shell" /ve /f
reg delete "HKCU\Software\Classes\CLSID\{52205fd8-5dfb-447d-801a-d0b52f2e83e1}" /f
```

The two lines with `/ve` remove the default verb. If you had set one of your own there before, set it again afterwards.

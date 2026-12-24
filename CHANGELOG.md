English | [Deutsch](docs/de/changelog.md)

# Changelog

What changes for users, newest first. Versions are named `Alpha-<date>.<number>`, for example `Alpha-2026-12-09.01` for the first version of that day.

## Unreleased

- **Security, shortcuts in folders opened as admin:** if a shortcut wants to start as administrator, DuxNav asks first and shows its target and parameters. Other shortcuts still start there without a question, with your normal rights ([Opening files there](docs/en/interface.md#opening-files-there)).
- **Security, copies:** programs whose name ends with a dot or a space, such as `p.exe.`, are no longer offered as a copy there.
- **Grant access…** warns if the right would hold for a whole drive or network share. The question now also says that the right includes running programs and that `Undo` reaches only the last 20 jobs. If access is still denied afterwards, the message also names a folder above and the network share as possible causes.
- **Retry as admin** is now also offered when you move into an existing folder and a source folder cannot be read, or cannot be removed at the end.
- **Path of a file in a protected folder:** “Open as admin” now opens the folder with the cursor on the file. Before, this failed, or the cursor was somewhere else.
- **Updates:** started as administrator, DuxNav no longer discards a downloaded update. It stays until you start DuxNav normally; the bar and the status say so, and “Update” and “Restart now” give the reason ([Limits](docs/en/updates.md#limits)).
- **Documentation:** the page [Administrator rights](docs/en/admin.md) now also describes “Grant access…”, “Open a copy” and the limits of the protection. Statements that promised too much are corrected.
- **Fixed:** if a move with “Keep both” could not remove the source, “Retry failed” could then refer to the file that was already at the target instead of the numbered copy; spaces before `\Windows` in the path bar got in the way; the total of the selection in the status bar did not show “≥” if the size of a selected folder was incomplete; names that are equal only by Unicode rules, such as those with `ſ` and `s`, could still be mixed up when selecting, for the cursor, in placeholders and for network shares.

## Alpha-2026-12-24.01: opening protected folders, a safer elevated helper, no stalls with very many files

- **Folders without access** show “Access denied” with the path and buttons in the list instead of a dialog. The tab keeps the path, also after a restart; before, it opened This PC then ([Folders without access](docs/en/interface.md#folders-without-access)).
- **Open as admin** (`Go ADMIN`) shows such a folder and its subfolders after the UAC prompt, without changing its access rights. Changes by other programs appear by themselves, and the viewer works there too. DuxNav never asks for administrator rights on its own.
- **Grant access…** (`Go GRANT`) permanently gives your account the right to read the folder; `Undo` takes it back while DuxNav is running and the job is among the last 20.
- **Opening files in folders opened as admin:** “Open as administrator” starts the program of the file, or a program itself, with administrator rights, after a question. “Open a copy” opens a read-only copy instead, only with the new setting “Offer copies of files opened as admin” on the page “Lister” (off by default), because all programs of your account can read such a copy ([Opening files there](docs/en/interface.md#opening-files-there)).
- **Retry as admin** is also offered when access to the source is missing, when copying, moving, deleting permanently and creating links, and when the originals of files dragged in from another program cannot be removed. Files and folders can also be dragged out of folders opened as admin ([Retry as admin](docs/en/file-operations.md#retry-as-admin)).
- **Security, jobs as administrator:** a job works only where its paths led when it started, with a few [exceptions](docs/en/admin.md#limits). If another program replaces a folder by a link while a question or the UAC prompt is open, the job reports an error, and nothing changes at the target of the link. If you move a folder of the job yourself meanwhile, start the job again. Copies within one network share now run through your computer with administrator rights and can take longer.
- **Security, starting as administrator:** file types set for your account can no longer redirect the start of an `.exe`, `.bat` or `.cmd` file with a full path to another program. For a bare name such as `regedit.exe`, Windows still looks for the program, and other file types such as `.com` are not protected even with a full path ([Programs](docs/en/commands.md#programs)).
- **Security, elevated helper:** it works only for DuxNav itself and loads DLLs only from the system folder of Windows. It no longer writes `duxnav-helper.log`; its messages are in `duxnav.log`, marked `helper:`. An old file stays and can be deleted.
- **Security, updates:** if DuxNav itself was started as administrator, it no longer installs updates and says why. Files dragged in and moved then stay at their old place if Windows cannot tell where that is. The new page [Administrator rights](docs/en/admin.md) explains why DuxNav is better started normally and where `duxnav.exe` should be.
- **Very many files:** copy, cut, `Rename` with a pattern and `Restore` no longer block the interface; with 100,000 selected files it was about 10 seconds. The same goes for many changes at once in a large folder, for the target folder of a large copy, whose new entries can now appear up to about a second later, and for large selections. Very many files also get to the recycle bin faster.
- **Drives that do not answer** no longer hold up the folder tree and the automatic folder sizes. DuxNav exits without waiting for the cleanup of the thumbnail cache.
- **Names that differ only in special characters**, such as `ſ` and `s`, are different entries, as in Windows. Such files can be renamed together, and a folder `s` can be copied into a folder `ſ`.
- **Fixed:** filtering a large folder while it was still being sorted left the list unsorted; files dragged in and moved could stay at their old place if Windows could not tell where that is.

## Alpha-2026-12-23.02: edited sources survive “Retry”, cancelled updates stay cancelled

- **Moving to another drive:** if the source could not be removed after the copy, “Retry” and “Retry failed” removed it later even if you had edited it meanwhile, and the edit was lost. Now an edited source stays, and the job reports it; “Retry failed” then repeats the whole move ([Moving to another drive](docs/en/file-operations.md#moving-to-another-drive)).
- **Updates:** an update you cancelled could still be installed at the next start in rare cases, if you chose “Update” again or closed DuxNav right after “Cancel”. “Update” right after “Cancel” no longer fails either.
- **Spaces at the start of a name** count in the path bar, in `Go` and in `Search FROM=`: ` foo` opens the folder with the space, no longer `foo`. Before a full path a space still does no harm ([Relative paths](docs/en/commands.md#relative-paths)).
- **Search:** `FROM=` and the field “From” expand `%VAR%` and `~`, and `C:x` is refused with the reason ([Searching](docs/en/search.md#searching)).
- **`Copy` and `Move` with `TO=new\`** report a missing folder; with a relative path, `Move` used to rename the entry to `new`.
- **Visible spaces in more places:** in the columns “Folder” and “Original location”, in the quick filter and in the bar for selecting by pattern. If a name ends with a dot, the spaces before it are marked too, as in `name .` ([Spaces in names](docs/en/interface.md#spaces-in-names)).
- **Fixed:** the full text of a cut name covered the suggestions of the path bar and questions in a tab; “Go to link target” went to the wrong place for a target such as `C:foo` and now reports an error; `Run PATH=app.lnk.` started the shortcut `app.lnk`; `Run` took a path with `://` in the middle for a web address; a message about the recycle bin could name the same reason twice; editors marked `null` as an error for three settings in `settings.json` that allow it.

## Alpha-2026-12-23.01: visible spaces in names, cut names in full, relative paths from the lister's folder

- **Spaces in names are visible:** DuxNav marks each space at the start or end of a name with a small bracket (like `␣`), and in the listers also spaces before the extension (`name .txt`). The brackets appear in the listers, the folder tree and the preview of the panel “Rename”, and while you type a name. Two new settings on the page “Lister” switch them off ([Spaces in names](docs/en/interface.md#spaces-in-names)).
- **Names that are cut off show in full** when the mouse rests on them for a moment: in all views of the lister, in Details in every column, in the folder tree and on tabs ([Names that are cut off](docs/en/interface.md#names-that-are-cut-off)).
- **Relative paths** in `Go` and the path bar now start at the lister's folder, like the suggestions, no longer at the folder DuxNav was started from. `\x` means the root of the lister's drive everywhere; `Open` and `Run` used to look in the lister's folder, and `TO=` refused it. In search results, relative paths start where the search began. `C:x` without `\` after the colon is an error, and so is a relative path in This PC ([Relative paths](docs/en/commands.md#relative-paths)).
- **Jobs with several errors:** if several files fail, for example because a program is still running, one “Retry” is enough once the cause is gone. It applies to all waiting errors, also those with another reason; what fails again asks again. While an error question is open, the job now also goes on with files that replace existing ones, if you have already answered that for all ([Errors](docs/en/file-operations.md#errors)).
- **Recycle Bin:** if an entry in it cannot be read, restoring and undo ask, with “Retry” and, if access is missing, “Retry as admin”; before, they reported “no longer in the recycle bin”. If an entry can neither be read nor moved to the recycle bin, the message names both reasons.
- **Fixed:** `Run` on a shortcut whose target or working folder ends with a dot or a space opened the entry without it; a space at the end of a path was dropped in the path bar; symbolic links with a target such as `\x` led into the folder of the link instead of the root of the drive; `Run PATH=https://…` failed in a folder; if the server went away while a file was being replaced, the new file could get the permissions of its folder instead of those of the old file; an update whose download was cancelled at the last moment could still be installed at the next start.

## Alpha-2026-12-22.02: a path means exactly its entry, no silent overwriting after “Retry”

- **A path means exactly its entry:** if `foo.` does not exist, DuxNav no longer opens `foo` instead, but reports “Not found”: in the path bar, for favorites and shortcuts, and in commands. A path with a dot or space too many at the end is therefore not found any more. `duxnav.exe C:\foo.` opens exactly this folder ([Names that end with a dot or a space](docs/en/file-operations.md#names-that-end-with-a-dot-or-a-space)).
- **New names apply as typed**, also with a dot or a space at the end: when renaming, for new folders and in `TO=`. Spaces at the start and end are no longer removed, so one typed by mistake stays in the name ([Rename and new folders](docs/en/file-operations.md#rename-and-new-folders)).
- **Opening and starting:** `Run`, dropping files on a program and shortcuts no longer hit the entry without the dot or space, but refuse and say why. With the new setting “Opening names that end with a dot or a space” on the page “Lister”, DuxNav starts the program itself with the exact path; some programs open the wrong file even then ([Settings](docs/en/settings.md#lister)).
- **Copying and moving:** if an entry fails and you choose “Retry”, the job asks if there is a file at the target by now. Before, it was overwritten without a question, for example after a NAS was away for a moment. “Skip” during a copy removes only what the job itself created ([Errors](docs/en/file-operations.md#errors)).
- **Recycle bin:** Del reports entries it cannot read, instead of leaving them without a message. If a folder cannot go to the recycle bin because of a name inside it that ends with a dot or a space, DuxNav names that entry and asks whether to delete the folder permanently; before, it failed with “Not found” again and again ([Delete](docs/en/file-operations.md#delete)).
- **Thumbnail cache:** in a folder of your own choice, DuxNav now counts and deletes only its own files. If the folder already held a folder `v1` with other files, cleaning up could delete some of them and “Clear cache” all ([Thumbnails](docs/en/settings.md#thumbnails)).
- **Fixed:** shortcuts and symbolic links to a name that ends with a dot or a space led to the entry without it; shortcuts are now refused, symbolic links lead to the right entry, and wrong ones from before have to be made again; the job window often named a file that was still waiting, with an empty bar; a server that could not be reached was reported as “Not found”; an entry in the Recycle Bin that could not be read could lose its name and original location there; a file named `nul` was read as the device of that name; “Other hard links” also listed the file itself if its folder was opened through a junction or a path with short names (`C:\PROGRA~1`); the message of a failed `Run` named the program twice.

## Alpha-2026-12-22.01: no silent permanent delete, exact names, updates bound to their release

- **Deleting where there is no recycle bin:** Del now asks before it deletes permanently, for example under `\\wsl.localhost`, where files used to disappear at once and without a message; so does undoing a copy. The new setting “Deleting without a recycle bin” on the page “Lister” turns the question off; Shift+Del always asks ([Delete](docs/en/file-operations.md#delete)).
- **Names that end with a dot or a space**, as WSL or a NAS can create them, are no longer mistaken for the entry without it: `foo.` showed the content of `foo`, and jobs could read from or write to the wrong folder. Windows cannot move them to the recycle bin, so Del asks before it deletes them permanently; dragging them and opening them with a program is refused ([Names that end with a dot or a space](docs/en/file-operations.md#names-that-end-with-a-dot-or-a-space)).
- **Replacing files:** if a job cannot tell whether source and target are the same file, for example for want of access, it asks instead of replacing. A file in the target folder that only an administrator can see is no longer overwritten without a question after “Retry as admin” ([Conflicts](docs/en/file-operations.md#conflicts)).
- **Origin of updates:** the check now also covers the version and the name of the ZIP, so an older genuine version cannot pass as a newer one. The running version does the check, so this first applies to the update after this one ([Checking the origin](docs/en/updates.md#checking-the-origin)).
- **Start with paths:** folders opened shortly after one another get their tabs in that order, also if one is on a slow drive, and in the lister that was active at the time; the focus no longer jumps away from the other lister ([Getting started](docs/en/getting-started.md#starting-duxnav)).
- **Fixed:** F2 on a name with a space at the end renamed it even if you left it unchanged, and Ctrl+Z could not give such a name back after renaming many entries; `duxnav.exe.old` often stayed until the next start after an update; the first start with a file and its folder, or with several files of one folder, opened the folder twice.

## Alpha-2026-12-21.01: safer overwriting, visible commands, free space follows

- **Overwriting and moving:** a link no longer replaces the file it leads to, which lost the file; the job reports “source and target are the same file”. An overwritten file keeps its own access rights, and a read-only file that cannot be replaced stays read-only. When moving to another drive, the source stays if DuxNav cannot tell whether it changed during the copy ([Conflicts](docs/en/file-operations.md#conflicts)).
- **Symbolic links** can be copied and moved to another drive without administrator rights in the Windows developer mode; without it, the error offers “Retry as admin”. Copied links and junctions keep their times and attributes, also when copied as administrator ([Links](docs/en/links.md#creating-symbolic-links-and-junctions)).
- **Retry as admin** also restores entries with several missing parent folders and moves files directly below `C:\` that DuxNav itself may not read. The elevated helper no longer follows junctions and links that lead out of the folders of the job ([Retry as admin](docs/en/file-operations.md#retry-as-admin)).
- **Waiting commands are visible:** if a command waits for a slow drive, the command line shows “Running… Esc cancels”, and Esc cancels it. For keys, buttons and menus, the bar above the list and the tab show it. Pressing Enter or a button several times no longer starts the command several times ([Commands](docs/en/commands.md#when-a-command-has-to-wait)).
- **Free space follows other programs** in the status bar and in This PC: every 10 seconds on local drives, every 30 seconds on network drives, with two new settings on the page “Lister” ([Settings](docs/en/settings.md#lister)).
- **Start with a file or several paths:** a file opens its folder with the cursor on it, and each of several paths gets a tab. A folder that is already open in the active lister no longer gets a second tab at the start ([Getting started](docs/en/getting-started.md#starting-duxnav)).
- **Replace the Explorer:** a partial registration shows as off, and switching on repairs it; `=on` and `=off` always act, also for “Start with Windows”. The Win+E command of another program comes back unchanged when you switch off, and stays if it took over Win+E later ([Replacing the Explorer](docs/en/explorer.md)).
- **Jobs with very many files** no longer slow down the more files are done, need much less memory, and no longer make the window stall at the end.
- **Fixed:** overwriting could hit a file of another program that had the name of DuxNav's temporary file; messages showed every `\` in paths twice; if the server or drive of `TO` could not be reached, `Copy` and `Move` reported “not found” after twice the wait; Ctrl, Shift, Alt or Win could stay pressed for DuxNav during a job, so that typing in filter and search did nothing; after a shell extension hung in a submenu or while a menu closed, later context menus lacked the Windows entries; the `.bak` copy of a configuration file could be incomplete after an error; quitting did not wait for a job started at the same moment; questions and errors after a click on “Update” or “Restart now” in the dialog “About DuxNav” stayed hidden until it was closed.

## Alpha-2026-12-19.01: origin of updates verified

- **Origin of updates verified:** the files of a release now carry a signed attestation from GitHub, and DuxNav checks it before it downloads an update: the ZIP must have been built by the release workflow of this repository. If the check fails or there is no attestation, “Update” asks, with “Install anyway” and “Cancel”; in the background nothing is installed then, and the reason is in the status. The running version does the check, so it first applies to the update after this one ([Checking the origin](docs/en/updates.md#checking-the-origin)).

## Alpha-2026-12-18.01: in place of Explorer, start with Windows, safer file jobs

- **Replace the Explorer:** on request, folders and drives that Windows or other programs open, and Win+E, open in DuxNav. Switch on the new page “System” of the settings, or `Settings shell.replaceExplorer=on`; only for your own user account, without administrator rights, and it can be switched off at any time ([Replacing the Explorer](docs/en/explorer.md)).
- **Start with Windows**, if you like minimized in the taskbar: also on the page “System” ([Settings](docs/en/settings.md#system)).
- **Folders from outside** select the tab of the active lister that already shows them instead of opening a second one ([Getting started](docs/en/getting-started.md#starting-duxnav)).
- **Overwriting keeps the old file until the new one is complete:** a failed or cancelled copy no longer leaves a damaged file behind ([Conflicts](docs/en/file-operations.md#conflicts)).
- **Moving to another drive** removes the source only once the copy is written to the disk, and keeps it if it changed meanwhile. Many small files take somewhat longer ([Moving to another drive](docs/en/file-operations.md#moving-to-another-drive)).
- **Undo asks** before it takes back an entry that changed since the job, and “Retry failed” repeats failed steps ([Undo](docs/en/file-operations.md#undo)).
- **Retry as admin:** the elevated helper now ends 30 seconds after the last job instead of 10 minutes, so the UAC prompt can come more often; the new setting “Keep elevated helper after a job” changes the time. The helper also works only in the folders of the job ([Retry as admin](docs/en/file-operations.md#retry-as-admin)).
- **Drives that do not answer:** a command waits at most 30 seconds for one and then fails, instead of starting something much later ([Commands](docs/en/commands.md#when-a-command-has-nothing-to-do)); the page “Favorites” marks missing folders one by one.
- **Hanging shell extensions** no longer keep the Windows entries out of all later context menus ([Menus](docs/en/interface.md#menus)).
- **Configuration files:** before an older file is upgraded, a copy is kept as `.bak`; older `.bad` copies of the session stay; files over 16 MiB are not read ([Configuration](docs/en/configuration.md#files-that-cannot-be-read)).
- **Security:** Go and the libraries for images, text and network are updated to versions without the known vulnerabilities; a crafted TIFF or WebP image could crash DuxNav or use a lot of memory. An update is checked against its checksum once more right before it is installed ([Updates](docs/en/updates.md#installing-an-update)).
- **Fixed:** an image that makes its decoder fail crashed DuxNav, now only its picture is missing; a configuration file with `null` or an invalid `version` crashed DuxNav; a folder could be copied into itself by way of a junction if the target did not exist yet; the content search read files without limit that grew during the search; “Clear cache” could fail while the thumbnail cache was being counted or cleaned up, or while another program had its folder open for a moment; release tags without a valid date counted as versions.

## Alpha-2026-12-17.02: fixes

- **Fixed:** moving files dragged in from an archiver could delete the originals although they were not moved, if their temporary copies had been removed meanwhile; thumbnails still being made while “Clear cache” ran were written into the emptied cache; when the update check used the release feed, a version switched from pre-release to release on GitHub was not offered with “Releases only” ([Privacy](docs/en/updates.md#privacy)).

## Alpha-2026-12-17.01: Back keeps the place in the list

- **Back, Forward and Up keep the place:** going back or forward puts the cursor on the entry it was on, at the same height in the list as before, in every view. Up does the same if you came down from there ([Path bar](docs/en/interface.md#path-bar)).
- **Name without extension:** in filters and searches, a name without `*`, `?` and `re:` also matches names without their extension: `NAME=claude` finds `claude.exe` ([Filter values](docs/en/commands.md#filter-and-search)).
- **Esc closes the panels:** Esc in the list closes an open Search or Filter panel once there is no quick filter, search or folder size left to stop ([Keyboard](docs/en/keyboard.md#lister)).
- **Search tabs** show a magnifier icon in the tab and the path bar ([The results tab](docs/en/search.md#the-results-tab)).
- **Jobs know their totals sooner:** copy, move and delete count all files and bytes as soon as the folders are listed, so progress and remaining time are right early ([File operations](docs/en/file-operations.md)).
- **Update check behind a shared IP address:** if GitHub's limit for requests is used up (60 an hour per IP address, shared by all computers behind it), DuxNav reads the release feed of `github.com` instead ([Privacy](docs/en/updates.md#privacy)).
- **Text fields:** Ctrl+Insert copies, Shift+Insert pastes, Shift+Del cuts ([Text fields](docs/en/keyboard.md#text-fields)).
- **Fixed:** ending a rename with a click into the folder tree or the other lister pulled the focus back into the list; emoji showed as spaces; some fonts with embedded bitmaps were not drawn; some Unicode characters could not be typed in text fields; thumbnails written while the cache was being counted or cleaned up were left out of its size, so on a slow computer the cache could grow beyond its limit.

## Alpha-2026-12-16.01: viewer, thumbnails, larger icon views

**Breaking changes** for your own `keymap.json`, `toolbars.json` and `contextmenu.json`; lines that need changing are reported when loaded:
- **`Setting` is now `Settings`:** `Settings appearance.theme=dark`; `Settings` without a path still opens the panel. Old `Setting` lines report “unknown command” ([Commands](docs/en/commands.md#set-or-settings)).
- **`cycle` instead of `next`:** `Set VIEW`, `Set VIEWERMODE` and `Tab LOCK` go round with `cycle`; `next` and `prev` now stop at the end everywhere. `VIEW=next` and `LOCK=next` report an error ([`next`, `prev` and `cycle`](docs/en/commands.md#next-prev-and-cycle)).
- **`Open NEWTAB`** opens the new tab in front, `Open NEWTAB BACKGROUND` behind, as with `Go` and `Tree OPEN`. A middle click on a folder still opens it in the background; “Open in new tab” in the context menu now in front.

New and changed:
- **Viewer:** F3 shows the file at the cursor in a panel: images fitted, text with detection of the encoding, or hex, which shows even very large files at once. Shift+F3 switches between Auto, Text and Hex. The panel stands below, between, right or left of the listers or instead of the other lister; place, size, mode and whether it is open stay after a restart. New button “Viewer” and submenu “Viewer position” in the toolbar “View”; settings in the new section “Viewer” on the page “Lister” ([Viewer](docs/en/viewer.md)).
- **Larger icon views:** “Extra large icons” (Ctrl+Shift+1) and “Huge icons”, `Set VIEW=xlarge|huge`, also in presets; Ctrl+mouse wheel goes up to Huge. The tiles fill the width of the list, and long names show their end after “…” ([Views](docs/en/interface.md#views)).
- **Thumbnails:** in the icon views, images (JPEG, PNG, GIF, BMP, TIFF, WebP) show a thumbnail, also in search results, cached on disk. Each row is only as high as its tallest picture. Settings in the section “Thumbnails” on the page “Lister”: on/off, cache folder, cache size and “Clear cache” ([Thumbnails](docs/en/interface.md#thumbnails)).
- **Check marks and pressed buttons:** buttons and menu entries whose command already holds are shown pressed or with a check mark: view, sort, columns, hidden files, folder tree, tab lock, filter, viewer mode, settings and more, also in your own toolbars and context menu entries ([Toolbars](docs/en/toolbars.md#check-marks-and-pressed-buttons)). Some default entries are renamed for this (“Show hidden files”, “Automatic”, “Stacked”); “Reset to default” brings them into an existing `toolbars.json`, as well as the new button “Viewer”.
- **Every setting on a button:** `Settings <path>=cycle` goes round, yes/no settings also take `toggle`, `on` and `off` ([Changing settings by command](docs/en/settings.md#changing-settings-by-command)).
- **Suggestions for values:** after `KEY=` the command line, the Keyboard and Mouse pages and the toolbar editor suggest the options of settings and the names of presets, filters, rename presets, tab groups and toolbars ([Suggestions](docs/en/commands.md#suggestions)).
- **Job window:** new setting “Open job window” on the page “Jobs”: never, at once, or after 1, 3 or 10 seconds; a job with errors always opens it ([Settings](docs/en/settings.md#jobs)).
- **Closing a locked tab:** new setting on the page “Tabs”; with “Ask first”, ×, middle click, Ctrl+W and “Close” ask before closing a locked tab ([Settings](docs/en/settings.md#tabs)).
- **Collapsing on the pages “Toolbars” and “Context menu”:** rows with entries below them can be collapsed with ▸/▾, ← and → or the context menu; toolbars start collapsed, the filter still finds everything ([Collapsing](docs/en/toolbars.md#collapsing)).
- **Commands:** new `Rename PANEL CLOSE` and `Toolbars FOLD=…`; `Column FIT=all` and `FILL=none` are now suggested in lower case.
- **Fixed:** clicking the last row of a list in Details made the columns twitch; coming from another window, a click into the inactive lister gave the focus back to the other one.
- **Linux:** DuxNav now builds on Linux, the user interface included; much is not implemented there yet ([Building on Linux](docs/en/dev/building.md#building-on-linux)).

## Alpha-2026-12-13.02: version in the file properties

- **Version in Explorer:** right-click `duxnav.exe` → Properties → Details now shows the version (product version `Alpha-2026-12-13.02`, file version `2026.12.13.2`), the description and the copyright, without starting DuxNav. Helpful for a bug report if DuxNav does not start ([Version](docs/en/getting-started.md#version)).

## Alpha-2026-12-13.01: columns of This PC, fill column, presets everywhere

- **Columns of This PC:** This PC has its own columns: Name, Type, Total size, Free space, Used (with percent, for example `412 GB (82 %)`) and File system. The free space no longer stands under “Modified”; the folder columns (Size, Modified, Created, Extension, Attributes, Links) are not offered there. Every column sorts correctly, Type by the type name of the drive; new values `Set SORT=free|used|fs`. Columns and sort apply to all tabs in This PC and stay after a restart, as in the Recycle Bin and in search results.
- **Fill column:** one column fills the width of the list, Name by default. It grows and shrinks with the window, but never below its own width; below that the list scrolls sideways. Right-click a column header → “Fill width” chooses the column; chosen again, no column fills. Command `Column FILL=<column>|NONE`.
- **Fitting columns:** a double click on the edge of a header now only fits that column and no longer gives it the remaining space. Ctrl+double click fits all columns, as do “Size all columns to fit” in the header menu and `Column FIT=ALL`; “Size column to fit” and `Column FIT=<column>` fit one.
- **View presets everywhere:** presets can now also be saved and applied in the Recycle Bin, in search results and in This PC, with the columns and sorts of those places; there they act on all tabs of the place. A preset applies only to the kind of place where it was saved, and the submenu “Presets” lists only those. A preset also remembers which column fills the width. In `presets.json` these are the new fields `location` and `fill`; existing presets work in folders as before ([View presets](docs/en/presets.md)).
- **Fixed:** in This PC, folder presets could be applied and mixed up the columns of the drives.
- **Word keys in text fields:** Ctrl+← / Ctrl+→ also stop at punctuation and symbols, not only at spaces: in `my-file_v2.txt` before `-`, `file`, `_`, `v2`, `.` and `txt`, in the path bar at `\`. With Shift they select; Ctrl+Backspace and Ctrl+Del delete up to there ([Text fields](docs/en/keyboard.md#text-fields)).
- **Renaming:** End first jumps before the extension, a second End to the end; Home inside the extension first to its start, a second Home to the start (with Shift, both select). A double click selects the part of the name under the mouse pointer, not only the part between dots.
- **Focus:** a click into a field of the panel “Search” or “Filter”, or into the filter field, of the other lister puts the cursor into the field at once. Until now the list got the focus, and only a second click reached the field.
- **Log:** after the first frame, `duxnav.log` says how long the start took in which step (`startup: …`). Two rare failures of drag & drop that went unnoticed are now logged.

## Alpha-2026-12-12.01: hard links, symbolic links and junctions

- **Hard links recognized:** files with more than one name carry a small chain at the bottom left of their icon. The new column “Links” (“Hard links” in the column header menu, `Column SHOW=links`) shows the number of names; only in folders, not sortable, empty on network drives.
- **Jumping:** the context menu of a file with hard links has a submenu “Other hard links” with its other names; a click shows that folder with the cursor on the name. On symbolic links and junctions, “Go to link target” opens the target. New command `Open LINKTARGET`; `Open CONTAINING` takes `PATH=` and then works anywhere, not only in search results.
- **Creating links:** “Paste as link ▸” in the context menu of a folder or of the folder background creates shortcuts, hard links, symbolic links or junctions to the entries on the clipboard; when dragging with the right mouse button, “Create links here ▸” offers the same and replaces “Create shortcuts here”. Entries that cannot work are left out. Command `Clipboard PASTELINK TYPE=shortcut|hard|symbolic|junction`, with `RELATIVE` for relative symbolic links. Without the developer mode, a failed symbolic link offers “Retry as admin”. Undo removes only the link.
- **Keeping hard links when copying:** new page “Jobs” in the settings with “Keep hard links when copying” (`jobs.keepHardLinks`, off by default). Several names of one file copied by a job stay hard links to one copy in the target. `Settings PAGE=jobs` opens the page.
- **Update channel:** new choice “Versions to look for” on the page “Updates”: “Pre-releases and releases” or “Releases only” (`update.channel`). Without a value, an Alpha build looks for pre-releases as before. Whether a version is a pre-release is decided by its mark on GitHub.
- **File path in the path bar:** a file path (also a file suggestion or `Go PATH=…`) opens the file's folder with the cursor on the file instead of showing a missing folder. Nothing is run.
- **WSL:** `\\wsl.localhost` and `\\wsl$` list the WSL distributions instead of reporting “The network path was not found”.
- **Focus:** closing a job window that is in front gives the focus back to the main window instead of another program.
- See `docs/en/links.md` for details.

## Alpha-2026-12-10.02: updates from GitHub

- **Check for new versions:** DuxNav can look on GitHub once a day for a newer release. On the first start a bar below the toolbars asks whether it should; the answer can be changed any time on the new page “Updates” of the settings. GitHub sees only the IP address and the version of DuxNav.
- **New version found:** a bar “DuxNav … is available” with “Update”, “What's new” and ×. × hides it for this version; a dot on the gear of the toolbar, on “About” in its menu and on the page “Updates” stays until it is installed. The dialog “About DuxNav” (F1) and the page “Updates” show the state of the check with “Check now”.
- **Update:** “Update” downloads the new version with progress, checks its SHA256, closes DuxNav, replaces `duxnav.exe` and starts again; the session is restored. Running jobs ask first, as on closing. With the setting “Install at the next start” DuxNav downloads a new version in the background and the next start installs it; until then the bar offers “Restart now”. After an update a bar says once which version was installed.
- **New command** `Update`: `CHECK` checks now, `PAGE` opens the release page, `INSTALL` works like the button “Update”.
- See `docs/en/updates.md` for details. Versions before this one cannot update themselves: download this one once by hand.

## Alpha-2026-12-10.01: log with time and crash reports

- **Log:** every line in `duxnav.log` starts with date and time (with microseconds), also in the log of the elevated helper (`duxnav-helper.log`).
- **Crash reports:** if DuxNav crashes, the report (for example a panic with its stack) lands in `duxnav.log` too; a build without console lost it before.

## Alpha-2026-12-09.01: first public version

The first public state of DuxNav. It includes:

- **Layout:** two listers side by side or one above the other, each with tabs; the second lister can be hidden. Tabs can be duplicated, reordered, locked, dragged to the other lister and saved and loaded as tab groups. The session is restored on start.
- **Lister:** streamed listing, virtualized views (Details, List, Medium icons, Large icons), sorting by up to three columns with natural number order, selectable and movable columns, rubber band and pattern selection, quick filter, hidden and system files on demand, live updates, folder sizes on demand, “This PC” and UNC shares, relative dates.
- **Navigation:** folder tree with favorites (with custom icons), user folders, This PC, network and recycle bin; breadcrumb path bar with folder menus; path editor with completion; history.
- **File operations:** copy, move, delete and recycle as parallel background jobs with a job window, queue per target drive, conflict questions, retry of failed entries, undo of the last 20 jobs, and “Retry as admin”. Own copy engine with long paths. Clipboard and drag & drop with Explorer and other programs in both directions; Windows shell context menu.
- **Commands:** command line with completion and placeholders; freely assignable keys and mouse clicks; custom toolbars and context menu entries; panel “Settings” with search.
- **Batch rename** with patterns, steps and presets.
- **Filter and search:** filter panel and named filters; recursive search by name, criteria and file contents, results in a tab of their own.
- **View presets**, **themes** (system, dark, light and your own colors and icons), adjustable font size.
- **Portable mode** and a single instance per configuration folder.

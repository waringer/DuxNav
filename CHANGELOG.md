English | [Deutsch](docs/de/changelog.md)

# Changelog

What changes for users, newest first. Versions are named `Alpha-<date>.<number>`, for example `Alpha-2026-12-09.01` for the first version of that day.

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

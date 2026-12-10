English | [Deutsch](docs/de/changelog.md)

# Changelog

What changes for users, newest first. Versions are named `Alpha-<date>.<number>`, for example `Alpha-2026-12-09.01` for the first version of that day.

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

English | [Deutsch](../../de/dev/architecture.md)

# Architecture

An overview for people who work on the code: how the packages fit together, which goroutine owns what, and where the rules in [CONTRIBUTING](../../../CONTRIBUTING.md) come from. How to build and test is in [Building and testing](building.md).

## Goals that shape the code

- **The interface never waits for the disk.** A slow network drive, a hanging shell extension or a folder with a million entries must not freeze the window.
- **User actions are commands.** Keys, mouse clicks, buttons, menus and the command line all run the same commands. What exists as a command does not go around it, with a few deliberate [exceptions](#commands).
- **No native controls.** DuxNav draws its whole interface itself with [Gio](https://gioui.org), immediate mode. Lists are virtualized: only visible rows are drawn.
- **Platform code stays at the edge.** DuxNav builds on Linux, the user interface included, even though only Windows is supported today; Windows-only code sits behind build tags.

## Packages

```
cmd/duxnav/          program start; also runs as the elevated helper process
cmd/genicon/         draws the application icon (ICO, PNG, Windows resource with icon and version information)
cmd/genpo/           finds the texts of the interface in the code and keeps the translations up to date
internal/ui/         main window, listers, tree, menus, panels, job windows, commands
internal/ui/widget/  own widgets
internal/ui/theme/   colors, fonts, theme files
internal/ui/uiicons/ SVG interface icons (Tabler)
internal/app/        application state: lister, workspace, tree, favorites, settings, search
internal/command/    command lines: parser, registry, placeholders (no UI)
internal/job/        job queue for file operations, undo
internal/rename/     rename engine: patterns, steps, conflicts, order (no disk access)
internal/config/     configuration files: JSONC, versions, migration, schemas
internal/backup/     backup of the configuration to a ZIP file and back (no UI)
internal/vfs/        file system abstraction; vfs/local, vfs/recyclebin
internal/icons/      file icons from the system, in the background, cached
internal/elevate/    protocol for file system calls in the elevated helper
internal/platform/   platform code (drives, known folders, links, rights), Windows and stub
  platform/instance    one instance per configuration folder, passing on paths
  platform/elevation   starting and securing the helper process (UAC, named pipe)
  platform/shell       shell context menu, Recycle Bin
  platform/shellreg    registry entries that open folders, drives and Win+E in DuxNav
  platform/autostart   start with Windows (Run key)
  platform/dnd         drag & drop (OLE)
  platform/clip        clipboard
  platform/hdrop       file lists of clipboard and drag & drop (CF_HDROP), read with checks
  platform/com         COM helpers
  platform/win         window hook
  platform/winpath     the one way to the user's entries in the file system, with exact paths
internal/samefile/   whether replacing one entry with another would lose the file (job queue and helper)
internal/stage/      holding area for dropped files that their source deletes at once
internal/fontlist/   installed font families
internal/i18n/       texts of the interface in the chosen language, translatable errors, own language files; lang/de.po
internal/i18n/po/    reads PO files, plural rules
internal/diag/       dlog (log with levels), pprofsrv (pprof server), dump (goroutine dump)
internal/version/    version from Go's build information, platform, repository, license
internal/update/     update check on GitHub, download, checksum, stage and swap of the EXE (no UI)
assets/              application icon
gio/                 Gio fork (submodule), see Patches to Gio
```

The fork's patches are described in [Patches to Gio](gio-patches.md).

Dependencies point down: `ui` uses `app`, `command`, `job` and the rest; `app`, `job`, `rename`, `command`, `config` and `vfs` know nothing about Gio and are tested without a window.

## Goroutines and state

**The state belongs to the UI goroutine.** The types in `internal/app` (lister, tabs, tree) may only be used from the goroutine that draws the frames. Background work never writes into them directly.

**The UI goroutine never touches the file system.** No `os.Stat`, no reading or writing, not even for a single small file. File system work runs in its own goroutine, and the result comes back in one of two ways:
- `Window.post(f)` queues `f` to run on the UI goroutine before the next frame and asks for a redraw. It may be called from any goroutine.
- Background work in `app` (listing, sorting, filtering, watching) puts its results into a mutex-protected inbox, which `Update` empties once per frame.

Commands that need the disk, for example to check a target folder, use `cmdCtx.later`: the check runs in a goroutine; if it succeeds, the action runs on the UI goroutine. The command line stays open until then. A check without an answer after 30 seconds fails the command, and a late answer is dropped; `cmdCtx.laterWait` has no limit, for what Windows itself opens.

Some more rules follow from this:
- **Listing** runs in one goroutine per load, can be cancelled, and streams entries in batches. The list shows them while the folder is still being read.
- **Icons** are loaded by worker pools in `internal/icons`, visible rows first. Overlay icons have their own workers, because they ask other programs' shell extensions, which can hang; a call that hangs is replaced by another worker.
- **Drives** are queried in parallel; a drive that does not answer within a second shows as “Not responding” until its answer arrives.
- **Slots per drive:** a call to a network drive that does not answer cannot be cancelled. The viewer, folder sizes, thumbnails and the tree's checks for subfolders therefore limit their parallel reads per drive or share (`winpath.VolumeKey`), not overall, so a hanging drive holds up only itself. In the tree each node has at most one listing; further reloads are remembered and done once it ends.
- **Cancellation everywhere:** closing a tab, changing the folder or cancelling a job ends the goroutines that belong to it.
- **Timers** redraw through `time.AfterFunc` and an invalidate, not through Gio's `InvalidateCmd{At}`, which replays events.

### Windows-specific traps

- The Gio window does not pump messages while it draws a frame. UI code must never send a synchronous message to its own window or operate another window synchronously; that deadlocks.
- The OLE drop target runs on a thread of its own. Everything it does to the interface goes through `post`.
- Win32 rewrites ordinary paths: it drops a dot or space at the end of a name (`C:\a\foo.` means `C:\a\foo`, which may be another entry), takes `NUL` for a device and refuses long paths. Only the `\\?\` form is exact. Every access to entries of the user therefore goes through `internal/platform/winpath`: its functions replace those of `os` (`winpath.Stat`, `Open`, `ReadDir` …), `winpath.UTF16` passes a path to Win32, `winpath.Long` returns the exact form. Errors name the ordinary path. `TestGuard` [enforces this](building.md#the-guard-for-paths).
- `filepath.Abs` asks Windows too, and depends on the working folder of the process. `winpath.Resolve` turns a typed path or the target of a link into a full one instead: from the text alone and a given base folder. In the UI the base is `folderOf`, the folder of the lister or the one a search started in; `goPath` and `app.Location` also know names such as “This PC”.
- The shell knows no exact form. `winpath.ShellUTF16` passes a path to it and refuses one the shell would take for another entry (`winpath.ErrInexact`). Whatever opens or starts something goes through `platform.Open`, `Run`, `RunParams` or `Start`; `internal/platform/direct.go` decides there whether the shell does it, DuxNav starts the program directly, or it is refused.
- Go counts some network errors as `fs.ErrNotExist`. Before code takes an entry for missing, it also asks `platform.IsNetworkError`; otherwise a server that is away for a moment looks like a deleted file.

## File system abstraction

All listing goes through providers (`internal/vfs`):

```go
type Provider interface {
	List(ctx context.Context, dir string, out func([]Entry)) error
	Stat(dir, name string) (Entry, error)
}
```

Optional interfaces add more: `Opener` (read files), `Watcher` (report changes) and `SubdirProber` (does a folder have subfolders, for the tree's expanders). Writing does not go through providers but through the job queue.

- `vfs.Mux` routes each location to a provider: the local file system by default, plus routes such as the Recycle Bin. A provider that cannot do something answers `vfs.ErrUnsupported`.
- **Virtual locations** have paths starting with `::`, for example the Recycle Bin (`::{645FF040-…}`, the shell's parsing name) and search results (`::search\…`). They have no parent folder; commands that write are disabled there.
- **Search** is a provider, `app.SearchFS`: its location carries the whole search, and listing it searches. The lister loads, streams and cancels it like any folder. Hits are never stored, so refreshing searches again.
- `vfs/local` reads folders in batches; on Windows the entries already carry size, dates and attributes, so no separate `Stat` is needed. It watches with fsnotify (`ReadDirectoryChangesW` on Windows), debounces changes for 100 ms and merges them into the list instead of reloading.

## Jobs

All file operations are jobs in one queue (`internal/job`): copy, move, delete, recycle, restore from the Recycle Bin, new folders, new files, shortcuts, rename, batch rename and undo.

- The queue limits parallel I/O per volume. Copies to the same target volume wait in a lane behind each other; in the job window's queue a job can be started past its lane (`Queue.StartNow`).
- A job starts while its source is still being scanned.
- Conflicts and errors block only the entry concerned; the rest of the job goes on.
- Each finished job leaves undo steps (`job.UndoStep`). Undo is itself a job.
- The UI reads snapshots of the jobs and learns about changes through callbacks; `job` knows nothing about the UI.
- The buttons in a job window call the queue directly instead of running the command `Jobs`: commands run in the frame of the main window, and cancelling has to work while that one is busy. Buttons and command share their conditions, and the debug log shows a button as the command it corresponds to.
- “Retry as admin” runs the failed entries again and the whole rest of the job through `internal/elevate`: from then on the job's file system calls go over a named pipe to a helper process started with UAC. The pipe can only be opened by the user, and the helper must prove a random token. Each job registers its folders with the helper (a lease); the helper refuses calls outside them, as well as device and volume paths and `..`. The job notes at its start where its paths lead; the helper opens each entry, checks on the handle that it lies there, and works through that handle (the `Exact` functions in `internal/platform` and `vfs/local`).
- “Open as admin” uses the same helper with a lease for reading only (`Client.LeaseRead`): it can list, watch and read the folder of the tab, but change nothing.
- Batch renames come from the rename engine (`internal/rename`), which computes the new names and finds conflicts without touching the disk. The job renames all or nothing: chains and swaps work, and a failure or cancel restores the old names.

## Commands

`internal/command` parses command lines and knows nothing about the interface:

- A `Registry` holds `Spec`s, each with a name, arguments (`ArgSpec`: string, path, enum, int, flag) and a function to run. It is generic over the context a command runs in.
- `Run` parses a line, replaces placeholders, binds the arguments and runs the command. `Check` does the same without running, and asks the command's `Enabled`: a command that has nothing to do returns `ErrDisabled` (“not available here”). Menus grey out their entries through it; keys and the command line check the same way. `Enabled` must not block or touch the disk.
- `Validate` checks a line without a context, for example the commands in `keymap.json` and `toolbars.json`.

The commands themselves are registered in `internal/ui` (`commands_*.go`), because they need focus, editors and the frame. They run on the UI goroutine.

- **Text from placeholders** is marked, so that a file named `%TEMP%.txt` is not taken for a variable: code that expands variables in a path uses `Args.Marked`, all other code the plain `Args.String`.
- **Direct on purpose** are selecting and typing, dragging and dropping, a click on a column header, answers in dialogs, the entries of the Windows context menu, the buttons in the job window, the controls of the Settings panel, and the menu of a toolbar, which means the toolbar clicked and not a name.

## Configuration

`internal/config` reads and writes the files in the configuration folder (`%APPDATA%\DuxNav`, or `config` next to the EXE in portable mode).

- Files are read as JSONC (comments and trailing commas) and written as strict, indented JSON.
- Every file has a `"version"` field. Older versions are migrated step by step when they are read.
- Several files are checked against JSON schemas, which DuxNav writes into `schemas/` in the configuration folder; files it writes point to them with `"$schema"`.
- The UI watches the files and reloads them when they change on disk. A file that cannot be read keeps the last good state, and the pages that edit it are locked.
- To tell its own writes from changes made outside, DuxNav remembers the last states it saved (`app.OwnDocs`). Once it has read one of them back, older ones count as changes from outside again, so a restored file applies.
- A default toolbar with unchanged buttons is stored as a reference (`"default"`), not as a copy, so it gets the buttons of later versions.
- A restore of a [backup](../backup.md) replaces the files only after the window is closed, in `cmd/duxnav`, when nothing reads or writes them any more; then DuxNav starts anew. The new process gets the outcome in the variable `DUXNAV_RESTORED`. A new configuration file needs an entry in `configWatches` (with `check`) and in `backupParts`, and its saver in `configSaved`.
- Tests set the folder with `config.SetDir` and never touch the real configuration.

The user's side of this is in [Configuration](../configuration.md).

## Language

The text in the code is English and serves as the key of its translation (`internal/i18n`): `T` translates a text, `Tf` one with placeholders, `N` one with a plural, `C` one with a context for equal English words of different meaning. German is built in as `internal/i18n/lang/de.po`; the UI reads and watches users' own files in the folder `lang` of the configuration folder.

- **Errors** users can see are created with `i18n.Errorf` and shown with `i18n.ErrText(err)`. The log gets `err.Error()`, which is always English.
- **No logic on the text of errors:** they carry their details as fields and are checked with `errors.Is` and `errors.As`.
- **Not translated** are commands and their syntax errors, the log, and the technical reasons for configuration files.
- **Default toolbars** stay English in memory and in the file; they are translated when they are drawn.

How to add texts is in [Translations](building.md#translations).

## Diagnostics

- `diag/dlog` writes `duxnav.log` with levels and rotates it at 1 MB.
- `diag/pprofsrv` serves Go's pprof on 127.0.0.1 when the setting or the variable `DUXNAV_PPROF` asks for it.
- `diag/dump` writes a goroutine dump into the configuration folder.

How users use them is in [Troubleshooting](../troubleshooting.md).

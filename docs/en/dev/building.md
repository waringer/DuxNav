English | [Deutsch](../../de/dev/building.md)

# Building and testing

This page is for people who build DuxNav from source or work on its code. For using DuxNav see the [documentation](../index.md).

## Requirements

- Go 1.27.1 or newer (the version in `go.mod`).
- Git, for the submodule and for the version shown in the program.
- Windows 10 or 11. Windows is the only tested platform. DuxNav also builds on Linux, including the user interface (see [Building on Linux](#building-on-linux)); running it there is not supported yet, and macOS is not covered.

DuxNav uses a fork of [Gio](https://gioui.org) as a Git submodule in `gio/` (repository `github.com/waringer/gio`, branch `DuxNav-Fixes`). `go.mod` points to it with `replace gioui.org => ./gio`. Without the submodule the build fails. What the fork changes is described in [Patches to Gio](gio-patches.md).

## Getting the source

```powershell
git clone --recurse-submodules https://github.com/waringer/DuxNav.git
```

In an existing checkout, or after a pull that moved the submodule:

```powershell
git submodule update --init
```

## Running and building

Start from the source; a path opens as a new tab, without one the last session comes back:

```powershell
go run ./cmd/duxnav C:\Windows
```

Build the program:

```powershell
go build -ldflags "-H windowsgui" -o duxnav.exe ./cmd/duxnav
```

### Building on Linux

On Linux, Gio needs cgo and the development packages for Wayland, X11, xkbcommon, EGL and Vulkan; the [Gio documentation](https://gioui.org/doc/install/linux) lists them per distribution. Then build on Linux itself:

```bash
go build -o duxnav ./cmd/duxnav
```

The binary starts, but much is not implemented on Linux yet: among others the Recycle Bin, the clipboard, the shell context menu, “Retry as admin” and drag & drop with other programs. Cross-compiling with `GOOS=linux` from Windows does not work for `cmd/duxnav` and `internal/ui`, because cgo is off there (see [Checks before a pull request](#checks-before-a-pull-request)).

Without `-H windowsgui` Windows opens an extra, empty console window next to DuxNav. That can be useful while debugging, because panics then show up there at once; they land in `duxnav.log` either way.

For Windows on ARM, build with `GOARCH=arm64`; this works on an x64 machine as well:

```powershell
$env:GOARCH = 'arm64'
```

```powershell
go build -ldflags "-H windowsgui" -o duxnav-arm64.exe ./cmd/duxnav
```

```powershell
Remove-Item Env:GOARCH
```

Only one DuxNav runs per configuration folder. If one is already running, a second start hands its path to the open window and exits. To try a build next to your everyday DuxNav, use portable mode: put an empty file `duxnav.portable` next to the built EXE, and the build keeps its configuration in a folder `config` next to it (see [Getting started](../getting-started.md#portable-mode)).

### The version

The version in the dialog “About DuxNav” (F1) comes from the build information that `go build` takes from Git:
- `dev` with the commit and its time;
- with uncommitted changes, `modified` in addition;
- a build from a folder without Git shows only `dev`.

Go takes a tag into the build information only if it is a semantic version (`v1.2.3`); tags like `Alpha-2026-12-09.01` are not. The [release build](#releases) therefore sets the version explicitly, and so can you:

```powershell
go build -ldflags "-H windowsgui -X github.com/waringer/DuxNav/internal/version.Override=Alpha-2026-12-09.01" -o duxnav.exe ./cmd/duxnav
```

Only a build with such a version checks GitHub for [updates](../updates.md) and installs them; a `dev` build never does. A build with an older version is a way to try an update by hand: put it into an empty folder with `duxnav.portable`, so neither its configuration nor the downloaded update touches your everyday DuxNav.

### The application icon

`cmd/genicon` draws the application icon and writes `assets/icon/duxnav.ico`, the PNG files next to it and the Windows resources `cmd/duxnav/duxnav_windows_amd64.syso` and `duxnav_windows_arm64.syso`, which the Go linker embeds (each in the build for its architecture). The generated files are in the repository; run it only after changing the icon or the version information in `cmd/genicon`:

```powershell
go run ./cmd/genicon
```

The drawing follows `assets/icon/duxnav.svg`.

The resources also hold the version information that Explorer shows under Properties → Details. In the repository it has no version (`dev`, file version `0.0.0.0`); the test `TestSysoCurrent` fails if the resources in the repository are not the current ones. The [release build](#releases) writes the version of its tag before `go build`. For a build of your own with a version, do the same together with `version.Override`, and reset the resources afterwards:

```powershell
go run ./cmd/genicon -sysoonly -version Alpha-2026-12-09.01
```

```powershell
go run ./cmd/genicon -sysoonly
```

`-sysoonly` writes only the resources, not the ICO and PNG files. The file version is made from the tag (`Alpha-2026-12-09.01` → `2026.12.9.1`); Alpha and Beta are marked as pre-release.

## Translations

`cmd/genpo` finds the texts of the interface in the code and keeps `internal/i18n/lang/de.po` up to date. After adding or changing a text, take it over:

```powershell
go run ./cmd/genpo -update
```

Then translate the new entries in `de.po` and check:

```powershell
go run ./cmd/genpo -check
```

`-check` reports texts that do not go through `internal/i18n`, placeholders that do not fit and missing translations; the test `TestRepo` in `cmd/genpo` does the same. A text that is meant to stay fixed gets a comment `//i18n:skip <reason>` in its line or above the statement. `-why "<text>"` prints how a fixed text comes to be shown, `-report` lists all fixed texts.

## Tests

```powershell
go vet ./cmd/... ./internal/...
```

```powershell
go test ./cmd/... ./internal/...
```

The tests do not touch your configuration, the clipboard or the Recycle Bin: they use temporary folders and fakes. If your temp folder is given with short names (`C:\Users\ABCDEF~1\…`) or lies below a hidden folder (by default `AppData`), the tests use its long form or a folder `DuxNavTest-…` in `%PUBLIC%` instead, which they remove afterwards. A few tests that need the real system run only on request, through environment variables:

| Variable | Test |
|---|---|
| `DUXNAV_TEST_RECYCLE=1` | Moves test files to the real Recycle Bin and back |
| `DUXNAV_TEST_CLIPBOARD=1` | Uses the real clipboard and overwrites its content |
| `DUXNAV_TEST_VOLUME=<path>` | Logs which volume a path belongs to, for example a network drive |
| `DUXNAV_TEST_WATCH=<folder>` | Watches the folder for two seconds, read only; meant for network drives |
| `DUXNAV_TEST_SERVER=<server>` | Server for the UNC test (default `localhost`); it needs at least one visible share |
| `DUXNAV_TEST_NOBIN=<folder>` | Checks in a folder without a recycle bin, for example `\\wsl.localhost\Ubuntu\tmp`, that nothing is deleted permanently unasked |

Tests never assign package variables that background goroutines read, such as `statPath` or `readLink`: a goroutine can outlive its test, and the race detector reports it. Swap the function behind them instead (`testHook.use` in `internal/ui/hooks_test.go`, `useReadLink` in `internal/app/main_test.go`).

The tests of `internal/app`, `internal/job` and `internal/ui` rename and remove files with `Rename`, `Remove` and `RemoveAll` from `internal/testtemp`, not with those of `os`: something in the background may have a folder open for a moment, and Windows then refuses. The helpers try again for up to 5 seconds. `TestGuard` in `internal/testtemp/guard_test.go` enforces this, except in `Cleanup`. Tests also wait for an event, such as a watch that has started, never for a fixed time.

In PowerShell, set a variable for the session and run the tests:

```powershell
$env:DUXNAV_TEST_CLIPBOARD = '1'; go test ./internal/platform/clip
```

### The guard for paths

`TestGuard` in `internal/platform/winpath/guard_test.go` searches the source of `internal` and `cmd` and fails where code calls functions such as `os.Stat`, `filepath.Abs` or `windows.UTF16PtrFromString` directly. Use the counterparts in `winpath` instead (see [Architecture](architecture.md#windows-specific-traps)). A direct call is right only if its path is passed as `winpath.Long(…)`; for `os.Rename` and `os.Link` that means both paths, for `os.Symlink` the second one, as the first is the text of the target. Exceptions, for example for DuxNav's own files, are in the list `allowed` there, each with its reason; the test also reports exceptions nobody needs any more. It does not check tests and files for other systems (`*_other.go`).

### Interface tests

The interface tests send mouse and keyboard events through Gio's input router (`input.Router`) and look at the result; they need no window. In Gio, events only reach handlers that were registered in an earlier frame, and pointer handlers need an enclosing area; a test therefore usually draws one frame before it sends events.

### Screenshots without a window

For a visual check, the main window can be rendered headless into a PNG:

```powershell
$env:DUXNAV_SHOT = 'out.png'; $env:DUXNAV_SHOT_DIR = 'C:\Windows'; go test -run TestScreenshot ./internal/ui
```

More variables add to the picture:

| Variable | Shows |
|---|---|
| `DUXNAV_SHOT_TABS=1` | more tabs, one of them locked |
| `DUXNAV_SHOT_MENU=1` | the context menu of two entries; `single`: of one entry |
| `DUXNAV_SHOT_FILTER=<text>` | the quick filter with this text |
| `DUXNAV_SHOT_EDIT=1` | the path editor |
| `DUXNAV_SHOT_PICKER=1` | the icon panel of a favorite; `file` with the icons from `imageres.dll`, `path` with suggestions in the path field, `browse` with the mini browser, `menu` with the source menu |
| `DUXNAV_SHOT_CONFLICT=1` | the conflict question in the main window |

A job window, with a paused example job:

```powershell
$env:DUXNAV_SHOT_JOBS = 'jobs.png'; go test -run TestJobWindowScreenshot ./internal/ui
```

`DUXNAV_SHOT_JOBS_QUEUE=1` shows the Queue tab, `DUXNAV_SHOT_JOBS_RUNNING=1` a running job with its graph, `DUXNAV_SHOT_JOBS_ERRORS=1` the error list of a finished job and `DUXNAV_SHOT_JOBS_CONFLICT=1` a conflict question in the job window.

The page “Backup” and the dialog “Restore settings”, each in several PNG files whose names start with the value:

```powershell
$env:DUXNAV_BACKUP_SHOT = 'C:\Temp\backup-'; go test -run 'TestBackupListShot|TestRestoreShot' ./internal/ui
```

## Checks before a pull request

All of these must pass:

```powershell
gofmt -l ./cmd ./internal
```

```powershell
go vet ./cmd/... ./internal/...
```

```powershell
go test ./cmd/... ./internal/...
```

```powershell
$env:GOOS = 'linux'; go build ./...; Remove-Item Env:GOOS
```

```powershell
staticcheck ./cmd/... ./internal/...
```

- `gofmt -l` lists files that are not formatted; the list must be empty.
- The Linux build keeps the code portable. Platform code sits behind build tags (`_windows.go`, `_other.go`). Cross-compiled from Windows, `cmd/duxnav` and `internal/ui` are expected to fail, because Gio needs cgo on Linux; all other packages must build. Built on Linux itself, everything builds (see [Building on Linux](#building-on-linux)).
- [staticcheck](https://staticcheck.dev) is installed with `go install honnef.co/go/tools/cmd/staticcheck@2026.2.2`, the version the CI uses.

GitHub runs the same checks for every pull request and every push to `master` (`.github/workflows/ci.yml`). In addition it runs the tests of `job`, `app`, `update` and `config` with the race detector (`-race`, needs cgo) and [govulncheck](https://go.dev/doc/security/vuln/), and for Linux it builds every package except `cmd/duxnav`, `internal/ui` and `internal/ui/widget`. It also builds `duxnav.exe` for x64 and ARM64, and runs `go vet` and the tests once more on a Windows on ARM runner. A new push to a pull request cancels the run still going for it. The workflow can also be started by hand under Actions.

## Releases

A release is made from a tag `Alpha-<date>.<number>`, for example `Alpha-2026-12-09.01`:

1. Add a section to `CHANGELOG.md` and `docs/de/changelog.md` whose heading starts with the tag name (`## Alpha-2026-12-09.01: …`).
2. Push the commit to `master`.
3. Tag that commit and push the tag:

```powershell
git tag Alpha-2026-12-09.01
```

```powershell
git push origin Alpha-2026-12-09.01
```

The workflow `.github/workflows/release.yml` then checks that the commit is on `master` and that `CHANGELOG.md` has the section, runs all the checks of `ci.yml` (x64 and Windows on ARM). It builds `duxnav.exe` for x64 and ARM64 with the version from the tag, also in the version information of the exe, and publishes a pre-release with `duxnav-<tag>-windows-amd64.zip` and `duxnav-<tag>-windows-arm64.zip` (program, licenses, README, changelog each) and `SHA256SUMS.txt`. Before publishing, it creates a signed [attestation](../updates.md#checking-the-origin) for these three files and adds it to the release as `attestation.sigstore.json`. The release text is the section from `CHANGELOG.md`, followed by a note that the ARM64 build has not been tried by hand. If a step fails, no release is made; after fixing it, delete the tag (locally and on GitHub) and set it again.

The [update](../updates.md) in DuxNav relies on these names: the ZIP `duxnav-<tag>-windows-<arch>.zip` with `duxnav.exe` at its top level, and `SHA256SUMS.txt` with a line for each ZIP. Changing them in `release.yml` breaks updating from every version already installed. Versions after `Alpha-2026-12-18.01` also check `attestation.sigstore.json` and expect it to come from `.github/workflows/release.yml` in this repository; if the asset, the workflow file or the repository is renamed, they cannot verify the update and ask before installing it. Versions after `Alpha-2026-12-21.01` also expect the attestation to be for the tag of the release and the name of the ZIP; a release built from a branch counts as not verified.

More on how changes are made is in [CONTRIBUTING](../../../CONTRIBUTING.md).

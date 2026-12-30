English | [Deutsch](README.de.md)

# <img src="assets/icon/duxnav.svg" width="40" height="40" alt=""> DuxNav

[![Release](https://img.shields.io/github/v/release/waringer/DuxNav?include_prereleases&sort=date)](https://github.com/waringer/DuxNav/releases)
[![CI](https://github.com/waringer/DuxNav/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/waringer/DuxNav/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/waringer/DuxNav)](LICENSE)

An open-source file manager for Windows, built as a replacement for Explorer and inspired by Directory Opus. DuxNav is written in Go, does its work in parallel in the background, and draws its whole interface itself (no native Windows controls). Linux and macOS will follow later.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/images/main-light.png">
  <img alt="DuxNav with folder tree and two listers side by side" src="docs/images/main-dark.png">
</picture>

> **Status:** alpha. DuxNav is usable day to day and is released in this repository as alpha versions (`Alpha-<date>.<number>`, see the [changelog](CHANGELOG.md)); download `duxnav.exe` from the [releases](https://github.com/waringer/DuxNav/releases) (`windows-amd64` for usual PCs, `windows-arm64` for Windows on ARM) or build it from source (see [Building](#building)). Configuration formats may still change; older files are upgraded automatically.

## Features

- **Two listers** side by side or one above the other, each with tabs. Tabs can be locked, dragged to the other lister and saved as tab groups.
- **Fast file lists:** entries appear while a folder is still being read; hundreds of thousands of entries scroll smoothly. Details, Power, List and four icon views up to Huge icons, with **thumbnails** of images (cached on disk); sorting by up to three columns; **groups** that can be collapsed, for example by type or date; live updates, also on network drives.
- **Viewer** next to the lists for images, text (with encoding detection) and hex, also for very large files.
- **Folder tree** with favorites (which follow folders renamed or moved in DuxNav), user folders, This PC and network, following the active lister. Breadcrumb path bar with folder menus and a path editor with completion.
- **File operations as background jobs:** copy, move, delete and recycle run in parallel, with a job window per long job (progress, throughput graph, pause, skip, queue), conflict questions, retry, **undo** of the last 20 jobs and **Retry as admin** on “Access denied”.
- **Protected folders:** open a folder without access as administrator in its tab, without changing its access rights, or give your account the right to read it.
- **Drag & drop and clipboard** with Explorer and other programs in both directions, plus the real Windows shell context menu.
- **Links:** hard links are marked and counted; create shortcuts, hard links, symbolic links and junctions, and keep hard links when copying.
- **Commands for everything:** a command line with completion of commands, values and names, freely assignable keys and mouse clicks, custom toolbars and context menu entries whose buttons and entries show their state.
- **Batch rename** with patterns and presets, **filters**, **recursive search** including file contents, **view presets**, **themes**.
- **In place of Explorer, if you like:** folders and drives opened by Windows or other programs, and Win+E, open in DuxNav; it can start with Windows.
- **Portable mode:** all settings next to the program.
- **English and German**, matching the language of Windows, plus your own translations as PO files.
- **Backup:** all settings in one ZIP file, restored as a whole or in parts.
- **Updates:** checks GitHub for new versions (if you agree) and installs them on request or at the next start.

## Getting started

- [Getting started](docs/en/getting-started.md): first start, sessions, portable mode
- [The interface](docs/en/interface.md): listers, tabs, views, thumbnails, folder tree, path bar
- [Viewer](docs/en/viewer.md): images, text and hex next to the lists
- [File operations](docs/en/file-operations.md): jobs, undo, Recycle Bin, drag & drop
- [Administrator rights](docs/en/admin.md): single steps as administrator, where `duxnav.exe` should be
- [Links](docs/en/links.md): hard links, symbolic links and junctions
- [Keys and mouse](docs/en/keyboard.md)
- [Commands](docs/en/commands.md): command line and command reference
- [Custom keys and clicks](docs/en/keymap.md)
- [Settings](docs/en/settings.md)
- [Language](docs/en/language.md): language of the interface, your own translations
- [Themes and icons](docs/en/theme.md), [Toolbars](docs/en/toolbars.md), [Context menu](docs/en/contextmenu.md), [Favorites](docs/en/favorites.md)
- [Rename](docs/en/rename.md), [Filter](docs/en/filter.md), [Search](docs/en/search.md), [Grouping](docs/en/grouping.md), [View presets](docs/en/presets.md)
- [Replacing the Explorer](docs/en/explorer.md): folders, drives and Win+E in DuxNav
- [Updates](docs/en/updates.md): checking for new versions, installing them, privacy
- [Backup](docs/en/backup.md): backing up and restoring the settings
- [Troubleshooting](docs/en/troubleshooting.md): log, hangs, bug reports
- [Configuration](docs/en/configuration.md): configuration folder and files
- [All documentation](docs/en/index.md)

## Building

Requirements: Go 1.27.1 or newer, Git. Windows is the only tested platform.

DuxNav uses a fork of [Gio](https://gioui.org) as a Git submodule (`gio/`, wired up with `replace` in `go.mod`), so clone with submodules:

```powershell
git clone --recurse-submodules https://github.com/waringer/DuxNav.git
```

In an existing checkout:

```powershell
git submodule update --init
```

Build (`-H windowsgui` keeps Windows from opening an extra console window):

```powershell
go build -ldflags "-H windowsgui" -o duxnav.exe ./cmd/duxnav
```

Tests, checks and the structure of the code are described in [Building and testing](docs/en/dev/building.md) and [Architecture](docs/en/dev/architecture.md). If you want to contribute, see [CONTRIBUTING](CONTRIBUTING.md).

## Roadmap and changes

- [Roadmap](docs/en/roadmap.md): what comes next
- [Changelog](CHANGELOG.md)

## How DuxNav is made

DuxNav is developed with substantial help from Claude, an AI assistant by Anthropic. Large parts of the code and of this documentation were written by Claude, under the direction and with the review of the maintainer, who also tests every change by hand before it is accepted.

## License

BSD-3-Clause, see [LICENSE](LICENSE). Bundled third-party components (among them the UI icons from [Tabler Icons](https://tabler.io/icons), MIT) are listed with their license texts in [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).

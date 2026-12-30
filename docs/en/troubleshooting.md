English | [Deutsch](../de/troubleshooting.md)

# Troubleshooting

The page “Diagnostics” of the [Settings panel](settings.md#diagnostics-page) (`Settings PAGE=diagnostics`) collects the tools on this page.

## The log

DuxNav writes errors that have no dialog of their own to `duxnav.log` in the [configuration folder](configuration.md). Above 1 MB the log becomes `duxnav.log.1` and a new one starts, so together at most about 2 MB. Every line starts with date and time. Lines with `helper:` come from the elevated helper process (“Retry as admin”, “Open as admin”). If DuxNav crashes, the report of the crash (for example a panic with its stack) lands at the end of the log as well. The log is in English in every language of the interface.

The setting “Log level” decides what else goes in:

| Level | Content |
|---|---|
| Errors only | Only errors |
| **Normal** | Errors, notes, start and end, and after the first frame how long the start took in which step (`startup: …`) |
| Debug | Also the trace of drag & drop (`dnd: …`), every command line with its source (`command: … (key)`), also for most clicks in the path bar, in panels, in the menus of the Settings pages and in the dialog “About DuxNav”, and start and end of every job |

The level applies at once. Debug helps with problems that cannot be reproduced easily, for example drag & drop with other programs. “Open log” opens the file, “Show folder” opens the configuration folder in a new tab with the cursor on the log.

## When DuxNav hangs

**If the window still reacts** (for example a job or a folder that never finishes): “Write goroutine dump” on the Diagnostics page or the command `Diagnostics DUMP` writes a file `goroutines-YYYYMMDD-hhmmss.txt` into the configuration folder. It shows where each part of the program currently is; a dialog names the path.

**If the window no longer reacts:** turn on “Profiling server (pprof)” on the Diagnostics page beforehand. It starts a server on `127.0.0.1`, port 6060 by default (change it if the port is taken). When DuxNav hangs, open

```
http://127.0.0.1:6060/debug/pprof/goroutine?debug=2
```

in a browser. The server runs independently of the window and still answers. “Open in browser” and “Copy link” on the page help. The setting applies at once and at every start.

**If DuxNav already hangs at start**, set the environment variable `DUXNAV_PPROF` to a loopback address instead. It takes precedence over the setting, which is then greyed out:

```powershell
$env:DUXNAV_PPROF = "127.0.0.1:6060"; .\duxnav.exe
```

## Configuration files that cannot be read

If a configuration file is broken, a dialog says which one and why, and DuxNav does not overwrite it. See [Configuration](configuration.md#files-that-cannot-be-read).

## Reporting a bug

Helpful in a bug report: the version (dialog “About DuxNav”, ⓘ in the Settings panel; if DuxNav does not start, Properties → Details of `duxnav.exe`), the steps to reproduce, `duxnav.log` (ideally with log level Debug), and for a hang the goroutine dump or the pprof page.

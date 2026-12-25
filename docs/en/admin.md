English | [Deutsch](../de/admin.md)

# Administrator rights

DuxNav runs with your normal rights. Where they are not enough, it offers ways with administrator rights and asks through UAC. DuxNav itself keeps your normal rights.

## Start it normally

- **“Open as admin”** ([`Go ADMIN`](commands.md#navigation)) opens a [folder without access](interface.md#folders-without-access) and its subfolders until the tab leaves it. DuxNav only reads there.
- **“Retry as admin”** continues a [job](file-operations.md#retry-as-admin) after “Access denied”. The whole rest of this job then runs with administrator rights.
- **The helper process** does both. It works only on the folders of the tab or job, and refuses a step if a link would lead it somewhere else (exceptions under [Limits](#limits)). Afterwards it keeps running for 30 seconds ([adjustable](settings.md#jobs)); during that time UAC does not ask again.
- **“Open as administrator”** starts a program or document from a folder opened with “Open as admin”. DuxNav asks first and names the file and its path, and where needed also its real place and the parameters. For a document it names the program that opens it; which one that is depends on the file types of your account.
- **Shortcuts** in such a folder start without a question, with your normal rights. If a shortcut itself asks for administrator rights, a question shows its target and parameters first.
- **Invisible characters** in names and paths appear as codes in the questions before “Open as administrator” and “Grant access”, for example `[U+202E]`. This one reverses the writing direction and can make a program look like a text document. Harmless names can show codes too, for example with combined emojis or non-breaking spaces.

## Permanent access with “Grant access…”

“Grant access…” ([`Go GRANT`](commands.md#navigation)) changes the access rights of the folder instead of opening it once:

- Your account permanently gets the right “Read & execute”, and with it every program you start.
- It holds for everything that inherits its access rights from the folder. At the root, that can be a whole drive or a whole network share; the question warns of this.
- `Undo` takes the right back while DuxNav is running and the job is among the last 20. After that, only the page “Security” of the Windows properties does.

For folders of Windows, “Open as admin” is the better choice, because it changes no access rights.

## A copy with “Open a copy”

With the setting [“Offer copies of files opened as admin”](settings.md#lister) (off by default), DuxNav also opens documents from a folder opened as admin as a copy in the temp folder:

- All programs of your account can read the copy, even if the original is protected from them.
- The copy is read-only just to prevent accidental changes. Programs of your account can remove this protection.
- The copy is deleted when DuxNav exits. If a program still holds it open then, the next start deletes it.

Programs and shortcuts get no copy.

## Starting all of DuxNav as administrator

This is not recommended (“Run as administrator” in Explorer):

- Every step then runs with administrator rights, without a question and without the checks of the helper process. Another program of your account can redirect paths at the wrong moment.
- DuxNav still reads your [configuration](configuration.md), which every program of your account can change, for example the commands of the [toolbars](toolbars.md).
- Programs you open from it get administrator rights as well.
- It installs no [updates](updates.md#limits). The next normal start installs a version already downloaded. Exception: if UAC is switched off in Windows altogether, DuxNav installs as usual.

## Where `duxnav.exe` should be

Best in a folder only administrators can write to, such as `C:\Program Files\DuxNav`. Elsewhere, every program of your account can replace the file and wait for the next time you confirm UAC. `duxnav.exe` is not signed, so the UAC prompt would show no difference.

DuxNav cannot install updates there by itself:

1. Download the ZIP from the [releases](https://github.com/waringer/DuxNav/releases) (“What's new” leads to the new version).
2. Close DuxNav.
3. Copy the contents into the folder with administrator rights, for example in Explorer, which asks for them.

Leave the setting [“When a new version is found”](updates.md#installing-an-update) on “Ask before installing” then; otherwise DuxNav downloads new versions it cannot install.

## Limits

- **Programs of your account:** the helper process works only for DuxNav. But a program of your account can take control of DuxNav itself, and so also use a helper that is running.
- **Links that lead to other folders:** besides its own checks, the helper uses a protection built into Windows. Windows versions before Windows 10 22H2 do not have it, and it does not cover network shares. Without it, a program of your account could lead the helper to another folder while it reads; names, sizes and times there would become visible. If the protection is missing, `duxnav.log` says “no protection from foreign junctions”.
- **Mapped drives:** if a drive letter is mapped to another network share while the UAC prompt is open, the job may go on there.
- **Redirected program starts:** programs of your account can set what Windows starts for a file type. With [`Run … ADMIN`](commands.md#programs), DuxNav avoids this only for `.exe`, `.bat` and `.cmd` files with a full path, not for other file types such as `.com` or `.msi`, shortcuts, and bare names such as `regedit.exe`.
- **End of the helper process:** if it ends while a tab shows a folder opened as admin, the list stays as it was, and the status bar shows “not watched”. F5 then leads to the notice “Access denied”.

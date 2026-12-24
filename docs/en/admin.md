English | [Deutsch](../de/admin.md)

# Administrator rights

DuxNav runs with your normal rights. If a single step needs more, DuxNav asks through UAC, and only this step gets administrator rights.

## Start it normally

- **“Open as admin”** ([`Go ADMIN`](commands.md#navigation)) opens a [folder without access](interface.md#folders-without-access), and **“Retry as admin”** continues a [job](file-operations.md#retry-as-admin) after “Access denied”. A separate helper process does both. It works only on the folders it was allowed for, and refuses a step if a link would lead it somewhere else.
- **“Open as administrator”** starts a program or document from a folder opened this way. DuxNav asks first and names the file and its path, and where needed also its real place, the program and its parameters.
- **Invisible characters** in names and paths appear as codes in the questions before “Open as administrator” and “Grant access”, for example `[U+202E]`. This one reverses the writing direction and can make a program look like a text document. Harmless names can show codes too, for example with combined emojis or non-breaking spaces.

## Starting all of DuxNav as administrator

This is not recommended (“Run as administrator” in Explorer):

- Every step then runs with administrator rights, without a question and without the checks of the helper process. Another program of your account can redirect paths at the wrong moment.
- DuxNav still reads your [configuration](configuration.md), which every program of your account can change, for example the commands of the [toolbars](toolbars.md).
- Programs you open from it get administrator rights as well.
- It installs no [updates](updates.md#limits).

## Where `duxnav.exe` should be

Best in a folder only administrators can write to, such as `C:\Program Files\DuxNav`. Elsewhere, every program of your account can replace the file and wait for the next time you confirm UAC. `duxnav.exe` is not signed, so the UAC prompt would show no difference.

DuxNav cannot install updates there by itself:

1. Download the ZIP from the [releases](https://github.com/waringer/DuxNav/releases) (“What's new” leads to the new version).
2. Close DuxNav.
3. Copy the contents into the folder with administrator rights, for example in Explorer, which asks for them.

Leave the setting [“When a new version is found”](updates.md#installing-an-update) on “Ask before installing” then; otherwise DuxNav downloads new versions it cannot install.

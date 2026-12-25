English | [Deutsch](../de/updates.md)

# Updates

DuxNav can look on GitHub for a newer release and install it itself: when you click “Update”, or downloaded in the background and installed at the next start. The check is off until you agree to it, and you can switch it off any time.

Only release builds check and install (versions such as `Alpha-2026-12-12.01`; `Beta-…` and `Release-…` are recognized too). A build of your own (version `dev …`) never asks GitHub and never installs anything; the page “Updates” says so.

## Checking for new versions

- **First start:** a bar below the toolbars asks “Should DuxNav check GitHub for new versions once a day?” with “Yes”, “No” and ×. “Yes” and “No” are saved; × closes the bar until the next start without saving anything.
- **Setting:** checkbox “Check for new versions on GitHub” on the page [Updates](settings.md#updates) of the Settings panel, or `Settings update.check=on|off|toggle`. It takes effect at once; switching it off cancels a check that is running.
- **When:** 10 seconds after the start (or after switching it on), then every 24 hours while DuxNav runs. The check runs in the background; the window never waits for it. The result is also written to `duxnav.log`.
- **Errors** (no network, firewall, GitHub does not answer) show no dialog, since the check runs without being asked. The last error appears in red in the dialog “About DuxNav” and on the page “Updates”, and in `duxnav.log`.

## Channel

- **Pre-release or release** is decided only by the mark on GitHub, not by the tag. Every new build appears as a pre-release first; once tested it is switched to a release on GitHub and keeps its tag `Alpha-…`.
- **Setting** “Versions to look for” on the page “Updates” (`update.channel`, also `Settings update.channel=prerelease|release`):
  - **Pre-releases and releases:** the newest version, whether pre-release or not.
  - **Releases only:** full releases only.
  - Without a value it follows the running build: `Alpha-…` and `Beta-…` look for pre-releases, `Release-…` for releases only. Since builds are named `Alpha-…`, also those switched to a release, that means “Pre-releases and releases” for now.
- **Order:** the later date and the higher number of the day are newer, across `Alpha-`, `Beta-` and `Release-`; with the same date and number, `Release-` is newer.
- **Switching** checks again at once if the check is on. With “Releases only”, a pre-release already found disappears with its bar and dot, and one downloaded in the background is discarded. A download started with “Update” finishes.
- **No downgrade:** only versions newer than the running one are offered. After switching an Alpha to “Releases only”, the next update comes with a release newer than that Alpha.

## A new version is found

- **Bar:** “DuxNav Alpha-… is available (this is Alpha-…).” with “Update”, “What's new” and ×.
  - “What's new” opens the page of the release on GitHub.
  - × hides the bar for this version (saved as `update.dismissed`); a newer version shows it again.
- **Dot:** as long as a new version is waiting, a small dot in the accent color marks the toolbar buttons and menu items that lead to it (`About`, `Update …`, `Settings PAGE=updates`), in the default toolbar the gear and “About” in its menu, and the entry “Updates” in the page list of the Settings panel. The dot stays after × on the bar.
- **Dialog “About DuxNav”** (F1): below the version, the state of the check, for example “Up to date (checked 14:03)”, “Alpha-… is available (checked 14:03)”, “Checking for updates…” or “Checks for updates are off”, with the links “Update”, “What's new” and “Check now”. “Check now” checks at once, also when the check is switched off; the dialog stays open.
- **Page “Updates”** of the settings: the same state under “Status”, with the buttons “Check now”, “Update” and “What's new”.

## Installing an update

- **Setting** “When a new version is found” on the page “Updates” (`update.install`):
  - **Ask before installing** (default): nothing is downloaded until you click “Update”.
  - **Install at the next start:** DuxNav downloads a new version at once in the background and checks it; the next start installs it. Until then the bar says “DuxNav Alpha-… is ready and will be installed at the next start.” with “Restart now”. Switching back to “Ask” cancels the download and discards a version already downloaded.
- **“Update”** (bar, About, page “Updates”, or `Update INSTALL`) downloads the new version; the bar shows the progress with “Cancel”, which also discards what is already downloaded. Then DuxNav closes, replaces `duxnav.exe` and starts again; tabs and folders are restored. If jobs are still running, DuxNav asks first, as on closing. If the download fails, a dialog says why and DuxNav keeps running. If the [origin](#checking-the-origin) cannot be verified, DuxNav asks before it downloads the ZIP.
- **After the update** a bar says once “DuxNav Alpha-… was installed (was Alpha-…).” with “What's new”.
- **What is downloaded:** the ZIP of the release for this system (`duxnav-<version>-windows-amd64.zip` or `-arm64.zip`), `SHA256SUMS.txt` and the attestation (`attestation.sigstore.json`), which is checked before the ZIP is downloaded. The ZIP must match its checksum, otherwise it is discarded. DuxNav takes `duxnav.exe` from it and replaces `LICENSE`, `THIRD_PARTY_LICENSES`, `README.md` and `CHANGELOG.md` only where they already lie next to the program.
- **Where:** until it is installed, the download waits in the folder `update` of the [configuration folder](configuration.md). Before installing, DuxNav checks the program against its checksum once more and discards a download that contains files it does not know. On installing, the old program becomes `duxnav.exe.old`, which the new version deletes as soon as the old one has ended; if that does not work within 30 seconds, the next start does it. If a second DuxNav still runs from an older `duxnav.exe.old`, that file is first renamed to `duxnav.exe.old2` (up to `.old9`) and deleted later in the same way. If the computer stops exactly between the two steps of the swap, only `duxnav.exe.old` is left; rename it back to `duxnav.exe`.
- **If installing fails** (for example without write access to the program's folder), the old program stays and a dialog at the start says why. A new attempt begins with the next check.

## Checking the origin

- **What it proves:** releases after `Alpha-2026-12-18.01` carry a signed attestation from GitHub (build provenance through [Sigstore](https://www.sigstore.dev/)). It proves that the workflow `.github/workflows/release.yml` of the repository `waringer/DuxNav` built the ZIP with exactly this name and checksum, for exactly this version.
- **What DuxNav checks** before it downloads the ZIP: the signature, the certificate up to the root of Sigstore, the repository, the workflow and the tag of the release named in it, the entry in Sigstore's public log, and that the attestation is about the name of the ZIP and its checksum in `SHA256SUMS.txt`. So an older genuine version cannot pass as a newer one. The downloaded ZIP must then have this checksum too.
- **No further server:** the keys of Sigstore are built into DuxNav; the attestation comes from the release on `github.com`, like the other files.
- **If the check fails** or the release has no attestation:
  - “Update” asks “DuxNav Alpha-… could not be verified: …” with “Install anyway” and “Cancel” (preselected). “Install anyway” installs the version without this check; the checksum must still match.
  - In the background (“Install at the next start”) DuxNav does not ask and installs nothing. The reason appears in red in the status (About, page “Updates”) and in `duxnav.log`; “Update” then asks.
- **By hand**, for a ZIP you downloaded yourself, with the [GitHub CLI](https://cli.github.com/): `gh attestation verify duxnav-<version>-windows-amd64.zip --repo waringer/DuxNav --source-ref refs/tags/<version>`.

## Privacy

- DuxNav asks `https://api.github.com/repos/waringer/DuxNav/releases`, without login and without cookies. An update also downloads the files of the release from `github.com`, which forwards to `objects.githubusercontent.com`.
- **GitHub's limit:** without login, GitHub answers 60 requests an hour per IP address, shared by all computers behind it (for example in a company network). Once they are used up, DuxNav reads the release feed `https://github.com/waringer/DuxNav/releases.atom` instead, which does not count towards the limit. Since the feed does not mark pre-releases, DuxNav also asks `https://github.com/waringer/DuxNav/releases/latest` which version is the newest release; that does not count either. Only if that fails too does the check report an error.
- GitHub sees the IP address of the computer and, in the `User-Agent` header, the version of DuxNav. Nothing else is sent, no paths and no settings.
- For a firewall, `duxnav.exe` needs access to `api.github.com`, `github.com` and `objects.githubusercontent.com`.

## Limits

- **Write access:** if `duxnav.exe` lies in a folder without write access (such as `C:\Program Files`), installing fails; download the new version from the [releases](https://github.com/waringer/DuxNav/releases) instead. DuxNav does not ask for administrator rights for this. How to update by hand there is described in [Administrator rights](admin.md#where-duxnavexe-should-be).
- **Started as administrator,** DuxNav installs no update; “Update”, “Restart now” and `Update INSTALL` only say why. A version already downloaded stays, and the next normal start installs it; until then the bar says “DuxNav Alpha-… is ready. Start DuxNav normally to install it.” The reason: every program of your account can change the downloaded version and could get a program of its own started with administrator rights that way. If UAC is switched off in Windows altogether, DuxNav installs as usual.
- **Origin, not a signature of the program:** the attestation proves that the ZIP comes from the release workflow, not that the code in it is harmless. `duxnav.exe` itself is not signed, and Windows (SmartScreen) does not know the attestation. The checksum alone protects only against damaged or incomplete downloads, since `SHA256SUMS.txt` comes from the same release.
- **Keys of Sigstore:** they are built in and not updated separately. If Sigstore changes its keys or its log, the check fails and “Update” asks until a version of DuxNav knows the new ones.
- **Proxy:** DuxNav takes a proxy only from the environment variables `HTTPS_PROXY` and `NO_PROXY`, not the proxy set in Windows.
- Releases exist only for Windows (x64 and ARM64).
- Only the 30 newest releases are seen; with “Releases only”, a release behind more than 29 newer pre-releases is not found. The release feed lists only the 10 newest; the newest release is found anyway.

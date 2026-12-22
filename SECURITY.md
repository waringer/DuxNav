# Security policy

## Supported versions

DuxNav is in its alpha phase. Only the latest release receives fixes; please check that a problem still occurs there before you report it.

## Reporting a vulnerability

Please do **not** open a public issue for a security problem. Report it privately through GitHub instead: on the [Security tab](https://github.com/waringer/DuxNav/security) of the repository, choose “Report a vulnerability”.

Helpful in a report: the version (dialog “About DuxNav”), the steps to reproduce, and what an attacker gains.

DuxNav is maintained by one person. You will get an answer as soon as possible, usually within a few days; a fix goes into the next release, and the advisory is published together with it.

## Scope

Of particular interest:

- **The update channel:** download, check and replacement of `duxnav.exe` (see [Updates](docs/en/updates.md)). This includes ways around the check of the attestation, which proves that the release workflow of this repository built the ZIP ([Checking the origin](docs/en/updates.md#checking-the-origin)). Known limits: if that check fails, the user can still choose “Install anyway”; versions up to `Alpha-2026-12-18.01` check only `SHA256SUMS.txt`, which comes from the same release and so does not protect against a tampered one; versions up to `Alpha-2026-12-21.01` do not check which release the attestation belongs to, so an older genuine version offered as a newer one passes; `duxnav.exe` itself is not signed.
- **File operations** that follow links, junctions or unusual paths to a place the user did not choose.
- **Configuration files** whose content leads to running unexpected programs.

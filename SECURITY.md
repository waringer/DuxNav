# Security policy

## Supported versions

DuxNav is in its alpha phase. Only the latest release receives fixes; please check that a problem still occurs there before you report it.

## Reporting a vulnerability

Please do **not** open a public issue for a security problem. Report it privately through GitHub instead: on the [Security tab](https://github.com/waringer/DuxNav/security) of the repository, choose “Report a vulnerability”.

Helpful in a report: the version (dialog “About DuxNav”), the steps to reproduce, and what an attacker gains.

DuxNav is maintained by one person. You will get an answer as soon as possible, usually within a few days; a fix goes into the next release, and the advisory is published together with it.

## Scope

Of particular interest:

- **The update channel:** download, check and replacement of `duxnav.exe` (see [Updates](docs/en/updates.md)). Known limit: `SHA256SUMS.txt` comes from the same release, so the checksum protects against damaged downloads, not against a tampered release.
- **File operations** that follow links, junctions or unusual paths to a place the user did not choose.
- **Configuration files** whose content leads to running unexpected programs.

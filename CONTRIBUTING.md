English | [Deutsch](docs/de/contributing.md)

# Contributing to DuxNav

Thank you for helping. DuxNav is in its alpha phase and is maintained by one person, so please keep changes small and talk about larger ones first.

## Reporting bugs

Open an issue on GitHub. [Reporting a bug](docs/en/troubleshooting.md#reporting-a-bug) lists what helps: the version from the dialog “About DuxNav” (F1), the steps, and the log or a goroutine dump if DuxNav hangs.

Security problems do not belong in a public issue: see the [security policy](SECURITY.md).

## Ideas and larger changes

Open an issue before you start on a new feature or a larger change. The [roadmap](docs/en/roadmap.md) shows what is planned; something listed there may already have a design that a pull request should follow.

## Pull requests

- By opening a pull request you agree that your contribution is licensed under the project's license, BSD-3-Clause (see [LICENSE](LICENSE)).
- One topic per pull request, as small as possible.
- [Building and testing](docs/en/dev/building.md) describes the build and the checks that must pass.
- New tests must fail without your fix. Check that once by undoing the fix.
- Tests must not touch the real clipboard, the Recycle Bin or the user's configuration: use temporary folders, `config.SetDir` and fakes.
- A change that users notice gets a line in the [changelog](CHANGELOG.md) (in a section “Unreleased” at the top; create it if it is missing) and the matching update of the user documentation.

## Code

[Architecture](docs/en/dev/architecture.md) explains the packages and the threading model. The most important rules:

- **The UI thread never touches the file system.** No `os.Stat`, no reading or writing of files, not even “just quickly”. That work runs in a goroutine, and the result comes back through `post` (in commands: `cmdCtx.later`).
- **Files and folders of the user only through `winpath`,** not through `os` or Win32 directly; a test [enforces this](docs/en/dev/building.md#the-guard-for-paths).
- **No native OS dialogs, no modal chains, no dead ends.** Panels take effect at once; messages appear where they belong.
- **Errors as dialogs, never in the status bar.** Input (rename, new folder) is checked before anything happens; an error shows as a hint at the input, which stays open.
- **A tab never changes its settings on its own.** Only the user, a command or a preset changes them.
- Code, comments and identifiers are in English.
- **Text of the interface** is in English in the code and goes through `internal/i18n` (`T`, `Tf`, `N`, `C`; errors users can see: `i18n.Errorf`). New text needs its German translation in `internal/i18n/lang/de.po`, see [Translations](docs/en/dev/building.md#translations).
- Go files use LF line endings and are formatted with `gofmt`.
- Platform code goes behind build tags; packages without user interface must build for Linux.
- Split files that grow past about 1000 lines by responsibility; keep state that belongs together in embedded structs.

## Documentation

The documentation is in English and German, in `docs/en/` and `docs/de/` with the same file names. Developer pages are in `docs/en/dev/` and `docs/de/dev/`.

- Change both languages in the same pull request. If you cannot write German, say so in the pull request, and the German text will be added.
- The first line of every page links to its counterpart in the other language. Apart from that line, each language links only within itself.
- Name text of the interface in quotes, as the interface shows it in the language of the page: “Settings” on English pages, „Einstellungen“ on German ones, word for word from `internal/i18n/lang/de.po`. The same goes for keys: Ctrl+Shift+P, Strg+Umschalt+P. Commands and the contents of files stay English.
- The user pages describe today's behavior only: no history, no “since version …”. Changes over time belong in the changelog.
- Links to sections of other pages name the file: `keymap.md#…`. When you move a section, keep its heading so the anchor stays.
- Markdown files use CRLF line endings.

English | [Deutsch](../de/rename.md)

# Renaming many entries

F2 renames a single entry in place. For many entries at once there are rename patterns, the “Rename” panel with a live preview, and rename presets. The commands `Rename` and `RenamePreset` are in [Commands](commands.md#files).

## Rename patterns

A pattern describes the whole new name of an entry. `Rename PATTERN="…"` applies it to the selection (without a selection to the entry at the cursor); the “Rename” panel has it as the step “Pattern”.

| Placeholder | Value |
|---|---|
| `{name}` | Name without extension |
| `{ext}` | Extension **with** the dot (`.txt`), otherwise empty; so `{name}{ext}` is the old name |
| `{counter}`, `{counter:DIGITS:START:STEP}` | Counter in list order, starting at START (default 1) and changing by STEP (default 1, not 0; negative counts down). DIGITS pads with zeros (1–20) |
| `{date}`, `{date:LAYOUT}` | Modification date; default `2006-01-02`. The layout uses Go's reference date: `2006` year, `01` month, `02` day, `15` hour, `04` minute, `05` second, for example `{date:20060102_1504}` |
| `{parent}` | Name of the folder the entry is in |
| `{size}` | Size in bytes, empty for folders |

Counter examples: `{counter:3}` → `001, 002`; `{counter::0}` → `0, 1`; `{counter:3:10:5}` → `010, 015, 020`; `{counter:2:10:-1}` → `10, 09, 08`.

- The extension starts at the last dot: `a.tar.gz` has `{name}` = `a.tar` and `{ext}` = `.gz`. Folders have no extension, nor do names whose only dot is at the start (`.gitignore`).
- Unlike the [command placeholders](commands.md#placeholders), `{ext}` contains the dot here, so a name without extension does not end in a dot.
- Placeholders are case-insensitive. `{{` gives a literal `{`.
- Errors name the column of the placeholder.

**Conflicts** block the whole rename:
- invalid: empty or only spaces, forbidden characters, a Windows device name;
- too long: more than 255 characters;
- duplicate: two entries would get the same name (on Windows also when they differ only in case);
- exists: another entry in the folder already has the name and is not renamed itself.

Chains and swaps within the selection (`a→b`, `b→a`) and changing only the case (`a.txt` → `A.txt`) are no conflict. Entries whose name stays the same are skipped.

**All or nothing:** the rename runs as one job. If an entry fails, a dialog offers “Retry”, possibly “Retry as admin”, and “Roll back”; rolling back or cancelling the job gives every renamed entry its old name back. Afterwards the new names are selected, and `Undo` (Ctrl+Z) takes back all renames at once.

**Subfolders:** with `RECURSIVE` (or “Include subfolders” in the panel), the files inside the selected folders and all their subfolders are renamed instead of the folders themselves.
- Only files are renamed; the folders keep their names.
- `{counter}` and the step “Number” start again in each folder; `{parent}` is the folder the file is in.
- Hidden and system files are included only if the lister shows them. Shortcuts and junctions are not followed.
- Conflicts are checked per folder: the same new name in two folders is fine.

## The Rename panel

**Shift+F2** (`Rename PANEL`) shows the “Rename” panel in place of the listers. It renames the selection, without a selection the entry at the cursor. `Rename PANEL PATTERN="…"` opens it with that pattern, `Rename PANEL PRESET=<name>` with the steps of a preset.

- **Steps:** the list at the top holds the steps, applied one after another; each gets the name the previous one produced. The panel opens with the steps of your last rename in this session, otherwise with the pattern `{name}{ext}`.
  - “Add ▾” (Ins) adds a step after the chosen one, “Remove” (Del) removes it, “Up” / “Down” (Alt+↑ / Alt+↓) move it, “Reset” leaves a single pattern step.
  - “Presets ▾” loads a [rename preset](#rename-presetsjson), saves the steps as one (“Save as preset…”), renames or deletes presets.
- **Settings of the chosen step** below the list; see the table.
- **Preview table** with Old name, New name and Status, updated as you type. Conflicts are red with their reason, unchanged rows grey. A line below the fields says “N of M will be renamed” or why renaming is blocked.
- **Spaces** at the start or end of a name, and before the extension, show as [small brackets](interface.md#spaces-in-names) in the table. The text fields of the steps mark only those at the start and end of the field.
- **“Include subfolders”** renames the files inside selected folders, as described above. While the subfolders are read, “Rename” is blocked.
- **“Rename”** (or Enter in a field) starts the rename and closes the panel. If it is rolled back, the panel comes back with its steps and the reason.
- **Keys:** Tab / Shift+Tab move through the step list, buttons, fields, table and “Rename”; Space toggles a switch; Esc closes a menu, then the panel.

| Step | Settings |
|---|---|
| Pattern | A [rename pattern](#rename-patterns). After `{` a list suggests placeholders; ↑ ↓ without the list go through patterns used before |
| Find/Replace | “Find:” and “Replace:”, switches “Regex”, “Match case”, “First only”, and the range “Whole name” / “Name only” / “Extension only”. With “Regex”, Find is a regular expression (Go/RE2) and Replace may use groups: `$1`, `${1}`, `${name}`. `(\d+)-(\w+)` → `$2-$1` turns `12-ab.txt` into `ab-12.txt` |
| Number | “Start:”, “Step:”, “Digits:”, “Separator:” and the place: “Before name” (`001_a.txt`), “After name” (`a_001.txt`), “At position” (with “Position:” and “From end”) or “Replace name” (`001.txt`) |
| Case | “Name:” Keep, lower, UPPER, Words, Sentence; “Extension:” Keep, lower, UPPER. Words: `my_file-name (draft)` → `My_File-Name (Draft)` |
| Remove | Remove “Count:” characters after “Position:” characters, optionally “From end”: `abcdef`, count 2, position 1 → `adef` |
| Insert | Insert “Text:” after “Position:” characters, optionally “From end” |
| Trim | Remove spaces, plus the characters in “Also:”, at the “Start” and/or “End”: `_a_b_` with Also `_` → `a_b` |

Remove, Insert and Trim work on “Name only” by default and can also work on the whole name or the extension (without the dot).

## rename-presets.json

A rename preset is a named sequence of steps. `Rename PRESET=<name>` renames the selection with it directly, `Rename PANEL PRESET=<name>` and “Presets ▾” load it into the panel. Names are compared without regard to case; an unknown name shows a dialog.

The presets are stored in `rename-presets.json` in the [configuration folder](configuration.md). Each step has a `type` and the fields of its kind; missing fields have the panel's defaults:

```json
{
  "$schema": "./schemas/rename-presets.schema.json",
  "version": 1,
  "presets": [
    { "name": "Photos", "steps": [
        {"type": "case", "name": "lower", "ext": "lower"},
        {"type": "replace", "find": " ", "with": "_"},
        {"type": "number", "start": 1, "digits": 3, "separator": "_", "position": "before"} ] },
    { "name": "Tidy", "steps": [
        {"type": "trim", "chars": "_-"},
        {"type": "replace", "find": "\\s+", "with": " ", "regex": true, "scope": "name"} ] }
  ]
}
```

| `type` | Fields (default) |
|---|---|
| `pattern` | `pattern` (`{name}{ext}`) |
| `replace` | `find`, `with`, `regex`, `matchCase`, `first` (all `false`), `scope` (`whole`) |
| `number` | `start` (1), `step` (1), `digits` (0), `separator` (`_`), `position` (`before`, `after`, `at`, `replace`; default `before`), `at` (0), `fromEnd` (`false`) |
| `case` | `name` (`keep`, `lower`, `upper`, `words`, `sentence`; default `keep`), `ext` (`keep`, `lower`, `upper`; default `lower`) |
| `remove` | `count` (1), `at` (0), `fromEnd` (`false`), `scope` (`name`) |
| `insert` | `text` (empty), `at` (0), `fromEnd` (`false`), `scope` (`name`) |
| `trim` | `chars` (empty), `start`, `end` (both `true`), `scope` (`name`) |

- `scope` is `whole`, `name` or `ext`.
- A preset needs a unique `name` and at least one step.
- Changes to the file apply at once. DuxNav rewrites the whole file when you save, rename or delete a preset; comments are lost.
- **Errors:** the file is checked strictly. An unknown field, type or value, a number out of range, an invalid pattern or regular expression makes the whole file unusable, and a dialog names preset, step and reason, for example `preset "Photos", step 2: json: unknown field "fnd"`. At start there are then no presets; if the file breaks while DuxNav runs, the previous presets stay usable, but saving, renaming and deleting are locked until the file can be read again.

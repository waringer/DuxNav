[English](../en/rename.md) | Deutsch

# Mehrere Einträge umbenennen

F2 benennt einen einzelnen Eintrag an Ort und Stelle um. Für viele Einträge auf einmal gibt es Rename-Muster, das Panel „Rename“ mit Live-Vorschau und Rename-Presets. Die Befehle `Rename` und `RenamePreset` stehen unter [Befehle](commands.md#dateien).

## Rename-Muster

Ein Muster beschreibt den ganzen neuen Namen eines Eintrags. `Rename PATTERN="…"` wendet es auf die Auswahl an (ohne Auswahl auf den Eintrag am Cursor); im Panel „Rename“ ist es der Schritt „Pattern“.

| Platzhalter | Wert |
|---|---|
| `{name}` | Name ohne Endung |
| `{ext}` | Endung **mit** Punkt (`.txt`), sonst leer; `{name}{ext}` ist also der alte Name |
| `{counter}`, `{counter:STELLEN:START:SCHRITT}` | Zähler in der Reihenfolge der Liste, beginnt bei START (Vorgabe 1) und ändert sich um SCHRITT (Vorgabe 1, nicht 0; negativ zählt rückwärts). STELLEN füllt mit Nullen auf (1–20) |
| `{date}`, `{date:LAYOUT}` | Änderungsdatum; ohne Layout `2006-01-02`. Das Layout nutzt das Referenzdatum von Go: `2006` Jahr, `01` Monat, `02` Tag, `15` Stunde, `04` Minute, `05` Sekunde, z. B. `{date:20060102_1504}` |
| `{parent}` | Name des Ordners, in dem der Eintrag liegt |
| `{size}` | Größe in Bytes, bei Ordnern leer |

Beispiele für den Zähler: `{counter:3}` → `001, 002`; `{counter::0}` → `0, 1`; `{counter:3:10:5}` → `010, 015, 020`; `{counter:2:10:-1}` → `10, 09, 08`.

- Die Endung beginnt am letzten Punkt: `a.tar.gz` hat `{name}` = `a.tar` und `{ext}` = `.gz`. Ordner haben keine Endung, ebenso Namen, deren einziger Punkt vorne steht (`.gitignore`).
- Anders als bei den [Platzhaltern der Befehle](commands.md#platzhalter) enthält `{ext}` hier den Punkt, damit ein Name ohne Endung nicht auf einen Punkt endet.
- Groß- und Kleinschreibung der Platzhalter ist egal. `{{` ergibt ein wörtliches `{`.
- Fehler nennen die Spalte des Platzhalters.

**Konflikte** sperren das ganze Umbenennen:
- ungültig: leer oder nur Leerzeichen, verbotene Zeichen, ein Gerätename von Windows;
- zu lang: über 255 Zeichen;
- doppelt: Zwei Einträge bekämen denselben Namen (unter Windows auch, wenn sie sich nur in Groß/Klein unterscheiden);
- existiert: Ein anderer Eintrag des Ordners heißt schon so und wird nicht selbst umbenannt.

Kein Konflikt sind Ketten und Tausch innerhalb der Auswahl (`a→b`, `b→a`) und eine reine Änderung von Groß/Klein (`a.txt` → `A.txt`). Einträge, deren Name gleich bleibt, werden übersprungen.

**Alles oder nichts:** Das Umbenennen läuft als ein Job. Scheitert ein Eintrag, bietet ein Dialog „Retry“, ggf. „Retry as admin“, und „Roll back“; Zurückrollen oder Abbrechen des Jobs gibt allen umbenannten Einträgen ihren alten Namen zurück. Danach sind die neuen Namen ausgewählt, und `Undo` (Strg+Z) nimmt alle Umbenennungen auf einmal zurück.

**Unterordner:** Mit `RECURSIVE` (bzw. „Include subfolders“ im Panel) werden statt der ausgewählten Ordner die Dateien in ihnen und all ihren Unterordnern umbenannt.
- Nur Dateien werden umbenannt; die Ordner behalten ihre Namen.
- `{counter}` und der Schritt „Number“ beginnen in jedem Ordner neu; `{parent}` ist der Ordner, in dem die Datei liegt.
- Versteckte und Systemdateien kommen nur mit, wenn der Lister sie zeigt. Verknüpfungen und Junctions werden nicht verfolgt.
- Konflikte werden je Ordner geprüft: Derselbe neue Name in zwei Ordnern ist in Ordnung.

## Panel „Rename“

**Shift+F2** (`Rename PANEL`) zeigt das Panel „Rename“ an Stelle der Lister. Es benennt die Auswahl um, ohne Auswahl den Eintrag am Cursor. `Rename PANEL PATTERN="…"` öffnet es mit diesem Muster, `Rename PANEL PRESET=<Name>` mit den Schritten eines Presets.

- **Schritte:** Die Liste oben enthält die Schritte, die nacheinander wirken; jeder bekommt den Namen, den der vorige ergeben hat. Beim Öffnen stehen dort die Schritte des letzten Umbenennens dieser Sitzung, sonst das Muster `{name}{ext}`.
  - „Add ▾“ (Einfg) fügt einen Schritt hinter dem gewählten ein, „Remove“ (Entf) entfernt ihn, „Up“ / „Down“ (Alt+↑ / Alt+↓) verschieben ihn, „Reset“ lässt einen einzigen Muster-Schritt übrig.
  - „Presets ▾“ lädt ein [Rename-Preset](#rename-presetsjson), speichert die Schritte als eines („Save as preset…“), benennt Presets um oder löscht sie.
- **Einstellungen des gewählten Schritts** unter der Liste; siehe Tabelle.
- **Vorschau-Tabelle** mit Old name, New name und Status, die beim Tippen mitrechnet. Konflikte sind rot mit ihrem Grund, unveränderte Zeilen grau. Eine Zeile unter den Feldern sagt „N of M will be renamed“ oder warum das Umbenennen gesperrt ist.
- **Leerzeichen** am Anfang oder Ende eines Namens und vor der Endung erscheinen in der Tabelle als [kleine Klammern](interface.md#leerzeichen-in-namen). Die Textfelder der Schritte markieren nur die am Anfang und Ende des Felds.
- **„Include subfolders“** benennt die Dateien in ausgewählten Ordnern um, wie oben beschrieben. Solange die Unterordner gelesen werden, ist „Rename“ gesperrt.
- **„Rename“** (oder Enter in einem Feld) startet das Umbenennen und schließt das Panel. Wird es zurückgerollt, kommt das Panel mit seinen Schritten und dem Grund wieder.
- **Tasten:** Tab / Shift+Tab gehen durch Schrittliste, Buttons, Felder, Tabelle und „Rename“; Leertaste schaltet einen Schalter; Esc schließt erst ein Menü, dann das Panel.

| Schritt | Einstellungen |
|---|---|
| Pattern | Ein [Rename-Muster](#rename-muster). Nach `{` schlägt eine Liste Platzhalter vor; ↑ ↓ ohne Liste blättern durch früher benutzte Muster |
| Find/Replace | „Find:“ und „Replace:“, Schalter „Regex“, „Match case“, „First only“ und der Bereich „Whole name“ / „Name only“ / „Extension only“. Mit „Regex“ ist Find ein regulärer Ausdruck (Go/RE2), Replace darf Gruppen einsetzen: `$1`, `${1}`, `${name}`. `(\d+)-(\w+)` → `$2-$1` macht aus `12-ab.txt` `ab-12.txt` |
| Number | „Start:“, „Step:“, „Digits:“, „Separator:“ und die Lage: „Before name“ (`001_a.txt`), „After name“ (`a_001.txt`), „At position“ (mit „Position:“ und „From end“) oder „Replace name“ (`001.txt`) |
| Case | „Name:“ Keep, lower, UPPER, Words, Sentence; „Extension:“ Keep, lower, UPPER. Words: `my_file-name (draft)` → `My_File-Name (Draft)` |
| Remove | „Count:“ Zeichen nach „Position:“ Zeichen entfernen, wahlweise „From end“: `abcdef`, Count 2, Position 1 → `adef` |
| Insert | „Text:“ nach „Position:“ Zeichen einfügen, wahlweise „From end“ |
| Trim | Leerraum und die Zeichen aus „Also:“ am Anfang („Start“) und/oder Ende („End“) entfernen: `_a_b_` mit Also `_` → `a_b` |

Remove, Insert und Trim arbeiten standardmäßig auf „Name only“ und können auch auf dem ganzen Namen oder der Endung (ohne Punkt) arbeiten.

## rename-presets.json

Ein Rename-Preset ist eine benannte Folge von Schritten. `Rename PRESET=<Name>` benennt die Auswahl direkt damit um, `Rename PANEL PRESET=<Name>` und „Presets ▾“ laden es ins Panel. Namen werden ohne Rücksicht auf Groß- und Kleinschreibung verglichen; ein unbekannter Name meldet ein Dialog.

Die Presets stehen in `rename-presets.json` im [Konfigurationsordner](configuration.md). Jeder Schritt hat einen `type` und die Felder seiner Art; fehlende Felder haben die Vorbelegung des Panels:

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

| `type` | Felder (Vorbelegung) |
|---|---|
| `pattern` | `pattern` (`{name}{ext}`) |
| `replace` | `find`, `with`, `regex`, `matchCase`, `first` (alle `false`), `scope` (`whole`) |
| `number` | `start` (1), `step` (1), `digits` (0), `separator` (`_`), `position` (`before`, `after`, `at`, `replace`; Vorgabe `before`), `at` (0), `fromEnd` (`false`) |
| `case` | `name` (`keep`, `lower`, `upper`, `words`, `sentence`; Vorgabe `keep`), `ext` (`keep`, `lower`, `upper`; Vorgabe `lower`) |
| `remove` | `count` (1), `at` (0), `fromEnd` (`false`), `scope` (`name`) |
| `insert` | `text` (leer), `at` (0), `fromEnd` (`false`), `scope` (`name`) |
| `trim` | `chars` (leer), `start`, `end` (beide `true`), `scope` (`name`) |

- `scope` ist `whole`, `name` oder `ext`.
- Ein Preset braucht einen eindeutigen `name` und mindestens einen Schritt.
- Änderungen an der Datei wirken sofort. Beim Speichern, Umbenennen oder Löschen eines Presets schreibt DuxNav die ganze Datei neu; Kommentare gehen verloren.
- **Fehler:** Die Datei wird streng geprüft. Ein unbekanntes Feld, ein unbekannter Typ oder Wert, eine Zahl außerhalb der Grenzen, ein ungültiges Muster oder ein ungültiger regulärer Ausdruck machen die ganze Datei unbrauchbar, und ein Dialog nennt Preset, Schritt und Grund, z. B. `preset "Photos", step 2: json: unknown field "fnd"`. Beim Start gibt es dann keine Presets; geht die Datei im Betrieb kaputt, bleiben die bisherigen Presets nutzbar, Speichern, Umbenennen und Löschen sind aber gesperrt, bis die Datei wieder lesbar ist.

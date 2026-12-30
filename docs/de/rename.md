[English](../en/rename.md) | Deutsch

# Mehrere Einträge umbenennen

F2 benennt einen einzelnen Eintrag an Ort und Stelle um. Für viele Einträge auf einmal gibt es Umbenennen-Muster, das Panel „Umbenennen“ mit Live-Vorschau und Umbenennen-Presets. Die Befehle `Rename` und `RenamePreset` stehen unter [Befehle](commands.md#dateien).

## Umbenennen-Muster

Ein Muster beschreibt den ganzen neuen Namen eines Eintrags. `Rename PATTERN="…"` wendet es auf die Auswahl an (ohne Auswahl auf den Eintrag am Cursor); im Panel „Umbenennen“ ist es der Schritt „Muster“.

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

**Alles oder nichts:** Das Umbenennen läuft als ein Job. Scheitert ein Eintrag, bietet ein Dialog „Wiederholen“, ggf. „Als Admin wiederholen“, und „Zurücknehmen“; Zurückrollen oder Abbrechen des Jobs gibt allen umbenannten Einträgen ihren alten Namen zurück. Danach sind die neuen Namen ausgewählt, und `Undo` (Strg+Z) nimmt alle Umbenennungen auf einmal zurück.

**Unterordner:** Mit `RECURSIVE` (bzw. „Unterordner einbeziehen“ im Panel) werden statt der ausgewählten Ordner die Dateien in ihnen und all ihren Unterordnern umbenannt.
- Nur Dateien werden umbenannt; die Ordner behalten ihre Namen.
- `{counter}` und der Schritt „Nummerieren“ beginnen in jedem Ordner neu; `{parent}` ist der Ordner, in dem die Datei liegt.
- Versteckte und Systemdateien kommen nur mit, wenn der Lister sie zeigt. Verknüpfungen und Junctions werden nicht verfolgt.
- Konflikte werden je Ordner geprüft: Derselbe neue Name in zwei Ordnern ist in Ordnung.

## Panel „Umbenennen“

**Umschalt+F2** (`Rename PANEL`) zeigt das Panel „Umbenennen“ an Stelle der Lister. Es benennt die Auswahl um, ohne Auswahl den Eintrag am Cursor. `Rename PANEL PATTERN="…"` öffnet es mit diesem Muster, `Rename PANEL PRESET=<Name>` mit den Schritten eines Presets.

- **Schritte:** Die Liste oben enthält die Schritte, die nacheinander wirken; jeder bekommt den Namen, den der vorige ergeben hat. Beim Öffnen stehen dort die Schritte des letzten Umbenennens dieser Sitzung, sonst das Muster `{name}{ext}`.
  - „Hinzufügen ▾“ (Einfg) fügt einen Schritt hinter dem gewählten ein, „Entfernen“ (Entf) entfernt ihn, „Nach oben“ / „Nach unten“ (Alt+↑ / Alt+↓) verschieben ihn, „Zurücksetzen“ lässt einen einzigen Muster-Schritt übrig.
  - „Presets ▾“ lädt ein [Umbenennen-Preset](#rename-presetsjson), speichert die Schritte als eines („Als Preset speichern…“), benennt Presets um oder löscht sie.
- **Einstellungen des gewählten Schritts** unter der Liste; siehe Tabelle.
- **Vorschau-Tabelle** mit Alter Name, Neuer Name und Status, die beim Tippen mitrechnet. Konflikte sind rot mit ihrem Grund, unveränderte Zeilen grau. Eine Zeile unter den Feldern sagt „N von M werden umbenannt“ oder warum das Umbenennen gesperrt ist.
- **Leerzeichen** am Anfang oder Ende eines Namens und vor der Endung erscheinen in der Tabelle als [kleine Klammern](interface.md#leerzeichen-in-namen). Die Textfelder der Schritte markieren nur die am Anfang und Ende des Felds.
- **„Unterordner einbeziehen“** benennt die Dateien in ausgewählten Ordnern um, wie oben beschrieben. Solange die Unterordner gelesen werden, ist „Umbenennen“ gesperrt.
- **„Umbenennen“** (oder Eingabe in einem Feld) startet das Umbenennen und schließt das Panel. Wird es zurückgerollt, kommt das Panel mit seinen Schritten und dem Grund wieder.
- **Tasten:** Tab / Umschalt+Tab gehen durch Schrittliste, Buttons, Felder, Tabelle und „Umbenennen“; Leertaste schaltet einen Schalter; Esc schließt erst ein Menü, dann das Panel.

| Schritt | Einstellungen |
|---|---|
| Muster | Ein [Umbenennen-Muster](#umbenennen-muster). Nach `{` schlägt eine Liste Platzhalter vor; ↑ ↓ ohne Liste blättern durch früher benutzte Muster |
| Suchen/Ersetzen | „Suchen:“ und „Ersetzen durch:“, Schalter „Regex“, „Groß/klein beachten“, „Nur erster Treffer“ und der Bereich „Ganzer Name“ / „Nur Name“ / „Nur Endung“. Mit „Regex“ ist „Suchen“ ein regulärer Ausdruck (Go/RE2), „Ersetzen durch“ darf Gruppen einsetzen: `$1`, `${1}`, `${name}`. `(\d+)-(\w+)` → `$2-$1` macht aus `12-ab.txt` `ab-12.txt` |
| Nummerieren | „Start:“, „Schrittweite:“, „Stellen:“, „Trenner:“ und die Lage: „Vor dem Namen“ (`001_a.txt`), „Nach dem Namen“ (`a_001.txt`), „An Position“ (mit „Position:“ und „Von hinten“) oder „Statt des Namens“ (`001.txt`) |
| Groß/klein | „Name:“ „Beibehalten“, „klein“, „GROSS“, „Jedes Wort Groß“, „Nur erster Buchstabe groß“; „Endung:“ „Beibehalten“, „klein“, „GROSS“. „Jedes Wort Groß“: `my_file-name (draft)` → `My_File-Name (Draft)` |
| Zeichen entfernen | „Anzahl:“ Zeichen nach „Position:“ Zeichen entfernen, wahlweise „Von hinten“: `abcdef`, Anzahl 2, Position 1 → `adef` |
| Text einfügen | „Text:“ nach „Position:“ Zeichen einfügen, wahlweise „Von hinten“ |
| Leerraum entfernen | Leerraum und die Zeichen aus „Auch:“ „Am Anfang“ und/oder „Am Ende“ entfernen: `_a_b_` mit „Auch“ `_` → `a_b` |

„Zeichen entfernen“, „Text einfügen“ und „Leerraum entfernen“ arbeiten standardmäßig auf „Nur Name“ und können auch auf dem ganzen Namen oder der Endung (ohne Punkt) arbeiten.

## rename-presets.json

Ein Umbenennen-Preset ist eine benannte Folge von Schritten. `Rename PRESET=<Name>` benennt die Auswahl direkt damit um, `Rename PANEL PRESET=<Name>` und „Presets ▾“ laden es ins Panel. Namen werden ohne Rücksicht auf Groß- und Kleinschreibung verglichen; ein unbekannter Name meldet ein Dialog.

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

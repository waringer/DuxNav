[English](../en/search.md) | Deutsch

# Suche

Die Suche durchsucht einen Ordner und alle Ordner darunter und zeigt die Treffer in einem eigenen Tab. Mit den Treffern arbeitet man wie in einem Ordner: öffnen, kopieren, verschieben, löschen, umbenennen. Der Befehl `Search` steht unter [Befehle](commands.md#filter-und-suche); seine Kriterien sind die des [erweiterten Filters](filter.md).

## Suchen

- **Strg+F** öffnet das [Panel „Suche“](#panel-suche); die Befehlszeile nimmt `Search *.go`.
- **Wo:** standardmäßig im Ordner des aktiven Tabs. `FROM=` nennt einen anderen Ordner, auch relativ zum Ordner des Tabs; `\x` beginnt an der Wurzel des Laufwerks des Tabs. `%VAR%` und `~` werden aufgelöst; `C:x` ohne `\` ist ein Fehler (siehe [Relative Pfade](commands.md#relative-pfade)). Eine Suche aus einem Ergebnis-Tab beginnt wieder dort, wo die gezeigte Suche begann.
- **Kriterien:** ein Namensmuster, dazu `SIZE`, `MODIFIED`, `CREATED`, `ATTR`, `EXT` und `SHOW` wie bei `Filter`. Ohne Muster ist jeder Eintrag ein Treffer, der die übrigen Kriterien erfüllt (`Search SIZE=>10MB`). Ordner sind Treffer, wenn Name, Datum und Attribute passen; mit `SHOW=files`, `SIZE` oder `EXT` sind Ordner nie Treffer.
- **Versteckte und System-Einträge** werden nur durchsucht, wenn der Tab sie zeigt.
- **Verknüpfungen und Junctions** auf Ordner werden nicht verfolgt: Sie können Treffer sein, ihr Inhalt wird aber nicht durchsucht.
- Auf SSDs werden mehrere Ordner gleichzeitig durchsucht.

### Inhaltssuche

`CONTAINS=<Text>` (im Panel: „Enthält“) findet Dateien, deren Inhalt den Text enthält, zusätzlich zu den übrigen Kriterien: `Search *.go CONTAINS=registerSearch`.

- Der Vergleich ignoriert Groß- und Kleinschreibung und Akzente („größe“ findet „GRÖSE“), außer mit `CASE` („Groß/klein beachten“). Der Text darf über Zeilenenden gehen.
- Nur Dateien sind Treffer. Gelesen werden nur Dateien, die die übrigen Kriterien schon erfüllen; `NAME` oder `EXT` machen eine Inhaltssuche also schneller.
- **Kodierung:** Eine BOM entscheidet zwischen UTF-8, UTF-16LE und UTF-16BE; ohne BOM gilt UTF-8, wenn der Anfang der Datei gültiges UTF-8 ist, sonst Windows-1252.
- **Nicht gelesen** und damit nie Treffer: Dateien über der Einstellung „Inhaltssuche: größte Datei“ (Standard 64 MB, siehe [Einstellungen](settings.md#tabs)), Binärdateien (ein NUL-Byte in den ersten 8 KB), Cloud-Platzhalter, deren Inhalt nicht auf der Platte liegt (die Suche lädt nichts herunter), und Verknüpfungen auf Dateien.

## Panel „Suche“

**Strg+F** (`Search PANEL`), „Suchen…“ im Tab-Menü oder der Lupen-Button der [Toolbar](toolbars.md#standard-toolbars) „View“ öffnet ein Panel unter der Liste des Tabs.

- **Felder:** „Suchen in“ (leer: der Ordner des Tabs), „Enthält“ mit „Groß/klein beachten“, dann Name, Endungen, Größe, Attribute, Geändert und Erstellt wie im [Panel „Filter“](filter.md#panel-filter), und „Anzeigen“.
- **Suchen in** schlägt beim Tippen Ordner vor, wie die Pfadleiste; ↓ ↑ wählen, Tab oder → übernehmen einen Vorschlag, Strg+Leertaste öffnet die Liste.
- **Eingabe** oder „Suchen“ startet die Suche. Ein ungültiges Feld zeigt seinen Grund, und es wird nicht gesucht.
- Solange die Suche läuft, heißt der Button „Anhalten“.
- Das Panel geht mit der Suche: Es bleibt im Ergebnis-Tab offen und zeigt diese Suche.
- „Leeren“ leert alle Felder; Esc oder × schließt das Panel, eine laufende Suche läuft weiter.

## Ergebnis-Tab

- **Wo:** standardmäßig ein neuer Tab neben dem aktuellen. Die Einstellung „Suchergebnisse“ (Seite „Tabs“ der [Einstellungen](settings.md#tabs)) lässt die Suche stattdessen den aktuellen Tab ersetzen; `Search NEWTAB` und `Search HERE` wählen für eine einzelne Suche.
- **Während der Suche** füllt sich der Tab; die Statusleiste zeigt „Suche läuft… N gefunden“, danach „N gefunden“. Der Tab heißt nach der Suche, z. B. „Suche: \*.go“; Tab und Pfadleiste zeigen eine Lupe statt eines Ordner-Icons.
- **Anhalten:** Esc in der Liste oder `Search STOP` beendet eine laufende Suche; die bisherigen Treffer bleiben.
- **Übersprungene Ordner**, die sich nicht lesen lassen, zählt die Statusleiste („N Ordner übersprungen“); ein Klick listet sie. Eine Inhaltssuche zählt auch Dateien, die sie nicht lesen konnte, und solche, die während der Suche über die Größengrenze gewachsen sind („N übersprungen“).
- **Spalten:** Name, Ordner (relativ zum Startordner), Größe, Typ und Geändert; weitere lassen sich einblenden. Standardmäßig sortiert nach Ordner, dann Name.
- **Filter:** Ein neuer Ergebnis-Tab beginnt ohne den erweiterten Filter des Tabs, aus dem gesucht wurde. Hat ein Ergebnis-Tab einen erweiterten Filter, zeigt ihn ein Banner „Filter aktiv“ über der Liste, mit „Filter löschen“ und „Filter bearbeiten…“. Die Einstellung „Filterhinweis in Suchergebnissen“ schaltet das Banner ab.
- **Neu suchen:** Der Tab speichert die Suche, nicht die Treffer. F5 sucht neu, ebenso Zurück und Vor zu einer Suche und ein Ergebnis-Tab aus der Sitzung. Alt+↑ führt zum Startordner.

## Mit Treffern arbeiten

- **Öffnen:** Eingabe oder Doppelklick öffnet eine Datei bzw. wechselt in einen Ordner; Zurück führt zur Suche zurück. „Übergeordneten Ordner öffnen“ im Menü eines Treffers (`Open CONTAINING`) zeigt seinen Ordner mit dem Cursor darauf.
- **Kopieren, Verschieben, Löschen** wirken auf die ausgewählten Treffer wie in einem Ordner. Strg+C / Strg+X legen die Treffer mit vollen Pfaden in die Zwischenablage. Einfügen geht in einen Ordner-Treffer, nicht in den Ergebnis-Tab selbst.
- **Gleiche Namen:** Treffer aus verschiedenen Ordnern können gleich heißen. Landen sie im selben Ziel, fragt der Job wie bei jedem vorhandenen Ziel.
- Nach einem Job verschwinden gelöschte und verschobene Treffer aus der Liste. Neue Dateien und Kopien erscheinen erst nach F5.
- **Umbenennen:** F2 benennt einen Treffer an Ort und Stelle um. `Rename PATTERN`, `Rename PRESET` und das [Panel „Umbenennen“](rename.md#panel-umbenennen) arbeiten über mehrere Ordner: `{counter}` und „Nummerieren“ zählen über alle Treffer, Konflikte werden je Ordner geprüft. Mit `RECURSIVE` bzw. „Unterordner einbeziehen“ wird je Ordner neu gezählt.
- **Menüs:** Das Menü eines Treffers hat die Einträge von DuxNav, die [eigenen Kontextmenü-Einträge](contextmenu.md) und das Kontextmenü von Windows, auch für Treffer aus verschiedenen Ordnern.
- **Ziehen:** Treffer lassen sich aus der Liste ziehen, auch aus mehreren Ordnern zugleich.
- **Platzhalter** nennen die Treffer, `{dir}` deren Ordner; `{source}` scheitert.

Was während einer Suche anderswo gelöscht oder umbenannt wird, bleibt bis F5 so in der Liste.

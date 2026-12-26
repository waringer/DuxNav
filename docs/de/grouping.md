[English](../en/grouping.md) | Deutsch

# Gruppieren

Ein Tab kann seine Einträge in Gruppen zeigen, jede mit einer Kopfzeile aus Name und Anzahl, etwa alle Bilder unter „JPG File (12)“. Die Befehle `Set GROUP` und `Group` stehen unter [Befehle](commands.md#ansicht).

## Ein- und ausschalten

- **Tab-Menü** und Menü der freien Fläche: „Group by“ mit den Spalten und „None“; der Haken zeigt die aktuelle Wahl.
- **Spaltenkopf:** Rechtsklick, „Group by this column“; erneut gewählt hebt es die Gruppierung auf.
- **Befehl:** `Set GROUP=type` bzw. `Set GROUP=none`, auch für Tasten und Toolbars.

Alle Ansichten außer List zeigen Gruppen. In den Icon-Ansichten beginnt jede Gruppe eine neue Kachelzeile. In List ist „Group by“ ausgegraut; der Tab merkt sich seine Gruppierung und zeigt sie in den anderen Ansichten wieder.

## Gruppen je Spalte

| Spalte | `GROUP=` | Gruppen |
|---|---|---|
| Name | `name` | „Other“ (Sonderzeichen), „0–9“, dann je Anfangsbuchstabe (Ä bei A) |
| Type | `type` | „Folders“, dann je Typ; in This PC je Art des Laufwerks |
| Extension | `ext` | „Folders“, „No extension“, dann je Endung |
| Size | `size` | „Folders“, „Empty“, „Up to 16 KB“, „16 KB – 1 MB“, „1 – 128 MB“, „128 MB – 1 GB“, „1 – 4 GB“, „Over 4 GB“ |
| Modified, Created | `modified`, `created` | [Datumsstufen](#datumsstufen) |
| Date deleted | `deleted` | [Datumsstufen](#datumsstufen); nur im Papierkorb |
| Original location | `origin` | Je Ursprungsort; nur im Papierkorb |
| Folder | `folder` | Je Ordner; nur in Suchergebnissen. „Folder of the search“ ist der Ordner, in dem die Suche begann |
| File system | `fs` | Je Dateisystem; nur in This PC. „Not ready“ für Laufwerke ohne Medium |

Nach den anderen Spalten lässt sich nicht gruppieren. This PC lässt sich nur nach Name, Typ und Dateisystem gruppieren.

### Datumsstufen

„Future“ (ab morgen), „Today“, „Yesterday“, „Earlier this week“, „Last week“, „Earlier this month“, „Last month“, „Earlier this year“, „Last year“, „Older“ und „No date“. Ein Eintrag steht in der ersten Stufe, die passt: Vorgestern steht unter „Earlier this week“, wenn die Woche da schon begonnen hatte, sonst unter „Last week“. Die Woche beginnt am Montag.

Um Mitternacht ordnen sich die Gruppen von selbst neu. Die Einstellung „Dates in lists“ ändert nur die Spalten, nicht die Gruppen.

## Sortierung

- Sortiert wird innerhalb der Gruppen. Ein Klick auf einen Spaltenkopf ändert nur die Sortierung; die Gruppierung bleibt.
- Beim Gruppieren nach Name oder Datum stehen Ordner in der Gruppe ihres Buchstabens bzw. Datums, dort vor den Dateien. Bei Typ, Endung und Größe haben sie die Gruppe „Folders“, immer ganz oben.
- Die Gruppen stehen aufsteigend, Datumsstufen mit der neuesten zuerst. Ist die Liste nach der Spalte sortiert, nach der sie gruppiert ist, folgen die Gruppen deren Richtung: „Modified“ aufsteigend beginnt mit der ältesten.

## Mit Gruppen arbeiten

- Der Cursor überspringt die Kopfzeilen. Auswahl, Strg+A und Bild↑ / Bild↓ gehen über Gruppen hinweg.
- In den Icon-Ansichten gehen ↑ und ↓ eine Kachelzeile weiter, auch in die nächste Gruppe. Ist diese Zeile kürzer, steht der Cursor auf ihrer letzten Kachel und kehrt danach in seine Spalte zurück.
- Ein Gummiband darf auf einer Kopfzeile beginnen. Mittelklick und die Maustasten 4 und 5 wirken dort wie auf der freien Fläche der Liste.
- Eine große Liste zeigt ihre Gruppen erst, wenn sie fertig geladen und sortiert ist.

## Auf- und zuklappen

- **Maus:** Ein Klick auf eine Kopfzeile klappt die Gruppe zu (▸) bzw. auf (▾). Ein Rechtsklick öffnet ein Menü mit „Collapse group“ bzw. „Expand group“, „Collapse all“, „Expand all“ und „Group by“.
- **Befehl:** `Group COLLAPSE` klappt die Gruppe am Cursor zu, `Group COLLAPSE ALL` und `Group EXPAND ALL` wirken auf alle Gruppen. `Group EXPAND` und `Group TOGGLE` öffnen die zuletzt am Cursor zugeklappte Gruppe wieder, solange der Cursor seitdem nicht bewegt wurde. Eine Standardtaste gibt es nicht; man kann [eine belegen](keymap.md).
- **Auswahl:** Einträge in einer zugeklappten Gruppe lassen sich nicht auswählen, und Zuklappen hebt ihre Auswahl auf. Strg+A und alle Befehle lassen sie aus.
- **Cursor:** Stand er in der Gruppe, geht er auf den nächsten sichtbaren Eintrag, sonst auf den letzten vor der Gruppe.
- **Anzahl:** Die Kopfzeile zählt weiter alle Einträge der Gruppe. Zugeklappte Einträge gelten nicht als ausgefiltert.
- **Von selbst auf** geht eine Gruppe, wenn DuxNav einen Eintrag darin zeigen muss: einen neuen oder umbenannten, das Ergebnis eines Jobs oder einen, zu dem man springt.
- **Dauer:** Zugeklappt bleibt eine Gruppe, solange der Tab den Ort und die Spalte der Gruppierung behält, auch beim Neuladen und beim Umsortieren. Ein anderer Ort, eine andere Spalte oder ein Neustart klappt alles auf.

## Wo sie gilt

Die Gruppierung gehört zum Tab und bleibt nach einem Neustart erhalten. Duplizierte und aus einem Tab geöffnete Tabs übernehmen sie. Im Papierkorb, in Suchergebnissen und in This PC gilt sie wie die Sortierung für alle Tabs dort. Ein [Ansichts-Preset](presets.md) kann sie setzen oder aufheben.

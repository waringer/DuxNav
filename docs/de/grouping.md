[English](../en/grouping.md) | Deutsch

# Gruppieren

Ein Tab kann seine Einträge in Gruppen zeigen, jede mit einer Kopfzeile aus Name und Anzahl, etwa alle Bilder unter „JPG-Datei (12)“. Die Befehle `Set GROUP` und `Group` stehen unter [Befehle](commands.md#ansicht).

## Ein- und ausschalten

- **Tab-Menü** und Menü der freien Fläche: „Gruppieren nach“ mit den Spalten und „Keine“; der Haken zeigt die aktuelle Wahl.
- **Spaltenkopf:** Rechtsklick, „Nach dieser Spalte gruppieren“; erneut gewählt hebt es die Gruppierung auf.
- **Befehl:** `Set GROUP=type` bzw. `Set GROUP=none`, auch für Tasten und Toolbars.

Alle Ansichten außer „Liste“ zeigen Gruppen. In den Icon-Ansichten beginnt jede Gruppe eine neue Kachelzeile. In „Liste“ ist „Gruppieren nach“ ausgegraut; der Tab merkt sich seine Gruppierung und zeigt sie in den anderen Ansichten wieder.

## Gruppen je Spalte

| Spalte | `GROUP=` | Gruppen |
|---|---|---|
| Name | `name` | „Andere“ (Sonderzeichen), „0–9“, dann je Anfangsbuchstabe (Ä bei A) |
| Typ | `type` | „Ordner“, dann je Typ; in „Dieser PC“ je Art des Laufwerks |
| Erweiterung | `ext` | „Ordner“, „Ohne Erweiterung“, dann je Endung |
| Größe | `size` | „Ordner“, „Leer“, „Bis 16 KB“, „16 KB – 1 MB“, „1 – 128 MB“, „128 MB – 1 GB“, „1 – 4 GB“, „Über 4 GB“ |
| Geändert, Erstellt | `modified`, `created` | [Datumsstufen](#datumsstufen) |
| Gelöscht am | `deleted` | [Datumsstufen](#datumsstufen); nur im Papierkorb |
| Ursprünglicher Ort | `origin` | Je Ursprungsort; nur im Papierkorb |
| Ordner | `folder` | Je Ordner; nur in Suchergebnissen. „Ordner der Suche“ ist der Ordner, in dem die Suche begann |
| Dateisystem | `fs` | Je Dateisystem; nur in „Dieser PC“. „Nicht bereit“ für Laufwerke ohne Medium |

Nach den anderen Spalten lässt sich nicht gruppieren. „Dieser PC“ lässt sich nur nach Name, Typ und Dateisystem gruppieren.

### Datumsstufen

„Zukunft“ (ab morgen), „Heute“, „Gestern“, „Früher diese Woche“, „Letzte Woche“, „Früher diesen Monat“, „Letzter Monat“, „Früher dieses Jahr“, „Letztes Jahr“, „Älter“ und „Ohne Datum“. Ein Eintrag steht in der ersten Stufe, die passt: Vorgestern steht unter „Früher diese Woche“, wenn die Woche da schon begonnen hatte, sonst unter „Letzte Woche“. Die Woche beginnt am Montag.

Um Mitternacht ordnen sich die Gruppen von selbst neu. Die Einstellung „Datum in Listen“ ändert nur die Spalten, nicht die Gruppen.

## Sortierung

- Sortiert wird innerhalb der Gruppen. Ein Klick auf einen Spaltenkopf ändert nur die Sortierung; die Gruppierung bleibt.
- Beim Gruppieren nach Name oder Datum stehen Ordner in der Gruppe ihres Buchstabens bzw. Datums, dort vor den Dateien. Bei Typ, Endung und Größe haben sie die Gruppe „Ordner“, immer ganz oben.
- Die Gruppen stehen aufsteigend, Datumsstufen mit der neuesten zuerst. Ist die Liste nach der Spalte sortiert, nach der sie gruppiert ist, folgen die Gruppen deren Richtung: „Geändert“ aufsteigend beginnt mit der ältesten.

## Mit Gruppen arbeiten

- Der Cursor überspringt die Kopfzeilen. Auswahl, Strg+A und Bild↑ / Bild↓ gehen über Gruppen hinweg.
- In den Icon-Ansichten gehen ↑ und ↓ eine Kachelzeile weiter, auch in die nächste Gruppe. Ist diese Zeile kürzer, steht der Cursor auf ihrer letzten Kachel und kehrt danach in seine Spalte zurück.
- Ein Gummiband darf auf einer Kopfzeile beginnen. Mittelklick und die Maustasten 4 und 5 wirken dort wie auf der freien Fläche der Liste.
- Eine große Liste zeigt ihre Gruppen erst, wenn sie fertig geladen und sortiert ist.

## Auf- und zuklappen

- **Maus:** Ein Klick auf eine Kopfzeile klappt die Gruppe zu (▸) bzw. auf (▾). Ein Rechtsklick öffnet ein Menü mit „Gruppe zuklappen“ bzw. „Gruppe aufklappen“, „Alle zuklappen“, „Alle aufklappen“ und „Gruppieren nach“.
- **Befehl:** `Group COLLAPSE` klappt die Gruppe am Cursor zu, `Group COLLAPSE ALL` und `Group EXPAND ALL` wirken auf alle Gruppen. `Group EXPAND` und `Group TOGGLE` öffnen die zuletzt am Cursor zugeklappte Gruppe wieder, solange der Cursor seitdem nicht bewegt wurde. Eine Standardtaste gibt es nicht; man kann [eine belegen](keymap.md).
- **Auswahl:** Einträge in einer zugeklappten Gruppe lassen sich nicht auswählen, und Zuklappen hebt ihre Auswahl auf. Strg+A und alle Befehle lassen sie aus.
- **Cursor:** Stand er in der Gruppe, geht er auf den nächsten sichtbaren Eintrag, sonst auf den letzten vor der Gruppe.
- **Anzahl:** Die Kopfzeile zählt weiter alle Einträge der Gruppe. Zugeklappte Einträge gelten nicht als ausgefiltert.
- **Von selbst auf** geht eine Gruppe, wenn DuxNav einen Eintrag darin zeigen muss: einen neuen oder umbenannten, das Ergebnis eines Jobs oder einen, zu dem man springt.
- **Dauer:** Zugeklappt bleibt eine Gruppe, solange der Tab den Ort und die Spalte der Gruppierung behält, auch beim Neuladen und beim Umsortieren. Ein anderer Ort, eine andere Spalte oder ein Neustart klappt alles auf. Ein Wechsel der Sprache ändert daran nichts.

## Wo sie gilt

Die Gruppierung gehört zum Tab und bleibt nach einem Neustart erhalten. Duplizierte und aus einem Tab geöffnete Tabs übernehmen sie. Im Papierkorb, in Suchergebnissen und in „Dieser PC“ gilt sie wie die Sortierung für alle Tabs dort. Ein [Ansichts-Preset](presets.md) kann sie setzen oder aufheben.

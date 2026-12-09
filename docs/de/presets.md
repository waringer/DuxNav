[English](../en/presets.md) | Deutsch

# Ansichts-Presets

Ein Ansichts-Preset ist eine benannte Kombination aus Ansicht, Spalten (Reihenfolge und Breiten) und Sortierung (alle Stufen). Es wirkt nur, wenn man es anwendet, und nur auf einen Tab: Ein Tab ändert seine Ansicht nie von selbst, auch nicht beim Betreten eines Ordners. Die Befehle `Preset …` stehen unter [Befehle](commands.md#tabs-und-layout).

## Presets benutzen

- **Anwenden:** „Presets“ im Tab-Menü oder im Menü der freien Fläche wendet ein Preset auf diesen Tab an. Ein Toolbar-Button, eine Taste oder die Befehlszeile (`Preset APPLY=<Name>`) wenden es auf den aktuellen Tab an.
- **Speichern:** „Presets“ ▸ „Save as preset…“ (`Preset SAVE`) speichert Ansicht, Spalten und Sortierung des Tabs unter einem Namen. Die Häkchen „View“, „Columns“ und „Sort“ (Alt+V, Alt+C, Alt+S) wählen, welche Teile das Preset enthält; mindestens eines ist nötig. Fehlende Teile bleiben beim Anwenden, wie sie sind. Gibt es ein Preset dieses Namens schon, sagt das ein Hinweis; erneut „Save“ ersetzt es.
- **Umbenennen und Löschen:** die Untermenüs „Rename“ und „Delete“ unter „Presets“ (`Preset RENAME=<Name>`, `Preset DELETE=<Name>`, mit Rückfrage).
- Presets gelten nur für Ordner. Im Papierkorb, der eigene Spalten und eine eigene Sortierung hat, stehen sie nicht zur Verfügung.

## presets.json

Die Presets stehen in `presets.json` im [Konfigurationsordner](configuration.md). Die Werte heißen wie in den Befehlen:

```json
{
  "$schema": "./schemas/presets.schema.json",
  "version": 1,
  "presets": [
    { "name": "Photos", "view": "large",
      "columns": [{"id": "name", "width": 320}, {"id": "modified"}],
      "sort": [{"by": "modified", "desc": true}, {"by": "name"}] },
    { "name": "By size", "sort": [{"by": "size", "desc": true}] }
  ]
}
```

| Feld | Werte |
|---|---|
| `name` | Name des Presets, Pflicht und eindeutig (Groß-/Kleinschreibung egal) |
| `view` | `details`, `list`, `medium`, `large` (wie bei `Set VIEW`) |
| `columns` | Spalten in ihrer Reihenfolge: `id` wie bei `Column` (`name`, `size`, `type`, `modified`, `created`, `ext`, `attr`), `width` in dp, ohne Angabe die Standardbreite. `name` steht immer vorn |
| `sort` | Bis zu drei Stufen: `by` wie bei `Set SORT`, `desc` für absteigend |

- Mindestens einer der Teile `view`, `columns` und `sort` muss da sein.
- Änderungen an der Datei wirken sofort. Beim Speichern, Umbenennen oder Löschen eines Presets schreibt DuxNav die Datei neu; Kommentare gehen verloren.
- **Fehler:** Die Datei wird streng geprüft. Ein unbekanntes Feld oder ein unbekannter Wert, ein doppelter Name, eine doppelte Spalte oder Sortierstufe, eine negative Breite oder mehr als drei Stufen machen die ganze Datei unbrauchbar, und ein Dialog nennt den Grund. Beim Start gibt es dann keine Presets (das Menü zeigt „Presets cannot be read“); geht die Datei im Betrieb kaputt, lassen sich die bisherigen Presets weiter anwenden, Speichern, Umbenennen und Löschen sind aber gesperrt, bis die Datei wieder lesbar ist.

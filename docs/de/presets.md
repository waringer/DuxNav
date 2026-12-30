[English](../en/presets.md) | Deutsch

# Ansichts-Presets

Ein Ansichts-Preset ist eine benannte Kombination aus Ansicht, Spalten (Reihenfolge und Breiten), Sortierung (alle Stufen) und [Gruppierung](grouping.md). Es wirkt nur, wenn man es anwendet, und nur auf einen Tab: Ein Tab ändert seine Ansicht nie von selbst, auch nicht beim Betreten eines Ordners. Die Befehle `Preset …` stehen unter [Befehle](commands.md#tabs-und-layout).

## Presets benutzen

- **Anwenden:** „Presets“ im Tab-Menü oder im Menü der freien Fläche wendet ein Preset auf diesen Tab an. Ein Toolbar-Button, eine Taste oder die Befehlszeile (`Preset APPLY=<Name>`) wenden es auf den aktuellen Tab an.
- **Speichern:** „Presets“ ▸ „Als Preset speichern…“ (`Preset SAVE`) speichert Ansicht, Spalten, Sortierung und Gruppierung des Tabs unter einem Namen. Die Häkchen „Ansicht“, „Spalten“, „Sortierung“ und „Gruppierung“ (Alt+V, Alt+C, Alt+S, Alt+G, in jeder Sprache gleich) wählen, welche Teile das Preset enthält; mindestens eines ist nötig. Fehlende Teile bleiben beim Anwenden, wie sie sind. Gibt es ein Preset dieses Namens schon, sagt das ein Hinweis; erneut „Speichern“ ersetzt es.
- **Umbenennen und Löschen:** die Untermenüs „Umbenennen“ und „Löschen“ unter „Presets“ (`Preset RENAME=<Name>`, `Preset DELETE=<Name>`, mit Rückfrage).
- **Orte:** Ein Preset gilt für die Art von Ort, an der man es speichert: Ordner, Papierkorb, Suchergebnisse oder „Dieser PC“, jeweils mit den Spalten, Sortierungen und Gruppierungen dieses Ortes. Das Untermenü „Presets“ zeigt nur die passenden Presets; ein anderes per `Preset APPLY` meldet, für welchen Ort es ist. Im Papierkorb, in Suchergebnissen und in „Dieser PC“ wirkt ein Preset auf alle Tabs dort, weil sie Spalten, Sortierung und Gruppierung teilen; die Ansicht ändert sich nur am eigenen Tab.
- **Gruppierung:** Mit „Gruppierung“ merkt sich ein Preset auch, dass der Tab nicht gruppiert ist, und hebt dann beim Anwenden eine Gruppierung auf. Welche Gruppen zugeklappt sind, speichert es nicht.
- Mit den Spalten merkt sich ein Preset auch die [Füllspalte](interface.md#spalten-und-sortierung), also welche Spalte die Breite füllt oder dass keine füllt.

## presets.json

Die Presets stehen in `presets.json` im [Konfigurationsordner](configuration.md). Die Werte heißen wie in den Befehlen:

```json
{
  "$schema": "./schemas/presets.schema.json",
  "version": 1,
  "presets": [
    { "name": "Photos", "view": "large",
      "columns": [{"id": "name", "width": 320}, {"id": "modified"}],
      "sort": [{"by": "modified", "desc": true}, {"by": "name"}], "group": "modified" },
    { "name": "By size", "sort": [{"by": "size", "desc": true}] },
    { "name": "Drives", "location": "thisPC", "fill": "used",
      "columns": [{"id": "name"}, {"id": "free"}, {"id": "used"}],
      "sort": [{"by": "free", "desc": true}] }
  ]
}
```

| Feld | Werte |
|---|---|
| `name` | Name des Presets, Pflicht und eindeutig (Groß-/Kleinschreibung egal) |
| `location` | Wo das Preset gilt: `folders` (auch ohne Angabe), `recycleBin`, `search`, `thisPC` |
| `view` | `details`, `power`, `list`, `medium`, `large`, `xlarge`, `huge` (wie bei `Set VIEW`) |
| `columns` | Spalten in ihrer Reihenfolge: `id` wie bei `Column`, nur Spalten des Ortes (Ordner: `name`, `size`, `type`, `modified`, `created`, `ext`, `attr`, `links`), `width` in dp, ohne Angabe die Standardbreite. `name` steht immer vorn |
| `fill` | Die Spalte, die die Breite füllt (wie bei `Column FILL`): eine Spalte aus `columns` oder `name`, `none` für keine. Nur zusammen mit `columns`. Fehlt es (ältere Presets), behält der Tab seine Füllspalte, wenn das Preset sie zeigt |
| `sort` | Bis zu drei Stufen: `by` wie bei `Set SORT`, nur Sortierungen des Ortes, `desc` für absteigend |
| `group` | Die Spalte, nach der gruppiert wird, wie bei `Set GROUP`, nur [Gruppierungen des Ortes](grouping.md#gruppen-je-spalte); `none` für keine. Fehlt es, behält der Tab seine Gruppierung |

- Mindestens einer der Teile `view`, `columns`, `sort` und `group` muss da sein.
- Presets ohne `location` gelten für Ordner. Namen sind über alle Orte eindeutig.
- Änderungen an der Datei wirken sofort. Beim Speichern, Umbenennen oder Löschen eines Presets schreibt DuxNav die Datei neu; Kommentare gehen verloren.
- **Fehler:** Die Datei wird streng geprüft. Ein unbekanntes Feld oder ein unbekannter Wert (auch eine Spalte, Sortierung oder Gruppierung, die der Ort nicht hat), ein doppelter Name, eine doppelte Spalte oder Sortierstufe, eine negative Breite oder mehr als drei Stufen machen die ganze Datei unbrauchbar, und ein Dialog nennt den Grund. Beim Start gibt es dann keine Presets (das Menü zeigt „Presets können nicht gelesen werden“); geht die Datei im Betrieb kaputt, lassen sich die bisherigen Presets weiter anwenden, Speichern, Umbenennen und Löschen sind aber gesperrt, bis die Datei wieder lesbar ist.

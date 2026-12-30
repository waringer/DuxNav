[English](../en/filter.md) | Deutsch

# Filter

Neben dem [Schnellfilter](interface.md#schnellfilter) (einfach in der Liste tippen) kann jeder Tab einen erweiterten Filter nach Name, Endung, Größe, Attributen und Datum haben. Er bleibt beim Ordnerwechsel erhalten. Man setzt ihn über das Panel „Filter“, den Befehl `Filter` oder einen benannten Filter. Die Kriterien und ihre Syntax stehen unter [Filter-Werte](commands.md#filter-und-suche).

## Panel „Filter“

**Strg+Umschalt+F** (`Filter PANEL`) öffnet ein Panel unter der Liste des Tabs.

- **Felder:** Name, Endungen, Größe, Attribute, Geändert und Erstellt, mit derselben Syntax wie die Kriterien von `Filter` (`NAME`, `EXT`, `SIZE`, `ATTR`, `MODIFIED`, `CREATED`); darunter Anzeigen (Alle · Dateien · Ordner). Eine Zeile zeigt die Syntax des Felds mit dem Fokus. „Größe“ nimmt Komma oder Punkt (`>1,5MB`); in Befehlen und in `filters.json` steht immer der Punkt.
- **Änderungen wirken sofort.** Ein ungültiger Wert ändert nichts; den Grund zeigt das Feld nach Eingabe oder Tab. Ein leeres Feld entfernt sein Kriterium.
- **„Filter ▾“** wendet einen [benannten Filter](#benannte-filter) an, speichert den aktuellen Filter als einen („Als benannten Filter speichern…“), benennt benannte Filter um oder löscht sie.
- **„Leeren“** leert alle Felder und hebt den Filter und den Schnellfilter auf (`Filter CLEAR`); das Panel bleibt offen.
- **Tasten:** Tab / Umschalt+Tab gehen durch Felder und Buttons; in „Anzeigen“ wählen ← →. Eingabe geht in die Liste und lässt das Panel offen. Esc oder × schließt das Panel; der Filter bleibt.
- Das Panel gehört zum Tab und bleibt beim Ordnerwechsel offen. Von den Panels „Filter“ und „Suche“ ist immer nur eines offen.

Solange ein Filter aktiv ist, zeigt ihn die Statusleiste; ihr Menü bietet die benannten Filter und „Filter speichern unter…“.

## Benannte Filter

Ein benannter Filter ist ein erweiterter Filter mit Namen. `Filter PRESET=<Name>` wendet ihn an; das Tab-Menü („Filter“), der Filter-Button der Statusleiste und „Filter ▾“ im Panel bieten sie ebenfalls an, mit Haken an dem, der dem Filter des Tabs gleicht.

Anwenden kopiert die Kriterien in den Tab. Solange der Filter des Tabs einem benannten gleicht, zeigt die Statusleiste dessen Namen („Filter: Photos ▾“).

### filters.json

Die benannten Filter stehen in `filters.json` im [Konfigurationsordner](configuration.md). `filter` hat dieselben Schlüssel wie die Kriterien von `Filter`, in Großbuchstaben, mit denselben Werten:

```json
{
  "$schema": "./schemas/filters.schema.json",
  "version": 1,
  "filters": [
    { "name": "Photos", "filter": { "EXT": "jpg,jpeg,png", "SIZE": ">100KB" } },
    { "name": "This week", "filter": { "MODIFIED": "<7d", "SHOW": "files" } }
  ]
}
```

- Ein Filter braucht einen eindeutigen `name` und mindestens ein Kriterium (`SHOW: "all"` allein zählt nicht). Die Menüs zeigen die Filter nach Namen sortiert.
- Änderungen an der Datei wirken sofort; Tabs behalten ihren Filter. Beim Speichern, Umbenennen oder Löschen schreibt DuxNav die Datei nach Namen sortiert neu.
- **Fehler:** Die Datei wird streng geprüft. Ein unbekanntes Feld oder Kriterium oder ein leerer bzw. ungültiger Wert machen die ganze Datei unbrauchbar, und ein Dialog nennt Filter und Grund, z. B. `filter "Photos": SIZE: invalid size "x"`. Beim Start gibt es dann keine benannten Filter (die Menüs zeigen „Filter nicht lesbar“); geht die Datei im Betrieb kaputt, bleiben die bisherigen Filter nutzbar, Speichern, Umbenennen und Löschen sind aber gesperrt, bis die Datei wieder lesbar ist.

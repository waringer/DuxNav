[English](../en/contextmenu.md) | Deutsch

# Kontextmenü

Die Kontextmenüs von DuxNav lassen sich um eigene Einträge ergänzen, z. B. „Convert to PNG“ für Bilder oder „Open in VS Code“ für Quelltexte. Man verwaltet sie auf der Seite „Kontextmenü“ des [Panels „Einstellungen“](settings.md#panel-einstellungen) oder in `contextmenu.json`.

Eigene Einträge erscheinen in jeder [Sprache](language.md) so, wie sie in der Datei stehen. Ausgenommen sind Einträge mit Text und Befehl eines Eintrags der Standard-Toolbars: Die zeigt DuxNav übersetzt.

## Wo eigene Einträge erscheinen

Eigene Einträge stehen nach einem Trenner unter den Einträgen von DuxNav und vor denen von Windows, in diesen Menüs:

| Menü | Gezeigte Einträge | Der Befehl wirkt auf |
|---|---|---|
| Eintrag der Liste (Rechtsklick, Umschalt+F10) | Einträge, die auf jeden ausgewählten Eintrag passen, ohne Auswahl auf den angeklickten | Die ausgewählten Einträge |
| Freie Fläche der Liste | Einträge für Ordner | Den aktuellen Ordner |
| Knoten im Ordnerbaum | Einträge für Ordner, bei echten Ordnern, Laufwerken, Freigaben und Favoriten | Den Knoten |
| Teil der Pfadleiste | Einträge für Ordner, außer bei „Dieser PC“ und Servern | Den Teil |
| Treffer in Suchergebnissen | Wie bei Einträgen der Liste; Muster prüfen den Namen | Die Treffer |

Der Papierkorb zeigt keine eigenen Einträge. Ein Eintrag ist grau, wenn sein Befehl dort nichts zu tun hätte. Ein Eintrag mit genau einer Befehlszeile, die schon zutrifft, zeigt wie in den Toolbars einen Haken, siehe [Haken und gedrückte Buttons](toolbars.md#haken-und-gedrückte-buttons).

Auf der freien Fläche ist `{file}` der aktuelle Ordner, `{name}` sein Name und `{dir}` sein Elternordner. In Baum und Pfadleiste ist `{file}` der Knoten bzw. Teil; die Auswahl im Lister zählt nicht. Siehe [Platzhalter](commands.md#platzhalter).

Der Knoten „Dieser PC“ im Baum, der Teil „Dieser PC“ der Pfadleiste und die freie Fläche der Ansicht „Dieser PC“ zeigen außerdem die Einträge von Windows für „Dieser PC“, etwa „Verwalten“, „Netzlaufwerk verbinden…“ und „Eigenschaften“.

## Seite „Kontextmenü“

`Settings PAGE=contextmenu` oder ein Klick auf „Kontextmenü“ in der Seitenliste öffnet die Seite. Sie funktioniert wie die [Seite „Toolbars“](toolbars.md#seite-toolbars): dieselbe Tabelle, dieselben Tasten, dasselbe Bearbeiten und Ziehen und dieselbe [Befehlsliste](toolbars.md#befehlsliste).

- Die **Tabelle** zeigt die Einträge in der Reihenfolge der Datei, Einträge von Untermenüs eingerückt darunter. Spalten: Name, Art, Für, Befehl, Icon. Einträge mit Untermenü lassen sich [einklappen](toolbars.md#einklappen); beim Öffnen des Panels sind sie zugeklappt.
- **Für** sagt, wofür ein Eintrag der obersten Ebene erscheint: „Dateien“ (alle Dateien), Muster wie „*.jpg *.webp“, mit „, Ordner“ auch für Ordner, „Ordner“ (nur Ordner) oder „Nichts“.
- **Felder** beim Bearbeiten: Text, Icon, Tooltip und Befehl; ein Untermenü hat Text und Icon. Einträge der obersten Ebene haben dazu ihren Filter:
  - **Dateien** (Schalter): den Eintrag für Dateien zeigen.
  - **Muster:** Namensmuster durch Leerzeichen getrennt, z. B. `*.jpg *.png`; leer heißt jede Datei. Muster mit Leerzeichen stehen in Anführungszeichen.
  - **Ordner** (Schalter): den Eintrag auch für Ordner und Laufwerke zeigen.
- **Neue Einträge** (Einfg): Eintrag, Untermenü oder Trennlinie. Neue Einträge der obersten Ebene gelten für jede Datei.
- **Eine Datei oder einen Ordner ablegen** auf der Tabelle legt einen Eintrag dafür an: Ein Programm (`.exe`, `.com`, `.bat`, `.cmd`) wird `Run PATH=… {selpaths}` und startet mit den Einträgen, für die das Menü geöffnet wurde; eine andere Datei wird `Open PATH=…`, ein Ordner `Go PATH=…`.
- Kommt ein Eintrag der obersten Ebene in ein Untermenü, fällt sein Filter weg; die Statuszeile sagt das.

## contextmenu.json

Die Einträge stehen in `contextmenu.json` im [Konfigurationsordner](configuration.md). Ohne die Datei gibt es keine eigenen Einträge. DuxNav liest sie beim Start und nach jeder Änderung; das nächste geöffnete Menü zeigt den neuen Stand. Die Seite schreibt die Datei, wenn man dort etwas ändert; sonst schreibt DuxNav sie nie.

```jsonc
{
  "$schema": "./schemas/contextmenu.schema.json",
  "version": 1,
  "entries": [
    { "text": "Convert to PNG", "icon": "tabler:photo", "match": ["*.jpg", "*.webp"],
      "command": "Run EACH PATH=magick.exe {file} {dir}\\{name}.png" },
    { "text": "Open in VS Code", "folders": true, "match": ["*.go", "*.md"],
      "command": "Run PATH=code.exe {selpaths}" },
    { "separator": true },
    { "text": "Git", "folders": true, "match": [], "menu": [
      { "text": "Log", "command": "Run PATH=cmd.exe DIR={file}" } ] }
  ]
}
```

- **Felder** wie bei den Einträgen eines [Dropdown-Menüs](toolbars.md#dropdown-buttons): `text` (Pflicht), `icon`, `tip`, `command` (eine Zeile oder eine Liste als [Befehlsfolge](toolbars.md#befehlsfolgen)), `menu` (Untermenü) oder `separator`.
- Nur auf oberster Ebene:
  - **`match`:** Liste von Namensmustern für Dateien, mit Wildcards (`*.jpg`, `a?.txt`) oder als regulärer Ausdruck mit `re:`; Groß- und Kleinschreibung egal. Ohne `match` passt jede Datei; `[]` passt auf keine.
  - **`folders`:** `true` zeigt den Eintrag auch für Ordner und Laufwerke; Standard `false`.
- Die Zeile `"$schema"` trägt man selbst ein, bis die Seite die Datei zum ersten Mal schreibt; Editoren wie VS Code schlagen dann Felder, Befehle und Icons vor.

**Fehler** nennt beim Start der Dialog „Konfiguration“, nach einer Änderung ein Dialog „Kontextmenü“, z. B. `entry 2 (Convert): match: "re:(": invalid regular expression …`. Fehlerhafte Einträge fallen weg, die übrigen gelten. Ist die Datei nicht lesbar, gibt es beim Start keine eigenen Einträge (nach einer Änderung bleiben die bisherigen), und Bearbeiten auf der Seite ist aus.

[English](../en/favorites.md) | Deutsch

# Favoriten

Favoriten sind Ordner, die man schnell erreicht: über das Menü von ★ in der Pfadleiste, über die Gruppe „Favorites“ oben im Ordnerbaum und über das Toolbar-Menü „Go to“. Der Befehl `Favorite` steht unter [Befehle](commands.md#favoriten-und-menüs).

## Hinzufügen und entfernen

- **Strg+D** oder ein Rechtsklick auf ★ nimmt den aktuellen Ordner in die Favoriten auf bzw. entfernt ihn, wenn er schon einer ist. ★ ist gefüllt, solange der aktuelle Ordner ein Favorit ist.
- Im Ordnerbaum tut Strg+D oder das Kontextmenü des Knotens dasselbe für den Knoten; Entf entfernt einen Favoriten-Knoten.
- Im Baum benennt F2 einen Favoriten um, das Kontextmenü verschiebt ihn („Move up“, „Move down“) und gibt ihm ein Icon („Change icon…“).
- Ein Favorit, dessen Ordner fehlt (z. B. ein nicht eingestecktes Laufwerk), erscheint im Baum als fehlend.

## Seite „Favorites“

„Manage favorites…“ im Menü von ★, der Befehl `Favorite MANAGE` oder `Settings PAGE=favorites` öffnen die letzte Seite des [Panels „Settings“](settings.md#panel-settings). Der Cursor steht auf dem Favoriten des aktuellen Ordners, wenn er einer ist.

- Die **Tabelle** listet die Favoriten in ihrer Reihenfolge, mit Name (mit Icon) und Path. Sie folgt sofort, wenn Favoriten über ★ oder den Baum dazukommen oder wegfallen.
- **Fehlende Ordner** stehen rot da, in den Details mit „Error: Not found“. DuxNav prüft das im Hintergrund, wenn die Seite aufgeht, jeden Favoriten für sich; ein Server, der nicht antwortet, hält die anderen nicht auf. Als fehlend gilt auch ein Laufwerk, das nicht eingesteckt ist, oder ein Server, der nicht erreichbar ist.
- **Details** unter der Tabelle zeigen Name, Path und Icon.
- **Tippen** filtert über Name und Pfad; Esc leert erst den Filter und schließt dann das Panel.

| Taste / Maus | Wirkung |
|---|---|
| Enter, F2, Doppelklick | Felder der Zeile bearbeiten |
| Einfg | Neuer Favorit hinter der Cursorzeile |
| Entf | Favorit entfernen, ohne Nachfrage |
| Alt+↑, Alt+↓, Ziehen | Favorit verschieben |
| Shift+F10, Rechtsklick | Kontextmenü: „Move up“, „Move down“, „Remove“, „Edit“, „Open“, „New“ ▸ „Favorite“ |

Die Tasten sind dieselben wie auf den Seiten „Toolbars“ und „Context menu“ und lassen sich in der Area „Menus“ umbelegen (siehe [Eigene Tasten und Klicks](keymap.md)).

**Bearbeiten:** Tab / Shift+Tab oder ein Klick wechseln das Feld und übernehmen das aktuelle; Enter übernimmt, Esc verwirft das offene Feld. Ein Grund am Feld sagt, was nicht passt; das Feld bleibt dann offen.

- **Name:** leer stellt den Ordnernamen her.
- **Path:** ein voller Pfad (`D:\Projects`, `\\server\share`, `This PC`), auch in Anführungszeichen. Nicht erlaubt: leer, relativ oder ein Ordner, der schon Favorit ist. Beim Tippen schlägt eine Liste Unterordner vor (↓ ↑ wählen, Tab oder Enter übernehmen, Strg+Leertaste öffnet sie). War der Name der Ordnername, folgt er dem neuen Pfad. Einen Ordner, den es nicht gibt, übernimmt DuxNav trotzdem, die Zeile wird aber rot.
- **Icon:** leer für das Icon des Ordners, `tabler:<name>` für ein eingebautes Icon oder `<Datei>,<Index>` für ein Icon aus einer `.ico`-, `.exe`- oder `.dll`-Datei. Strg+Leertaste oder „...“ öffnet das Icon-Panel daneben.

**Ein neuer Favorit** (Einfg oder „New“ ▸ „Favorite“) beginnt als Entwurf mit dem Fokus in Path. Enter übernimmt ihn, sobald er einen Ordner hat, der noch kein Favorit ist; ein leerer Name wird zum Ordnernamen. Esc verwirft den Entwurf. Ein Seitenwechsel oder das Schließen des Panels übernimmt ihn wie Enter.

**Open** im Kontextmenü öffnet den Ordner im aktiven Lister und schließt das Panel.

Die Suche des Panels „Settings“ findet Favoriten über Name und Pfad.

## favorites.json

Die Favoriten stehen in `favorites.json` im [Konfigurationsordner](configuration.md), in ihrer Reihenfolge: `name`, `path` und, falls gewählt, `icon`. DuxNav schreibt die Datei nach jeder Änderung. Änderungen von außen liest es beim nächsten Start.

```json
{
  "version": 1,
  "items": [
    { "name": "Projects", "path": "D:\\Projects" },
    { "name": "Downloads", "path": "C:\\Users\\me\\Downloads", "icon": "tabler:download" }
  ]
}
```

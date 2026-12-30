[English](../en/favorites.md) | Deutsch

# Favoriten

Favoriten sind Ordner, die man schnell erreicht: über das Menü von ★ in der Pfadleiste, über die Gruppe „Favoriten“ oben im Ordnerbaum und über das Toolbar-Menü „Gehe zu“. Der Befehl `Favorite` steht unter [Befehle](commands.md#favoriten-und-menüs).

## Hinzufügen und entfernen

- **Strg+D** oder ein Rechtsklick auf ★ nimmt den aktuellen Ordner in die Favoriten auf bzw. entfernt ihn, wenn er schon einer ist. ★ ist gefüllt, solange der aktuelle Ordner ein Favorit ist.
- Im Ordnerbaum tut Strg+D oder das Kontextmenü des Knotens dasselbe für den Knoten; Entf entfernt einen Favoriten-Knoten.
- Im Baum benennt F2 einen Favoriten um, das Kontextmenü verschiebt ihn („Nach oben“, „Nach unten“) und gibt ihm ein Icon („Icon ändern…“).
- Ein Favorit, dessen Ordner fehlt (z. B. ein nicht eingestecktes Laufwerk), erscheint im Baum als fehlend.

## Umbenannte und verschobene Ordner

Benennt DuxNav einen Ordner um oder verschiebt ihn, folgen die Favoriten auf ihn und auf Ordner darin an den neuen Ort, auch beim Panel „Umbenennen“ und bei Strg+Z.

- **Name:** Heißt der Favorit wie sein Ordner, bekommt er den neuen Namen; ein eigener Name bleibt. Icon und Platz bleiben ebenfalls.
- **Der alte Ordner bleibt stehen**, etwa weil eine Datei gesperrt war oder übersprungen wurde oder der Job abgebrochen wurde: Der Favorit bleibt auf ihm.
- **In einen gleichnamigen Ordner verschoben:** Der Favorit folgt, sobald der alte Ordner weg ist. Strg+Z holt ihn dann nicht zurück, weil es den Zielordner schon vorher gab.
- **Der neue Ort ist schon ein Favorit:** Der andere Favorit bleibt, wie er ist, und erscheint als fehlend.
- Während man Favoriten bearbeitet oder solange `favorites.json` nicht lesbar ist, wartet das Folgen; beendet man DuxNav in dieser Zeit, verfällt es.
- Benennt der Explorer oder ein anderes Programm einen Ordner um, bemerkt DuxNav das nicht.

## Seite „Favoriten“

„Favoriten verwalten…“ im Menü von ★, der Befehl `Favorite MANAGE` oder `Settings PAGE=favorites` öffnen die letzte Seite des [Panels „Einstellungen“](settings.md#panel-einstellungen). Der Cursor steht auf dem Favoriten des aktuellen Ordners, wenn er einer ist.

- Die **Tabelle** listet die Favoriten in ihrer Reihenfolge, mit Name (mit Icon) und Pfad. Sie folgt sofort, wenn Favoriten über ★ oder den Baum dazukommen oder wegfallen.
- **Fehlende Ordner** stehen rot da, in den Details mit „Fehler: Nicht gefunden“. DuxNav prüft das im Hintergrund, wenn die Seite aufgeht, jeden Favoriten für sich; ein Server, der nicht antwortet, hält die anderen nicht auf. Als fehlend gilt auch ein Laufwerk, das nicht eingesteckt ist, oder ein Server, der nicht erreichbar ist.
- **Details** unter der Tabelle zeigen Name, Pfad und Icon.
- **Tippen** filtert über Name und Pfad; Esc leert erst den Filter und schließt dann das Panel.

| Taste / Maus | Wirkung |
|---|---|
| Eingabe, F2, Doppelklick | Felder der Zeile bearbeiten |
| Einfg | Neuer Favorit hinter der Cursorzeile |
| Entf | Favorit entfernen, ohne Nachfrage |
| Alt+↑, Alt+↓, Ziehen | Favorit verschieben |
| Umschalt+F10, Rechtsklick | Kontextmenü: „Nach oben“, „Nach unten“, „Entfernen“, „Bearbeiten“, „Öffnen“, „Neu“ ▸ „Favorit“ |

Die Tasten sind dieselben wie auf den Seiten „Toolbars“ und „Kontextmenü“ und lassen sich im Bereich „Menüs“ umbelegen (siehe [Eigene Tasten und Klicks](keymap.md)).

**Bearbeiten:** Tab / Umschalt+Tab oder ein Klick wechseln das Feld und übernehmen das aktuelle; Eingabe übernimmt, Esc verwirft das offene Feld. Ein Grund am Feld sagt, was nicht passt; das Feld bleibt dann offen.

- **Name:** leer stellt den Ordnernamen her.
- **Pfad:** ein voller Pfad (`D:\Projects`, `\\server\share`, `Dieser PC`), auch in Anführungszeichen. Nicht erlaubt: leer, relativ oder ein Ordner, der schon Favorit ist. Beim Tippen schlägt eine Liste Unterordner vor (↓ ↑ wählen, Tab oder Eingabe übernehmen, Strg+Leertaste öffnet sie). War der Name der Ordnername, folgt er dem neuen Pfad. Einen Ordner, den es nicht gibt, übernimmt DuxNav trotzdem, die Zeile wird aber rot.
- **Icon:** leer für das Icon des Ordners, `tabler:<name>` für ein eingebautes Icon oder `<Datei>,<Index>` für ein Icon aus einer `.ico`-, `.exe`- oder `.dll`-Datei. Strg+Leertaste oder „...“ öffnet das Icon-Panel daneben.

**Ein neuer Favorit** (Einfg oder „Neu“ ▸ „Favorit“) beginnt als Entwurf mit dem Fokus in Pfad. Eingabe übernimmt ihn, sobald er einen Ordner hat, der noch kein Favorit ist; ein leerer Name wird zum Ordnernamen. Esc verwirft den Entwurf. Ein Seitenwechsel oder das Schließen des Panels übernimmt ihn wie Eingabe.

**Öffnen** im Kontextmenü öffnet den Ordner im aktiven Lister und schließt das Panel.

Die Suche des Panels „Einstellungen“ findet Favoriten über Name und Pfad.

## favorites.json

Die Favoriten stehen in `favorites.json` im [Konfigurationsordner](configuration.md), in ihrer Reihenfolge: `name`, `path` und, falls gewählt, `icon`. DuxNav schreibt die Datei nach jeder Änderung. Änderungen von außen gelten sofort.

```json
{
  "version": 1,
  "items": [
    { "name": "Projects", "path": "D:\\Projects" },
    { "name": "Downloads", "path": "C:\\Users\\me\\Downloads", "icon": "tabler:download" }
  ]
}
```

- **Änderung von außen während einer Bearbeitung:** Sie wartet, solange auf der Seite „Favoriten“ ein Feld, ein neuer Favorit oder das Kontextmenü offen ist, man dort zieht oder im Baum einen Favoriten umbenennt. Wird währenddessen in DuxNav ein Favorit geändert, gewinnt das, und ein Dialog sagt es.
- **Datei nicht lesbar** (Syntaxfehler, `items` fehlt, neuere Version): Ein Dialog nennt den Grund. Die bisherigen Favoriten bleiben und lassen sich öffnen; gleich nach dem Start gibt es keine. Ändern geht erst wieder, wenn die Datei lesbar ist, damit sie nicht überschrieben wird; die Seite nennt den Grund über der Tabelle.
- **Datei gelöscht:** Es gibt keine Favoriten mehr. DuxNav schreibt die Datei erst bei der nächsten Änderung wieder.
- **Speichern scheitert**, etwa weil die Datei schreibgeschützt ist: Der Dialog „Favoriten“ nennt den Grund. Die Änderung bleibt in DuxNav und wird mit der nächsten gespeichert.

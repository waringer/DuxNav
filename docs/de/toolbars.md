[English](../en/toolbars.md) | Deutsch

# Toolbars

Die Toolbars liegen über Ordnerbaum und Listern oder am unteren Fensterrand. Man ändert sie direkt im Fenster, auf der Seite „Toolbars“ des [Panels „Settings“](settings.md#panel-settings) (Strg+Shift+B) oder in `toolbars.json`. Die Befehle `Toolbar`, `Toolbars` und `Set TOOLBAR` stehen unter [Befehle](commands.md#toolbars).

## Toolbars benutzen

- Ein Klick auf einen Button führt seinen Befehl im aktiven Lister aus, wie eine Taste: Fehler erscheinen als Dialog, `{prompt:…}` fragt nach.
- Ein Button ist grau, wenn sein Befehl dort nichts zu tun hätte (Delete ohne Einträge, Undo ohne Verlauf).
- Ein Button, dessen Befehl schon zutrifft, erscheint gedrückt, z. B. „Folder tree“, solange der Baum sichtbar ist; Menüeinträge zeigen einen Haken. Siehe [Haken und gedrückte Buttons](#haken-und-gedrückte-buttons).
- Der Tooltip nennt die Taste, auf der der Befehl liegt, z. B. „Rename (F2)“.
- Solange eine [neue Version](updates.md#eine-neue-version-ist-da) wartet, markiert ein kleiner Punkt die Buttons und Menüeinträge, deren Befehl dorthin führt (`About`, `Update …`, `Settings PAGE=updates`), in der Standard-Toolbar das Zahnrad; der Tooltip nennt die Version.
- Ein **geteilter Button** hat Befehl und Menü: Der Hauptteil führt den Befehl aus, der Pfeil öffnet das Menü. Ein **Menü-Button** öffnet sein Menü, wo man auch klickt.
- Passen nicht alle Buttons hin, zeigt `»` am Ende die übrigen als Menü.
- `Set TOOLBAR=off` blendet alle Toolbars aus.

### Rechtsklick auf eine Toolbar

Ein Rechtsklick auf einen Button, auf freie Fläche oder auf `»` öffnet ein Menü:
- Alle Toolbars, mit Haken an den sichtbaren; ein Klick blendet eine ein bzw. aus.
- „Position“ (Top / Bottom), „Same row“ und „Align“ (Left / Right) für die angeklickte Toolbar.
- Auf einem Button zusätzlich „Edit...“ (öffnet die Seite „Toolbars“ und bearbeitet gleich den Button) und „Remove“ (nach Rückfrage).
- „Toolbars...“ öffnet die [Seite „Toolbars“](#seite-toolbars).

### Mit der Maus anordnen

- **Button verschieben:** mit gedrückter **Alt**-Taste ziehen. Eine Linie zeigt, wo er landet, auch auf einer anderen Toolbar. Esc bricht ab. Ohne Alt bleibt Ziehen ein Klick.
- **Ganze Toolbar verschieben:** Bei gedrückter Alt-Taste zeigt jede Toolbar am ersten Button einen Griff. Den Griff mit Alt ziehen:
  - an den Rand einer anderen Toolbar: direkt davor bzw. dahinter;
  - auf freie Fläche einer Zeile: Die Toolbar bleibt genau dort, wo man sie ablegt;
  - ins obere bzw. untere Viertel einer Zeile: in eine eigene Zeile davor bzw. dahinter.
  Das geht auch zwischen oben und unten.
- **Datei oder Ordner als Button:** eine einzelne Datei bzw. einen einzelnen Ordner aus Explorer oder dem Lister mit gedrückter **Alt**-Taste auf eine Toolbar ziehen. Der neue Button heißt wie die Datei, zeigt ihr Icon und öffnet sie (`Open PATH=…`, bei Ordnern `Go PATH=…`).

## Standard-Toolbars

Ohne `toolbars.json` gibt es drei Toolbars in einer Zeile. Text haben nur Copy, Move, Rename, New Folder und Delete; die übrigen Buttons sind Icons und hier nach ihrem Tooltip benannt. `|` markiert einen Trenner.

**„Files“** (links)

| Button | Befehl | Menü |
|---|---|---|
| Copy | `Copy` | Copy to… |
| Move | `Move` | Move to… |
| Rename | `Rename` | Panel „Rename“, auch mit Unterordnern |
| New Folder | `CreateFolder` | – |
| Delete | `Delete` | Endgültig löschen, aus dem Papierkorb zurücklegen, auch in den anderen Lister, Papierkorb öffnen und leeren |
| \| Cut | `Clipboard CUT` | – |
| Copy to the clipboard | `Clipboard COPY` | Pfade bzw. Namen kopieren |
| Paste | `Clipboard PASTE` | Als Verknüpfungen einfügen |
| \| Undo | `Undo` | – |

**„View“** (daneben)

| Button | Befehl | Menü |
|---|---|---|
| Search this folder and below | `Search PANEL` | Suche beenden |
| Filter | `Filter PANEL` | Filter aufheben, als benannten Filter speichern |
| Select | – | Alles, nichts, umkehren, per Muster, wie im anderen Lister |
| View | – | Ansichten (auch Extra large und Huge icons), „Sort by“, „Columns“, „Show hidden files“, „Show system files“, als Preset speichern |
| Calculate folder sizes | `Sizes` | Abbrechen, „Automatic“ |
| \| Folder tree | `Set TREE=toggle` | – |
| Second lister | `Set DUAL=toggle` | Nebeneinander bzw. „Stacked“, dieser Ordner im anderen Lister und umgekehrt, Tab kopieren bzw. verschieben, Untermenü „Viewer position“ mit den fünf [Orten des Viewers](viewer.md#ort) |
| Viewer | `Set VIEWER=toggle` | – |
| Tabs | – | Neu, duplizieren, andere schließen, „Lock“, Tab-Gruppe speichern |

**„Tools“** (rechts)

| Button | Befehl | Menü |
|---|---|---|
| Go to | – | This PC, Papierkorb, Home, AppData, Temp, ProgramData, Program Files, Windows, Favoriten |
| PowerShell here | PowerShell im Ordner des Listers | Windows Terminal, Eingabeaufforderung, PowerShell und Eingabeaufforderung als Administrator, Explorer, Notepad |
| Command line | `CommandLine` | – |
| Settings | `Settings` | Seiten „Keyboard“/„Mouse“, „Toolbars“ und „Context menu“, dunkel oder hell, About |

Buttons und Menüeinträge zeigen ihren Zustand, siehe [Haken und gedrückte Buttons](#haken-und-gedrückte-buttons). Bringt eine neue Version von DuxNav neue Standard-Buttons oder -Menüeinträge mit, erscheinen sie von selbst, auch auf einer verschobenen, ausgeblendeten oder umbenannten Toolbar, solange deren Buttons unverändert sind (siehe [Standard-Toolbars in der Datei](#standard-toolbars-in-der-datei)). Eine Toolbar mit geänderten Buttons bleibt, wie sie ist; „Reset to default“ auf der Seite „Toolbars“ holt die Standard-Buttons zurück und lässt ihr ihren Platz.

### Haken und gedrückte Buttons

Ein Menüeintrag mit genau einer Befehlszeile, die schon zutrifft, zeigt einen Haken. Ein Button mit einer solchen Zeile erscheint gedrückt, solange sie zutrifft; bei einem geteilten Button nur der Hauptteil, ein ausgegrauter Button nie. Das gilt auch für eigene Einträge und das [Kontextmenü](contextmenu.md).

- **Schalter** (`on`, `off`, `toggle`): `on` und `toggle` treffen zu, wenn der Schalter an ist, `off`, wenn er aus ist. Beispiele: `Set HIDDEN=toggle`, solange versteckte Dateien zu sehen sind, `Set TREE=toggle`, solange der Ordnerbaum sichtbar ist, `Set SORTORDER=toggle` bei absteigender Sortierung.
- **Werte** treffen zu, wenn sie gelten: `Set VIEW=…`, `Set SORT=…`, `Set THEN=…` (die Spalte ist eine weitere Sortierstufe), `Set SORTORDER=asc|desc`, `Set GROUP=…`, `Set VIEWERMODE=…`, `Tab LOCK=…`, `Filter PRESET=…` (ohne weitere Argumente), `Settings <Pfad>=<Wert>`.
- **Spalten:** `Column SHOW=…` und `TOGGLE=…`, solange die Spalte sichtbar ist, `HIDE=…`, solange sie ausgeblendet ist, `FILL=…`, solange diese Spalte (`none`: keine) füllt.
- **Mehrere Argumente** in einer Zeile treffen nur zu, wenn alle zutreffen.
- **Nie** mit Haken: Befehlsfolgen, `next`, `prev`, `cycle`, `larger` und `smaller`, Listen bei `Settings`, Zeilen mit `{prompt:…}` und alle Aktionen (Kopieren, Go, `Column RESET` usw.).
- Dafür heißen die Standardeinträge „Show hidden files“, „Show system files“, „Automatic“ (Ordnergrößen) und „Stacked“. Toolbars mit geänderten Buttons behalten ihre Texte; „Reset to default“ bringt die neuen.

## toolbars.json

Die Toolbars stehen in `toolbars.json` im [Konfigurationsordner](configuration.md). Die Seite „Toolbars“ und die Aktionen oben schreiben die Datei; man kann sie auch selbst bearbeiten, DuxNav übernimmt Änderungen sofort. Kommentare und Kommas am Ende sind erlaubt, gehen aber verloren, wenn DuxNav die Datei speichert.

```jsonc
{
  "$schema": "./schemas/toolbars.schema.json",
  "version": 2,
  "toolbars": [
    { "name": "Main", "buttons": [
      { "text": "Copy", "icon": "tabler:copy", "tip": "Copy to the other lister", "command": "Copy" },
      { "separator": true },
      { "icon": "C:\\Tools\\app.exe,0", "tip": "App", "command": "Go PATH=C:\\Tools" }
    ] },
    { "name": "Tools", "row": "same", "align": "right", "buttons": [ … ] }
  ]
}
```

**Felder einer Toolbar:**

| Feld | Bedeutung |
|---|---|
| `name` | Name, für `Toolbar NAME=…` und im Rechtsklick-Menü |
| `buttons` | Die Buttons |
| `default` | `"files"`, `"view"` oder `"tools"` an Stelle von `buttons`: die Buttons dieser [Standard-Toolbar](#standard-toolbars-in-der-datei) |
| `hidden` | `true` blendet die Toolbar aus; in der Datei und auf der Seite „Toolbars“ bleibt sie |
| `position` | `"bottom"` stellt sie an den unteren Fensterrand; Standard oben |
| `row` | `"same"` stellt sie in die Zeile der Toolbar davor in der Datei (an derselben Position); Standard eine eigene Zeile |
| `align` | `"right"` stellt sie an den rechten Rand ihrer Zeile; Standard links |
| `offset` | Fester Abstand in dp vom Rand ihrer Seite (0 bis 10000), gesetzt durch Ziehen am Griff. Ohne das Feld reihen sich die Toolbars aneinander |

Ist eine Zeile zu schmal, schrumpfen zuerst die Abstände; dann bekommt jede Toolbar einen Anteil und zeigt den Rest in ihrem eigenen `»`. `"toolbars": []` blendet den Toolbar-Bereich ganz aus.

**Felder eines Buttons:**

| Feld | Bedeutung |
|---|---|
| `command` | Eine Befehlszeile oder eine Liste von Befehlszeilen (siehe [Befehlsfolgen](#befehlsfolgen)) |
| `menu` | Die Einträge eines Dropdown-Menüs (siehe [Dropdown-Buttons](#dropdown-buttons)) |
| `text` | Text auf dem Button; ohne ihn zeigt der Button nur sein Icon |
| `icon` | `tabler:<name>` für ein mitgeliefertes [Tabler](https://tabler.io/icons)-Icon, `<Datei>,<Index>` für ein Icon aus einer `.ico`-, `.exe`- oder `.dll`-Datei (`%SystemRoot%` erlaubt) oder `shell:<Pfad>` für das Icon, das der Lister für diese Datei bzw. diesen Ordner zeigt |
| `tip` | Tooltip; ohne ihn der Text bzw. die Befehlszeile |

`command` oder `menu` ist Pflicht; beide zusammen ergeben einen geteilten Button. Ein Trenner ist `{"separator": true}`.

### Standard-Toolbars in der Datei

```jsonc
{ "name": "View", "default": "view", "row": "same", "offset": 737 }
```

- So speichert DuxNav eine Standard-Toolbar, solange ihre Buttons unverändert sind, auch wenn sie verschoben, ausgeblendet oder umbenannt ist. Sie bekommt dann die Buttons der laufenden DuxNav-Version; Name, Sichtbarkeit und Platz kommen aus der Datei.
- Sobald man einen Button ändert, hinzufügt oder entfernt, stehen alle Buttons der Toolbar in der Datei, und sie folgt neuen Versionen nicht mehr. Sind es wieder die Standard-Buttons, von Hand oder mit [„Reset to default“](#seite-toolbars), folgt sie ihnen wieder.
- `default` zusammen mit `buttons` oder ein anderer Wert macht die Toolbar fehlerhaft.
- **Dateien der Versionen bis `Alpha-2026-12-26.01`** (`"version": 1`) enthalten eine Kopie der Buttons. Ist sie unverändert und nicht älter als vom 15.12.2026, folgt die Toolbar ab dem ersten Start der Vorgabe. Wer aus der Toolbar „View“ nur „Power“ entfernt hatte, bekommt es einmal zurück.
- Die alte Datei bleibt als `toolbars.json.v1.bak` erhalten. Ältere DuxNav-Versionen können die Datei nicht mehr lesen, sobald DuxNav sie nach einer Änderung an den Toolbars gespeichert hat; wer zu so einer Version zurück will, benennt die Kopie in `toolbars.json` um.

### Befehlsfolgen

Ein Button, dessen `command` eine Liste ist, führt die Zeilen nacheinander aus:

```jsonc
{ "text": "Temp tab", "icon": "tabler:folder", "command": ["Tab NEW", "Go PATH=C:\\Temp"] }
```

- Jede Zeile wartet, bis die vorige ganz fertig ist: ihre Abfragen, ein Dialog, Menü oder Eingabefeld, das sie geöffnet hat, und die Jobs, die sie gestartet hat. `["Copy", "Delete"]` löscht also erst, wenn fertig kopiert ist.
- Jede Zeile wirkt im Lister, der in dem Moment aktiv ist: Nach `Tab NEW` arbeiten die folgenden Zeilen im neuen Tab.
- Ein Fehler beendet die Folge mit dem Dialog „Command failed“, der die Zeile nennt. Eine Zeile ohne etwas zu tun, eine abgebrochene Abfrage, ein ohne Job geschlossener Dialog oder ein abgebrochener bzw. fehlerhafter Job beenden sie ohne Meldung.
- Der Button ist grau, solange seine Folge läuft. Andere Buttons, Tasten und Menüs bleiben frei.

### Dropdown-Buttons

Ein Button mit `menu` öffnet ein Menü unter sich:

```jsonc
{ "text": "Copy", "icon": "tabler:copy", "command": "Copy", "menu": [
    { "text": "Copy to…", "command": "Copy TO={prompt:Target}" },
    { "text": "Copy and delete", "command": ["Copy", "Delete"] } ] },
{ "text": "Go", "icon": "tabler:folder", "menu": [
    { "text": "Windows", "command": "Go PATH=C:\\Windows" },
    { "separator": true },
    { "text": "More", "menu": [ { "text": "Temp", "command": "Go PATH=C:\\Temp NEWTAB" } ] } ] }
```

- Menüeinträge haben `text` (Pflicht), wahlweise `icon` und `tip` und genau eines von `command` (eine Zeile oder eine Liste) oder `menu` (Untermenü, beliebig tief). Ein Trenner ist `{"separator": true}`.
- Einträge sind grau, wenn sie nichts zu tun hätten, und zeigen die Taste ihres Befehls.
- Im Menü `»` erscheint ein Menü-Button als Untermenü, ein geteilter Button als Untermenü mit seinem eigenen Befehl zuerst.

### Fehler

Fehler in der Datei nennt beim Start der Dialog „Configuration“, nach einer Änderung von außen ein Dialog „Toolbars“, jeweils mit dem Weg zum Eintrag, z. B. `button 3 (Go): item 2 (More): item 1 (Temp): unknown command …`. Fehlerhafte Buttons fehlen, die übrigen erscheinen. Ist die ganze Datei nicht lesbar, gelten beim Start die Standard-Toolbars (nach einer Änderung von außen bleiben die bisherigen), Bearbeiten ist gesperrt, und die Datei bleibt unverändert.

## Seite „Toolbars“

**Strg+Shift+B** (Befehl `Toolbars`) öffnet die Seite „Toolbars“ des Panels „Settings“, mit dem Fokus in der Tabelle.

- Die **Tabelle** zeigt die Toolbars als eingerückten Baum in der Reihenfolge der Datei: jede Toolbar, ihre Buttons, deren Menüeinträge und Untermenüs. Spalten: Name, Kind (Toolbar, Button, Menu button, Split button, Item, Submenu, Separator, Error), Command und Icon. Ausgeblendete Toolbars sind grau, fehlerhafte Einträge rot.
- **Details** unter der Tabelle zeigen alle Felder der Cursorzeile und bei Fehlern den Grund. Bei einer Standard-Toolbar sagt „Buttons“, ob sie neuen Versionen folgt („default (View), follows updates of DuxNav“) oder andere Buttons hat („changed; Reset to default brings back the default buttons“).
- **Tippen** filtert über Namen und Befehlszeilen; Treffer bleiben mit ihren Eltern sichtbar, auch aus zugeklappten Zeilen. Esc leert erst den Filter und schließt dann das Panel.
- Jede Änderung wirkt sofort auf die Toolbars und wird im Hintergrund gespeichert.

### Einklappen

Jede Zeile mit Einträgen darunter hat vorn ein ▸ (zugeklappt) bzw. ▾ (aufgeklappt); ein Klick darauf klappt die Zeile zu oder auf, ohne den Cursor zu bewegen.

- **→** klappt die Cursorzeile auf bzw. geht zu ihrem ersten Eintrag, **←** klappt sie zu bzw. geht zur Elternzeile. Im Filterfeld bewegen ← und → die Schreibmarke.
- Das Kontextmenü einer Zeile hat „Collapse“ bzw. „Expand“, „Collapse all“ und „Expand all“, das der freien Fläche die letzten beiden. `Toolbars FOLD=collapse|expand|toggle|all|none` tut dasselbe (`all` klappt alle Zeilen zu, `none` alle auf).
- Beim Öffnen des Panels sind die Toolbars zugeklappt, die Menüs darin aufgeklappt. Der Zustand bleibt beim Wechsel der Seite und endet, wenn das Panel schließt.
- Ein neuer Eintrag, Verschieben, Ziehen, Zurücksetzen und „Edit...“ auf einer Toolbar klappen auf, was den Eintrag verbergen würde.
- Solange im Filter Text steht, gibt es keine Pfeile, und „Collapse“/„Expand“ sind ausgegraut.
- ← und → in der Tabelle sind auf dieser Seite und der Seite „Context menu“ fest und lassen sich dort nicht umbelegen.

| Taste | Befehl | Wirkung |
|---|---|---|
| F2, Enter, Doppelklick | `Toolbars EDIT` | Felder der Cursorzeile bearbeiten |
| Einfg | `Toolbars ADD` | Menü „New“: Toolbar, Button, Menu button, Separator, Item, Submenu und die Standard-Toolbars |
| Entf | `Toolbars REMOVE` | Zeile samt allem darunter entfernen (fragt, wenn Inhalt mitgeht) |
| Alt+↑, Alt+↓ | `Toolbars UP`, `DOWN` | Zeile unter ihren Geschwistern verschieben |
| Shift+F10, Rechtsklick | `Toolbars MENU` | Kontextmenü |
| Strg+L | `Toolbars COMMANDS` | [Befehlsliste](#befehlsliste) ein- bzw. ausblenden |

Die Tasten liegen in der Area „Menus“ und lassen sich umbelegen (siehe [Eigene Tasten und Klicks](keymap.md)); sie gelten auch auf den Seiten „Context menu“ und „Favorites“.

**Bearbeiten:**
- Die Felder sind Name bei einer Toolbar; Text, Icon, Tip und Command bei Buttons und Menüeinträgen; Text und Icon bei Untermenüs.
- **Command** hat eine Befehlszeile je Zeile; Enter beginnt eine neue Zeile, ein leeres Feld entfernt den Befehl. Vorschläge wie in der [Befehlszeile](commands.md#vorschläge), auch Werte und Namen nach `KEY=`.
- **Icon:** „...“ neben dem Feld oder Strg+Leertaste öffnet das Icon-Panel. Klick, Enter oder Leertaste übernehmen ein Icon sofort; „Default“ leert es, „Undo“ stellt das vorige her.
- Enter (in Command Strg+Enter) übernimmt das Feld, Tab / Shift+Tab übernehmen und gehen zum nächsten bzw. vorigen Feld, Esc verwirft das offene Feld. Ein ungültiger Wert bleibt mit dem Grund darunter im Feld.

**Neue Einträge** beginnen als Entwurf und werden gleich bearbeitet; auf die Toolbar kommen sie, sobald sie gültig sind (Enter). Esc verwirft den Entwurf. Wohin ein neuer Eintrag kommt, hängt von der Cursorzeile ab: hinein, wenn sie ihn aufnehmen kann, sonst dahinter.

**Zeilen ziehen** mit der Maus verschiebt Einträge, auch in Menüs hinein und heraus. Eine Linie markiert die Stelle vor bzw. hinter einer Zeile, ein Rahmen heißt hinein. Ein Button, der in ein Menü gezogen wird, wird zum Menüeintrag und umgekehrt. Wo etwas nicht hin kann, nennt die Statuszeile den Grund.

**Kontextmenü** einer Zeile: „New“, „Edit“, „Move up“, „Move down“, „Remove“, „Duplicate“, „Shown“, „Position“, „Same row“, „Align“, „Reset to default“, „Reset all toolbars…“, „Collapse“ bzw. „Expand“, „Collapse all“, „Expand all“ und „Commands“.

**Zurücksetzen:**
- „Reset to default“ (`Toolbars RESET`) gibt der Toolbar der Cursorzeile ihre Standard-Buttons zurück. Name, Sichtbarkeit und Platz bleiben, wie sie sind. Das geht bei Toolbars mit dem Namen „Files“, „View“ oder „Tools“.
- „Reset all toolbars…“ (`Toolbars RESETALL`) ersetzt nach Rückfrage alle Toolbars durch die drei Standard-Toolbars an ihrem Standardplatz. Das geht auch, wenn die Datei nicht lesbar ist.
- „New“ ▸ „Default toolbar“ (`Toolbars RESTORE=files|view|tools`) legt eine gelöschte Standard-Toolbar wieder an.

Ein Rückgängig gibt es auf dieser Seite nicht: Was man entfernt, ist weg, sobald die Datei geschrieben ist.

### Befehlsliste

**Strg+L** blendet rechts auf der Seite die Liste aller Befehle ein. Unter jedem Befehl stehen seine Varianten, z. B. `Go BACK` oder `Set VIEW=details`.

- Tippen filtert die Liste. Esc leert erst den Filter und schließt dann die Liste.
- Enter oder Doppelklick legt die Zeile als neuen Button an der Cursorzeile der Tabelle an; der Fokus bleibt in der Liste, so kommen mehrere nacheinander hinzu.
- Eine Zeile lässt sich in die Tabelle oder direkt auf eine Toolbar ziehen (ohne Alt).
- Der neue Button hat den Befehl als Text und kein Icon; F2 benennt ihn um.
- Ein Befehl, der ein Argument braucht, ist nur Überschrift; man nimmt eine der Zeilen darunter.

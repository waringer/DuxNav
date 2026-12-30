[English](../en/commands.md) | Deutsch

# Befehle

Fast alles, was DuxNav tut, ist ein **Befehl**: eine Zeile wie `Go UP` oder `Copy TO=D:\Backup`. Tasten, Mausklicks, Menüs und Toolbar-Buttons führen Befehle aus, und in der Befehlszeile tippt man sie selbst.

Diese Seite ist die Referenz: Befehlszeile, Syntax, Platzhalter und alle Befehle. Welche Taste welchen Befehl ausführt, steht unter [Tastatur und Maus](keyboard.md#standardbelegung); wie man eigene Tasten belegt, unter [Eigene Tasten und Klicks](keymap.md); die Einstellungen unter [Einstellungen](settings.md). Wie Ordner aus Windows und Win+E in DuxNav öffnen, steht unter [Explorer ersetzen](explorer.md).

## Befehlszeile

**Strg+Umschalt+P** öffnet unter der Liste eine Eingabeleiste.

- **Eingabe** führt den Befehl aus. Bei Erfolg schließt die Leiste; bei einem Fehler bleibt sie offen, der Grund steht darunter.
- Unter der Leiste steht die **Syntax** des getippten Befehls, z. B. `Favorite [TOGGLE] … [MOVE=up|down] [PATH=<path>]`.
- **↑ / ↓** (ohne offene Vorschlagsliste) holen die letzten 20 Befehle zurück.
- **Esc** schließt erst die Vorschlagsliste, dann die Leiste.
- **Wartet ein Befehl** auf ein Laufwerk, das langsam antwortet, zeigt die Leiste „Läuft… Esc bricht ab“. Eingabe tut so lange nichts, und Esc verwirft den Befehl ohne Meldung; was `Run` oder `Open` schon gestartet haben, läuft weiter. Verliert die Leiste nur den Fokus, schließt sie, und der Befehl läuft weiter (siehe [unten](#wenn-ein-befehl-warten-muss)).

### Vorschläge

Beim Tippen schlägt eine Liste über der Leiste Befehlsnamen vor, die noch nicht genutzten Flags und `KEY=`-Argumente und nach `KEY=` die erlaubten Werte. Groß- und Kleinschreibung zählen nicht.

- **↓ / ↑** wählen, **Tab** übernimmt den gewählten (bzw. ersten) Vorschlag, **→** oder ein Klick den gewählten. **Eingabe** auf einem gewählten Vorschlag übernimmt ihn und führt die Zeile aus.
- **Strg+Leertaste** öffnet die Liste ohne Tippen; bei leerer Zeile zeigt sie alle Befehle.
- **Pfade:** Bei Pfad-Argumenten (`PATH=`, `TO=`, `FILES=` und Pfaden ohne Namen wie `Go C:\Us`) zeigt die Liste die Einträge des bisher getippten Ordners. Ohne `\` beginnt sie im Ordner des Listers, danach folgen Laufwerke und bekannte Ordner. `\x\` meint das Laufwerk des Lister-Ordners. `%VAR%` und `~` werden aufgelöst. Ordner werden mit `\` am Ende eingesetzt, sodass man weitertippen kann; Pfade mit Leerzeichen kommen von selbst in Anführungszeichen.
- Nach `{source}` oder `{dest}` zeigt die Liste die Einträge des aktiven bzw. des anderen Listers, z. B. `Go {dest}"\My Docs\"`.
- **Platzhalter:** Ein `{` in einem Wert zeigt die [Platzhalter](#platzhalter) mit kurzer Beschreibung.
- **Werte und Namen:** Nach `KEY=` bietet die Liste außerdem an:
  - bei `Settings <Pfad>=` die Optionen dieser Einstellung, dazu `next`, `prev` und `cycle`; bei Ja/Nein-Einstellungen auch `on`, `off` und `toggle`;
  - die eigenen Namen bei `Preset APPLY=`, `RENAME=`, `DELETE=`, `Filter PRESET=`, `FilterPreset RENAME=`, `DELETE=`, `Rename PRESET=`, `RenamePreset RENAME=`, `DELETE=`, `TabGroup LOAD=`, `RENAME=`, `DELETE=` und `Toolbar NAME=`;
  - die Jobs bei `Jobs … ID=`;
  - `all`, `files` und `folders` bei `SHOW=` von `Filter` und `Search`.
  - Namen mit Leerzeichen, `"`, `{`, `}` oder `=` kommen in Anführungszeichen, z. B. `Preset APPLY="Wide view"`. Freie Werte (Muster, Kriterien wie `SIZE=`, der Ordner von `Settings thumbnails.cacheDir=` und `backup.dir=`, die Teile von `Backup RESTORE ONLY=`) haben keine Vorschläge.
- Dieselben Vorschläge gibt es in der Spalte „Befehl“ der [Seiten „Tastatur“ und „Maus“](keymap.md#seiten-tastatur-und-maus) und im Toolbar-Editor.

## Syntax

```
Go PATH="C:\Program Files" NEWTAB
Select PATTERN=*.go
Set VIEW=list HIDDEN=on
```

- Das erste Wort ist der Befehl. Danach folgen in beliebiger Reihenfolge: Argumente `KEY=Wert`, Flags ohne Wert (`NEWTAB`) und Werte ohne Namen.
- Das Haupt-Argument ohne Namen (z. B. `PATH` bei `Open`, `ARGS` bei `Run`) lässt sich auch mit Namen schreiben. Jedes andere Argument darf nur einmal vorkommen.
- Ein Wert ohne Namen, der wie `name=wert` aussieht, braucht Anführungszeichen: `"out=foo"`.
- Groß- und Kleinschreibung zählen weder bei Befehlen noch bei Argumenten.
- Anführungszeichen erlauben Leerzeichen; `""` darin ist ein Anführungszeichen. Ein Backslash hat keine besondere Bedeutung.
- Ein Flag ist ein Wort ohne Anführungszeichen; `"UP"` ist ein Wert.
- Fehler nennen die Spalte, z. B. `unknown command "Selct" at 1`.

## Platzhalter

| Platzhalter | Wert |
|---|---|
| `{source}` | Ordner des aktiven Listers |
| `{dest}` | Ordner des anderen Listers (Fehler, wenn nur einer offen ist) |
| `{selpaths}` | Ausgewählte Einträge als volle Pfade; ohne Auswahl der Eintrag am Cursor |
| `{sel}` | Dasselbe als Namen |
| `{file}` | Voller Pfad des ersten Eintrags |
| `{name}` | Sein Name ohne Endung |
| `{ext}` | Seine Endung ohne Punkt |
| `{dir}` | Sein Ordner |
| `{prompt:Beschriftung}`, `{prompt:Beschriftung\|Vorgabe}` | Fragt beim Ausführen nach dem Wert, z. B. `CreateFolder NAME={prompt:Folder name}` oder `Move TO={prompt:New name\|{name}.{ext}}` |

- Ersetzt wird nach dem Zerlegen der Zeile, je Wert. Ein Pfad mit Leerzeichen bleibt deshalb ohne weitere Anführungszeichen ein Wert.
- `{sel}` und `{selpaths}` stehen nur allein als Wert ohne Namen; sie werden zu mehreren Werten.
- `{{` ergibt ein wörtliches `{`, `{%}` ein wörtliches `%`.
- **Namen wie `%TEMP%.txt`:** Was ein Platzhalter einsetzt, gilt in Pfaden wörtlich; `%VAR%` und `~` werden nur im getippten Teil aufgelöst. `Open {file}` öffnet also genau diese Datei, und `Go {dest}\%USERNAME%` löst nur `%USERNAME%` auf.
  - Wer so einen Namen selbst tippt, schreibt `{%}`: `Open {%}TEMP{%}.txt`. DuxNav tut das in Zeilen, die es anlegt, etwa für einen Button für einen solchen Ordner.
  - Die Antwort auf `{prompt:…}` gilt als getippt; eine unverändert übernommene Vorgabe mit Platzhaltern gilt wörtlich.
- Im Papierkorb scheitern `{source}` und die Platzhalter für Einträge, weil sie die internen Dateien von Windows nennen würden. In Suchergebnissen nennen die Platzhalter für Einträge die Treffer und `{dir}` den Ordner des Treffers; `{source}` scheitert dort.
- Mit `Run … EACH` wird die Zeile je Eintrag ersetzt; `{file}`, `{name}` usw. stehen dann für diesen einen Eintrag.

### Abfragen

- Eine Abfrage erscheint als Leiste im Lister, an der Stelle der Befehlszeile. Eingabe übernimmt, Esc bricht den ganzen Befehl still ab, auch während er nach der letzten Antwort auf ein Laufwerk wartet.
- Mehrere Abfragen einer Zeile kommen nacheinander; eine Beschriftung, die zweimal vorkommt, wird nur einmal gefragt.
- Die Vorgabe steht markiert in der Eingabe. Platzhalter darin werden ersetzt, außer `{sel}`, `{selpaths}` und einer weiteren Abfrage.
- Scheitert der Befehl nach der Antwort, steht der Grund unter der Eingabe, die offen bleibt.
- Ein Menüeintrag mit Abfrage ist nie ausgegraut, denn erst die Antwort entscheidet, ob es etwas zu tun gibt.

## Relative Pfade

`Go`, `Open`, `Run`, `Search FROM=`, `Backup FROM=`, `Favorite PATH=`, `TO=`, die Dateien von `Copy`, `Move`, `Delete` und `Clipboard COPY` bzw. `CUT` sowie die [Pfadleiste](interface.md#pfadleiste) verstehen einen unvollständigen Pfad gleich:

| Pfad | Bedeutung |
|---|---|
| `sub`, `..\anderer` | Ab dem Ordner des Listers; in einem Tab mit Suchergebnissen ab dem Ordner, in dem die Suche begann |
| `\x` | Ab der Wurzel des Laufwerks oder der Freigabe, die der Lister zeigt |
| `C:` | Die Wurzel des Laufwerks |
| `C:x` | Ein Fehler („… ist kein vollständiger Pfad“), weil Windows ihn ab einem Ordner nähme, den man nicht sieht |

- In „Dieser PC“ und im Papierkorb gibt es keinen Ordner, ab dem ein relativer Pfad gelten könnte; er ist dort ebenfalls ein Fehler. Nur `Restore TO=` rechnet ab dem Ordner des anderen Listers; zeigt der keinen Ordner, braucht `TO` einen vollen Pfad.
- **Ein Leerzeichen am Anfang** gehört in `Go`, `Search FROM=` und der Pfadleiste zum Namen: ` foo` ist der Ordner mit dem Leerzeichen. Vor einem vollen Pfad, einem Pfad ab der Wurzel wie `\x`, einem Laufwerk, einem Anführungszeichen oder einem Namen wie „Dieser PC“ zählt es nicht.
- **Dateien von `Copy`, `Move`, `Delete` und `Clipboard COPY` bzw. `CUT`**, z. B. `Delete a.txt`:
  - In einem Tab mit Suchergebnissen, im Ordnerbaum und im Menü der Pfadleiste brauchen sie einen vollen Pfad (`{file}`, `{selpaths}`); `Delete {sel}` ist dort ein Fehler. Die Einträge liegen in anderen Ordnern, ein bloßer Name könnte also die falsche Datei treffen.
  - `%VAR%` und `~` werden nur in Pfaden aufgelöst, die ein `\` enthalten und nicht schon voll sind (`%TEMP%\a.txt`, `~\a.txt`). Ein bloßer Name und ein voller Pfad gelten wörtlich.
  - Ist einer von mehreren Pfaden ungültig, läuft nichts.
- Beginnt ein Pfad in `Go`, `Favorite PATH=`, `Search FROM=`, im Feld „Suchen in“ oder in der Pfadleiste mit dem Ordner des Listers, gilt dieser Teil wörtlich, auch wenn er wie eine Variable aussieht.
- `Go … OTHER` nimmt einen relativen Pfad ab dem Lister, in dem der Befehl läuft, nicht ab dem anderen.
- **Namen der Orte:** „Dieser PC“ und „Papierkorb“ gelten in der Pfadleiste und in Pfaden wie `Go PATH=`, ohne Rücksicht auf Groß- und Kleinschreibung. Sie folgen der [Sprache](language.md) der Oberfläche; die englischen Namen „This PC“ und „Recycle Bin“ gelten immer. Ein Ordner, der selbst so heißt, braucht `.\Papierkorb` oder den vollen Pfad.
- Zu einem bloßen Programmnamen bei `Run` siehe [Programme](#programme).

## Wenn ein Befehl nichts zu tun hat

- Hat ein Befehl nichts zu tun, meldet er `not available here`, z. B. Einfügen bei leerer Zwischenablage, `Undo` ohne Verlauf oder `Tab CLOSE` beim letzten Tab. Die Befehlszeile zeigt das an; eine Taste bleibt still.
- Menüeinträge sind ausgegraut, wenn ihr Befehl nichts zu tun hätte. Die Taste neben einem Eintrag ist seine Standardtaste.
- Wartet ein Tab auf die Antwort auf eine [Frage](interface.md#fragen-im-tab), tun Befehle, die auf seinen Ordner oder seine Einträge wirken, für diesen Tab nichts; Befehle wie `Tab`, `Focus`, `Jobs`, `Settings` oder `Undo` wirken weiter, ebenso `Set DUAL`, `Set VIEWER` und `Set VIEWERMODE` ohne weitere Argumente sowie `Search`, `Filter` und `Rename` mit `PANEL CLOSE`.
- Scheitert ein Befehl aus Taste, Menü oder Toolbar, erscheint „Befehl fehlgeschlagen“ im Tab, für den er gedacht war, bis man „OK“ drückt; bei einem Knopf im Panel „Einstellungen“ erscheint es im Fenster.

## Wenn ein Befehl warten muss

- Wartet ein Befehl aus Taste, Button oder Menü auf ein Laufwerk, zeigen ihn der Balken über der Liste und eine Markierung am Tab, nach 2 Sekunden auch der Text „… wird ausgeführt…“. Die Liste bleibt bedienbar. Abbrechen lässt sich ein solcher Befehl nicht; das geht nur mit Esc in der [Befehlszeile](#befehlszeile) oder einer [Abfrage](#abfragen).
- Derselbe Befehl mit denselben Dateien und Ordnern startet im Tab kein zweites Mal, solange er wartet. Ausgenommen sind `Run` und das Öffnen von Dateien.
- Ein Befehl, der erst ein Laufwerk oder einen Ordner prüfen muss, wartet höchstens 30 Sekunden. Danach scheitert er mit „keine Antwort nach 30 s“, und eine späte Antwort startet nichts mehr. Wird der Tab inzwischen geschlossen, entfällt der Befehl. Für `Open`, `Diagnostics PPROF`, `Diagnostics LOG` und `Delete RECYCLEBIN` gilt diese Grenze nicht.

## `Set` oder `Settings`

- `Set` ändert den Zustand von Tab und Fenster: Ansicht, Sortierung, Gruppierung, zweiter Lister, Ordnerbaum, Viewer. Er steht in der Sitzung und in Presets.
- `Settings <Pfad>=<Wert>` ändert `settings.json`, wie das [Panel „Einstellungen“](settings.md#panel-einstellungen); `Settings` ohne Pfad öffnet dieses Panel.
- Bis Version `Alpha-2026-12-13.02` hieß der Befehl mit Pfaden `Setting`. In eigenen `keymap.json`, `toolbars.json` und `contextmenu.json` `Setting` durch `Settings` ersetzen; alte Zeilen melden beim Laden „unknown command“.

## `next`, `prev` und `cycle`

- `next` und `prev` gehen zur nächsten bzw. vorigen Option und halten am Ende an; dort ist der Befehl ausgegraut.
- `cycle` geht im Kreis: nach der letzten Option wieder die erste. Das passt zu Toolbar-Buttons und Tasten.
- `Settings <Pfad>=` kennt alle drei; `Set VIEW`, `Set VIEWERMODE` und `Tab LOCK` nur `cycle`. Für einzelne Schritte hat `Set VIEW` `larger` und `smaller`. Bis `Alpha-2026-12-13.02` gingen diese drei mit `next` im Kreis; solche Zeilen in eigenen Dateien melden jetzt beim Laden einen Fehler, `next` durch `cycle` ersetzen.

## Befehle

### Navigation

| Befehl | Wirkung |
|---|---|
| `Go UP`, `Go BACK`, `Go FORWARD`, `Go REFRESH` | Übergeordneter Ordner, zurück, vor, neu laden |
| `Go BACK COUNT=<n>`, `Go FORWARD COUNT=<n>` | n Schritte zurück bzw. vor |
| `Go BACK MENU`, `Go FORWARD MENU` | Verlaufsmenü; mit `OTHER` der Verlauf des anderen Listers |
| `Go PATH=<Pfad>` oder `Go <Pfad>` | Ordner öffnen; `%VAR%` und `~` werden aufgelöst, [relative Pfade](#relative-pfade) gelten ab dem Ordner des Listers. Ein Dateipfad öffnet ihren Ordner mit dem Cursor auf der Datei |
| `Go ADMIN` | Einen [Ordner ohne Zugriff](interface.md#ordner-ohne-zugriff) als Administrator öffnen, wie der Button „Als Admin öffnen“. Fragt per UAC, außer der erhöhte Hilfsprozess läuft noch. Sonst grau, auch wenn Administratorrechte nicht gereicht haben |
| `Go GRANT` | Dem eigenen Konto dauerhaft das [Recht „Lesen, Ausführen“](admin.md#dauerhafter-zugriff-mit-zugriff-gewähren) für einen Ordner ohne Zugriff geben, wie der Button „Zugriff gewähren…“; fragt vorher. `Undo` nimmt es zurück, solange der Job zu den letzten 20 gehört. Sonst grau |
| `Go THISPC`, `Go RECYCLEBIN` | „Dieser PC“ bzw. den Papierkorb öffnen |
| … `NEWTAB` | In einem neuen Tab (mit Pfad, `THISPC` oder `RECYCLEBIN`) |
| … `NEWTAB BACKGROUND` | In einem neuen Hintergrund-Tab |
| … `OTHER` | Im anderen Lister (auch mit `UP`, `BACK`, `FORWARD`, `REFRESH`) |
| `Open` | Eintrag am Cursor öffnen: Ordner betreten, Datei mit ihrem Standardprogramm öffnen. In einem mit `Go ADMIN` geöffneten Ordner [fragt](interface.md#dateien-dort-öffnen) es, wie sich eine Datei öffnen soll |
| `Open PATH=<Pfad>` oder `Open <Pfad>` | Datei mit ihrem Standardprogramm öffnen bzw. Ordner (oder eine Verknüpfung auf einen Ordner) im Lister zeigen. [Relative Pfade](#relative-pfade) gelten ab dem Ordner des Listers. Dateien, deren Name [auf Punkt oder Leerzeichen endet](file-operations.md#trotzdem-öffnen), öffnen sich nur, wenn die Einstellungen es erlauben |
| `Open NEWTAB [BACKGROUND]`, `Open OTHER`, `Open NEWTAB [BACKGROUND] OTHER` | Den Ordner am Cursor in einem neuen Tab, im anderen Lister bzw. in einem neuen Tab dort. Der neue Tab kommt nach vorn; mit `BACKGROUND` bleibt der aktuelle Tab vorn (wie bei `Go` und `Tree OPEN`) |
| `Open CONTAINING [PATH=<Pfad>] [NEWTAB [BACKGROUND]] [OTHER]` | Den Ordner von `<Pfad>` (relativ zum Ordner des Tabs) zeigen, mit dem Cursor darauf; ohne `PATH` in Suchergebnissen den Ordner des Treffers am Cursor. So springen die Einträge von [„Andere Hardlinks“](links.md#springen) |
| `Open LINKTARGET [NEWTAB [BACKGROUND]] [OTHER]` | Zum Ziel des symbolischen Links bzw. der Junction am Cursor: Ein Ordner wird geöffnet, eine Datei in ihrem Ordner mit dem Cursor darauf gezeigt („Zum Linkziel“, siehe [Links](links.md#springen)). Fehlt das Ziel, ist das ein Fehler |
| `Focus OTHER`, `TREE`, `PATH`, `LIST` | Anderer Lister, Ordnerbaum, Pfad bearbeiten, Liste |

### Cursor und Auswahl

| Befehl | Wirkung |
|---|---|
| `Cursor UP\|DOWN\|LEFT\|RIGHT\|PAGEUP\|PAGEDOWN\|HOME\|END [EXTEND] [KEEPSEL]` | Cursor bewegen. `EXTEND` wählt einen Bereich aus, `KEEPSEL` lässt die Auswahl stehen. Der Schritt hängt von der Ansicht ab; in Details scrollen `LEFT`/`RIGHT` die Spalten. Im Ordnerbaum klappen `LEFT`/`RIGHT` zu bzw. auf |
| `Select ALL`, `INVERT`, `NONE`, `TOGGLE` | Alles auswählen, umkehren, leeren, Cursorzeile umschalten |
| `Select SAMEASOTHER` | Die Namen auswählen, die im anderen Lister ausgewählt sind |
| `Select PATTERN=<Muster> [DESELECT]` | Per Muster aus- bzw. abwählen (Wildcards oder `re:` für einen regulären Ausdruck) |
| `Select PROMPT [DESELECT]` | Musterleiste öffnen; Eingabe führt `Select PATTERN=…` aus. Bei einem ungültigen Muster steht der Grund unter dem Feld, das offen bleibt |

### Ansicht

| Befehl | Wirkung |
|---|---|
| `Set VIEW=details\|power\|list\|medium\|large\|xlarge\|huge\|cycle\|larger\|smaller` | Ansicht des Tabs. `power` ist Details mit Icons von 48 dp. Die Kacheln von `medium` bis `huge` haben Icons von 48, 96, 192 und 256 dp. `cycle` nimmt die nächste Ansicht in dieser Reihenfolge, nach `huge` wieder `details`. `larger` und `smaller` gehen wie Strg+Mausrad eine Stufe weiter und halten bei `huge` bzw. `details` an |
| `Set HIDDEN=…`, `SYSTEM=…` | Versteckte bzw. System-Dateien: `toggle`, `on` oder `off` |
| `Set SORT=name\|size\|type\|modified\|created\|ext\|attr\|origin\|deleted\|folder\|free\|used\|fs` | Nach dieser Spalte sortieren; die Richtung bleibt, weitere Sortierstufen entfallen. `origin` und `deleted` nur im Papierkorb, `folder` nur in Suchergebnissen, `free`, `used` und `fs` nur in „Dieser PC“ (dort sortiert `size` nach der Gesamtgröße) |
| `Set THEN=…` | Weitere Sortierstufe, mit denselben Spalten wie `SORT`. Wirkt wie Umschalt+Klick auf den Spaltenkopf: hängt die Spalte aufsteigend an (höchstens drei Stufen, darüber ersetzt sie die letzte) oder kehrt ihre Richtung um, wenn schon nach ihr sortiert ist. Zusammen mit `SORT` beginnt die Sortierung neu: `Set SORT=type THEN=size` sortiert nach Typ und darin nach Größe. Dieselbe Spalte in beiden ist ein Fehler |
| `Set SORTORDER=asc\|desc\|toggle` | Richtung der ersten Sortierstufe; weitere Stufen bleiben |
| `Set GROUP=none\|name\|size\|type\|modified\|created\|ext\|origin\|deleted\|folder\|fs` | Den Tab nach dieser Spalte [gruppieren](grouping.md), `none` hebt die Gruppierung auf; die Sortierung bleibt und gilt innerhalb der Gruppen. `origin` und `deleted` nur im Papierkorb, `folder` nur in Suchergebnissen, `fs` nur in „Dieser PC“ (dort sonst nur `name` und `type`). Ausgegraut in der Ansicht `list`, die keine Gruppen zeigt |
| `Set FOLDERSIZES=…` | Ordnergrößen automatisch berechnen (nur lokale Laufwerke): `toggle`, `on` oder `off` |
| `Set DUAL=…`, `HORIZONTAL=…`, `TREE=…`, `VIEWER=…` | Zweiter Lister, übereinander, Ordnerbaum, [Viewer](viewer.md): `toggle`, `on` oder `off`. Den Ort des Viewers bestimmt `Settings viewer.position=bottom\|between\|right\|left\|other` |
| `Set VIEWERMODE=auto\|text\|hex\|cycle` | [Modus des Viewers](viewer.md#modi): `auto` (Bilder als Bild, Binärdateien als Hex, sonst Text), `text`, `hex` oder `cycle` (im Kreis). Öffnet den Viewer, wenn er zu ist; der Modus gilt für alle folgenden Dateien und bleibt nach einem Neustart |
| `Set TOOLBAR=…` | Alle Toolbars ein- bzw. ausblenden: `toggle`, `on` oder `off` |
| `Group COLLAPSE`, `EXPAND`, `TOGGLE` | Die [Gruppe](grouping.md#auf--und-zuklappen) am Cursor zuklappen; `EXPAND` und `TOGGLE` öffnen die so zuletzt zugeklappte wieder, solange der Cursor seitdem nicht bewegt wurde |
| `Group COLLAPSE ALL`, `EXPAND ALL`, `TOGGLE ALL` | Alle Gruppen zu- bzw. aufklappen; `TOGGLE` klappt zu, solange noch eine offen ist |
| `Column SHOW=<Spalte>`, `HIDE=<Spalte>`, `TOGGLE=<Spalte>` | Spalte ein- bzw. ausblenden: `size`, `type`, `modified`, `created`, `ext`, `attr`, `links` (nur in Ordnern, siehe [Links](links.md#hardlinks-erkennen)); im Papierkorb auch `origin` und `deleted`, in Suchergebnissen `folder`. In „Dieser PC“ nur `type`, `total`, `free`, `used` und `fs`. `name` bleibt immer |
| `Column FIT=<Spalte>`, `FIT=all` | Eine Spalte bzw. alle Spalten an den Inhalt anpassen (wie ein Doppelklick bzw. Strg+Doppelklick auf den Rand eines Kopfes) |
| `Column FILL=<Spalte>`, `FILL=none` | Diese Spalte füllt die Breite der Liste: Sie wächst und schrumpft mit der Liste, aber nie unter ihre eigene Breite. `none`: Keine Spalte füllt. Standard ist `name`; wird die Füllspalte ausgeblendet, füllt `name` |
| `Column RESET` | Standardspalten; Name füllt die Breite |
| `Sizes [CANCEL]` | Größen der ausgewählten Ordner berechnen bzw. abbrechen |

`Set` nimmt mehrere Einstellungen zugleich: `Set VIEW=list HIDDEN=on`, `Set SORT=size SORTORDER=desc`.

### Filter und Suche

| Befehl | Wirkung |
|---|---|
| `Filter [NAME=…] [SIZE=…] [MODIFIED=…] [CREATED=…] [ATTR=…] [EXT=…] [SHOW=all\|files\|folders] [ADD]` | Filter des Tabs setzen. Er bleibt beim Ordnerwechsel, anders als der Schnellfilter. Ohne `ADD` ersetzt er den Filter, mit `ADD` ändert er nur die genannten Kriterien; ein leerer Wert (`SIZE=`) entfernt ein Kriterium. Die Werte stehen unten |
| `Filter PRESET=<Name> [Kriterien] [ADD]` | Einen benannten Filter anwenden; Kriterien in der Zeile gehen vor |
| `Filter CLEAR` | Filter und Schnellfilter des Tabs aufheben |
| `Filter PANEL [CLOSE]` | [Panel „Filter“](filter.md#panel-filter) öffnen bzw. schließen |
| `FilterPreset SAVE` | Den Filter des Tabs als benannten Filter speichern (fragt nach dem Namen) |
| `FilterPreset RENAME=<Name>`, `DELETE=<Name>` | Benannten Filter umbenennen bzw. löschen |
| `Search [[NAME=]<Muster>] [FROM=<Ordner>] [Kriterien] [CONTAINS=<Text> [CASE]] [NEWTAB\|HERE]` | Rekursive Suche unter `FROM` (Standard: der Ordner des Tabs). Muster und Kriterien wie bei `Filter`. `CONTAINS` findet Dateien, deren Inhalt den Text enthält; mit `CASE` zählt die Groß- und Kleinschreibung. Die Treffer kommen in einen neuen Tab oder ersetzen den aktuellen, siehe die Einstellung „Suchergebnisse“; `NEWTAB` und `HERE` wählen für eine Suche |
| `Search PANEL [CLOSE]` | [Panel „Suche“](search.md#panel-suche) öffnen bzw. schließen |
| `Search STOP` | Laufende Suche beenden; die Treffer bleiben |

**Werte der Filter:**
- `NAME`: ein Muster wie bei `Select PATTERN`. Ohne `*`, `?` und `re:` passt es auch auf den Namen ohne Endung: `NAME=claude` findet `claude` und `claude.exe`, `NAME=claude.*` nur Namen mit Endung.
- `SIZE`: ein Vergleich (`>1MB`, `>=1MB`, `<500KB`, `=0`) oder ein Bereich `VON..BIS`, eine Seite darf fehlen (`1MB..`, `1MB..10MB`). Einheiten B, KB, MB, GB, TB (1024); Dezimalzahlen sind erlaubt.
- `MODIFIED`, `CREATED`: Daten `YYYY-MM-DD` (der ganze Tag, Ortszeit) oder Alter `12h`, `7d`, `2w`, `3m` (90 Tage), `1y` (365 Tage). Als Vergleich: `<7d` jünger als 7 Tage, `>30d` älter als 30 Tage, `>2026-01-01` nach diesem Tag, `=2026-01-01` dieser Tag. Als Bereich: `7d..` die letzten 7 Tage, `..30d` älter als 30 Tage, `30d..7d` dazwischen (das Ältere zuerst).
- `ATTR=+r-h`: `r` schreibgeschützt, `h` versteckt, `s` System, `a` Archiv.
- `EXT=jpg,png`: Endungen ohne Punkt, `*` und `?` als Platzhalter (`jp*`, `htm?`).
- Die Kriterien gelten für Dateien; Ordner bleiben sichtbar, außer mit `SHOW=files`. `SHOW=folders` blendet Dateien aus.
- Ein ungültiger Wert ist ein Fehler, der Filter bleibt dann, wie er war.

### Dateien

| Befehl | Wirkung |
|---|---|
| `Copy [TO=<Ziel>]`, `Move [TO=<Ziel>]` | Kopieren bzw. verschieben; ohne `TO` in den Ordner des anderen Listers (siehe unten) |
| `Delete [PERMANENT]` | In den Papierkorb bzw. endgültig löschen (mit Nachfrage). Wo es keinen Papierkorb gibt, [fragt](file-operations.md#löschen) es, bevor es endgültig löscht. Im Papierkorb löscht es immer endgültig |
| `Delete RECYCLEBIN` | Papierkorb leeren, von überall aus, nach einer Nachfrage |
| `Restore [OTHER] [TO=<Pfad>]` | Einträge aus dem Papierkorb an ihren Ursprungsort zurücklegen; `OTHER` in den Ordner des anderen Listers, `TO` in diesen Ordner (ein einzelner Eintrag: unter neuem Namen, wenn `TO` kein Ordner ist) |
| `Rename` | Eintrag am Cursor in der Liste umbenennen |
| `Rename PATTERN="<Muster>"`, `Rename PRESET=<Name>` | Auswahl nach einem Umbenennen-Muster bzw. mit den Schritten eines Umbenennen-Presets umbenennen; `RECURSIVE` benennt stattdessen die Dateien in ausgewählten Ordnern um. Zeigt der Lister einen anderen Ordner, bevor die neuen Namen fertig sind, wird nichts umbenannt, und eine Meldung sagt das |
| `Rename PANEL [PATTERN=… \| PRESET=…] [RECURSIVE]` | [Panel „Umbenennen“](rename.md#panel-umbenennen) mit Vorschau öffnen |
| `Rename PANEL CLOSE` | Panel „Umbenennen“ schließen |
| `RenamePreset SAVE`, `RENAME=<Name>`, `DELETE=<Name>` | Schritte des Panels „Umbenennen“ als Preset speichern, Preset umbenennen bzw. löschen |
| `CreateFolder [NAME=<Name>]` | Ohne `NAME` der Dialog „Neue Ordner“; mit `NAME` den Ordner direkt anlegen (`a\b` verschachtelt) |
| `Undo` | Letzten Job rückgängig machen; fragt vorher bei Einträgen, die sich seitdem geändert haben. Siehe [Rückgängig](file-operations.md#rückgängig) |
| `Clipboard COPY`, `CUT` | Dateien in die Zwischenablage kopieren bzw. ausschneiden |
| `Clipboard PASTE [TO=<Ordner>]` | Dateien, Text (`Clipboard.txt`) oder Bild (`Clipboard.png`) einfügen; ohne `TO` in den aktuellen Ordner |
| `Clipboard PASTELINK [TYPE=shortcut\|hard\|symbolic\|junction] [RELATIVE] [TO=<Ordner>]` | Verknüpfungen auf die Einträge der Zwischenablage anlegen; mit `TYPE` stattdessen [Hardlinks](links.md#hardlinks-anlegen) (nur Dateien auf demselben Laufwerk), [symbolische Links oder Junctions](links.md#symbolische-links-und-junctions-anlegen) (Junctions nur zu lokalen Ordnern). `RELATIVE`: symbolische Links mit relativem Ziel, wo möglich; nur mit `TYPE=symbolic` |
| `Clipboard COPYPATHS`, `COPYNAMES` | Volle Pfade bzw. Namen als Text kopieren, einer je Zeile |

- `Copy`, `Move`, `Delete` sowie `Clipboard COPY`, `CUT`, `COPYPATHS`, `COPYNAMES` nehmen auch Pfade als Werte ohne Namen, z. B. `Copy "C:\a.txt" "C:\b.txt" TO=D:\`, `Delete {selpaths}` oder, [relativ](#relative-pfade) zum Ordner des Listers, `Copy a.txt TO=sub`. Sonst wirken sie auf die Auswahl bzw. den Eintrag am Cursor. `COPYPATHS` und `COPYNAMES` kopieren so angegebene Werte als Text, ohne sie aufzulösen.
- `TO` bei `Copy` und `Move`:
  - Ein vorhandener Ordner nimmt die Einträge auf.
  - Bei genau einem Eintrag ist jeder andere Pfad sein neuer Pfad: ein neuer Name in einem vorhandenen Ordner oder eine vorhandene Datei, die ersetzt wird (der Job fragt vorher). `Move TO=neu.txt` benennt so den Eintrag am Cursor um.
  - Ein [relativer Pfad](#relative-pfade) gilt ab dem Ordner des Listers.
  - Ordner werden nicht angelegt. Ein fehlender Zielordner ist ein Fehler. Mit `\` am Ende meint `TO` immer einen Ordner: `Move TO=neu\` scheitert, wenn es keinen Ordner `neu` gibt, statt den Eintrag umzubenennen.
  - Der Pfad gilt genau wie geschrieben, auch mit [Punkt oder Leerzeichen am Ende](file-operations.md#namen-mit-punkt-oder-leerzeichen-am-ende): `TO=C:\one.` meint nicht den Ordner `C:\one`.
  - Meldet Windows, dass der Server oder das Laufwerk nicht erreichbar ist, scheitert der Befehl sofort mit „Server nicht erreichbar“ bzw. „Laufwerk nicht verbunden“ und dem Grund.
  - Nur die Groß- und Kleinschreibung eines Namens ändern geht mit `Move` nicht; dafür `Rename`.

### Jobs

| Befehl | Wirkung |
|---|---|
| `Jobs` | Die [Job-Fenster](file-operations.md#job-fenster) zeigen, wie ein Klick auf die Jobs in der Statusleiste: öffnet geschlossene Fenster laufender Jobs und von Jobs mit Fehlern wieder und holt alle nach vorn |
| `Jobs PAUSE [ID=<n>]`, `RESUME [ID=<n>]` | Alle Jobs anhalten bzw. fortsetzen, mit `ID` nur einen. Ein wartender Job behält seinen Platz in der Warteschlange und hält an, sobald er an der Reihe ist; die Jobs dahinter warten, bis er fortgesetzt wird |
| `Jobs ABORT [ID=<n>]` | Alle Jobs abbrechen, mit `ID` nur einen; was fertig ist, bleibt. Ab zwei Jobs kommt vorher eine Rückfrage; abgebrochen werden dann nur die Jobs, die es bei der Frage schon gab |
| `Jobs SKIP ID=<n>` | Wie „Überspringen“ im Job-Fenster: die Datei auslassen, die der Job gerade kopiert |
| `Jobs RETRY ID=<n>` | Wie „Fehlgeschlagene wiederholen“: wiederholen, was in einem beendeten Job fehlgeschlagen ist, als neuer Job mit neuer Nummer |
| `Jobs START ID=<n>` | Wie ▶ auf der Seite „Warteschlange“: einen wartenden Job sofort neben dem laufenden starten |
| `Jobs UP ID=<n>`, `DOWN ID=<n>` | Einen wartenden Job in seiner Warteschlange um einen Platz nach oben bzw. unten schieben |

Nach `ID=` schlägt die Befehlszeile die Jobs vor, auf die die Aktion passt, mit Nummer, Stand und Pfad. Eine unbekannte Nummer ist ein Fehler.

### Programme

| Befehl | Wirkung |
|---|---|
| `Run PATH=<Programm> [Parameter …] [DIR=<Ordner>] [ADMIN] [DIRECT] [EACH]` | Programm starten, ohne auf es zu warten |

- `PATH` ist Pflicht. `%VAR%` und `~` werden aufgelöst; ein [relativer Pfad](#relative-pfade) mit Ordneranteil gilt ab dem Ordner des Listers. Eine Webadresse wie `https://…` öffnet sich im Browser.
- Einen bloßen Namen wie `notepad.exe` sucht Windows, und zwar **zuerst im Arbeitsordner**: Liegt dort eine Datei dieses Namens, startet sie. Das vermeidet ein voller Pfad wie `%SystemRoot%\System32\cmd.exe`. Ein Dokument öffnet sich mit seinem Programm.
- Die Werte ohne Namen sind die Parameter, jeder einzeln gequotet; `{selpaths}` gibt einen je Datei.
- `DIR` ist der Arbeitsordner, standardmäßig der Ordner des Listers; in Suchergebnissen gibt es keinen Standard.
- `ADMIN` startet das Programm mit Administratorrechten (nach der UAC-Abfrage von Windows). PowerShell und Eingabeaufforderung beginnen dann in System32. Am besten mit vollem Pfad: Bei einem bloßen Namen bestimmen Einstellungen des eigenen Benutzerkontos mit, was startet. Auch mit vollem Pfad starten nur `.exe`, `.bat` und `.cmd` unabhängig von den Dateitypen des eigenen Kontos (siehe [Grenzen](admin.md#grenzen)).
- `DIRECT` startet das Programm als gewöhnlichen Prozess, nicht über die Windows-Shell. App-Aliase wie `wt.exe` (Windows Terminal) brauchen das. Dokumente öffnen sich damit nicht, und mit `ADMIN` geht es nicht. `wt` beachtet den Arbeitsordner nur mit dem Parameter `-d .`.
- `EACH` startet das Programm einmal je Eintrag, nacheinander. Ab einer bestimmten Zahl von Einträgen fragt DuxNav vorher (Einstellung „Vor dem Start eines Programms für viele Dateien fragen“, Standard 10). Der erste Fehler stoppt die übrigen Starts.
- Endet der Name des Programms, des Ziels einer Verknüpfung oder einer Datei unter den Parametern [auf Punkt oder Leerzeichen](file-operations.md#trotzdem-öffnen), startet `Run` nur, wenn die Einstellungen es erlauben. Ein Ordner mit so einem Namen kann nicht Arbeitsordner sein; dann mit `DIR` einen anderen nennen.
- Nennt eine Verknüpfung einen eigenen Arbeitsordner, gilt dieser, nicht `DIR`. Führt sie zu einer weiteren Verknüpfung, prüft DuxNav deren Ziel nicht.

Beispiele:

```
Run PATH=notepad.exe {file}
Run EACH PATH=magick.exe {file} {dir}\{name}.png
Run PATH="C:\Program Files\Microsoft VS Code\Code.exe" {selpaths}
Run PATH=%SystemRoot%\System32\cmd.exe DIR={source}
Run PATH=wt.exe DIRECT DIR={source} -d .
Run PATH=%SystemRoot%\regedit.exe ADMIN
```

### Tabs und Layout

| Befehl | Wirkung |
|---|---|
| `Tab NEW`, `DUPLICATE` | Neuer Tab mit dem aktuellen Ordner: hinter dem letzten bzw. direkt hinter dem aktuellen |
| `Tab CLOSE`, `CLOSEOTHERS` | Aktuellen Tab bzw. alle anderen schließen (der letzte Tab bleibt). `CLOSEOTHERS` lässt gesperrte Tabs offen; `CLOSE` fragt bei einem gesperrten Tab vorher, wenn die Einstellung [„Schließen eines gesperrten Tabs“](settings.md#tabs) das sagt |
| `Tab NEXT`, `PREV` | Nächster bzw. vorheriger Tab |
| `Tab QUESTION` | Zum nächsten Tab mit wartender Frage |
| `Tab SELECT` | Tab aktivieren; bei einem schon aktiven, mit erlaubten Änderungen gesperrten Tab: zurück in seinen Ordner |
| `Tab COPYTOOTHER`, `MOVETOOTHER` | Tab im anderen Lister öffnen bzw. dorthin verschieben |
| `Tab MOVE=left\|right\|first\|last` | Tab in seiner Leiste um eine Stelle oder an den Anfang bzw. das Ende verschieben; der aktuelle Tab bleibt aktuell. Ausgegraut, wenn der Tab schon dort steht |
| `Tab LOCK=off\|locked\|changes\|cycle` | Sperre: aus, gesperrt, gesperrt mit erlaubten Änderungen; `cycle` geht in dieser Reihenfolge im Kreis |
| `TabGroup SAVE [BOTH]` | Tabs dieses Listers (`BOTH`: beider Lister) als Gruppe speichern; fragt nach dem Namen |
| `TabGroup LOAD=<Name>` | Gruppe laden; fragt vorher, ob die bisherigen Tabs gespeichert werden sollen |
| `TabGroup RENAME=<Name>`, `DELETE=<Name>` | Gruppe umbenennen bzw. löschen. Wie `SAVE` ausgegraut, solange `tabgroups.json` [nicht lesbar](configuration.md#dateien-die-sich-nicht-lesen-lassen) ist; `LOAD` geht weiter |
| `Preset APPLY=<Name>` | [Ansichts-Preset](presets.md) auf den Tab anwenden: Ansicht, Spalten, Füllspalte, Sortierung und Gruppierung, soweit das Preset sie enthält. Nur ein Preset für diese Art von Ort; sonst sagt eine Meldung, für welchen Ort es ist |
| `Preset SAVE` | Ansicht, Spalten, Sortierung und Gruppierung des Tabs als Preset für diese Art von Ort speichern; fragt nach dem Namen und den Teilen |
| `Preset RENAME=<Name>`, `DELETE=<Name>` | Preset umbenennen bzw. löschen |

Namen von Gruppen und Presets werden ohne Rücksicht auf Groß- und Kleinschreibung verglichen. Ein unbekannter Name ergibt `not available here`.

### Ordnerbaum

| Befehl | Wirkung |
|---|---|
| `Tree OPEN [NEWTAB [BACKGROUND]] [OTHER]` | Knoten im aktiven Lister, in einem neuen Tab bzw. im anderen Lister öffnen |
| `Tree TOGGLE`, `REFRESH` | Knoten auf-/zuklappen, neu laden |
| `Tree RENAME` | Favorit oder Ordner umbenennen |
| `Tree DELETE [PERMANENT]` | Favorit entfernen, besuchten Server aus „Netzwerk“ entfernen oder Ordner löschen (in den Papierkorb bzw. endgültig) |
| `Tree CLEARSERVERS` | Alle besuchten Server aus „Netzwerk“ entfernen |
| `Tree COLLAPSEALL` | Alles zuklappen |
| `Tree FOLLOW=toggle\|on\|off` | Ob der Baum dem Lister folgt |

Im Baum wirken die Befehle auf den Knoten am Cursor bzw. den, dessen Menü offen ist. `Clipboard CUT`, `COPY`, `COPYPATHS` und `Favorite` ohne `PATH` nehmen seinen Ordner.

### Favoriten und Menüs

| Befehl | Wirkung |
|---|---|
| `Favorite TOGGLE\|ADD\|REMOVE [PATH=<Ordner>]` | Ordner zu den Favoriten hinzufügen bzw. entfernen; ohne `PATH` der aktuelle. Wie `MOVE` und `ICON` ausgegraut, solange [`favorites.json`](favorites.md#favoritesjson) nicht lesbar ist |
| `Favorite MOVE=up\|down [PATH=<Ordner>]` | Favoriten nach oben bzw. unten verschieben |
| `Favorite ICON [PATH=<Ordner>]` | Icon eines Favoriten wählen |
| `Favorite MENU` | Favoritenmenü (★) |
| `Favorite MANAGE [PATH=<Ordner>]` | [Seite „Favoriten“](favorites.md#seite-favoriten) des Panels „Einstellungen“ öffnen |
| `ContextMenu [TAB] [FOLDER] [EXTENDED]` | Kontextmenü dessen, worauf der Befehl wirkt: Eintrag, Ordner, Baumknoten. `TAB`: das Tab-Menü. `FOLDER`: immer das Menü des aktuellen Ordners. `EXTENDED`: mit den erweiterten Einträgen von Windows |

### Toolbars

| Befehl | Wirkung |
|---|---|
| `Toolbar NAME=<Name> [SHOW=toggle\|on\|off] [POSITION=top\|bottom] [ROW=same\|new] [ALIGN=left\|right]` | Die Toolbars dieses Namens ein- bzw. ausblenden, oben oder unten ins Fenster stellen, in die Zeile der Toolbar davor bzw. in eine eigene Zeile, links bzw. rechts ausgerichtet |
| `Toolbars […]` | [Seite „Toolbars“](toolbars.md#seite-toolbars) des Panels „Einstellungen“ öffnen; die Flags führen die Aktionen der Seite aus (bearbeiten, anlegen, entfernen, verschieben, zurücksetzen) |
| `Toolbars FOLD=collapse\|expand\|toggle\|all\|none` | Auf den Seiten „Toolbars“ und „Kontextmenü“: die Cursorzeile zu-, aufklappen oder umschalten, alle Zeilen zuklappen (`all`) bzw. alle aufklappen (`none`), siehe [Einklappen](toolbars.md#einklappen) |

### Einstellungen und Tasten

| Befehl | Wirkung |
|---|---|
| `Settings [CLOSE] [PAGE=<Seite>] [SEARCH=<Text>]` | [Panel „Einstellungen“](settings.md#panel-einstellungen) öffnen, auf einer Seite (`lister`, `tabs`, `tree`, `jobs`, `appearance`, `diagnostics`, `updates`, `system`, `backup`, `keyboard`, `mouse`, `toolbars`, `contextmenu`, `favorites`) oder mit einem Suchtext; `CLOSE` schließt es |
| `Settings <Pfad>=<Wert> …` | Eine Einstellung ändern, ohne das Panel zu öffnen, z. B. `Settings appearance.theme=dark,light` oder `Settings viewer.wrap=toggle`; für Buttons `toggle` oder `cycle`. Nicht zusammen mit `PAGE`, `SEARCH` oder `CLOSE`. Siehe [Einstellungen per Befehl](settings.md#einstellungen-per-befehl) |
| `Keymap [CLOSE\|CHANGE\|EDIT\|ADD\|REMOVE\|RESET\|MENU] [PAGE=keyboard\|mouse\|toggle]` | [Seiten „Tastatur“ und „Maus“](keymap.md#seiten-tastatur-und-maus) öffnen; die Flags führen die Aktionen der Seite auf der Cursorzeile aus |
| `Backup SAVE [TO=<Pfad>]` | Die Einstellungen in eine neue ZIP-Datei im [Ordner für Backups](backup.md#ordner) sichern; `TO` nimmt stattdessen einen vorhandenen Ordner oder einen neuen Dateinamen mit `.zip`. Eine vorhandene Datei wird nie ersetzt |
| `Backup RESTORE [FROM=<Pfad>] [ONLY=<Teil>,…]` | Die Einstellungen aus dem Backup unter dem Cursor bzw. dem ausgewählten wiederherstellen oder aus `FROM`; `ONLY` wählt [Teile](backup.md#teile) vor, z. B. `ONLY=keymap,toolbars`. Fragt vorher, sichert die jetzigen Einstellungen und startet DuxNav neu, siehe [Wiederherstellen](backup.md#wiederherstellen) |
| `CommandLine` | Befehlszeile öffnen |

### Diagnose und Information

| Befehl | Wirkung |
|---|---|
| `Diagnostics PPROF` | Seite des laufenden Profiling-Servers im Browser öffnen |
| `Diagnostics LOG` | `duxnav.log` mit dem Standardprogramm öffnen |
| `Diagnostics FOLDER [SHOW=log\|dump]` | Konfigurationsordner in einem neuen Tab öffnen, der Cursor auf dem Log bzw. dem neuesten Goroutine-Dump |
| `Diagnostics DUMP` | Einen Goroutine-Dump (wo jeder Teil des Programms gerade steht) in den Konfigurationsordner schreiben, siehe [Fehlersuche](troubleshooting.md#wenn-duxnav-hängt) |
| `About` | Dialog „Über DuxNav“: Version, Go-Version, Plattform, Link auf GitHub, Lizenz und der Stand der [Prüfung auf neue Versionen](updates.md) |
| `Update CHECK` | Dialog „Über DuxNav“ öffnen und sofort auf GitHub nach einem neueren Release sehen, auch bei ausgeschalteter Prüfung |
| `Update PAGE` | Seite des gefundenen neueren Releases im Browser öffnen; vor einem Fund die Liste aller Releases |
| `Update INSTALL` | Wie der Knopf „Update“: das neuere Release laden, DuxNav schließen, es installieren und neu starten; ist es schon geladen, wie „Jetzt neu starten“. Laufende Jobs fragen vorher. Ein Fehler, wenn kein neueres Release gefunden ist |

Siehe auch die [Seite „Diagnose“](settings.md#seite-diagnose) und [Updates](updates.md). Ein eigener Build prüft und installiert nie.

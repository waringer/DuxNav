[English](../en/keyboard.md) | Deutsch

# Tastatur und Maus

Die Standardbelegung von Tastatur und Maus. Die meisten Tasten und Klicks führen einen Befehl aus; welchen, steht unten unter [Standardbelegung](#standardbelegung). Die Tasten von Lister und Ordnerbaum und die meisten Klicks lassen sich in `keymap.json` oder auf den Seiten „Keyboard“ und „Mouse“ des Panels „Settings“ (Strg+K) ändern, siehe [Eigene Tasten und Klicks](keymap.md). Die Befehle selbst beschreibt [Befehle](commands.md).

Die Tasten innerhalb der Panels (Settings, Rename, Filter, Search, Toolbars) stehen bei den Panels selbst.

## Lister

| Taste / Maus | Aktion |
|---|---|
| ↑ ↓ Bild↑ Bild↓ Pos1 Ende | Cursor bewegen; mit Shift einen Bereich auswählen, mit Strg nur den Cursor bewegen |
| ← →, Shift+Mausrad | Spalten seitlich scrollen, wenn sie nicht passen; in List und den Icon-Ansichten eine Spalte bzw. Kachel weiter |
| Enter, Doppelklick | Ordner öffnen bzw. Datei mit ihrem Standardprogramm |
| Rücktaste, Alt+↑ | Übergeordneter Ordner |
| Alt+←, Alt+→, Maustasten 4/5 | Zurück / vor |
| F5 | Neu laden |
| Tippen | Schnellfilter (oder zum nächsten Namen springen, siehe [Schnellfilter](interface.md#schnellfilter)) |
| Esc | Schritt für Schritt: laufende Suche beenden (die Treffer bleiben); Schnellfilter leeren; laufende Ordnergrößen abbrechen; Panel „Search“ bzw. „Filter“ schließen; Auswahl leeren |
| Strg+A, Strg+I, Strg+Leertaste | Alles auswählen, Auswahl umkehren, Cursorzeile umschalten |
| Strg+Plus, Strg+Minus | Per Muster aus- bzw. abwählen; bei einem ungültigen Muster steht der Grund unter dem Feld |
| Strg+Shift+S | Dieselben Namen wie im anderen Lister auswählen |
| Strg+Shift+6, 5, 4, 3, 2, 1 | Ansicht Details, List, Power, Medium icons, Large icons, Extra large icons |
| Strg+Mausrad | Nächstgrößere bzw. -kleinere Ansicht (bis Huge icons, bis Details), `Set VIEW=larger` / `smaller` |
| F3 | [Viewer](viewer.md) ein/aus |
| Shift+F3 | Nächster [Modus des Viewers](viewer.md#modi): Auto, Text, Hex |
| Strg+H, Strg+Shift+H | Versteckte bzw. System-Dateien ein/aus |
| Strg+Alt+S | Größe der ausgewählten Ordner berechnen |
| Strg+F | [Panel „Search“](search.md#panel-search) unter der Liste |
| Strg+Shift+F | [Panel „Filter“](filter.md#panel-filter) unter der Liste |
| Strg+C, Strg+X, Strg+V | Kopieren, Ausschneiden, Einfügen (Dateien, Text oder Bild) |
| Strg+Einfg, Shift+Einfg | Kopieren, Einfügen |
| Strg+Shift+V | Als Verknüpfungen einfügen |
| Entf, Shift+Entf | In den Papierkorb / endgültig löschen (mit Nachfrage); im Papierkorb löschen beide endgültig |
| F2 | Umbenennen |
| Shift+F2 | [Panel „Rename“](rename.md#panel-rename) für die Auswahl |
| Langsamer Doppelklick auf einen ausgewählten Namen | Umbenennen |
| Strg+N | Neuer Ordner |
| Strg+Z | Rückgängig |
| Strg+J, Klick auf die Jobs in der Statusleiste | [Job-Fenster](file-operations.md#job-fenster) zeigen: geschlossene wieder öffnen, alle nach vorn holen |
| Shift+F10, Rechtsklick | Kontextmenü des Eintrags; auf der freien Fläche das Menü des Ordners. Mit Shift: erweiterte Einträge von Windows |
| Strg+Shift+P | Befehlszeile |
| Strg+, | Panel „Settings“ |
| Strg+K | Panel „Settings“, Seiten „Keyboard“ und „Mouse“ |
| Strg+Shift+B | Panel „Settings“, Seite „Toolbars“ |
| F1 | Dialog „About DuxNav“ |

### Spalten

| Maus | Aktion |
|---|---|
| Klick auf einen Spaltenkopf | Sortieren; erneuter Klick kehrt die Richtung um |
| Shift+Klick auf einen Spaltenkopf | Sortierstufe anhängen (bis zu drei) bzw. umkehren (`Set THEN=<Spalte>`) |
| Rechtsklick auf einen Spaltenkopf | Spalten wählen, „Group by this column“, „Fill width“, „Size column to fit“, „Size all columns to fit“, „Reset columns“ |
| Spaltenkopf ziehen | Spalte verschieben (Name bleibt vorn) |
| Rand eines Kopfes ziehen | Breite ändern |
| Doppelklick auf den Rand eines Kopfes | Diese Spalte an den Inhalt anpassen (`Column FIT=<Spalte>`) |
| Strg+Doppelklick auf den Rand eines Kopfes | Alle Spalten an den Inhalt anpassen (`Column FIT=all`) |
| Außerhalb der Spalte Name ziehen | Auswahl per Gummiband; Shift fügt hinzu, Strg kehrt um |

### Gruppen

| Maus | Aktion |
|---|---|
| Klick auf die Kopfzeile einer Gruppe | Gruppe [zu- bzw. aufklappen](grouping.md#auf--und-zuklappen); per Taste mit dem Befehl `Group`, der keine Standardtaste hat |
| Rechtsklick auf die Kopfzeile einer Gruppe | Menü: diese oder alle Gruppen zu- bzw. aufklappen, „Group by“ |

## Tabs und Layout

| Taste / Maus | Aktion |
|---|---|
| Tab | Anderer Lister |
| Strg+T, Strg+W | Kopie des aktuellen Tabs / Tab schließen |
| Strg+Tab, Strg+Shift+Tab | Nächster / vorheriger Tab |
| Alt+Shift+←, Alt+Shift+→ | Tab in seiner Leiste nach links / rechts verschieben (in der Liste) |
| Strg+Shift+Q | Nächster Tab mit Frage |
| Mittelklick auf einen Ordner / auf einen Tab | In einem Hintergrund-Tab öffnen / Tab schließen |
| Doppelklick auf die freie Tab-Leiste | Neuer Tab |
| Mausrad über der Tab-Leiste | Überlaufende Tab-Leiste blättern |
| Tab in den anderen Lister ziehen | Dorthin verschieben; mit Strg kopieren; Esc bricht ab |
| Klick auf den aktuellen Tab | Gesperrter Tab mit erlaubten Änderungen: zurück in seinen Ordner |
| F9, Strg+F9 | Zweiter Lister ein/aus, nebeneinander / übereinander |
| F8 | Ordnerbaum ein/aus |
| Strg+Shift+E | Fokus in den Ordnerbaum |

## Viewer

| Taste / Maus | Aktion |
|---|---|
| F3 | [Viewer](viewer.md) ein/aus (auch im Ordnerbaum) |
| Shift+F3 | Nächster Modus: Auto, Text, Hex (auch im Ordnerbaum) |
| Mausrad / Shift+Mausrad über dem Viewer | Text und Hex auf und ab / seitlich scrollen (seitlich nur ohne Umbruch, auch mit einem seitlichen Rad) |
| Klick auf „Auto“, „Text“, „Hex“ unten im Viewer | Modus wählen; die Liste behält den Fokus |
| Balken des Viewers ziehen | Größe ändern; bei „Between the lists“ verschiebt der Balken vor dem Viewer ihn |

## Pfadleiste und Favoriten

| Taste / Maus | Aktion |
|---|---|
| Strg+L, F4, Klick auf die freie Pfadleiste | Pfad bearbeiten |
| ↓ ↑, Tab oder →, Enter, Esc | Im Pfadeditor: Vorschlag wählen, übernehmen, hingehen, schließen |
| Klick auf ❯ | Unterordner dieses Segments (Mittelklick auf einen: Hintergrund-Tab) |
| Rechtsklick auf ← → | Verlauf |
| Klick auf ★ | Favoritenmenü |
| Rechtsklick auf ★, Strg+D | Aktuellen Ordner in die Favoriten aufnehmen bzw. entfernen |

## Ordnerbaum

| Taste / Maus | Aktion |
|---|---|
| Klick | Ordner im aktiven Lister öffnen |
| Doppelklick, Klick auf ▸ | Auf-/zuklappen |
| Mittelklick | In einem Hintergrund-Tab öffnen |
| ↑ ↓ ← →, Enter | Bewegen, zu-/aufklappen, öffnen |
| Tippen | Zum nächsten passenden Namen springen |
| F2 | Favorit oder Ordner umbenennen (keine Laufwerke, Server oder Freigaben) |
| Entf, Shift+Entf | Favorit entfernen; besuchten Server aus „Network“ entfernen; Ordner löschen (Papierkorb / endgültig) |
| Ziehen | Ordner kopieren, verschieben oder verknüpfen (Laufwerke nur verknüpfen) |
| F5 | Knoten neu laden |
| Strg+D | Ordner in die Favoriten aufnehmen bzw. entfernen |
| Strg+J | Job-Fenster zeigen |
| Shift+F10, Rechtsklick | Kontextmenü des Knotens |
| Esc, Tab, Strg+Shift+E | Fokus zurück in die Liste |

## Toolbars

Siehe auch [Toolbars](toolbars.md#toolbars-benutzen).

| Maus | Aktion |
|---|---|
| Klick auf einen Button | Seinen Befehl im aktiven Lister ausführen; ein Menü-Button oder der Pfeil eines geteilten Buttons öffnet sein Menü; `»` zeigt die Buttons, die nicht passen |
| Rechtsklick auf eine Toolbar | Toolbars ein- und ausblenden, Position, einen Button bearbeiten oder entfernen |
| Alt+Ziehen eines Buttons | Verschieben, auch auf eine andere Toolbar |
| Alt+Ziehen am Griff einer Toolbar | Die ganze Toolbar verschieben |
| Datei oder Ordner mit Alt auf eine Toolbar ziehen | Neuer Button, der sie öffnet |

## Job-Fenster

| Taste | Aktion |
|---|---|
| ← → bzw. Tab, Shift+Tab | Knopf unten wählen |
| Enter, Leertaste | Gewählten Knopf drücken |
| Esc | Fenster schließen (der Job läuft weiter) |
| Strg+Tab, Strg+Shift+Tab | Seiten Progress, Errors, Queue |
| ↑ ↓ Bild↑ Bild↓ Pos1 Ende | Fehlerliste scrollen; in der Queue einen Job wählen |
| Strg+↑, Strg+↓ (Queue) | Gewählten Job nach oben / unten |
| Strg+Enter, Entf (Queue) | Gewählten Job jetzt starten / abbrechen |

## Menüs

Gilt für alle Menüs, auch das Kontextmenü mit den Einträgen von Windows. Menüs haben keine Buchstabentasten.

| Taste | Aktion |
|---|---|
| ↑ ↓, Pos1 Ende | Eintrag wählen |
| Enter | Eintrag ausführen bzw. sein Untermenü öffnen |
| → | Untermenü öffnen |
| ←, Esc | Untermenü schließen; Esc im obersten Menü schließt das Menü |

## Eingabefelder

Gilt in allen Eingabefeldern: Pfadleiste, Filterfeld, Befehlszeile, Dialoge, Umbenennen in Liste und Baum, Tabellen der Einstellungen. Ein Text besteht dabei aus Teilen: Folgen von Buchstaben und Ziffern bzw. Folgen anderer Zeichen; Leerzeichen trennen nur. In `my-file_v2.txt` stoppt der Cursor vor `-`, `file`, `_`, `v2`, `.` und `txt`, in der Pfadleiste an `\`.

| Taste / Maus | Aktion |
|---|---|
| Strg+← / Strg+→ | An den Anfang des aktuellen bzw. vorigen / des nächsten Teils; mit Shift markieren |
| Strg+Rück / Strg+Entf | Bis zum vorigen / nächsten Stopp löschen; eine Markierung allein |
| Strg+Einfg / Shift+Einfg / Shift+Entf | Kopieren / Einfügen / Ausschneiden, wie Strg+C, Strg+V und Strg+X |
| Ende (beim Umbenennen) | Zuerst vor die Endung, ein zweites Ende ans Ende; mit Shift markieren |
| Pos1 (beim Umbenennen) | In der Endung zuerst an deren Anfang, ein zweites Pos1 an den Anfang des Namens; mit Shift markieren |
| Doppelklick (beim Umbenennen in der Liste) | Den Teil des Namens unter dem Mauszeiger wählen |

## Checkboxen in Dialogen

| Taste | Checkbox |
|---|---|
| Alt+M | „Multiple folders, one per line“ in „New folders“ |
| Alt+A | „Do this for all further conflicts of this job“ in „File already exists“ |
| Alt+V, Alt+C, Alt+S, Alt+G | „View“, „Columns“, „Sort“, „Group“ in „Save as preset“ |
| Alt+A, Leertaste | „Everything in the backup“ in „Restore settings“; die Tasten der einzelnen Teile stehen unter [Backup](backup.md#teile) |

## Standardbelegung

### Tasten im Lister

Diese Tasten führen Befehle aus. Fest und nicht änderbar sind Esc, die Rücktaste bei aktivem Filter und das Tippen.

| Taste | Befehl |
|---|---|
| ↑ ↓ ← → Bild↑ Bild↓ Pos1 Ende | `Cursor UP`, `DOWN`, `LEFT`, `RIGHT`, `PAGEUP`, `PAGEDOWN`, `HOME`, `END`; mit Shift dazu `EXTEND`, mit Strg `KEEPSEL` |
| Alt+↑, Rücktaste | `Go UP` |
| Alt+←, Browser-Zurück-Taste | `Go BACK` |
| Alt+→ | `Go FORWARD` |
| F5 | `Go REFRESH` |
| Strg+A | `Select ALL` |
| Strg+I | `Select INVERT` |
| Strg+Leertaste | `Select TOGGLE` |
| Strg+Shift+S | `Select SAMEASOTHER` |
| Strg+Plus | `Select PROMPT` |
| Strg+Minus | `Select PROMPT DESELECT` |
| Strg+F | `Search PANEL` |
| Strg+Shift+F | `Filter PANEL` |
| Strg+Shift+1, 2, 3, 4, 5, 6 | `Set VIEW=xlarge`, `large`, `medium`, `power`, `list`, `details` (`huge` hat keine Standardtaste) |
| F3 | `Set VIEWER=toggle` |
| Shift+F3 | `Set VIEWERMODE=cycle` |
| Strg+H | `Set HIDDEN=toggle` |
| Strg+Shift+H | `Set SYSTEM=toggle` |
| F9 | `Set DUAL=toggle` |
| Strg+F9 | `Set HORIZONTAL=toggle` |
| F8 | `Set TREE=toggle` |
| Tab | `Focus OTHER` |
| Strg+Shift+E | `Focus TREE` |
| F4, Strg+L | `Focus PATH` |
| Strg+Alt+S | `Sizes` |
| Strg+Shift+P | `CommandLine` |
| Enter | `Open` |
| Strg+C, Strg+Einfg | `Clipboard COPY` |
| Strg+X | `Clipboard CUT` |
| Strg+V, Shift+Einfg | `Clipboard PASTE` |
| Strg+Shift+V | `Clipboard PASTELINK` |
| Entf | `Delete` |
| Shift+Entf | `Delete PERMANENT` |
| F2 | `Rename` |
| Shift+F2 | `Rename PANEL` |
| Strg+N | `CreateFolder` |
| Strg+Z | `Undo` |
| Strg+T | `Tab DUPLICATE` |
| Strg+W | `Tab CLOSE` |
| Strg+Tab, Strg+Shift+Tab | `Tab NEXT`, `Tab PREV` |
| Alt+Shift+←, Alt+Shift+→ | `Tab MOVE=left`, `Tab MOVE=right` |
| Strg+Shift+Q | `Tab QUESTION` |
| Strg+D | `Favorite TOGGLE` |
| Strg+J | `Jobs` |
| Strg+K | `Keymap` |
| Strg+Shift+B | `Toolbars` |
| Strg+, | `Settings` |
| F1 | `About` |
| Shift+F10 | `ContextMenu` |

`Restore` (aus dem Papierkorb) und `Delete RECYCLEBIN` (leeren) haben keine Standardtaste.

### Tasten im Ordnerbaum

Sie wirken auf den Knoten am Cursor. Das Tippen zum Springen ist fest.

| Taste | Befehl |
|---|---|
| ↑ ↓ ← → Bild↑ Bild↓ Pos1 Ende | `Cursor UP`, `DOWN`, `LEFT`, `RIGHT`, `PAGEUP`, `PAGEDOWN`, `HOME`, `END` |
| Enter | `Tree OPEN` |
| Esc, Tab, Strg+Shift+E | `Focus LIST` |
| F2 | `Tree RENAME` |
| F5 | `Tree REFRESH` |
| F8 | `Set TREE=toggle` |
| F3 | `Set VIEWER=toggle` |
| Shift+F3 | `Set VIEWERMODE=cycle` |
| Shift+F10 | `ContextMenu` |
| Entf | `Tree DELETE` |
| Shift+Entf | `Tree DELETE PERMANENT` |
| Strg+D | `Favorite TOGGLE` |
| Strg+J | `Jobs` |
| Strg+K | `Keymap` |
| Strg+Shift+B | `Toolbars` |
| Strg+, | `Settings` |
| F1 | `About` |

### Maus

Klicks wirken auf den angeklickten Eintrag, Tab bzw. Ordner, nicht auf den Cursor. Die erste Spalte ist der Name in `keymap.json`, die zweite der auf der Seite „Mouse“.

| Ziel | Auf der Seite „Mouse“ | Klick | Befehl |
|---|---|---|---|
| `Lister` (überall über einem Lister) | Lister | `Button4`, `Button5` | `Go BACK`, `Go FORWARD` |
| `ListEntry` | List entry | `DoubleClick` | `Open` |
| | | `MiddleClick` (auf einen Ordner) | `Open NEWTAB BACKGROUND` |
| | | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `ListBackground` (freie Fläche der Liste) | List background | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` (Menü des Ordners) |
| `TreeFolder` | Tree folder | `Click` | `Tree OPEN` |
| | | `DoubleClick` | `Tree TOGGLE` |
| | | `MiddleClick` | `Tree OPEN NEWTAB BACKGROUND` |
| | | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `TreeBackground` | Tree background | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `Tab` | Tab | `MiddleClick` | `Tab CLOSE` |
| | | `RightClick` | `ContextMenu TAB` |
| `TabBar` (freie Fläche der Tab-Leiste) | Tab bar | `DoubleClick` | `Tab NEW` |
| | | `RightClick` | `ContextMenu TAB` |
| `Back`, `Forward` | Back ←, Forward → | `Click` | `Go BACK`, `Go FORWARD` |
| | | `RightClick` | `Go BACK MENU`, `Go FORWARD MENU` (Verlauf) |
| `Up`, `Refresh` | Up ↑, Refresh ⟳ | `Click` | `Go UP`, `Go REFRESH` |
| `Favorites` (★) | Favorites ★ | `Click` | `Favorite MENU` |
| | | `RightClick` | `Favorite TOGGLE` |

Klicks ohne Befehl in dieser Tabelle lassen sich ebenfalls belegen, ebenso `Button4` und `Button5` auf jedem Ziel. Die Standardbelegung gilt mit jedem Modifier, außer beim Doppelklick auf einen Eintrag (Strg und Shift ändern dort die Auswahl) und beim Rechtsklick in Liste und Baum (Shift zeigt das erweiterte Menü).

**Fest** und nicht änderbar:
- Ein Klick auf einen Eintrag, auch mit Strg oder Shift (Auswahl), sowie Klicken und Ziehen auf der freien Fläche der Liste (Auswahl, Gummiband).
- Klick und Rechtsklick auf die Kopfzeile einer Gruppe.
- Ein Klick auf einen Tab (wählen, ziehen), auf × und + sowie auf ▸ im Baum.
- Ziehen, das Drop-Menü, die Spaltenköpfe, das Mausrad und das Umbenennen per langsamem Doppelklick.
- Pfadleiste, Statusleiste und Toolbars.

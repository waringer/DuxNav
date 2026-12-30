[English](../en/keyboard.md) | Deutsch

# Tastatur und Maus

Die Standardbelegung von Tastatur und Maus. Die meisten Tasten und Klicks führen einen Befehl aus; welchen, steht unten unter [Standardbelegung](#standardbelegung). Die Tasten von Lister und Ordnerbaum und die meisten Klicks lassen sich in `keymap.json` oder auf den Seiten „Tastatur“ und „Maus“ des Panels „Einstellungen“ (Strg+K) ändern, siehe [Eigene Tasten und Klicks](keymap.md). Die Befehle selbst beschreibt [Befehle](commands.md).

Die Tasten innerhalb der Panels (Einstellungen, Umbenennen, Filter, Suche, Toolbars) stehen bei den Panels selbst.

Menüs, Tooltips und die Seite „Tastatur“ nennen Tasten in der [Sprache](language.md) der Oberfläche, auf Deutsch also „Strg+Umschalt+V“; Pfeil- und Bildtasten heißen dort „Oben“, „Unten“, „Links“, „Rechts“, „Bild auf“ und „Bild ab“. In `keymap.json` heißen sie immer englisch (`Ctrl+Shift+V`).

## Lister

| Taste / Maus | Aktion |
|---|---|
| ↑ ↓ Bild↑ Bild↓ Pos1 Ende | Cursor bewegen; mit Umschalt einen Bereich auswählen, mit Strg nur den Cursor bewegen |
| ← →, Umschalt+Mausrad | Spalten seitlich scrollen, wenn sie nicht passen; in „Liste“ und den Icon-Ansichten eine Spalte bzw. Kachel weiter |
| Eingabe, Doppelklick | Ordner öffnen bzw. Datei mit ihrem Standardprogramm |
| Rücktaste, Alt+↑ | Übergeordneter Ordner |
| Alt+←, Alt+→, Maustasten 4/5 | Zurück / vor |
| F5 | Neu laden |
| Tippen | Schnellfilter (oder zum nächsten Namen springen, siehe [Schnellfilter](interface.md#schnellfilter)) |
| Esc | Schritt für Schritt: laufende Suche beenden (die Treffer bleiben); Schnellfilter leeren; laufende Ordnergrößen abbrechen; Panel „Suche“ bzw. „Filter“ schließen; Auswahl leeren |
| Strg+A, Strg+I, Strg+Leertaste | Alles auswählen, Auswahl umkehren, Cursorzeile umschalten |
| Strg+Plus, Strg+Minus | Per Muster aus- bzw. abwählen; bei einem ungültigen Muster steht der Grund unter dem Feld |
| Strg+Umschalt+S | Dieselben Namen wie im anderen Lister auswählen |
| Strg+Umschalt+6, 5, 4, 3, 2, 1 | Ansicht Details, Liste, Power, Mittelgroße Icons, Große Icons, Sehr große Icons |
| Strg+Mausrad | Nächstgrößere bzw. -kleinere Ansicht (bis Riesige Icons, bis Details), `Set VIEW=larger` / `smaller` |
| F3 | [Viewer](viewer.md) ein/aus |
| Umschalt+F3 | Nächster [Modus des Viewers](viewer.md#modi): Auto, Text, Hex |
| Strg+H, Strg+Umschalt+H | Versteckte bzw. System-Dateien ein/aus |
| Strg+Alt+S | Größe der ausgewählten Ordner berechnen |
| Strg+F | [Panel „Suche“](search.md#panel-suche) unter der Liste |
| Strg+Umschalt+F | [Panel „Filter“](filter.md#panel-filter) unter der Liste |
| Strg+C, Strg+X, Strg+V | Kopieren, Ausschneiden, Einfügen (Dateien, Text oder Bild) |
| Strg+Einfg, Umschalt+Einfg | Kopieren, Einfügen |
| Strg+Umschalt+V | Als Verknüpfungen einfügen |
| Entf, Umschalt+Entf | In den Papierkorb / endgültig löschen (mit Nachfrage); im Papierkorb löschen beide endgültig |
| F2 | Umbenennen |
| Umschalt+F2 | [Panel „Umbenennen“](rename.md#panel-umbenennen) für die Auswahl |
| Langsamer Doppelklick auf einen ausgewählten Namen | Umbenennen |
| Strg+N | Neuer Ordner |
| Strg+Z | Rückgängig |
| Strg+J, Klick auf die Jobs in der Statusleiste | [Job-Fenster](file-operations.md#job-fenster) zeigen: geschlossene wieder öffnen, alle nach vorn holen |
| Umschalt+F10, Rechtsklick | Kontextmenü des Eintrags; auf der freien Fläche das Menü des Ordners. Mit Umschalt: erweiterte Einträge von Windows |
| Strg+Umschalt+P | Befehlszeile |
| Strg+, | Panel „Einstellungen“ |
| Strg+K | Panel „Einstellungen“, Seiten „Tastatur“ und „Maus“ |
| Strg+Umschalt+B | Panel „Einstellungen“, Seite „Toolbars“ |
| F1 | Dialog „Über DuxNav“ |

### Spalten

| Maus | Aktion |
|---|---|
| Klick auf einen Spaltenkopf | Sortieren; erneuter Klick kehrt die Richtung um |
| Umschalt+Klick auf einen Spaltenkopf | Sortierstufe anhängen (bis zu drei) bzw. umkehren (`Set THEN=<Spalte>`) |
| Rechtsklick auf einen Spaltenkopf | Spalten wählen, „Nach dieser Spalte gruppieren“, „Breite ausfüllen“, „Spaltenbreite anpassen“, „Alle Spaltenbreiten anpassen“, „Spalten zurücksetzen“ |
| Spaltenkopf ziehen | Spalte verschieben (Name bleibt vorn) |
| Rand eines Kopfes ziehen | Breite ändern |
| Doppelklick auf den Rand eines Kopfes | Diese Spalte an den Inhalt anpassen (`Column FIT=<Spalte>`) |
| Strg+Doppelklick auf den Rand eines Kopfes | Alle Spalten an den Inhalt anpassen (`Column FIT=all`) |
| Außerhalb der Spalte Name ziehen | Auswahl per Gummiband; Umschalt fügt hinzu, Strg kehrt um |

### Gruppen

| Maus | Aktion |
|---|---|
| Klick auf die Kopfzeile einer Gruppe | Gruppe [zu- bzw. aufklappen](grouping.md#auf--und-zuklappen); per Taste mit dem Befehl `Group`, der keine Standardtaste hat |
| Rechtsklick auf die Kopfzeile einer Gruppe | Menü: diese oder alle Gruppen zu- bzw. aufklappen, „Gruppieren nach“ |

## Tabs und Layout

| Taste / Maus | Aktion |
|---|---|
| Tab | Anderer Lister |
| Strg+T, Strg+W | Kopie des aktuellen Tabs / Tab schließen |
| Strg+Tab, Strg+Umschalt+Tab | Nächster / vorheriger Tab |
| Alt+Umschalt+←, Alt+Umschalt+→ | Tab in seiner Leiste nach links / rechts verschieben (in der Liste) |
| Strg+Umschalt+Q | Nächster Tab mit Frage |
| Mittelklick auf einen Ordner / auf einen Tab | In einem Hintergrund-Tab öffnen / Tab schließen |
| Doppelklick auf die freie Tab-Leiste | Neuer Tab |
| Mausrad über der Tab-Leiste | Überlaufende Tab-Leiste blättern |
| Tab in den anderen Lister ziehen | Dorthin verschieben; mit Strg kopieren; Esc bricht ab |
| Klick auf den aktuellen Tab | Gesperrter Tab mit erlaubten Änderungen: zurück in seinen Ordner |
| F9, Strg+F9 | Zweiter Lister ein/aus, nebeneinander / übereinander |
| F8 | Ordnerbaum ein/aus |
| Strg+Umschalt+E | Fokus in den Ordnerbaum |

## Viewer

| Taste / Maus | Aktion |
|---|---|
| F3 | [Viewer](viewer.md) ein/aus (auch im Ordnerbaum) |
| Umschalt+F3 | Nächster Modus: Auto, Text, Hex (auch im Ordnerbaum) |
| Mausrad / Umschalt+Mausrad über dem Viewer | Text und Hex auf und ab / seitlich scrollen (seitlich nur ohne Umbruch, auch mit einem seitlichen Rad) |
| Klick auf „Auto“, „Text“, „Hex“ unten im Viewer | Modus wählen; die Liste behält den Fokus |
| Balken des Viewers ziehen | Größe ändern; bei „Zwischen den Listen“ verschiebt der Balken vor dem Viewer ihn |

## Pfadleiste und Favoriten

| Taste / Maus | Aktion |
|---|---|
| Strg+L, F4, Klick auf die freie Pfadleiste | Pfad bearbeiten |
| ↓ ↑, Tab oder →, Eingabe, Esc | Im Pfadeditor: Vorschlag wählen, übernehmen, hingehen, schließen |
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
| ↑ ↓ ← →, Eingabe | Bewegen, zu-/aufklappen, öffnen |
| Tippen | Zum nächsten passenden Namen springen |
| F2 | Favorit oder Ordner umbenennen (keine Laufwerke, Server oder Freigaben) |
| Entf, Umschalt+Entf | Favorit entfernen; besuchten Server aus „Netzwerk“ entfernen; Ordner löschen (Papierkorb / endgültig) |
| Ziehen | Ordner kopieren, verschieben oder verknüpfen (Laufwerke nur verknüpfen) |
| F5 | Knoten neu laden |
| Strg+D | Ordner in die Favoriten aufnehmen bzw. entfernen |
| Strg+J | Job-Fenster zeigen |
| Umschalt+F10, Rechtsklick | Kontextmenü des Knotens |
| Esc, Tab, Strg+Umschalt+E | Fokus zurück in die Liste |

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
| ← → bzw. Tab, Umschalt+Tab | Knopf unten wählen |
| Eingabe, Leertaste | Gewählten Knopf drücken |
| Esc | Fenster schließen (der Job läuft weiter) |
| Strg+Tab, Strg+Umschalt+Tab | Seiten „Fortschritt“, „Fehler“, „Warteschlange“ |
| ↑ ↓ Bild↑ Bild↓ Pos1 Ende | Fehlerliste scrollen; in der Warteschlange einen Job wählen |
| Strg+↑, Strg+↓ (Warteschlange) | Gewählten Job nach oben / unten |
| Strg+Eingabe, Entf (Warteschlange) | Gewählten Job jetzt starten / abbrechen |

## Menüs

Gilt für alle Menüs, auch das Kontextmenü mit den Einträgen von Windows. Menüs haben keine Buchstabentasten.

| Taste | Aktion |
|---|---|
| ↑ ↓, Pos1 Ende | Eintrag wählen |
| Eingabe | Eintrag ausführen bzw. sein Untermenü öffnen |
| → | Untermenü öffnen |
| ←, Esc | Untermenü schließen; Esc im obersten Menü schließt das Menü |

## Eingabefelder

Gilt in allen Eingabefeldern: Pfadleiste, Filterfeld, Befehlszeile, Dialoge, Umbenennen in Liste und Baum, Tabellen der Einstellungen. Ein Text besteht dabei aus Teilen: Folgen von Buchstaben und Ziffern bzw. Folgen anderer Zeichen; Leerzeichen trennen nur. In `my-file_v2.txt` stoppt der Cursor vor `-`, `file`, `_`, `v2`, `.` und `txt`, in der Pfadleiste an `\`.

| Taste / Maus | Aktion |
|---|---|
| Strg+← / Strg+→ | An den Anfang des aktuellen bzw. vorigen / des nächsten Teils; mit Umschalt markieren |
| Strg+Rück / Strg+Entf | Bis zum vorigen / nächsten Stopp löschen; eine Markierung allein |
| Strg+Einfg / Umschalt+Einfg / Umschalt+Entf | Kopieren / Einfügen / Ausschneiden, wie Strg+C, Strg+V und Strg+X |
| Ende (beim Umbenennen) | Zuerst vor die Endung, ein zweites Ende ans Ende; mit Umschalt markieren |
| Pos1 (beim Umbenennen) | In der Endung zuerst an deren Anfang, ein zweites Pos1 an den Anfang des Namens; mit Umschalt markieren |
| Doppelklick (beim Umbenennen in der Liste) | Den Teil des Namens unter dem Mauszeiger wählen |

## Checkboxen in Dialogen

| Taste | Checkbox |
|---|---|
| Alt+M | „Mehrere Ordner, einer pro Zeile“ in „Neue Ordner“ |
| Alt+A | „Für alle weiteren Konflikte dieses Jobs“ in „Datei ist schon vorhanden“ |
| Alt+V, Alt+C, Alt+S, Alt+G | „Ansicht“, „Spalten“, „Sortierung“, „Gruppierung“ in „Als Preset speichern“ |
| Alt+A, Leertaste | „Alles im Backup“ in „Einstellungen wiederherstellen“; die Tasten der einzelnen Teile stehen unter [Backup](backup.md#teile) |

## Standardbelegung

### Tasten im Lister

Diese Tasten führen Befehle aus. Fest und nicht änderbar sind Esc, die Rücktaste bei aktivem Filter und das Tippen.

| Taste | Befehl |
|---|---|
| ↑ ↓ ← → Bild↑ Bild↓ Pos1 Ende | `Cursor UP`, `DOWN`, `LEFT`, `RIGHT`, `PAGEUP`, `PAGEDOWN`, `HOME`, `END`; mit Umschalt dazu `EXTEND`, mit Strg `KEEPSEL` |
| Alt+↑, Rücktaste | `Go UP` |
| Alt+←, Browser-Zurück-Taste | `Go BACK` |
| Alt+→ | `Go FORWARD` |
| F5 | `Go REFRESH` |
| Strg+A | `Select ALL` |
| Strg+I | `Select INVERT` |
| Strg+Leertaste | `Select TOGGLE` |
| Strg+Umschalt+S | `Select SAMEASOTHER` |
| Strg+Plus | `Select PROMPT` |
| Strg+Minus | `Select PROMPT DESELECT` |
| Strg+F | `Search PANEL` |
| Strg+Umschalt+F | `Filter PANEL` |
| Strg+Umschalt+1, 2, 3, 4, 5, 6 | `Set VIEW=xlarge`, `large`, `medium`, `power`, `list`, `details` (`huge` hat keine Standardtaste) |
| F3 | `Set VIEWER=toggle` |
| Umschalt+F3 | `Set VIEWERMODE=cycle` |
| Strg+H | `Set HIDDEN=toggle` |
| Strg+Umschalt+H | `Set SYSTEM=toggle` |
| F9 | `Set DUAL=toggle` |
| Strg+F9 | `Set HORIZONTAL=toggle` |
| F8 | `Set TREE=toggle` |
| Tab | `Focus OTHER` |
| Strg+Umschalt+E | `Focus TREE` |
| F4, Strg+L | `Focus PATH` |
| Strg+Alt+S | `Sizes` |
| Strg+Umschalt+P | `CommandLine` |
| Eingabe | `Open` |
| Strg+C, Strg+Einfg | `Clipboard COPY` |
| Strg+X | `Clipboard CUT` |
| Strg+V, Umschalt+Einfg | `Clipboard PASTE` |
| Strg+Umschalt+V | `Clipboard PASTELINK` |
| Entf | `Delete` |
| Umschalt+Entf | `Delete PERMANENT` |
| F2 | `Rename` |
| Umschalt+F2 | `Rename PANEL` |
| Strg+N | `CreateFolder` |
| Strg+Z | `Undo` |
| Strg+T | `Tab DUPLICATE` |
| Strg+W | `Tab CLOSE` |
| Strg+Tab, Strg+Umschalt+Tab | `Tab NEXT`, `Tab PREV` |
| Alt+Umschalt+←, Alt+Umschalt+→ | `Tab MOVE=left`, `Tab MOVE=right` |
| Strg+Umschalt+Q | `Tab QUESTION` |
| Strg+D | `Favorite TOGGLE` |
| Strg+J | `Jobs` |
| Strg+K | `Keymap` |
| Strg+Umschalt+B | `Toolbars` |
| Strg+, | `Settings` |
| F1 | `About` |
| Umschalt+F10 | `ContextMenu` |

`Restore` (aus dem Papierkorb) und `Delete RECYCLEBIN` (leeren) haben keine Standardtaste.

### Tasten im Ordnerbaum

Sie wirken auf den Knoten am Cursor. Das Tippen zum Springen ist fest.

| Taste | Befehl |
|---|---|
| ↑ ↓ ← → Bild↑ Bild↓ Pos1 Ende | `Cursor UP`, `DOWN`, `LEFT`, `RIGHT`, `PAGEUP`, `PAGEDOWN`, `HOME`, `END` |
| Eingabe | `Tree OPEN` |
| Esc, Tab, Strg+Umschalt+E | `Focus LIST` |
| F2 | `Tree RENAME` |
| F5 | `Tree REFRESH` |
| F8 | `Set TREE=toggle` |
| F3 | `Set VIEWER=toggle` |
| Umschalt+F3 | `Set VIEWERMODE=cycle` |
| Umschalt+F10 | `ContextMenu` |
| Entf | `Tree DELETE` |
| Umschalt+Entf | `Tree DELETE PERMANENT` |
| Strg+D | `Favorite TOGGLE` |
| Strg+J | `Jobs` |
| Strg+K | `Keymap` |
| Strg+Umschalt+B | `Toolbars` |
| Strg+, | `Settings` |
| F1 | `About` |

### Maus

Klicks wirken auf den angeklickten Eintrag, Tab bzw. Ordner, nicht auf den Cursor. Die erste Spalte ist der Name in `keymap.json`, die zweite der auf der Seite „Maus“.

| Ziel | Auf der Seite „Maus“ | Klick | Befehl |
|---|---|---|---|
| `Lister` (überall über einem Lister) | Lister | `Button4`, `Button5` | `Go BACK`, `Go FORWARD` |
| `ListEntry` | Listeneintrag | `DoubleClick` | `Open` |
| | | `MiddleClick` (auf einen Ordner) | `Open NEWTAB BACKGROUND` |
| | | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `ListBackground` (freie Fläche der Liste) | Listenhintergrund | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` (Menü des Ordners) |
| `TreeFolder` | Baumordner | `Click` | `Tree OPEN` |
| | | `DoubleClick` | `Tree TOGGLE` |
| | | `MiddleClick` | `Tree OPEN NEWTAB BACKGROUND` |
| | | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `TreeBackground` | Baumhintergrund | `RightClick`, `Shift+RightClick` | `ContextMenu`, `ContextMenu EXTENDED` |
| `Tab` | Tab | `MiddleClick` | `Tab CLOSE` |
| | | `RightClick` | `ContextMenu TAB` |
| `TabBar` (freie Fläche der Tab-Leiste) | Tab-Leiste | `DoubleClick` | `Tab NEW` |
| | | `RightClick` | `ContextMenu TAB` |
| `Back`, `Forward` | Zurück ←, Vorwärts → | `Click` | `Go BACK`, `Go FORWARD` |
| | | `RightClick` | `Go BACK MENU`, `Go FORWARD MENU` (Verlauf) |
| `Up`, `Refresh` | Übergeordnet ↑, Aktualisieren ⟳ | `Click` | `Go UP`, `Go REFRESH` |
| `Favorites` (★) | Favoriten ★ | `Click` | `Favorite MENU` |
| | | `RightClick` | `Favorite TOGGLE` |

Klicks ohne Befehl in dieser Tabelle lassen sich ebenfalls belegen, ebenso `Button4` und `Button5` auf jedem Ziel. Die Standardbelegung gilt mit jedem Modifier, außer beim Doppelklick auf einen Eintrag (Strg und Umschalt ändern dort die Auswahl) und beim Rechtsklick in Liste und Baum (Umschalt zeigt das erweiterte Menü).

**Fest** und nicht änderbar:
- Ein Klick auf einen Eintrag, auch mit Strg oder Umschalt (Auswahl), sowie Klicken und Ziehen auf der freien Fläche der Liste (Auswahl, Gummiband).
- Klick und Rechtsklick auf die Kopfzeile einer Gruppe.
- Ein Klick auf einen Tab (wählen, ziehen), auf × und + sowie auf ▸ im Baum.
- Ziehen, das Drop-Menü, die Spaltenköpfe, das Mausrad und das Umbenennen per langsamem Doppelklick.
- Pfadleiste, Statusleiste und Toolbars.

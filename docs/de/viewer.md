[English](../en/viewer.md) | Deutsch

# Viewer

Der Viewer ist ein Panel, das die Datei am Cursor des aktiven Listers zeigt: Bilder als Bild, andere Dateien als Text oder Hex. **F3** (Befehl `Set VIEWER=toggle`, Button „Viewer“ in der Standard-Toolbar „View“) öffnet und schließt ihn.

## Was er zeigt

Der Viewer folgt dem Cursor des aktiven Listers. Er wartet, bis der Cursor einen Moment auf einer Datei steht, damit schnelles Scrollen nicht jede Datei lädt. Antwortet ein Netzlaufwerk nicht, erscheinen Dateien auf anderen Laufwerken trotzdem.

- **Bilder** (JPEG, PNG, GIF (erstes Bild), BMP, TIFF, WebP) werden ins Panel eingepasst und zentriert, nie vergrößert; Fotos vom Handy werden richtig herum gedreht. Darunter: Name, Größe in Pixeln und Dateigröße. Dateien über 256 MB und Bilder über 100 Megapixel werden nicht gezeigt.
- **Text:** Alle anderen Dateien werden als Text gelesen, in einer Schrift mit fester Breite, Tabs auf 4 Zeichen. Die Kodierung wird erkannt wie bei der [Inhaltssuche](search.md#inhaltssuche): ein BOM (UTF-8, UTF-16 LE/BE), sonst UTF-8, wenn gültig, sonst Windows-1252. Darunter: Name, Kodierung, Zahl der Zeilen und Größe.
  - Große Dateien werden nur bis zur Einstellung „Höchstens gelesener Text“ gelesen (Standard 1 MB); die Infozeile sagt dann, wie viel zu sehen ist.
  - Mit „Zeilen umbrechen“ (Standard an) brechen lange Zeilen an der Breite des Panels um. Aus laufen sie nach rechts weiter; Umschalt+Mausrad, ein seitliches Rad und eine Bildlaufleiste unten scrollen seitlich.
- **Hex:** 16 Bytes je Zeile mit dem Offset, die Bytes in zwei Gruppen und die Zeichen in Windows-1252 („.“ für nicht druckbare Zeichen). Es zeigt die ganze Datei, auch eine sehr große, ohne Warten: Gelesen wird nur der sichtbare Teil.
- **Als Administrator geöffnete Ordner:** In einem [als Administrator geöffneten Ordner](interface.md#ordner-ohne-zugriff) liest der Viewer mit Administratorrechten, ohne weitere UAC-Abfrage. Dateien, die ein anderes Programm gesperrt hat, bleiben auch dort unlesbar.
- **Hinweise statt Fehler:** Ordner, Dateien, die nur online liegen (sie werden nicht heruntergeladen), Bilder, die sich nicht lesen lassen, „Dieser PC“ und der Papierkorb zeigen einen Hinweis im Panel.

Das Mausrad scrollt Text und Hex. Das Panel nimmt keinen Fokus und keine Tasten; die Liste behält den Fokus, auch beim Klick auf die Buttons. Einen Zoom gibt es nicht.

## Modi

Die Buttons **Auto**, **Text** und **Hex** rechts in der Infozeile wählen den Modus; ebenso **Umschalt+F3** (`Set VIEWERMODE=cycle`, im Kreis) und `Set VIEWERMODE=auto|text|hex`.

| Modus | Zeigt |
|---|---|
| Auto | Bilder als Bild, Binärdateien als Hex, alles andere als Text. Eine Datei mit einem NUL-Byte in den ersten 8 KB gilt als binär |
| Text | Jede Datei als Text, ohne Erkennung von Binärdateien (UTF-8, wenn gültig, sonst Windows-1252); Steuerzeichen als „·“ |
| Hex | Jede Datei als Hex |

Der Modus gilt für alle folgenden Dateien, bis man ihn ändert, und bleibt nach einem Neustart.

## Ort

Die Einstellung „Platz des Viewers“ (Seite „Lister“ der [Einstellungen](settings.md#viewer), `Settings viewer.position=…`) bestimmt, wo das Panel steht. Die Standard-Toolbar „View“ hat dafür im Menü von „Zweiter Lister“ das Untermenü „Position des Viewers“; der aktuelle Ort hat einen Haken.

| Ort | `viewer.position` | Wo |
|---|---|---|
| Unter den Listen | `bottom` (Standard) | Ein Streifen unter den Listern über die ganze Breite |
| Zwischen den Listen | `between` | Zwischen den beiden Listern: nebeneinander eine Spalte, übereinander ein Streifen. Er nimmt seinen Platz beiden Listern zu gleichen Teilen; schließt er, sind sie wie vorher. Der Balken vor dem Viewer verschiebt ihn, der danach ändert seine Größe. Mit nur einem Lister steht er darunter |
| Rechts von den Listen | `right` | Eine Spalte rechts der Lister |
| Links von den Listen | `left` | Eine Spalte zwischen Ordnerbaum und Listern |
| Anstelle der anderen Liste | `other` | Das Fenster wird wie für zwei Lister geteilt, und der Viewer nimmt den Platz des anderen Listers ein, solange er offen ist. Der andere Lister kann so lange nicht aktiv werden; schließt der Viewer, sind beide Lister wie vorher |

Den Balken ziehen ändert die Größe. Breite (links, rechts) und Höhe (unten) werden getrennt gemerkt, und ob der Viewer offen ist, bleibt nach einem Neustart. Ändert sich die Größe des Panels, skaliert das Bild sofort und wird kurz danach in der neuen Größe scharf gezeichnet.

## Einstellungen

| Einstellung | Standard | `settings.json` |
|---|---|---|
| Platz des Viewers | Unter den Listen | `viewer.position` |
| Zeilen umbrechen | an | `viewer.wrap` |
| Höchstens gelesener Text | 1 MB (256 KB bis 16 MB) | `viewer.textLimit` (KB) |

Siehe [Einstellungen → Viewer](settings.md#viewer).

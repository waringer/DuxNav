[English](../../en/dev/gio-patches.md) | Deutsch

# Patches an Gio

DuxNav nutzt [Gio](https://gioui.org) über einen Fork, eingebunden als Submodul `gio/`: Repository `github.com/waringer/gio`, Branch `DuxNav-Fixes`, in `go.mod` verbunden mit `replace gioui.org => ./gio`. Der Fork ist Upstream-`main` (Stand `140e82ce`) plus die Patches unten.

Die Patches sind voneinander unabhängig. Jeder behebt etwas, das DuxNav braucht: einen Fehler, einen Hänger oder eine fehlende Funktion. Keiner ist bisher upstream gemeldet. Upstream-Tickets gehen an <https://todo.sr.ht/~eliasnaur/gio>, Patches an die Gio-Mailingliste auf sourcehut.

| # | Commit | Paket | Art | Kurz |
|---|---|---|---|---|
| 1 | `78140c01` | `text` | fehlende Funktion | COLR-Farbglyphen (Emoji) werden nicht gezeichnet |
| 2 | `1f0d7589` | `widget` | fehlende Funktion | CUA-Tasten für die Zwischenablage im Editor |
| 3 | `7a66994e` | `app` | Fehler, Windows | Überfahren mit der Maus nimmt den Fokus |
| 4 | `03f1b16b` | `app` | Fehler, Windows | getippte Leerzeichen außer U+0020 gehen verloren |
| 5 | `9c9f96a9` | `text` | Fehler | Schriften mit eingebetteten Schwarz-Weiß-Bitmaps zeigen keinen Text |

Wird das Submodul auf ein neueres Upstream gehoben, werden die Patches darauf rebased, und `go test` in `gio/` (Pakete `app`, `text`, `widget`) und in DuxNav muss durchlaufen.

## 1. COLR-Farbglyphen werden als Leerraum gezeichnet

**Dateien:** `text/colr.go` (neu), `text/gotext.go`

**Symptom:** Emoji aus Schriften mit `COLR`-Tabelle, etwa Segoe UI Emoji unter Windows, erscheinen als leerer Platz. Schriftauswahl und Shaping funktionieren, und der Glyph hat eine Breite; er wird nur nicht gezeichnet.

**Ursache:** go-text liefert Farbglyphen als `font.GlyphColor`, einen Paint-Baum aus COLRv0/COLRv1. `shaperImpl.Shape` behandelt nur `font.GlyphOutline` und `font.GlyphSVG`; `GlyphColor` landet in `default: continue`.

**Änderung:** als erster Schritt eine einfarbige Silhouette. `colrSilhouette` läuft durch den Paint-Baum (höchstens 32 Ebenen tief) und sammelt die Konturen aller Ebenen zu einer `font.GlyphOutline`, die wie jeder Glyph in der Textfarbe gezeichnet wird. Füllungen, Farben und Verläufe fallen weg.
- Unterstützt: `PaintColrLayersResolved`, `PaintColrLayers`, `PaintGlyph`, `PaintColrGlyph`, `PaintComposite` (Backdrop und Source) und die affinen Transformationen `PaintTransform` und `PaintTranslate` samt ihren `Var`-Varianten.
- Noch nicht angewendet: Skalieren, Drehen und Scheren. Ihre Kind-Paints werden trotzdem gesammelt, damit der Glyph sichtbar bleibt.

**Grenzen:** Emoji sind als einfarbige Formen erkennbar. ZWJ-Sequenzen wie 👨‍👩‍👧 sind verzerrt, weil Skalieren, Drehen und Scheren fehlen. Flaggen erscheinen als Buchstaben („DE“), wie in Windows selbst, weil Segoe UI Emoji keine Flaggen hat. Beim Scrollen kostet es nichts Messbares.

**Test:** keiner im Fork.

**Vor einer Meldung:** Upstream will vermutlich echtes Farb-Rendering; die Silhouette ließe sich als Zwischenschritt anbieten. Skalieren, Drehen und Scheren sollten vorher ergänzt werden, und es fehlt ein Test mit einer kleinen COLR-Schrift oder einem Referenzbild.

## 2. CUA-Tasten für die Zwischenablage im Editor

**Datei:** `widget/editor.go`

**Symptom:** Unter Windows funktionieren Strg+Einfg (Kopieren), Shift+Einfg (Einfügen) und Shift+Entf (Ausschneiden) in jedem Eingabefeld. Gios `widget.Editor` kennt nur Strg+C, Strg+V und Strg+X. Shift+Entf löscht sogar das Zeichen hinter dem Cursor, statt die Auswahl auszuschneiden.

**Änderung:** zwei weitere Tastenfilter, `key.NameInsert` mit `ModShortcut` und mit `ModShift`. Strg+Einfg kopiert, Shift+Einfg fügt ein, Shift+Entf (nur Shift) schneidet aus, über denselben Code wie Strg+C/V/X. Ohne Auswahl tun Kopieren und Ausschneiden nichts.

**Test:** `TestEditorCUAKeys` in DuxNav (`internal/ui/cuakeys_test.go`), über `input.Router` und dessen Zwischenablage, nicht die echte. Ohne den Patch scheitert er.

## 3. Windows: Überfahren mit der Maus nimmt den Fokus

**Datei:** `app/os_windows.go` (`pointerUpdate`)

**Symptom:** Zwei Gio-Fenster, die einem dritten Gio-Fenster als Owner gehören (in DuxNav: Job-Fenster): Fährt die Maus über das Fenster ohne Fokus, wird es aktiv. Beim Hin- und Herfahren folgt der Fokus der Maus.

**Ursache:** `pointerUpdate` ruft `SetFocus` für jedes Pointer-Ereignis außer `Leave` auf, solange das Fenster keinen Fokus hat, also auch für bloße Bewegungen. Gedacht war das, um den Fokus nach einem Klick zurückzuholen. Jedes Gio-Fenster hat einen eigenen Thread, und `SetFocus` auf das Fenster eines anderen Threads wirkt normalerweise nicht. Mit einem Owner auf einem anderen Thread sind die Eingabe-Warteschlangen aber verbunden, und `SetFocus` aktiviert das Fenster.

**Änderung:** `SetFocus` nur noch bei `pointer.Press`. Einen Klick aktiviert Windows ohnehin.

**Test:** nicht automatisch prüfbar (echte Fenster auf mehreren Threads); von Hand geprüft.

## 4. Windows: getippte Leerzeichen außer U+0020 gehen verloren

**Datei:** `app/os_windows.go` (`windowProc`, `WM_CHAR`)

**Symptom:** Ein geschütztes Leerzeichen (U+00A0, getippt mit Alt+0160) kommt in keinem Eingabefeld an, ebenso wenig andere Unicode-Leerzeichen wie U+2003 oder das ideografische Leerzeichen U+3000 aus einem Eingabesystem. Einfügen über die Zwischenablage funktioniert.

**Ursache:** `WM_CHAR` gibt ein Zeichen nur an den Editor weiter, wenn `unicode.IsPrint` es annimmt. `IsPrint` lässt aus der Kategorie Zs nur U+0020 durch.

**Änderung:** eine Hilfsfunktion `isTextRune` mit `unicode.IsGraphic`. Sie nimmt alle Zs-Leerzeichen an und weist Steuerzeichen wie Tab, CR und Backspace weiter ab (die kommen als Tasten).

Linux (`app/internal/xkb/xkb_unix.go`), macOS (`app/os_macos.go`) und JS (`app/os_js.go`) filtern genauso und sind noch nicht geändert, weil DuxNav dort nicht läuft; eine Meldung upstream sollte sie einschließen.

**Test:** `TestIsTextRune` (`app/textrune_windows_test.go`) scheitert mit `IsPrint`. Dass Windows für Alt+0160 ein `WM_CHAR` mit 0xA0 schickt, lässt sich nur von Hand prüfen.

## 5. Schriften mit eingebetteten Schwarz-Weiß-Bitmaps zeigen keinen Text

**Dateien:** `text/gotext.go` (`Shape`, `glyphOutline`, `imageBitmap`), `text/bitmap_test.go` (neu)

**Symptom:** Mit Calibri, Cambria oder Cambria Math (Windows) verschwindet jeder Text: Die Glyphen haben Breite und Position, werden aber nicht gezeichnet.

**Ursache:** Diese Schriften haben für alle Größen eingebettete Schwarz-Weiß-Bitmaps (`EBLC`/`EBDT`). go-text liefert ihre Glyphen als `font.GlyphBitmap`, zusätzlich mit der Kontur. `Shape` überspringt jeden Bitmap-Glyph, und `Bitmaps` zeichnet nur PNG, JPG und TIFF, also zeichnet keiner der beiden Wege den Glyph.

**Änderung:** Die Wahl der Kontur steckt jetzt in `glyphOutline`. Für einen Bitmap-Glyph, den `Bitmaps` nicht zeichnen kann und der eine Kontur hat, nimmt `Shape` die Kontur. PNG-, JPG- und TIFF-Bitmaps zeichnet weiter `Bitmaps`.

**Test:** `TestGlyphOutlineOfBitmapGlyph` (`text/bitmap_test.go`): Das „H“ von Calibri bei 13 ppem ist ein Bitmap-Glyph und bekommt eine Kontur. Ohne Calibri wird der Test übersprungen; ohne die Änderung scheitert er.

## Schon upstream

- Font-Fallback nach Schrift (`SetScript`): Gio-Commit `3397eb8f`, Ticket <https://todo.sr.ht/~eliasnaur/gio/711>.
- Deadlock beim Schließen eines Fensters, das aus einer anderen Goroutine invalidiert wird: Gio-Commit `1ee76820` („app: don't deliver events after DestroyEvent“).

Gios eigene Datei-Drops (`input.DropEvent` über `WM_DROPFILES`) sind nur eingeschaltet, solange ein Frame einen `transfer.TargetFilter` für `text/uri-list` hat. DuxNav registriert keinen und nutzt sein eigenes OLE-Drop-Ziel (`internal/platform/dnd`).

## Kandidaten (nicht umgesetzt)

In den Fork kommen nur Patches, die DuxNav wirklich braucht. Kosmetisches wird hier nur festgehalten.

**Windows-Fehlerton bei Alt+Buchstabe:** Jedes Alt+Buchstabe spielt den Windows-Standardton; die Tastenkürzel selbst funktionieren. Alt+Buchstabe kommt als `WM_SYSKEYDOWN`, `TranslateMessage` macht daraus ein `WM_SYSCHAR`, Gio behandelt es nicht, und `DefWindowProc` sucht eine Menü-Mnemonik, findet ohne Menüleiste keine und piept. Möglicher Fix: `WM_SYSCHAR` in `windowProc` behandeln und 0 zurückgeben, außer bei Alt+Leertaste (Systemmenü).

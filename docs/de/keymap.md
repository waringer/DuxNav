[English](../en/keymap.md) | Deutsch

# Eigene Tasten und Klicks

Eigene Tasten und Mausklicks belegt man auf den Seiten „Tastatur“ und „Maus“ des Panels „Einstellungen“ oder in der Datei `keymap.json`. Die Standardbelegung steht unter [Tastatur und Maus](keyboard.md#standardbelegung), die belegbaren Befehle unter [Befehle](commands.md#befehle).

## Seiten „Tastatur“ und „Maus“

**Strg+K** (Befehl `Keymap`) öffnet das Panel „Einstellungen“ auf der zuletzt gezeigten der beiden Seiten, mit dem Fokus in der Tabelle.

- **„Tastatur“** listet die Tasten, **„Maus“** die Klicks. Strg+Tab / Strg+Umschalt+Tab oder ein Klick in die Seitenliste wechseln die Seite.
- Die Kopfzeile zeigt den Pfad von `keymap.json` („(noch nicht angelegt)“, solange es die Datei nicht gibt).
- Die **Tabelle** hat die Spalten Bereich, Taste (bzw. Klick), Befehl und Herkunft. Bereich ist Liste, Baum, Tasten (die Tasten dieser Seiten) oder Menüs (die Tasten der Seiten „Toolbars“, „Kontextmenü“ und „Favoriten“); auf der Seite „Maus“ ist es das Ziel, z. B. „Listeneintrag“ oder „Favoriten ★“. Herkunft ist:
  - „Standard“: die Standardbelegung
  - `keymap.json`: eine eigene oder geänderte Belegung
  - „entfernt“ (gedimmt): eine entfernte Standardbelegung
  - „Fehler“ (rot): ein übersprungener Eintrag, mit dem Grund
- **Tippen** filtert über alle Spalten, ohne Rücksicht auf Groß- und Kleinschreibung, nach dem gezeigten und dem englischen Text. Ein Klick auf einen Spaltenkopf sortiert.
- **Tasten und Klicks** heißen hier wie in den Menüs, z. B. „Strg+Umschalt+V“ und „Mittelklick“. In `keymap.json` stehen immer die englischen Namen.
- **Tab / Umschalt+Tab** wechseln zwischen Seitenliste, Filter und Tabelle. ↑ ↓ Bild↑ Bild↓ Pos1 Ende bewegen den Cursor, auch aus dem Filter. **Esc** leert erst den Filter und schließt dann das Panel.

### Tasten ändern

Die Knöpfe unten, das Kontextmenü (Rechtsklick auf eine Zeile oder Umschalt+F10) und diese Tasten wirken auf die Zeile am Cursor. Jede Änderung gilt sofort und wird im Hintergrund in `keymap.json` gespeichert.

| Taste | Knopf | Wirkung |
|---|---|---|
| Eingabe | Taste ändern | Nimmt die nächste Taste auf und legt den Befehl darauf; die alte Taste wird frei |
| F2, Doppelklick | Bearbeiten | Bearbeitet die Zeile: Bereich, Taste und Befehl |
| Einfg | Hinzufügen | Nimmt eine Taste für den Bereich der Cursorzeile auf und öffnet dann die Zeile zum Bearbeiten; Esc legt nichts an |
| Entf | Entfernen | Entfernt die Taste (eine Standardtaste wird in der Datei zu `null`) |
| Strg+R | Zurücksetzen | Stellt die Standardbelegung der Taste wieder her |
| Strg+Tab, Strg+Umschalt+Tab | – | Nächste / vorige Seite des Panels „Einstellungen“ |
| Strg+F | – | Fokus in die Suche des Panels „Einstellungen“ |

Die Tasten dieser Tabelle lassen sich selbst umbelegen (Bereich „Tasten“); Knöpfe, Rechtsklick und Doppelklick bleiben immer, sodass man sich nicht aussperren kann. Was nicht möglich ist, ist ausgegraut.

**Taste aufnehmen:** Das Panel fordert zur Taste auf; Modifier allein zählen nicht, Esc bricht ab. Eine nicht belegbare Taste nennt den Grund, die Aufnahme läuft weiter. Ist die Taste im selben Bereich schon belegt, nennt DuxNav den Befehl: Eingabe ersetzt ihn, Esc bricht ab, eine andere Taste versucht es mit dieser. Esc selbst lässt sich nicht aufnehmen, nur in der Datei belegen.

**Zeile bearbeiten (F2):**
- **Befehl** schlägt beim Tippen Namen, Flags, Werte, Platzhalter und Pfade vor, wie die [Befehlszeile](commands.md#vorschläge), auch die Optionen von Einstellungen und die Namen von Presets, Filtern, Tab-Gruppen und Toolbars nach `KEY=`. Unten links steht die Syntax des Befehls.
- **Taste** ist die Taste als Text, z. B. „Strg+Alt+J“ oder wie in `keymap.json` `Ctrl+Alt+J`; bei Klicks ebenso „Strg+Mittelklick“ oder `Ctrl+Middle click`.
- **Bereich** ist eine Auswahl: Leertaste, Alt+↓ oder ein Klick öffnet sie; L, B, T und M wählen direkt.
- Tab / Umschalt+Tab wechseln die Zelle. Eingabe, ↑ ↓ oder ein Klick außerhalb der Zellen übernehmen die Zeile; Esc verwirft sie.
- Ein Fehler steht an der Zelle, und die Zeile bleibt offen. Ist die neue Taste schon belegt, nennt DuxNav den Befehl; ein zweites Eingabe ersetzt ihn.

Bekommt eine Taste wieder ihren Standardbefehl, verschwindet ihr Eintrag aus der Datei, und die Zeile zeigt wieder „Standard“.

### Klicks ändern

Die Seite „Maus“ funktioniert genauso; der erste Knopf heißt „Klick ändern“.

- **Klick aufnehmen (Eingabe):** Ein umrandetes Feld „Hier klicken“ erscheint. Nur Klicks hinein zählen, zusammen mit den gehaltenen Tasten Strg, Alt und Umschalt. Mittelklick, Rechtsklick und die Maustasten 4/5 gelten sofort; ein Linksklick wartet die Doppelklickzeit ab, ein zweiter Klick ergibt dann einen Doppelklick.
- Ein Klick, der auf diesem Ziel fest ist (z. B. ein Klick auf einen Eintrag, der ihn auswählt), nennt den Grund, und die Aufnahme läuft weiter.
- **Hinzufügen (Einfg)** fragt erst nach dem Ziel und nimmt dann den Klick auf.

## keymap.json

`keymap.json` im [Konfigurationsordner](configuration.md) enthält die eigenen Änderungen, nicht die ganze Belegung. Die Seiten „Tastatur“ und „Maus“ schreiben sie; man kann sie auch selbst bearbeiten. DuxNav liest sie beim Start und nach jeder Änderung. Ohne Datei gilt die Standardbelegung. Wird sie gelöscht, schreibt DuxNav sie mit der geltenden Belegung neu.

```jsonc
{
  "$schema": "./schemas/keymap.schema.json",
  "version": 1,
  "list": {
    "Ctrl+E": "Set TREE=toggle",                       // neue Taste
    "F8": null,                                        // Standardbelegung entfernen
    "F5": "Go UP",                                     // Taste umbelegen
    "Ctrl+Shift+N": "CreateFolder NAME={prompt:Name}"
  },
  "tree": {
    "Ctrl+R": "Tree REFRESH"
  },
  "keys": {
    "F2": null,
    "Ctrl+E": "Keymap EDIT"
  },
  "menus": {
    "Ctrl+D": "Toolbars DUPLICATE"
  },
  "mouse": {
    "ListEntry": { "Ctrl+MiddleClick": "Open NEWTAB BACKGROUND" },
    "Favorites": { "MiddleClick": "Favorite TOGGLE" },
    "Tab":       { "MiddleClick": null }
  }
}
```

### Abschnitte

| Abschnitt | Tasten von |
|---|---|
| `list` | Den Listern |
| `tree` | Dem Ordnerbaum |
| `keys` | Den Seiten „Tastatur“ und „Maus“; nur Befehle `Keymap`, `Toolbars` und `Settings` |
| `menus` | Den Seiten „Toolbars“, „Kontextmenü“ und „Favoriten“; nur Befehle `Keymap`, `Toolbars` und `Settings` |
| `mouse` | Mausklicks, je Ziel ein Objekt |

Jeder Eintrag ordnet einer Taste (bzw. einem Klick) eine [Befehlszeile](commands.md#syntax) mit Platzhaltern zu; `null` entfernt die Belegung.

- Ein Eintrag ersetzt die Standardbelegung genau dieser Taste mit genau diesen Modifiern.
- Andere Tasten mit demselben Befehl bleiben: `"Ctrl+Shift+C": "Clipboard COPY"` lässt Strg+C bestehen.
- Menüs zeigen die eigene Taste vor der Standardtaste.

### Tastennamen

- Die Datei kennt nur die englischen Namen, in jeder Sprache der Oberfläche. Modifier `Ctrl`, `Alt`, `Shift` mit `+`, in beliebiger Reihenfolge und Schreibweise, dann die Taste: `Ctrl+Shift+P`, `Alt+Up`, `Ctrl+Plus` bzw. `Ctrl++`.
- Tasten: Buchstaben und Ziffern, Zeichen wie `,` `.` `/`, `F1`–`F12`, `Up`, `Down`, `Left`, `Right`, `Home`, `End`, `PgUp`/`PageUp`, `PgDn`/`PageDown`, `Enter`/`Return`, `Esc`/`Escape`, `Tab`, `Space`, `Backspace`, `Del`/`Delete`, `Ins`/`Insert`, `Plus`, `Minus`, `Back` (Browser-Zurück-Taste).
- `Enter` meint beide Eingabe-Tasten. Die Tasten des Ziffernblocks wirken wie die Haupttasten und lassen sich nicht getrennt belegen.

**Nicht belegbar:**
- Tasten, die Text tippen (Buchstaben, Ziffern, Zeichen, Leertaste), ohne Strg oder Alt, auch mit Umschalt: Sie filtern bzw. springen.
- Esc im Lister: Es leert Filter und Auswahl und bricht Ordnergrößen ab. Im Baum ist Esc belegbar.
- Die Rücktaste ist belegbar, kürzt aber zuerst einen aktiven Filter.
- In `keys` und `menus`: ↑ ↓ Bild↑ Bild↓ Pos1 Ende und Esc ohne Modifier.

### Klicks und Ziele

Klicks sind `Click`, `DoubleClick`, `MiddleClick`, `RightClick`, `Button4` und `Button5`, mit Modifiern wie bei Tasten: `Ctrl+MiddleClick`. Die Ziele und ihre Standardklicks stehen unter [Tastatur und Maus](keyboard.md#maus); dort als fest genannte Klicks lassen sich nicht umbelegen.

### Fehler

Beim Start nennt der Dialog „Konfiguration“ jeden fehlerhaften Eintrag; die übrigen gelten. Nach einer Änderung von außen nennt sie ein Dialog „Tasten“, einmal. Fehler sind:
- eine unbekannte Taste, ein unbekanntes Ziel oder ein unbekannter Klick
- eine nicht belegbare Taste bzw. ein auf diesem Ziel fester oder nicht möglicher Klick
- eine Taste in `mouse` oder ein Klick in einem anderen Abschnitt
- zwei Schreibweisen derselben Taste (beide werden übersprungen)
- eine Befehlszeile mit Syntaxfehler, unbekanntem Befehl, Argument oder Platzhalter, ungültigem Wert oder Argumenten, die sich ausschließen (`Go UP NEWTAB`)
- ein unbekannter Abschnitt

Was erst beim Ausführen feststeht (etwa ein Wert aus einem Platzhalter), meldet sich beim Drücken der Taste. Ist die Datei kein gültiges JSON oder ihre Version neuer als das Programm, gilt die Standardbelegung.

### Gut zu wissen

- Die Seiten speichern die Datei als reines JSON; Kommentare und nachgestellte Kommas gehen beim ersten Speichern verloren. Das Panel weist vorher darauf hin.
- Ist `keymap.json` nicht lesbar, ist das Bearbeiten auf den Seiten gesperrt und die Datei bleibt unberührt.
- Die Datei verweist auf `schemas/keymap.schema.json`; Editoren wie VS Code schlagen damit Tasten, Klicks und Befehle vor. Siehe [Konfiguration](configuration.md).

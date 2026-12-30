[English](../en/configuration.md) | Deutsch

# Konfiguration

## Konfigurationsordner

DuxNav legt seine Dateien in `%APPDATA%\DuxNav` ab, im [Portable-Modus](getting-started.md#portable-modus) in einem Ordner `config` neben `duxnav.exe`.

Von Hand bearbeiten muss man die Dateien selten: Fast alles lässt sich im Panel „Einstellungen“ (Strg+,) ändern und wirkt dort sofort. Wer sie doch bearbeitet, beachtet:
- DuxNav liest JSON mit Kommentaren (`//`, `/* */`) und Kommas am Ende.
- Speichert DuxNav eine Datei selbst, schreibt es reines JSON; Kommentare in dieser Datei gehen dabei verloren.
- Während DuxNav läuft, gelten Änderungen an `settings.json`, `keymap.json`, `toolbars.json`, `contextmenu.json`, `presets.json`, `rename-presets.json`, `filters.json`, `favorites.json` und `tabgroups.json` sofort, auch wenn man einen früheren Stand zurückspielt, etwa mit Rückgängig im Editor oder aus einer Sicherungskopie.
- Jede Datei hat ein Feld `version`. Dateien älterer Versionen werden beim Lesen umgestellt; die alte Datei hebt DuxNav vorher als `<Datei>.v<alte Version>.bak` auf.

## Cache-Ordner

Daten, die sich neu erzeugen lassen, wie die [Miniaturansichten](interface.md#miniaturansichten), kommen nach `%LOCALAPPDATA%\DuxNav`, im Portable-Modus in einen Ordner `cache` neben `duxnav.exe`. Die Miniaturansichten nutzen dessen Unterordner `thumbs`; die Einstellung „Ordner des Caches der Miniaturansichten“ wählt einen anderen Ordner (siehe [Einstellungen](settings.md#miniaturansichten)). Den Cache-Ordner zu löschen, kostet nur Zeit.

## JSON-Schemas

Bei jedem Start schreibt DuxNav JSON-Schemas für seine Dateien in den Unterordner `schemas`. Dateien, die DuxNav schreibt, verweisen mit `"$schema"` darauf; Editoren wie VS Code schlagen dann Werte vor, zeigen Beschreibungen und markieren Fehler.

## Dateien

| Datei | Inhalt |
|---|---|
| `settings.json` | Einstellungen aus dem Panel „Einstellungen“, siehe [Einstellungen](settings.md) |
| `session.json` | Fenster, Layout, Tabs und Ordnerbaum; wird automatisch geschrieben |
| `favorites.json` | Favoriten, siehe [Favoriten](favorites.md#favoritesjson) |
| `tabgroups.json` | Gespeicherte Tab-Gruppen (Tab-Kontextmenü „Tab-Gruppen“) |
| `keymap.json` | Eigene Tasten- und Mausbelegung, siehe [Eigene Tasten und Klicks](keymap.md#keymapjson) |
| `toolbars.json` | Toolbars mit ihren Knöpfen und Menüs, siehe [Toolbars](toolbars.md#toolbarsjson) |
| `contextmenu.json` | Eigene Kontextmenü-Einträge, siehe [Kontextmenü](contextmenu.md#contextmenujson) |
| `presets.json` | Ansichts-Presets, siehe [Ansichts-Presets](presets.md#presetsjson) |
| `filters.json` | Benannte Filter, siehe [Filter](filter.md#filtersjson) |
| `rename-presets.json` | Umbenennen-Presets, siehe [Mehrere Einträge umbenennen](rename.md#rename-presetsjson) |
| `themes\<name>\theme.json` | Eigene Themes, siehe [Themes und Icons](theme.md#theme-dateien); den Ordner `themes` legt DuxNav beim Start an |
| `lang\duxnav.pot` | Vorlage mit allen Texten der Oberfläche, von DuxNav geschrieben |
| `lang\<sprache>.po` | Eigene Übersetzungen, siehe [Sprache](language.md#eigene-übersetzungen) |
| `backups\` | Backups der Einstellungen, wenn kein anderer Ordner eingestellt ist, siehe [Backup](backup.md) |
| `schemas\` | JSON-Schemas, bei jedem Start neu geschrieben |
| `duxnav.log` | Protokoll der Fehler ohne eigenen Dialog und, je nach Log-Level, Hinweise und Spuren; Zeilen mit `helper:` stammen vom erhöhten Hilfsprozess („Als Admin wiederholen“, „Als Admin öffnen“) |
| `update\` | Eine geladene neue Version, die auf das Installieren wartet, siehe [Updates](updates.md#update-installieren); nach dem Installieren entfernt |

Wächst das Protokoll über 1 MB, wird es zu `duxnav.log.1` umbenannt und neu begonnen; es belegt also höchstens etwa 2 MB.

## Dateien, die sich nicht lesen lassen

Lässt sich eine Datei beim Start nicht lesen (Syntaxfehler, eine ungültige `version` oder eine, die neuer ist als das Programm, oder eine Datei über 16 MiB), nennt ein Dialog die Datei und den Grund.
- **`session.json`** wird als `session.json.bad` aufgehoben und durch eine neue Sitzung ersetzt. Gibt es eine solche Kopie schon, heißt die nächste `session.json.2.bad`, dann `.3.bad` und so weiter.
- **`settings.json`, `favorites.json`, `tabgroups.json`, `keymap.json` und `toolbars.json`** bleiben, wie sie sind. Stattdessen gelten die Standardwerte (keine Favoriten oder Gruppen, die Standardtasten, die Standard-Toolbar), und DuxNav speichert keine Änderungen in diese Datei, damit sie nicht überschrieben wird. Toolbars und Favoriten lassen sich gar nicht bearbeiten, Tab-Gruppen nicht speichern, umbenennen oder löschen, bis ihre Datei wieder lesbar ist. Auch `favorites.json` ohne `items` und `tabgroups.json` ohne `groups` gelten als nicht lesbar.
- **Einzelne fehlerhafte Einträge** in `keymap.json` und `toolbars.json` (unbekannte Taste, unbekannter Befehl oder unbekanntes Feld) nennt der Dialog; alle übrigen Einträge gelten. Fehlerhafte Toolbar-Einträge bleiben beim Speichern so stehen, wie sie waren. Dasselbe gilt für `contextmenu.json`; ist sie gar nicht lesbar, gibt es keine eigenen Kontextmenü-Einträge, und die Seite „Kontextmenü“ kann sie nicht bearbeiten.
- **`presets.json`, `filters.json` und `rename-presets.json`** werden streng geprüft: Ein einzelner Fehler macht die ganze Datei unbrauchbar, und der Dialog nennt Eintrag und Grund. Es gibt dann keine Presets bzw. benannten Filter, und DuxNav schreibt die Datei nicht.
- **Dateien, die im Betrieb kaputtgehen** (weil man sie bearbeitet), meldet ein Dialog einmal. Bis die Datei wieder lesbar ist, gilt der bisherige Stand, und DuxNav schreibt die Datei nicht.

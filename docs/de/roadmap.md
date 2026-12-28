[English](../en/roadmap.md) | Deutsch

# Roadmap

Was geplant ist, ungefähr in dieser Reihenfolge. Pläne können sich ändern; nichts hier ist ein Terminversprechen.

## Einstellungen sichern

- Alle Einstellungen in eine Datei sichern und wiederherstellen, ganz oder in Teilen, etwa nur Tasten und Toolbars. Vor dem Wiederherstellen sichert DuxNav den aktuellen Stand.

## Übersetzung der Oberfläche

- Die Oberfläche lässt sich übersetzen. Englisch bleibt eingebaut und ist der Rückfall; weitere Sprachen kommen als Dateien im Konfigurationsordner dazu (`lang/<Sprache>.json`), ohne DuxNav neu zu bauen. Deutsch wird die erste Übersetzung.
- Die Sprache folgt der Anzeigesprache von Windows oder wird in den Einstellungen gewählt. Was in einer Übersetzung fehlt, erscheint englisch.
- Pluralformen und Platzhalter folgen den Regeln der jeweiligen Sprache, sodass Übersetzer Sätze umstellen können.
- Nicht übersetzt werden: Befehle, ihre Argumente und Platzhalter (sie sind Eingaben und stehen in Konfigurationsdateien), Pfade und Dateinamen, eigene Texte wie Toolbar-Buttons, benannte Filter und Presets sowie Texte, die Windows liefert, etwa Dateitypen und Fehlermeldungen des Systems.

## Skripting

- Eine Skript-Engine (JavaScript) mit Typdefinitionen.
- Skript-Regeln, die Ansichts-Presets automatisch anwenden, etwa nach Pfad oder nach der Art der Dateien in einem Ordner.

## Plugins

- Ein Plugin-Host und ein SDK.
- Plugins als Icon-Quelle und für eine indizierte Suche.

## Später

- Weitere Spalten: Datei-Metadaten, Bilder und Medien, Dokumente, Prüfsummen.
- Archive als Ordner (zip, 7z, tar) mit Jobs zum Packen und Entpacken.
- Entfernte Orte (SFTP, FTP, WebDAV, Cloud-Speicher).
- Sync-Jobs, ein Job-Journal, Prüfung per Hash und Job-Prioritäten.
- Linux und macOS: DuxNav baut schon unter Linux; es fehlen noch Plattformschicht, Papierkorb, Zwischenablage, Drag & Drop, eine Instanz, Icons und eine Spalte für Rechte.

[English](../en/roadmap.md) | Deutsch

# Roadmap

Was geplant ist, ungefähr in dieser Reihenfolge. Pläne können sich ändern; nichts hier ist ein Terminversprechen.

## Lister: Spalten und Gruppieren

- This PC: Spalten für belegten und freien Platz und für das Dateisystem.
- Gruppieren wie im Explorer: nach einer Spalte wie Typ, Datum in Stufen („Today“, „Yesterday“, …) oder Größe in Stufen; Gruppen mit Kopfzeile, auf- und zuklappbar; je Tab einstellbar.
- Weitere Spalten: Datei-Metadaten, Bilder und Medien, Dokumente, Prüfsummen.

## Vorschau

- Ein Viewer-Panel für Text, Bilder und Hex.
- Thumbnails mit Cache auf der Platte.

## Skripting und Plugins

- Eine Skript-Engine (JavaScript) mit Typdefinitionen, ein Plugin-Host und ein SDK.
- Plugins als Icon-Quelle und für eine indizierte Suche.
- Skript-Regeln, die Ansichts-Presets automatisch anwenden, etwa nach Pfad oder nach der Art der Dateien in einem Ordner.

## Übersetzung der Oberfläche

- Die Oberfläche lässt sich übersetzen. Englisch bleibt eingebaut und ist der Rückfall; weitere Sprachen kommen als Dateien im Konfigurationsordner dazu (`lang/<Sprache>.json`), ohne DuxNav neu zu bauen. Deutsch wird die erste Übersetzung.
- Die Sprache folgt der Anzeigesprache von Windows oder wird in den Einstellungen gewählt. Was in einer Übersetzung fehlt, erscheint englisch.
- Pluralformen und Platzhalter folgen den Regeln der jeweiligen Sprache, sodass Übersetzer Sätze umstellen können.
- Nicht übersetzt werden: Befehle, ihre Argumente und Platzhalter (sie sind Eingaben und stehen in Konfigurationsdateien), Pfade und Dateinamen, eigene Texte wie Toolbar-Buttons, benannte Filter und Presets sowie Texte, die Windows liefert, etwa Dateitypen und Fehlermeldungen des Systems.

## Später

- Archive als Ordner (zip, 7z, tar) mit Jobs zum Packen und Entpacken.
- Entfernte Orte (SFTP, FTP, WebDAV, Cloud-Speicher).
- Sync-Jobs, ein Job-Journal, Prüfung per Hash und Job-Prioritäten.
- Übernahme von Win+E.
- Linux und macOS: Plattformschicht, Papierkorb, Zwischenablage, Drag & Drop, eine Instanz, Icons, Spalte für Rechte.

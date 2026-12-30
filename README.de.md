[English](README.md) | Deutsch

# <img src="assets/icon/duxnav.svg" width="40" height="40" alt=""> DuxNav

[![Release](https://img.shields.io/github/v/release/waringer/DuxNav?include_prereleases&sort=date)](https://github.com/waringer/DuxNav/releases)
[![CI](https://github.com/waringer/DuxNav/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/waringer/DuxNav/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/waringer/DuxNav)](LICENSE)

Ein Open-Source-Dateimanager für Windows, gedacht als Ersatz für den Explorer und inspiriert von Directory Opus. DuxNav ist in Go geschrieben, erledigt seine Arbeit parallel im Hintergrund und zeichnet seine Oberfläche vollständig selbst (keine nativen Windows-Steuerelemente). Linux und macOS folgen später.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/images/main-light.png">
  <img alt="DuxNav mit Ordnerbaum und zwei Listern nebeneinander" src="docs/images/main-dark.png">
</picture>

> **Stand:** Alpha. DuxNav ist im Alltag nutzbar und erscheint in diesem Repository als Alpha-Versionen (`Alpha-<Datum>.<Nummer>`, siehe [Änderungen](docs/de/changelog.md)); `duxnav.exe` gibt es unter [Releases](https://github.com/waringer/DuxNav/releases) zum Herunterladen (`windows-amd64` für übliche PCs, `windows-arm64` für Windows auf ARM), oder man baut es aus dem Quelltext (siehe [Bauen](#bauen)). Die Formate der Konfiguration können sich noch ändern; ältere Dateien werden automatisch umgestellt.

Die Oberfläche gibt es auf Deutsch und Englisch, passend zur Sprache von Windows; weitere Sprachen lassen sich [selbst ergänzen](docs/de/language.md).

## Funktionen

- **Zwei Lister** nebeneinander oder übereinander, jeder mit Tabs. Tabs lassen sich sperren, in den anderen Lister ziehen und als Tab-Gruppen speichern.
- **Schnelle Dateilisten:** Einträge erscheinen, während ein Ordner noch gelesen wird; auch Hunderttausende Einträge scrollen flüssig. Ansichten Details, Power, Liste und vier Icon-Ansichten bis „Riesige Icons“, mit **Miniaturansichten** von Bildern (auf der Platte zwischengespeichert); Sortierung über bis zu drei Spalten; auf- und zuklappbare **Gruppen**, etwa nach Typ oder Datum; Live-Aktualisierung, auch auf Netzlaufwerken.
- **Viewer** neben den Listen für Bilder, Text (mit Erkennung der Kodierung) und Hex, auch bei sehr großen Dateien.
- **Ordnerbaum** mit Favoriten (die in DuxNav umbenannten oder verschobenen Ordnern folgen), Benutzerordnern, „Dieser PC“ und Netzwerk, der dem aktiven Lister folgt. Pfadleiste mit klickbaren Segmenten und Ordnermenüs sowie ein Pfadeditor mit Vervollständigung.
- **Dateioperationen als Jobs im Hintergrund:** Kopieren, Verschieben, Löschen und Papierkorb laufen parallel, mit einem Job-Fenster je längerem Job (Fortschritt, Durchsatz-Graph, Pause, Überspringen, Warteschlange), Konfliktfragen, Wiederholen, **Rückgängig** für die letzten 20 Jobs und **Als Admin wiederholen** bei „Zugriff verweigert“.
- **Geschützte Ordner:** Einen Ordner ohne Zugriff im Tab als Administrator öffnen, ohne seine Rechte zu ändern, oder dem eigenen Konto das Leserecht geben.
- **Drag & Drop und Zwischenablage** mit dem Explorer und anderen Programmen in beide Richtungen, dazu das echte Windows-Kontextmenü.
- **Links:** Hardlinks werden markiert und gezählt; Verknüpfungen, Hardlinks, symbolische Links und Junctions anlegen, Hardlinks beim Kopieren erhalten.
- **Befehle für alles:** eine Befehlszeile mit Vervollständigung von Befehlen, Werten und Namen, frei belegbare Tasten und Mausklicks, eigene Toolbars und Kontextmenü-Einträge, deren Buttons und Einträge ihren Zustand zeigen.
- **Massen-Umbenennen** mit Mustern und Presets, **Filter**, **rekursive Suche** auch im Dateiinhalt, **Ansichts-Presets**, **Themes**.
- **Deutsch und Englisch**, dazu eigene Übersetzungen als PO-Dateien.
- **Auf Wunsch anstelle des Explorers:** Ordner und Laufwerke, die Windows oder andere Programme öffnen, und Win+E öffnen DuxNav; es kann mit Windows starten.
- **Portable-Modus:** alle Einstellungen neben dem Programm.
- **Backup:** alle Einstellungen in einer ZIP-Datei, ganz oder in Teilen wiederherstellbar.
- **Updates:** sieht auf GitHub nach neuen Versionen (wenn man zustimmt) und installiert sie auf Klick oder beim nächsten Start.

## Erste Schritte

- [Erste Schritte](docs/de/getting-started.md): erster Start, Sitzung, Portable-Modus
- [Die Oberfläche](docs/de/interface.md): Lister, Tabs, Ansichten, Miniaturansichten, Ordnerbaum, Pfadleiste
- [Viewer](docs/de/viewer.md): Bilder, Text und Hex neben den Listen
- [Dateioperationen](docs/de/file-operations.md): Jobs, Rückgängig, Papierkorb, Drag & Drop
- [Administratorrechte](docs/de/admin.md): einzelne Schritte als Administrator, wo `duxnav.exe` liegen sollte
- [Links](docs/de/links.md): Hardlinks, symbolische Links und Junctions
- [Tastatur und Maus](docs/de/keyboard.md)
- [Befehle](docs/de/commands.md): Befehlszeile und Befehlsreferenz
- [Eigene Tasten und Klicks](docs/de/keymap.md)
- [Einstellungen](docs/de/settings.md)
- [Sprache](docs/de/language.md): Sprache der Oberfläche, eigene Übersetzungen
- [Themes und Icons](docs/de/theme.md), [Toolbars](docs/de/toolbars.md), [Kontextmenü](docs/de/contextmenu.md), [Favoriten](docs/de/favorites.md)
- [Umbenennen](docs/de/rename.md), [Filter](docs/de/filter.md), [Suche](docs/de/search.md), [Gruppieren](docs/de/grouping.md), [Ansichts-Presets](docs/de/presets.md)
- [Explorer ersetzen](docs/de/explorer.md): Ordner, Laufwerke und Win+E in DuxNav
- [Updates](docs/de/updates.md): Prüfung auf neue Versionen, Installieren, Datenschutz
- [Backup](docs/de/backup.md): Einstellungen sichern und wiederherstellen
- [Fehlersuche](docs/de/troubleshooting.md): Log, Hänger, Fehler melden
- [Konfiguration](docs/de/configuration.md): Konfigurationsordner und Dateien
- [Gesamte Doku](docs/de/index.md)

## Bauen

Voraussetzungen: Go 1.27.1 oder neuer, Git. Getestet ist nur Windows.

DuxNav nutzt einen Fork von [Gio](https://gioui.org) als Git-Submodul (`gio/`, eingebunden per `replace` in `go.mod`). Deshalb mit Submodulen klonen:

```powershell
git clone --recurse-submodules https://github.com/waringer/DuxNav.git
```

In einem bestehenden Checkout:

```powershell
git submodule update --init
```

Bauen (`-H windowsgui` verhindert, dass Windows zusätzlich ein Konsolenfenster öffnet):

```powershell
go build -ldflags "-H windowsgui" -o duxnav.exe ./cmd/duxnav
```

Tests, Prüfungen und der Aufbau des Codes stehen in [Bauen und testen](docs/de/dev/building.md) und [Architektur](docs/de/dev/architecture.md). Wer mitarbeiten möchte, findet die Regeln in [Mitarbeiten](docs/de/contributing.md).

## Roadmap und Änderungen

- [Roadmap](docs/de/roadmap.md): was als Nächstes kommt
- [Änderungen](docs/de/changelog.md)

## Wie DuxNav entsteht

DuxNav wird mit erheblicher Hilfe von Claude entwickelt, einem KI-Assistenten von Anthropic. Große Teile des Codes und dieser Doku hat Claude geschrieben, nach den Vorgaben und unter der Prüfung des Maintainers, der zudem jede Änderung von Hand testet, bevor sie übernommen wird.

## Lizenz

BSD-3-Clause, siehe [LICENSE](LICENSE). Mitgelieferte Fremdkomponenten (u. a. die UI-Icons von [Tabler Icons](https://tabler.io/icons), MIT) stehen mit ihren Lizenztexten in [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).

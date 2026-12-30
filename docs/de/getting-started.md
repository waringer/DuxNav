[English](../en/getting-started.md) | Deutsch

# Erste Schritte

## DuxNav starten

Ohne Argumente stellt `duxnav.exe` die letzte Sitzung wieder her: die Tabs beider Lister, das Layout, die Fensterposition und die Breite des Ordnerbaums. Beim allerersten Start zeigen beide Lister den Benutzerordner.

Ein übergebener Ordner öffnet sich als neuer Tab im aktiven Lister (beim allerersten Start zeigen ihn beide Lister):

```powershell
duxnav.exe C:\Windows
```

Relative Pfade gelten ab dem aktuellen Ordner der Shell. Zeigt ein Tab des aktiven Listers den Ordner schon, wird stattdessen dieser Tab aktiv.

- **Eine Datei** öffnet ihren Ordner mit dem Cursor auf der Datei; ausgeführt wird sie nicht.
- **Mehrere Pfade** öffnen je einen Tab, der letzte ist aktiv: `duxnav.exe C:\Windows C:\Temp`. Ein Laufwerk ohne Anführungszeichen oder als `D:` angeben, denn in `"D:\"` maskiert der Backslash das schließende Anführungszeichen.

DuxNav kann auch bei der Anmeldung an Windows starten ([Einstellungen](settings.md#system)) und die Ordner öffnen, die Windows und andere Programme öffnen ([Explorer ersetzen](explorer.md)).

## Nur eine Instanz

Je Konfigurationsordner läuft nur ein DuxNav. Läuft es schon, übergibt ein weiterer Start seine Pfade (falls welche angegeben sind) an das offene Fenster und holt es nach vorn. Die Tabs öffnen sich in dem Lister, der in diesem Moment aktiv ist. Startet man DuxNav mehrmals kurz nacheinander, kommen die Tabs in der Reihenfolge der Starts, und der letzte ist aktiv; ein Laufwerk, das nicht antwortet, hält die späteren höchstens je 2 Sekunden auf. Reagiert die laufende Instanz nicht, sagt eine Meldung das.

Weil die Prüfung je Konfigurationsordner gilt, läuft eine [portable Kopie](#portable-modus) neben einer installierten.

## Die ersten Tasten

| Taste | Öffnet |
|---|---|
| Strg+Umschalt+P | Die [Befehlszeile](commands.md#befehlszeile): einen Befehl wie `Go C:\Users` oder `Select *.txt` tippen |
| Strg+, | Das Panel „[Einstellungen](settings.md)“, auch mit Tasten, Maus, Toolbars, Kontextmenü und Favoriten |
| F1 | Den Dialog „Über DuxNav“ mit der Version |

Die Oberfläche hat die Sprache von Windows, wenn DuxNav sie kennt, sonst Englisch. Umstellen lässt sie sich im Panel „Einstellungen“ auf der Seite „Darstellung“, siehe [Sprache](language.md).

Die Bedienung folgt dem Explorer und Directory Opus: Doppelklick oder Eingabe öffnet, Rücktaste oder Alt+↑ geht eine Ebene hoch, Alt+← und Alt+→ gehen zurück und vor, F5 lädt neu, Strg+T öffnet eine Kopie des aktuellen Tabs.

## Portable-Modus

Eine leere Datei `duxnav.portable` neben `duxnav.exe` schaltet ihn ein. DuxNav legt seine Dateien dann in einem Ordner `config` neben dem Programm ab statt in `%APPDATA%\DuxNav`. Der Ordner entsteht beim ersten Start. Vorhandene Einstellungen werden nicht übernommen; wer sie behalten will, macht vorher ein [Backup](backup.md) und stellt es im Portable-Modus wieder her oder kopiert die Dateien aus `%APPDATA%\DuxNav` selbst hinüber.

Die Dateien in diesem Ordner beschreibt die [Konfiguration](configuration.md).

## Version

Der Dialog „Über DuxNav“ (F1) zeigt die Version. Ein Download unter [Releases](https://github.com/waringer/DuxNav/releases) zeigt seine Version, etwa `Alpha-2026-12-09.01`. Ein eigener Build zeigt `dev` mit Commit und Zeit, bei nicht committeten Änderungen dazu `modified`. Ein Build aus einem Ordner ohne Git zeigt nur `dev`.

Ohne DuxNav zu starten, steht die Version eines Downloads auch im Explorer: Rechtsklick auf `duxnav.exe` → Eigenschaften → Details zeigt sie als Produktversion (`Alpha-2026-12-09.01`) und Dateiversion (`2026.12.9.1`). Ein eigener Build zeigt dort `dev` und `0.0.0.0`.

Beim ersten Start fragt ein Release in einer Leiste unter den Toolbars, ob es einmal am Tag auf GitHub nach neuen Versionen sehen darf; siehe [Updates](updates.md).

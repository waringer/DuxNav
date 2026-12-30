[English](../en/troubleshooting.md) | Deutsch

# Fehlersuche

Die Seite „Diagnose“ des [Panels „Einstellungen“](settings.md#seite-diagnose) (`Settings PAGE=diagnostics`) bündelt die Werkzeuge dieser Seite.

## Das Log

Fehler ohne eigenen Dialog schreibt DuxNav in `duxnav.log` im [Konfigurationsordner](configuration.md). Über 1 MB wird das Log zu `duxnav.log.1`, und ein neues beginnt; zusammen also höchstens etwa 2 MB. Jede Zeile beginnt mit Datum und Uhrzeit. Zeilen mit `helper:` stammen vom erhöhten Hilfsprozess („Als Admin wiederholen“, „Als Admin öffnen“). Stürzt DuxNav ab, steht der Bericht dazu (etwa ein Panic mit Stack) ebenfalls am Ende des Logs. Das Log ist in jeder Sprache der Oberfläche englisch.

Die Einstellung „Protokollstufe“ bestimmt, was sonst noch hineinkommt:

| Stufe | Inhalt |
|---|---|
| Nur Fehler | Nur Fehler |
| **Normal** | Fehler, Hinweise, Start und Ende, nach dem ersten Bild auch, wie lange der Start in welchem Schritt gedauert hat (`startup: …`) |
| Debug | Dazu die Spur von Drag & Drop (`dnd: …`), jede Befehlszeile mit ihrer Quelle (`command: … (key)`), auch zu den meisten Klicks in der Pfadleiste, in Panels, in den Menüs der Einstellungsseiten und im Dialog „Über DuxNav“, sowie Start und Ende jedes Jobs |

Die Stufe gilt sofort. Debug hilft bei Problemen, die sich schwer nachstellen lassen, z. B. Drag & Drop mit anderen Programmen. „Protokoll öffnen“ öffnet die Datei, „Ordner anzeigen“ öffnet den Konfigurationsordner in einem neuen Tab mit dem Cursor auf dem Log.

## Wenn DuxNav hängt

**Reagiert das Fenster noch** (z. B. ein Job oder ein Ordner, der nicht fertig wird): „Goroutine-Dump schreiben“ auf der Seite „Diagnose“ oder der Befehl `Diagnostics DUMP` schreibt eine Datei `goroutines-JJJJMMTT-hhmmss.txt` in den Konfigurationsordner. Sie zeigt, wo jeder Teil des Programms gerade steht; ein Dialog nennt den Pfad.

**Reagiert das Fenster nicht mehr:** Vorher auf der Seite „Diagnose“ „Profiling-Server starten (pprof)“ einschalten. Das startet einen Server auf `127.0.0.1`, standardmäßig an Port 6060 (anpassbar, falls er belegt ist). Hängt DuxNav, öffnet man

```
http://127.0.0.1:6060/debug/pprof/goroutine?debug=2
```

im Browser. Der Server läuft unabhängig vom Fenster und antwortet weiterhin. „Im Browser öffnen“ und „Link kopieren“ auf der Seite helfen dabei. Die Einstellung gilt sofort und bei jedem Start.

**Hängt DuxNav schon beim Start**, setzt man stattdessen die Umgebungsvariable `DUXNAV_PPROF` auf eine Loopback-Adresse. Sie hat Vorrang vor der Einstellung, die dann grau ist:

```powershell
$env:DUXNAV_PPROF = "127.0.0.1:6060"; .\duxnav.exe
```

## Konfigurationsdateien, die sich nicht lesen lassen

Ist eine Konfigurationsdatei kaputt, nennt ein Dialog Datei und Grund, und DuxNav überschreibt sie nicht. Siehe [Konfiguration](configuration.md#dateien-die-sich-nicht-lesen-lassen).

## Fehler melden

Hilfreich in einer Fehlermeldung: die Version (Dialog „Über DuxNav“, ⓘ im Panel „Einstellungen“; startet DuxNav nicht, Eigenschaften → Details von `duxnav.exe`), die Schritte zum Nachstellen, `duxnav.log` (am besten mit Protokollstufe Debug) und bei einem Hänger der Goroutine-Dump oder die pprof-Seite.

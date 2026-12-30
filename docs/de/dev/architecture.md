[English](../../en/dev/architecture.md) | Deutsch

# Architektur

Ein Überblick für alle, die am Code arbeiten: wie die Pakete zusammenhängen, welche Goroutine was besitzt und woher die Regeln in [Mitarbeiten](../contributing.md) kommen. Wie man baut und testet, steht in [Bauen und testen](building.md).

## Ziele, die den Code prägen

- **Die Oberfläche wartet nie auf die Platte.** Ein langsames Netzlaufwerk, eine hängende Shell-Erweiterung oder ein Ordner mit einer Million Einträgen dürfen das Fenster nicht einfrieren.
- **Benutzeraktionen sind Befehle.** Tasten, Mausklicks, Buttons, Menüs und die Befehlszeile führen dieselben Befehle aus. Was es als Befehl gibt, geht nicht daran vorbei, mit wenigen bewussten [Ausnahmen](#befehle).
- **Keine nativen Steuerelemente.** DuxNav zeichnet seine ganze Oberfläche selbst mit [Gio](https://gioui.org), im Immediate Mode. Listen sind virtualisiert: Gezeichnet werden nur sichtbare Zeilen.
- **Plattformcode bleibt am Rand.** DuxNav baut unter Linux, die Oberfläche eingeschlossen, auch wenn heute nur Windows unterstützt wird; Code nur für Windows liegt hinter Build-Tags.

## Pakete

```
cmd/duxnav/          Programmstart; läuft auch als erhöhter Hilfsprozess
cmd/genicon/         zeichnet das Programm-Icon (ICO, PNG, Windows-Ressource mit Icon und Versionsinformation)
cmd/genpo/           findet die Texte der Oberfläche im Code und hält die Übersetzungen aktuell
internal/ui/         Hauptfenster, Lister, Baum, Menüs, Panels, Job-Fenster, Befehle
internal/ui/widget/  eigene Widgets
internal/ui/theme/   Farben, Schriften, Theme-Dateien
internal/ui/uiicons/ SVG-Icons der Oberfläche (Tabler)
internal/app/        Anwendungszustand: Lister, Workspace, Baum, Favoriten, Einstellungen, Suche
internal/command/    Befehlszeilen: Parser, Registry, Platzhalter (ohne UI)
internal/job/        Job-Queue für Dateioperationen, Undo
internal/rename/     Rename-Engine: Muster, Schritte, Konflikte, Reihenfolge (ohne Plattenzugriff)
internal/config/     Konfigurationsdateien: JSONC, Versionen, Migration, Schemas
internal/backup/     Backup der Konfiguration in eine ZIP-Datei und zurück (ohne UI)
internal/vfs/        Dateisystem-Abstraktion; vfs/local, vfs/recyclebin
internal/icons/      Datei-Icons vom System, im Hintergrund, mit Cache
internal/elevate/    Protokoll für Dateisystem-Aufrufe im erhöhten Hilfsprozess
internal/platform/   Plattformcode (Laufwerke, bekannte Ordner, Verknüpfungen, Rechte), Windows und Stub
  platform/instance    eine Instanz je Konfigurationsordner, Pfade weiterreichen
  platform/elevation   Start und Absicherung des Hilfsprozesses (UAC, Named Pipe)
  platform/shell       Shell-Kontextmenü, Papierkorb
  platform/shellreg    Registry-Einträge, die Ordner, Laufwerke und Win+E in DuxNav öffnen
  platform/autostart   Start mit Windows (Run-Schlüssel)
  platform/dnd         Drag & Drop (OLE)
  platform/clip        Zwischenablage
  platform/hdrop       Dateilisten von Zwischenablage und Drag & Drop (CF_HDROP), geprüft gelesen
  platform/com         COM-Hilfen
  platform/win         Fenster-Hook
  platform/winpath     der eine Weg zu den Einträgen des Nutzers im Dateisystem, mit genauen Pfaden
internal/samefile/   ob beim Ersetzen eines Eintrags durch einen anderen die Datei verloren ginge (Job-Queue und Hilfsprozess)
internal/stage/      Zwischenlager für gedroppte Dateien, die ihre Quelle sofort löscht
internal/fontlist/   installierte Schriftfamilien
internal/i18n/       Texte der Oberfläche in der gewählten Sprache, übersetzbare Fehler, eigene Sprachdateien; lang/de.po
internal/i18n/po/    liest PO-Dateien, Pluralregeln
internal/diag/       dlog (Log mit Stufen), pprofsrv (pprof-Server), dump (Goroutine-Dump)
internal/version/    Version aus den Build-Informationen von Go, Plattform, Repository, Lizenz
internal/update/     Update-Prüfung auf GitHub, Download, Prüfsumme, Stufe und Tausch der EXE (ohne UI)
assets/              Programm-Icon
gio/                 Gio-Fork (Submodul), siehe Patches an Gio
```

Die Patches des Forks beschreibt [Patches an Gio](gio-patches.md).

Abhängigkeiten zeigen nach unten: `ui` nutzt `app`, `command`, `job` und den Rest; `app`, `job`, `rename`, `command`, `config` und `vfs` kennen Gio nicht und werden ohne Fenster getestet.

## Goroutinen und Zustand

**Der Zustand gehört der UI-Goroutine.** Die Typen in `internal/app` (Lister, Tabs, Baum) dürfen nur von der Goroutine benutzt werden, die die Frames zeichnet. Hintergrundarbeit schreibt nie direkt hinein.

**Die UI-Goroutine greift nie auf das Dateisystem zu.** Kein `os.Stat`, kein Lesen oder Schreiben, auch nicht für eine einzelne kleine Datei. Arbeit am Dateisystem läuft in einer eigenen Goroutine, und das Ergebnis kommt auf einem von zwei Wegen zurück:
- `Window.post(f)` reiht `f` ein, damit es vor dem nächsten Frame auf der UI-Goroutine läuft, und fordert ein Neuzeichnen an. Es darf von jeder Goroutine aus aufgerufen werden.
- Hintergrundarbeit in `app` (Lesen, Sortieren, Filtern, Beobachten) legt ihre Ergebnisse in einen mit Mutex geschützten Eingang, den `Update` einmal je Frame leert.

Befehle, die die Platte brauchen, etwa um einen Zielordner zu prüfen, nutzen `cmdCtx.later`: Die Prüfung läuft in einer Goroutine; gelingt sie, läuft die Aktion auf der UI-Goroutine. Die Befehlszeile bleibt bis dahin offen. Antwortet die Prüfung nach 30 Sekunden nicht, scheitert der Befehl, und eine späte Antwort wird verworfen; `cmdCtx.laterWait` hat keine Grenze, für das, was Windows selbst öffnet.

Daraus folgen weitere Regeln:
- **Ordner lesen** läuft in einer Goroutine je Ladevorgang, ist abbrechbar und liefert die Einträge in Blöcken. Die Liste zeigt sie, während der Ordner noch gelesen wird.
- **Icons** laden Worker-Pools in `internal/icons`, sichtbare Zeilen zuerst. Overlay-Icons haben eigene Worker, weil sie Shell-Erweiterungen fremder Programme fragen, und die können hängen; ein hängender Aufruf wird durch einen weiteren Worker ersetzt.
- **Laufwerke** werden parallel abgefragt; ein Laufwerk, das nicht innerhalb einer Sekunde antwortet, erscheint als „Antwortet nicht“, bis seine Antwort kommt.
- **Plätze je Laufwerk:** Ein Zugriff auf ein Netzlaufwerk, das nicht antwortet, lässt sich nicht abbrechen. Viewer, Ordnergrößen, Miniaturansichten und die Prüfung auf Unterordner im Baum begrenzen ihre gleichzeitigen Zugriffe deshalb je Laufwerk bzw. Freigabe (`winpath.VolumeKey`), nicht insgesamt; ein hängendes Laufwerk hält so nur sich selbst auf. Im Baum hat jeder Knoten höchstens eine laufende Auflistung; weiteres Neuladen wird gemerkt und nach ihrem Ende einmal nachgeholt.
- **Abbruch überall:** Einen Tab schließen, den Ordner wechseln oder einen Job abbrechen beendet die zugehörigen Goroutinen.
- **Timer** zeichnen über `time.AfterFunc` und ein Invalidate neu, nicht über Gios `InvalidateCmd{At}`, das Ereignisse erneut abspielt.

### Fallen unter Windows

- Das Gio-Fenster pumpt keine Nachrichten, während es einen Frame zeichnet. UI-Code darf nie eine synchrone Nachricht an das eigene Fenster schicken oder ein anderes Fenster synchron bedienen; das führt zum Deadlock.
- Das OLE-Drop-Ziel läuft auf einem eigenen Thread. Alles, was es an der Oberfläche tut, geht über `post`.
- Win32 schreibt gewöhnliche Pfade um: Es lässt einen Punkt oder ein Leerzeichen am Ende eines Namens weg (`C:\a\foo.` meint `C:\a\foo`, und das kann ein anderer Eintrag sein), hält `NUL` für ein Gerät und lehnt lange Pfade ab. Genau ist nur die Form `\\?\`. Jeder Zugriff auf Einträge des Nutzers geht deshalb durch `internal/platform/winpath`: Seine Funktionen ersetzen die aus `os` (`winpath.Stat`, `Open`, `ReadDir` …), `winpath.UTF16` gibt einen Pfad an Win32, `winpath.Long` liefert die genaue Form. Fehler nennen den gewöhnlichen Pfad. `TestGuard` [erzwingt das](building.md#der-wächter-für-pfade).
- Auch `filepath.Abs` fragt Windows und hängt am Arbeitsordner des Prozesses. `winpath.Resolve` macht stattdessen aus einem getippten Pfad oder dem Ziel eines Links einen vollen: allein aus dem Text und einem gegebenen Bezugsordner. In der Oberfläche ist das `folderOf`, der Ordner des Listers bzw. der, in dem eine Suche begann; `goPath` und `app.Location` kennen auch Namen wie „This PC“.
- Die Shell kennt keine genaue Form. `winpath.ShellUTF16` gibt ihr einen Pfad und lehnt einen ab, den sie für einen anderen Eintrag hielte (`winpath.ErrInexact`). Was etwas öffnet oder startet, geht über `platform.Open`, `Run`, `RunParams` oder `Start`; dort entscheidet `internal/platform/direct.go`, ob die Shell es tut, DuxNav das Programm direkt startet oder es abgelehnt wird.
- Go zählt manche Netzfehler zu `fs.ErrNotExist`. Bevor Code einen Eintrag für verschwunden hält, fragt er auch `platform.IsNetworkError`; sonst sieht ein Server, der kurz weg ist, wie eine gelöschte Datei aus.

## Dateisystem-Abstraktion

Alles Lesen von Ordnern läuft über Provider (`internal/vfs`):

```go
type Provider interface {
	List(ctx context.Context, dir string, out func([]Entry)) error
	Stat(dir, name string) (Entry, error)
}
```

Optionale Schnittstellen ergänzen das: `Opener` (Dateien lesen), `Watcher` (Änderungen melden) und `SubdirProber` (hat ein Ordner Unterordner, für die Aufklapper des Baums). Geschrieben wird nicht über Provider, sondern über die Job-Queue.

- `vfs.Mux` verteilt jeden Ort an einen Provider: standardmäßig das lokale Dateisystem, dazu Routen wie der Papierkorb. Kann ein Provider etwas nicht, antwortet er mit `vfs.ErrUnsupported`.
- **Virtuelle Orte** haben Pfade, die mit `::` beginnen, etwa der Papierkorb (`::{645FF040-…}`, der Parsing-Name der Shell) und Suchergebnisse (`::search\…`). Sie haben keinen Elternordner; schreibende Befehle sind dort gesperrt.
- **Die Suche** ist ein Provider, `app.SearchFS`: Ihr Ort trägt die ganze Suche, und ihn zu lesen heißt zu suchen. Der Lister lädt, streamt und bricht sie ab wie jeden Ordner. Treffer werden nie gespeichert, Neuladen sucht daher neu.
- `vfs/local` liest Ordner in Blöcken; unter Windows bringen die Einträge Größe, Zeiten und Attribute schon mit, ein eigenes `Stat` ist nicht nötig. Beobachtet wird mit fsnotify (unter Windows `ReadDirectoryChangesW`); Änderungen werden 100 ms gesammelt und in die Liste eingearbeitet, statt neu zu laden.

## Jobs

Alle Dateioperationen sind Jobs in einer Queue (`internal/job`): Kopieren, Verschieben, Löschen, in den Papierkorb, Wiederherstellen aus dem Papierkorb, neue Ordner, neue Dateien, Verknüpfungen, Umbenennen, Massen-Umbenennen und Undo.

- Die Queue begrenzt die parallele I/O je Laufwerk. Kopien auf dasselbe Ziellaufwerk warten in einer Spur hintereinander; in der Queue des Job-Fensters lässt sich ein Job an seiner Spur vorbei starten (`Queue.StartNow`).
- Ein Job beginnt, während seine Quelle noch gezählt wird.
- Konflikte und Fehler halten nur den betroffenen Eintrag auf; der Rest des Jobs läuft weiter.
- Jeder fertige Job hinterlässt Undo-Schritte (`job.UndoStep`). Undo ist selbst ein Job.
- Die Oberfläche liest Momentaufnahmen der Jobs und erfährt über Callbacks von Änderungen; `job` weiß nichts von der Oberfläche.
- Die Knöpfe im Job-Fenster rufen die Queue direkt auf, statt den Befehl `Jobs` auszuführen: Befehle laufen im Frame des Hauptfensters, und Abbrechen muss auch gehen, wenn das blockiert ist. Knöpfe und Befehl teilen ihre Bedingungen, und im Debug-Log steht ein Knopf als der Befehl, dem er entspricht.
- „Als Admin wiederholen“ führt die gescheiterten Einträge erneut und den ganzen Rest des Jobs über `internal/elevate` aus: Die Dateisystem-Aufrufe des Jobs gehen ab dann über eine Named Pipe an einen Hilfsprozess, der mit UAC gestartet wurde. Die Pipe kann nur der Nutzer öffnen, und der Hilfsprozess muss ein zufälliges Token kennen. Jeder Job meldet dem Hilfsprozess seine Ordner an (ein Lease); Aufrufe außerhalb davon lehnt er ab, ebenso Geräte- und Volume-Pfade und `..`. Der Job hält beim Start fest, wohin seine Pfade führen; der Hilfsprozess öffnet jeden Eintrag, prüft am Handle, dass er dort liegt, und arbeitet über dieses Handle (die `Exact`-Funktionen in `internal/platform` und `vfs/local`).
- „Als Admin öffnen“ nutzt denselben Hilfsprozess mit einem Lease nur zum Lesen (`Client.LeaseRead`): Er kann den Ordner des Tabs auflisten, beobachten und lesen, aber nichts ändern.
- Massen-Umbenennungen kommen aus der Rename-Engine (`internal/rename`), die die neuen Namen berechnet und Konflikte findet, ohne die Platte anzufassen. Der Job benennt alles oder nichts um: Ketten und Tausch funktionieren, ein Fehler oder Abbruch stellt die alten Namen wieder her.

## Befehle

`internal/command` parst Befehlszeilen und weiß nichts von der Oberfläche:

- Eine `Registry` hält `Spec`s, jede mit Namen, Argumenten (`ArgSpec`: String, Pfad, Enum, Int, Flag) und einer Funktion zum Ausführen. Sie ist generisch über den Kontext, in dem ein Befehl läuft.
- `Run` parst eine Zeile, ersetzt Platzhalter, bindet die Argumente und führt den Befehl aus. `Check` tut dasselbe ohne Ausführen und fragt das `Enabled` des Befehls: Ein Befehl, der nichts zu tun hat, liefert `ErrDisabled` („not available here“). Darüber grauen Menüs ihre Einträge aus; Tasten und die Befehlszeile prüfen genauso. `Enabled` darf nicht blockieren und nicht auf die Platte zugreifen.
- `Validate` prüft eine Zeile ohne Kontext, etwa die Befehle in `keymap.json` und `toolbars.json`.

Die Befehle selbst registriert `internal/ui` (`commands_*.go`), weil sie Fokus, Editoren und den Frame brauchen. Sie laufen auf der UI-Goroutine.

- **Text aus Platzhaltern** ist markiert, damit eine Datei namens `%TEMP%.txt` nicht als Variable gilt: Code, der in einem Pfad Variablen auflöst, nimmt `Args.Marked`, aller übrige den reinen Text aus `Args.String`.
- **Bewusst direkt** bleiben Auswählen und Tippen, Ziehen und Ablegen, der Klick auf einen Spaltenkopf, Antworten in Dialogen, die Einträge des Windows-Kontextmenüs, die Knöpfe im Job-Fenster, die Bedienelemente des Panels „Einstellungen“ und das Menü einer Toolbar, das die angeklickte Toolbar meint und keinen Namen.

## Konfiguration

`internal/config` liest und schreibt die Dateien im Konfigurationsordner (`%APPDATA%\DuxNav`, im Portable-Modus `config` neben der EXE).

- Gelesen wird JSONC (Kommentare und Trailing Commas), geschrieben striktes, eingerücktes JSON.
- Jede Datei hat ein Feld `"version"`. Ältere Versionen werden beim Lesen schrittweise migriert.
- Mehrere Dateien werden gegen JSON-Schemas geprüft, die DuxNav nach `schemas/` im Konfigurationsordner schreibt; Dateien, die DuxNav schreibt, verweisen mit `"$schema"` darauf.
- Die Oberfläche beobachtet die Dateien und lädt sie neu, wenn sie sich auf der Platte ändern. Eine Datei, die sich nicht lesen lässt, behält den letzten guten Stand, und die Seiten, die sie bearbeiten, sind gesperrt.
- Um eigene Speicherungen von Änderungen von außen zu unterscheiden, merkt sich DuxNav die zuletzt gespeicherten Stände (`app.OwnDocs`). Hat es einen davon zurückgelesen, gelten ältere wieder als Änderung von außen; eine zurückgespielte Datei gilt also.
- Eine Standard-Toolbar mit unveränderten Buttons steht als Verweis (`"default"`) in der Datei, nicht als Kopie; so bekommt sie die Buttons späterer Versionen.
- Das Wiederherstellen eines [Backups](../backup.md) tauscht die Dateien erst aus, wenn das Fenster geschlossen ist, in `cmd/duxnav`: Dann liest und schreibt sie nichts mehr. Danach startet DuxNav neu; das Ergebnis bekommt der neue Prozess in der Variable `DUXNAV_RESTORED`. Eine neue Konfigurationsdatei braucht einen Eintrag in `configWatches` (mit `check`) und in `backupParts` und ihren Saver in `configSaved`.
- Tests setzen den Ordner mit `config.SetDir` und berühren nie die echte Konfiguration.

Die Sicht des Nutzers darauf steht in [Konfiguration](../configuration.md).

## Sprache

Der Text im Code ist englisch und zugleich der Schlüssel seiner Übersetzung (`internal/i18n`): `T` übersetzt einen Text, `Tf` einen mit Platzhaltern, `N` einen mit Mehrzahl, `C` einen mit Kontext für gleiche englische Wörter verschiedener Bedeutung. Deutsch ist als `internal/i18n/lang/de.po` eingebaut; eigene Dateien der Nutzer im Ordner `lang` des Konfigurationsordners liest und beobachtet die Oberfläche.

- **Fehler**, die der Nutzer sehen kann, werden mit `i18n.Errorf` angelegt und mit `i18n.ErrText(err)` gezeigt. Ins Log kommt `err.Error()`, das immer englisch ist.
- **Keine Logik am Text von Fehlern:** Sie tragen ihre Angaben als Felder und werden mit `errors.Is` und `errors.As` geprüft.
- **Nicht übersetzt** werden Befehle und ihre Syntaxfehler, das Log und die technischen Gründe zu Konfigurationsdateien.
- **Standard-Toolbars** bleiben im Speicher und in der Datei englisch; übersetzt wird beim Zeichnen.

Wie Texte dazukommen, steht unter [Übersetzungen](building.md#übersetzungen).

## Diagnose

- `diag/dlog` schreibt `duxnav.log` mit Stufen und rotiert es bei 1 MB.
- `diag/pprofsrv` bietet Gos pprof auf 127.0.0.1 an, wenn die Einstellung oder die Variable `DUXNAV_PPROF` es verlangt.
- `diag/dump` schreibt einen Goroutine-Dump in den Konfigurationsordner.

Wie Nutzer sie einsetzen, steht in [Fehlersuche](../troubleshooting.md).

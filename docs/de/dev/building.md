[English](../../en/dev/building.md) | Deutsch

# Bauen und testen

Diese Seite ist für alle, die DuxNav aus dem Quelltext bauen oder am Code arbeiten. Zur Bedienung siehe die [Dokumentation](../index.md).

## Voraussetzungen

- Go 1.27.1 oder neuer (die Version aus `go.mod`).
- Git, für das Submodul und für die Version im Programm.
- Windows 10 oder 11. Getestet ist nur Windows. DuxNav baut auch unter Linux, die Oberfläche eingeschlossen (siehe [Unter Linux bauen](#unter-linux-bauen)); laufen soll es dort noch nicht, und macOS ist nicht abgedeckt.

DuxNav nutzt einen Fork von [Gio](https://gioui.org) als Git-Submodul in `gio/` (Repository `github.com/waringer/gio`, Branch `DuxNav-Fixes`). `go.mod` verweist mit `replace gioui.org => ./gio` darauf. Ohne das Submodul scheitert der Build. Was der Fork ändert, steht in [Patches an Gio](gio-patches.md).

## Quelltext holen

```powershell
git clone --recurse-submodules https://github.com/waringer/DuxNav.git
```

In einem bestehenden Checkout oder nach einem Pull, der das Submodul verschoben hat:

```powershell
git submodule update --init
```

## Starten und bauen

Aus dem Quelltext starten; ein Pfad öffnet sich als neuer Tab, ohne Pfad kommt die letzte Sitzung zurück:

```powershell
go run ./cmd/duxnav C:\Windows
```

Das Programm bauen:

```powershell
go build -ldflags "-H windowsgui" -o duxnav.exe ./cmd/duxnav
```

### Unter Linux bauen

Unter Linux braucht Gio cgo und die Entwicklerpakete für Wayland, X11, xkbcommon, EGL und Vulkan; die [Gio-Doku](https://gioui.org/doc/install/linux) nennt sie je Distribution. Dann unter Linux selbst bauen:

```bash
go build -o duxnav ./cmd/duxnav
```

Das Programm startet, aber vieles ist unter Linux noch nicht umgesetzt: unter anderem Papierkorb, Zwischenablage, Shell-Kontextmenü, „Als Admin wiederholen“ und Drag & Drop mit anderen Programmen. Von Windows aus mit `GOOS=linux` zu bauen, geht für `cmd/duxnav` und `internal/ui` nicht, weil cgo dort aus ist (siehe [Prüfungen vor einem Pull Request](#prüfungen-vor-einem-pull-request)).

Ohne `-H windowsgui` öffnet Windows neben DuxNav ein zusätzliches, leeres Konsolenfenster. Beim Debuggen kann das nützlich sein, weil Panics dann sofort dort erscheinen; in `duxnav.log` landen sie so oder so.

Für Windows auf ARM baut man mit `GOARCH=arm64`; das geht auch auf einem x64-Rechner:

```powershell
$env:GOARCH = 'arm64'
```

```powershell
go build -ldflags "-H windowsgui" -o duxnav-arm64.exe ./cmd/duxnav
```

```powershell
Remove-Item Env:GOARCH
```

Je Konfigurationsordner läuft nur ein DuxNav. Läuft schon eines, übergibt ein zweiter Start seinen Pfad an das offene Fenster und beendet sich. Um einen Build neben dem alltäglichen DuxNav auszuprobieren, hilft der Portable-Modus: Liegt eine leere Datei `duxnav.portable` neben der gebauten EXE, hält der Build seine Konfiguration in einem Ordner `config` daneben (siehe [Erste Schritte](../getting-started.md#portable-modus)).

### Die Version

Die Version im Dialog „Über DuxNav“ (F1) kommt aus den Build-Informationen, die `go build` aus Git übernimmt:
- `dev` mit dem Commit und seiner Zeit;
- bei nicht committeten Änderungen zusätzlich `modified`;
- ein Build aus einem Ordner ohne Git zeigt nur `dev`.

Go übernimmt einen Tag nur dann in die Build-Informationen, wenn er eine semantische Version ist (`v1.2.3`); Tags wie `Alpha-2026-12-09.01` sind das nicht. Der [Release-Build](#releases) setzt die Version deshalb ausdrücklich, und das geht auch von Hand:

```powershell
go build -ldflags "-H windowsgui -X github.com/waringer/DuxNav/internal/version.Override=Alpha-2026-12-09.01" -o duxnav.exe ./cmd/duxnav
```

Nur ein Build mit einer solchen Version sieht auf GitHub nach [Updates](../updates.md) und installiert sie; ein `dev`-Build nie. Mit einer älteren Version lässt sich ein Update von Hand ausprobieren: den Build mit `duxnav.portable` in einen leeren Ordner legen, damit weder seine Konfiguration noch das geladene Update das DuxNav des Alltags berühren.

### Das Programm-Icon

`cmd/genicon` zeichnet das Programm-Icon und schreibt `assets/icon/duxnav.ico`, die PNG-Dateien daneben und die Windows-Ressourcen `cmd/duxnav/duxnav_windows_amd64.syso` und `duxnav_windows_arm64.syso`, die der Go-Linker einbindet (jeweils in den Build für ihre Architektur). Die erzeugten Dateien liegen im Repository; nötig ist der Aufruf nur, wenn sich das Icon oder die Versionsinformation in `cmd/genicon` ändert:

```powershell
go run ./cmd/genicon
```

Die Zeichnung folgt `assets/icon/duxnav.svg`.

Die Ressourcen enthalten auch die Versionsinformation, die der Explorer unter Eigenschaften → Details zeigt. Im Repository steht dort keine Version (`dev`, Dateiversion `0.0.0.0`); der Test `TestSysoCurrent` schlägt fehl, wenn die Ressourcen im Repository nicht mehr aktuell sind. Der [Release-Build](#releases) schreibt vor `go build` die Version seines Tags hinein. Für einen eigenen Build mit Version dasselbe zusammen mit `version.Override`, danach die Ressourcen zurücksetzen:

```powershell
go run ./cmd/genicon -sysoonly -version Alpha-2026-12-09.01
```

```powershell
go run ./cmd/genicon -sysoonly
```

`-sysoonly` schreibt nur die Ressourcen, nicht die ICO- und PNG-Dateien. Die Dateiversion entsteht aus dem Tag (`Alpha-2026-12-09.01` → `2026.12.9.1`); Alpha und Beta sind als Vorabversion markiert.

## Übersetzungen

`cmd/genpo` findet die Texte der Oberfläche im Code und hält `internal/i18n/lang/de.po` aktuell. Nach neuen oder geänderten Texten übernimmt sie:

```powershell
go run ./cmd/genpo -update
```

Dann die neuen Einträge in `de.po` übersetzen und prüfen:

```powershell
go run ./cmd/genpo -check
```

`-check` meldet Texte, die nicht über `internal/i18n` laufen, unpassende Platzhalter und fehlende Übersetzungen; der Test `TestRepo` in `cmd/genpo` tut dasselbe. Ein Text, der bewusst fest bleibt, bekommt in seiner Zeile oder über der Anweisung einen Kommentar `//i18n:skip <Grund>`. `-why "<Text>"` zeigt, auf welchem Weg ein fester Text angezeigt wird, `-report` listet alle festen Texte.

## Tests

```powershell
go vet ./cmd/... ./internal/...
```

```powershell
go test ./cmd/... ./internal/...
```

Die Tests berühren weder die eigene Konfiguration noch die Zwischenablage oder den Papierkorb: Sie nutzen temporäre Ordner und Fakes. Ist der Temp-Ordner mit Kurznamen angegeben (`C:\Users\ABCDEF~1\…`) oder liegt er unter einem versteckten Ordner (standardmäßig `AppData`), nehmen die Tests stattdessen seine Langform oder einen Ordner `DuxNavTest-…` in `%PUBLIC%`, den sie danach wieder löschen. Einige Tests, die das echte System brauchen, laufen nur auf Wunsch, über Umgebungsvariablen:

| Variable | Test |
|---|---|
| `DUXNAV_TEST_RECYCLE=1` | Verschiebt Testdateien in den echten Papierkorb und zurück |
| `DUXNAV_TEST_CLIPBOARD=1` | Nutzt die echte Zwischenablage und überschreibt ihren Inhalt |
| `DUXNAV_TEST_VOLUME=<Pfad>` | Protokolliert, zu welchem Laufwerk ein Pfad gehört, etwa zu einem Netzlaufwerk |
| `DUXNAV_TEST_WATCH=<Ordner>` | Beobachtet den Ordner zwei Sekunden lang, nur lesend; gedacht für Netzlaufwerke |
| `DUXNAV_TEST_SERVER=<Server>` | Server für den UNC-Test (Standard `localhost`); er braucht mindestens eine sichtbare Freigabe |
| `DUXNAV_TEST_NOBIN=<Ordner>` | Prüft in einem Ordner ohne Papierkorb, etwa `\\wsl.localhost\Ubuntu\tmp`, dass nichts ungefragt endgültig gelöscht wird |

Tests weisen Paketvariablen, die Goroutinen im Hintergrund lesen, etwa `statPath` oder `readLink`, nie selbst zu: Eine Goroutine kann ihren Test überleben, und der Race-Detector meldet das. Stattdessen die Funktion dahinter austauschen (`testHook.use` in `internal/ui/hooks_test.go`, `useReadLink` in `internal/app/main_test.go`).

Die Tests von `internal/app`, `internal/job` und `internal/ui` benennen Dateien mit `Rename`, `Remove` und `RemoveAll` aus `internal/testtemp` um bzw. löschen sie damit, nicht mit denen aus `os`: Im Hintergrund kann etwas einen Ordner kurz offen haben, und Windows lehnt dann ab. Die Helfer versuchen es bis zu 5 Sekunden lang erneut. `TestGuard` in `internal/testtemp/guard_test.go` setzt das durch, ausgenommen in `Cleanup`. Außerdem warten Tests auf ein Ereignis, etwa eine angemeldete Überwachung, nie eine feste Zeit.

In PowerShell die Variable für die Sitzung setzen und die Tests starten:

```powershell
$env:DUXNAV_TEST_CLIPBOARD = '1'; go test ./internal/platform/clip
```

### Der Wächter für Pfade

`TestGuard` in `internal/platform/winpath/guard_test.go` durchsucht den Quelltext von `internal` und `cmd` und scheitert, wo Code Funktionen wie `os.Stat`, `filepath.Abs` oder `windows.UTF16PtrFromString` direkt aufruft. Stattdessen die Gegenstücke in `winpath` nehmen (siehe [Architektur](architecture.md#fallen-unter-windows)). Ein direkter Aufruf ist nur richtig, wenn sein Pfad als `winpath.Long(…)` übergeben wird; bei `os.Rename` und `os.Link` gilt das für beide Pfade, bei `os.Symlink` für den zweiten, denn der erste ist der Text des Ziels. Ausnahmen, etwa für DuxNavs eigene Dateien, stehen dort in der Liste `allowed`, jede mit ihrem Grund; der Test meldet auch Ausnahmen, die keiner mehr braucht. Tests und Dateien für andere Systeme (`*_other.go`) prüft er nicht.

### Tests der Oberfläche

Die Tests der Oberfläche schicken Maus- und Tastatur-Ereignisse durch Gios Input-Router (`input.Router`) und prüfen das Ergebnis; ein Fenster brauchen sie nicht. In Gio erreichen Ereignisse nur Handler, die in einem früheren Frame registriert wurden, und Pointer-Handler brauchen eine umgebende Area; ein Test zeichnet deshalb meist erst einen Frame, bevor er Ereignisse schickt.

### Screenshots ohne Fenster

Zur Sichtkontrolle lässt sich das Hauptfenster ohne Bildschirm als PNG rendern:

```powershell
$env:DUXNAV_SHOT = 'out.png'; $env:DUXNAV_SHOT_DIR = 'C:\Windows'; go test -run TestScreenshot ./internal/ui
```

Weitere Variablen ergänzen das Bild:

| Variable | Zeigt |
|---|---|
| `DUXNAV_SHOT_TABS=1` | weitere Tabs, einer davon gesperrt |
| `DUXNAV_SHOT_MENU=1` | das Kontextmenü zweier Einträge; `single`: eines Eintrags |
| `DUXNAV_SHOT_FILTER=<Text>` | den Schnellfilter mit diesem Text |
| `DUXNAV_SHOT_EDIT=1` | den Pfadeditor |
| `DUXNAV_SHOT_PICKER=1` | das Icon-Panel eines Favoriten; `file` mit den Icons aus `imageres.dll`, `path` mit Vorschlägen im Pfadfeld, `browse` mit dem Mini-Browser, `menu` mit dem Quellen-Menü |
| `DUXNAV_SHOT_CONFLICT=1` | die Konfliktfrage im Hauptfenster |

Ein Job-Fenster mit einem pausierten Beispiel-Job:

```powershell
$env:DUXNAV_SHOT_JOBS = 'jobs.png'; go test -run TestJobWindowScreenshot ./internal/ui
```

`DUXNAV_SHOT_JOBS_QUEUE=1` zeigt den Tab „Warteschlange“, `DUXNAV_SHOT_JOBS_RUNNING=1` einen laufenden Job mit Graph, `DUXNAV_SHOT_JOBS_ERRORS=1` die Fehlerliste eines fertigen Jobs und `DUXNAV_SHOT_JOBS_CONFLICT=1` eine Konfliktfrage im Job-Fenster.

Die Seite „Backup“ und den Dialog „Einstellungen wiederherstellen“, je in mehreren PNG-Dateien, deren Namen mit dem Wert beginnen:

```powershell
$env:DUXNAV_BACKUP_SHOT = 'C:\Temp\backup-'; go test -run 'TestBackupListShot|TestRestoreShot' ./internal/ui
```

## Prüfungen vor einem Pull Request

Alle diese Prüfungen müssen durchlaufen:

```powershell
gofmt -l ./cmd ./internal
```

```powershell
go vet ./cmd/... ./internal/...
```

```powershell
go test ./cmd/... ./internal/...
```

```powershell
$env:GOOS = 'linux'; go build ./...; Remove-Item Env:GOOS
```

```powershell
staticcheck ./cmd/... ./internal/...
```

- `gofmt -l` nennt Dateien, die nicht formatiert sind; die Liste muss leer sein.
- Der Linux-Build hält den Code portabel. Plattformcode liegt hinter Build-Tags (`_windows.go`, `_other.go`). Von Windows aus gebaut, scheitern `cmd/duxnav` und `internal/ui` erwartungsgemäß, weil Gio unter Linux cgo braucht; alle anderen Pakete müssen bauen. Unter Linux selbst baut alles (siehe [Unter Linux bauen](#unter-linux-bauen)).
- [staticcheck](https://staticcheck.dev) wird mit `go install honnef.co/go/tools/cmd/staticcheck@2026.2.2` installiert, der Version, die auch die CI nimmt.

GitHub führt dieselben Prüfungen für jeden Pull Request und jeden Push auf `master` aus (`.github/workflows/ci.yml`). Zusätzlich laufen die Tests von `job`, `app`, `update` und `config` mit dem Race Detector (`-race`, braucht cgo) und [govulncheck](https://go.dev/doc/security/vuln/), und für Linux baut es jedes Paket außer `cmd/duxnav`, `internal/ui` und `internal/ui/widget`. Dazu baut es `duxnav.exe` für x64 und ARM64 und führt auf einem Runner mit Windows auf ARM noch einmal `go vet` und die Tests aus. Ein neuer Push auf einen Pull Request bricht den Lauf ab, der für ihn noch läuft. Unter Actions lässt sich der Workflow auch von Hand starten.

## Releases

Ein Release entsteht aus einem Tag `Alpha-<Datum>.<Nummer>`, etwa `Alpha-2026-12-09.01`:

1. In `CHANGELOG.md` und `docs/de/changelog.md` einen Abschnitt anlegen, dessen Überschrift mit dem Namen des Tags beginnt (`## Alpha-2026-12-09.01: …`).
2. Den Commit auf `master` pushen.
3. Den Tag auf diesen Commit setzen und pushen:

```powershell
git tag Alpha-2026-12-09.01
```

```powershell
git push origin Alpha-2026-12-09.01
```

Der Workflow `.github/workflows/release.yml` prüft dann, dass der Commit auf `master` liegt und `CHANGELOG.md` den Abschnitt hat, führt alle Prüfungen von `ci.yml` aus (x64 und Windows auf ARM). Er baut `duxnav.exe` für x64 und ARM64 mit der Version aus dem Tag, auch in der Versionsinformation der Exe, und veröffentlicht ein Pre-Release mit `duxnav-<Tag>-windows-amd64.zip` und `duxnav-<Tag>-windows-arm64.zip` (jeweils Programm, Lizenzen, README, Changelog) und `SHA256SUMS.txt`. Vor dem Veröffentlichen erzeugt er für diese drei Dateien eine signierte [Attestation](../updates.md#herkunft-prüfen) und legt sie dem Release als `attestation.sigstore.json` bei. Der Text des Releases ist der Abschnitt aus `CHANGELOG.md`, gefolgt von einem Hinweis, dass der ARM64-Build nicht von Hand ausprobiert ist. Scheitert ein Schritt, entsteht kein Release; nach der Korrektur den Tag löschen (lokal und auf GitHub) und neu setzen.

Das [Update](../updates.md) in DuxNav verlässt sich auf diese Namen: die ZIP-Datei `duxnav-<Tag>-windows-<arch>.zip` mit `duxnav.exe` auf oberster Ebene und `SHA256SUMS.txt` mit einer Zeile je ZIP-Datei. Wer sie in `release.yml` ändert, nimmt allen schon installierten Versionen das Update. Versionen nach `Alpha-2026-12-18.01` prüfen außerdem `attestation.sigstore.json` und erwarten, dass sie von `.github/workflows/release.yml` in diesem Repository stammt; werden das Asset, die Workflow-Datei oder das Repository umbenannt, können sie das Update nicht prüfen und fragen vor dem Installieren nach. Versionen nach `Alpha-2026-12-21.01` erwarten außerdem, dass die Attestation zum Tag des Releases und zum Namen der ZIP-Datei gehört; ein auf einem Branch gebautes Release gilt als nicht geprüft.

Mehr dazu, wie Änderungen entstehen, steht in [Mitarbeiten](../contributing.md).

[English](../en/updates.md) | Deutsch

# Updates

DuxNav kann auf GitHub nachsehen, ob es ein neueres Release gibt, und es selbst installieren: auf Klick auf „Update“ oder im Hintergrund geladen und beim nächsten Start installiert. Die Prüfung ist aus, bis man ihr zustimmt, und lässt sich jederzeit wieder abschalten.

Nur Release-Builds prüfen und installieren (Versionen wie `Alpha-2026-12-12.01`; erkannt werden auch `Beta-…` und `Release-…`). Ein eigener Build (Version `dev …`) fragt GitHub nie und installiert nichts; die Seite „Updates“ sagt das.

## Prüfung auf neue Versionen

- **Erster Start:** Eine Leiste unter den Toolbars fragt „Soll DuxNav einmal am Tag auf GitHub nach neuen Versionen suchen?“ mit „Ja“, „Nein“ und ×. „Ja“ und „Nein“ werden gespeichert; × schließt die Leiste bis zum nächsten Start, ohne etwas zu speichern.
- **Einstellung:** Checkbox „Auf GitHub nach neuen Versionen suchen“ auf der Seite [Updates](settings.md#updates) des Panels „Einstellungen“ oder `Settings update.check=on|off|toggle`. Sie wirkt sofort; Ausschalten bricht eine laufende Prüfung ab.
- **Wann:** 10 Sekunden nach dem Start (bzw. nach dem Einschalten), danach alle 24 Stunden, solange DuxNav läuft. Die Prüfung läuft im Hintergrund; das Fenster wartet nie darauf. Das Ergebnis steht zusätzlich in `duxnav.log`.
- **Fehler** (kein Netz, Firewall, GitHub antwortet nicht) zeigen keinen Dialog, denn die Prüfung läuft ungefragt. Der letzte Fehler steht rot im Dialog „Über DuxNav“ und auf der Seite „Updates“ sowie in `duxnav.log`.

## Kanal

- **Pre-Release oder Release** entscheidet allein die Markierung auf GitHub, nicht der Tag. Jeder neue Build erscheint zuerst als Pre-Release; ist er getestet, wird er auf GitHub zum Release umgeschaltet und behält seinen Tag `Alpha-…`.
- **Einstellung** „Gesuchte Versionen“ auf der Seite „Updates“ (`update.channel`, auch `Settings update.channel=prerelease|release`):
  - **Vorabversionen und Releases:** die neueste Version, ob Pre-Release oder nicht.
  - **Nur Releases:** nur Voll-Releases.
  - Ohne Wert folgt sie dem laufenden Build: `Alpha-…` und `Beta-…` suchen Pre-Releases, `Release-…` nur Releases. Da die Builds `Alpha-…` heißen, auch die zum Release umgeschalteten, heißt das bis auf Weiteres „Vorabversionen und Releases“.
- **Reihenfolge:** Neuer ist das spätere Datum bzw. die höhere Nummer des Tages, über `Alpha-`, `Beta-` und `Release-` hinweg; bei gleichem Datum und gleicher Nummer ist `Release-` neuer.
- **Wechsel:** Er prüft sofort neu, wenn die Prüfung an ist. Bei „Nur Releases“ verschwindet ein schon gefundenes Pre-Release samt Leiste und Punkt, ein im Hintergrund geladenes wird verworfen. Ein Download, der per „Update“ läuft, läuft zu Ende.
- **Kein Downgrade:** Angeboten wird nur, was neuer ist als die laufende Version. Wer ein Alpha auf „Nur Releases“ umstellt, bekommt das nächste Update mit einem Release, das neuer ist als dieses Alpha.

## Eine neue Version ist da

- **Leiste:** „DuxNav Alpha-… ist verfügbar (installiert ist Alpha-…).“ mit „Update“, „Neuerungen“ und ×.
  - „Neuerungen“ öffnet die Seite des Releases auf GitHub.
  - × blendet die Leiste für diese Version aus (gespeichert als `update.dismissed`); eine neuere Version zeigt sie wieder.
- **Punkt:** Solange eine neue Version wartet, markiert ein kleiner Punkt in der Akzentfarbe die Toolbar-Knöpfe und Menüeinträge, die dorthin führen (`About`, `Update …`, `Settings PAGE=updates`), in der Standard-Toolbar also das Zahnrad und „Über DuxNav“ in dessen Menü, dazu den Eintrag „Updates“ in der Seitenliste des Panels „Einstellungen“. Der Punkt bleibt auch nach × an der Leiste.
- **Dialog „Über DuxNav“** (F1): Unter der Version steht der Stand der Prüfung, etwa „Aktuell (geprüft: 14:03)“, „Alpha-… ist verfügbar (geprüft: 14:03)“, „Suche nach Updates…“ oder „Die Prüfung auf Updates ist aus“, mit den Links „Update“, „Neuerungen“ und „Jetzt prüfen“. „Jetzt prüfen“ prüft sofort, auch bei ausgeschalteter Prüfung; der Dialog bleibt offen.
- **Seite „Updates“** der Einstellungen: derselbe Stand unter „Status“, mit den Knöpfen „Jetzt prüfen“, „Update“ und „Neuerungen“.

## Update installieren

- **Einstellung** „Wenn es eine neue Version gibt“ auf der Seite „Updates“ (`update.install`):
  - **Vor dem Installieren fragen** (Standard): Geladen wird erst nach einem Klick auf „Update“.
  - **Beim nächsten Start installieren:** DuxNav lädt eine neue Version sofort im Hintergrund und prüft sie; der nächste Start installiert sie. Bis dahin steht in der Leiste „DuxNav Alpha-… ist bereit und wird beim nächsten Start installiert.“ mit „Jetzt neu starten“. Der Wechsel zurück auf „Vor dem Installieren fragen“ bricht das Laden ab und verwirft eine schon geladene Version.
- **„Update“** (Leiste, „Über DuxNav“, Seite „Updates“ oder `Update INSTALL`) lädt die neue Version; die Leiste zeigt den Fortschritt mit „Abbrechen“, das auch schon Geladenes verwirft. Danach schließt DuxNav, ersetzt `duxnav.exe` und startet neu; Tabs und Ordner stellen sich wieder her. Laufen noch Jobs, fragt DuxNav vorher wie beim Schließen. Scheitert das Laden, nennt ein Dialog den Grund, und DuxNav läuft weiter. Lässt sich die [Herkunft](#herkunft-prüfen) nicht prüfen, fragt DuxNav, bevor es die ZIP-Datei lädt.
- **Nach dem Update** sagt eine Leiste einmal „DuxNav Alpha-… wurde installiert (vorher Alpha-…).“ mit „Neuerungen“.
- **Was geladen wird:** die ZIP-Datei des Releases für dieses System (`duxnav-<Version>-windows-amd64.zip` bzw. `-arm64.zip`), `SHA256SUMS.txt` und die Attestation (`attestation.sigstore.json`), die vor dem Laden der ZIP-Datei geprüft wird. Die ZIP-Datei muss zu ihrer Prüfsumme passen, sonst wird sie verworfen. DuxNav übernimmt daraus `duxnav.exe` und ersetzt `LICENSE`, `THIRD_PARTY_LICENSES`, `README.md` und `CHANGELOG.md` nur dort, wo sie schon neben dem Programm liegen.
- **Wo:** Bis zum Installieren wartet die geladene Version im Ordner `update` des [Konfigurationsordners](configuration.md). Vor dem Installieren prüft DuxNav das Programm noch einmal gegen seine Prüfsumme und verwirft eine geladene Version, die unbekannte Dateien enthält. Beim Installieren wird das alte Programm zu `duxnav.exe.old`; das löscht die neue Version, sobald die alte beendet ist, oder der nächste Start, wenn das nicht innerhalb von 30 Sekunden gelingt. Läuft noch ein zweites DuxNav aus einer älteren `duxnav.exe.old`, wird diese vorher in `duxnav.exe.old2` umbenannt (bis `.old9`) und später ebenso gelöscht. Bricht der Rechner genau zwischen den beiden Schritten des Tauschs ab, bleibt nur `duxnav.exe.old`; dann die Datei wieder in `duxnav.exe` umbenennen.
- **Scheitert das Installieren** (etwa ohne Schreibrecht im Ordner des Programms), bleibt das alte Programm, und ein Dialog beim Start nennt den Grund. Ein neuer Versuch beginnt mit der nächsten Prüfung.

## Herkunft prüfen

- **Was sie belegt:** Releases nach `Alpha-2026-12-18.01` tragen eine signierte Bescheinigung (Attestation) von GitHub (Build Provenance über [Sigstore](https://www.sigstore.dev/)). Sie belegt, dass der Workflow `.github/workflows/release.yml` des Repositorys `waringer/DuxNav` die ZIP-Datei mit genau diesem Namen und dieser Prüfsumme für genau diese Version gebaut hat.
- **Was DuxNav prüft**, bevor es die ZIP-Datei lädt: die Signatur, das Zertifikat bis zur Wurzel von Sigstore, Repository, Workflow und Tag des Releases darin, den Eintrag im öffentlichen Log von Sigstore und dass die Attestation vom Namen der ZIP-Datei und ihrer Prüfsumme aus `SHA256SUMS.txt` handelt. Eine ältere echte Version kann so nicht als neuere durchgehen. Diese Prüfsumme muss danach auch die geladene ZIP-Datei haben.
- **Kein weiterer Server:** Die Schlüssel von Sigstore sind in DuxNav eingebaut; die Attestation kommt wie die übrigen Dateien aus dem Release auf `github.com`.
- **Scheitert die Prüfung** oder hat das Release keine Attestation:
  - „Update“ fragt „Die Herkunft von DuxNav Alpha-… konnte nicht geprüft werden: …“ mit „Trotzdem installieren“ und „Abbrechen“ (vorgewählt). „Trotzdem installieren“ installiert die Version ohne diese Prüfung; die Prüfsumme muss weiterhin passen.
  - Im Hintergrund („Beim nächsten Start installieren“) fragt DuxNav nicht und installiert nichts. Der Grund steht rot im Status („Über DuxNav“, Seite „Updates“) und in `duxnav.log`; „Update“ fragt dann nach.
- **Von Hand** geht es für eine selbst geladene ZIP-Datei mit der [GitHub CLI](https://cli.github.com/): `gh attestation verify duxnav-<Version>-windows-amd64.zip --repo waringer/DuxNav --source-ref refs/tags/<Version>`.

## Datenschutz

- DuxNav fragt `https://api.github.com/repos/waringer/DuxNav/releases`, ohne Anmeldung und ohne Cookies. Ein Update lädt zusätzlich die Dateien des Releases von `github.com`, das auf `objects.githubusercontent.com` weiterleitet.
- **GitHubs Grenze:** Ohne Anmeldung beantwortet GitHub 60 Anfragen pro Stunde je IP-Adresse, geteilt von allen Rechnern dahinter (etwa in einem Firmennetz). Sind sie verbraucht, liest DuxNav stattdessen den Release-Feed `https://github.com/waringer/DuxNav/releases.atom`, der nicht auf die Grenze zählt. Da der Feed Pre-Releases nicht kennzeichnet, fragt DuxNav zusätzlich `https://github.com/waringer/DuxNav/releases/latest`, welche Version das neueste Release ist; auch das zählt nicht. Erst wenn auch der scheitert, meldet die Prüfung einen Fehler.
- GitHub sieht dabei die IP-Adresse des Rechners und im Header `User-Agent` die Version von DuxNav. Sonst wird nichts gesendet, keine Pfade und keine Einstellungen.
- Für eine Firewall braucht `duxnav.exe` Zugang zu `api.github.com`, `github.com` und `objects.githubusercontent.com`.

## Grenzen

- **Schreibrecht:** Liegt `duxnav.exe` in einem Ordner ohne Schreibrecht (etwa `C:\Program Files`), scheitert das Installieren; dann die neue Version von den [Releases](https://github.com/waringer/DuxNav/releases) laden. DuxNav fragt dafür nicht nach Administratorrechten. Wie das Update dort von Hand geht, steht unter [Administratorrechte](admin.md#wo-duxnavexe-liegen-sollte).
- **Als Administrator gestartet** installiert DuxNav kein Update; „Update“, „Jetzt neu starten“ und `Update INSTALL` nennen nur den Grund. Eine schon geladene Version bleibt liegen, und der nächste normale Start installiert sie; bis dahin steht in der Leiste „DuxNav Alpha-… ist bereit. Zum Installieren DuxNav normal starten.“ Der Grund: Jedes Programm des eigenen Kontos kann die geladene Version ändern und könnte so ein eigenes Programm mit Administratorrechten starten lassen. Ist UAC in Windows ganz ausgeschaltet, installiert DuxNav wie gewohnt.
- **Herkunft, keine Signatur des Programms:** Die Attestation belegt, dass die ZIP-Datei aus dem Release-Workflow stammt, nicht, dass der Code darin harmlos ist. `duxnav.exe` selbst ist nicht signiert, und Windows (SmartScreen) kennt die Attestation nicht. Die Prüfsumme allein schützt nur gegen beschädigte oder unvollständige Downloads, denn `SHA256SUMS.txt` kommt aus demselben Release.
- **Schlüssel von Sigstore:** Sie sind eingebaut und werden nicht nachgeladen. Wechselt Sigstore seine Schlüssel oder sein Log, scheitert die Prüfung, und „Update“ fragt nach, bis eine Version von DuxNav die neuen kennt.
- **Proxy:** DuxNav nimmt einen Proxy nur aus den Umgebungsvariablen `HTTPS_PROXY` und `NO_PROXY`, nicht den in Windows eingestellten.
- Releases gibt es nur für Windows (x64 und ARM64).
- Gesehen werden nur die 30 neuesten Releases; bei „Nur Releases“ fände DuxNav ein Release hinter mehr als 29 neueren Pre-Releases nicht. Der Release-Feed nennt nur die 10 neuesten; das neueste Release wird trotzdem gefunden.

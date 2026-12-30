[English](../../CONTRIBUTING.md) | Deutsch

# Mitarbeiten an DuxNav

Danke für die Hilfe. DuxNav ist in der Alpha-Phase und wird von einer Person gepflegt. Änderungen daher bitte klein halten und größere vorher besprechen.

## Fehler melden

Ein Issue auf GitHub öffnen. [Fehler melden](troubleshooting.md#fehler-melden) nennt, was hilft: die Version aus dem Dialog „Über DuxNav“ (F1), die Schritte und, wenn DuxNav hängt, das Log oder einen Goroutine-Dump.

Sicherheitsprobleme gehören nicht in ein öffentliches Issue: siehe die [Sicherheitsrichtlinie](../../SECURITY.md) (Englisch).

## Ideen und größere Änderungen

Vor einer neuen Funktion oder einer größeren Änderung bitte erst ein Issue öffnen. Die [Roadmap](roadmap.md) zeigt, was geplant ist; für manches davon gibt es schon einen Entwurf, dem ein Pull Request folgen sollte.

## Pull Requests

- Wer einen Pull Request öffnet, stimmt zu, dass der Beitrag unter der Lizenz des Projekts steht, BSD-3-Clause (siehe [LICENSE](../../LICENSE)).
- Ein Thema je Pull Request, so klein wie möglich.
- [Bauen und testen](dev/building.md) beschreibt den Build und die Prüfungen, die durchlaufen müssen.
- Neue Tests müssen ohne den Fix scheitern. Das einmal prüfen, indem der Fix zurückgenommen wird.
- Tests dürfen die echte Zwischenablage, den Papierkorb und die Konfiguration des Nutzers nicht berühren: temporäre Ordner, `config.SetDir` und Fakes verwenden.
- Eine Änderung, die Nutzer bemerken, bekommt eine Zeile im [Changelog](changelog.md) (in einem Abschnitt „Unreleased“ ganz oben; fehlt er, wird er angelegt) und die passende Änderung der Nutzer-Doku.

## Code

[Architektur](dev/architecture.md) erklärt die Pakete und das Thread-Modell. Die wichtigsten Regeln:

- **Der UI-Thread greift nie auf das Dateisystem zu.** Kein `os.Stat`, kein Lesen oder Schreiben von Dateien, auch nicht „nur kurz“. Solche Arbeit läuft in einer Goroutine, das Ergebnis kommt über `post` zurück (in Befehlen: `cmdCtx.later`).
- **Dateien und Ordner des Nutzers nur über `winpath`,** nicht direkt über `os` oder Win32; ein Test [erzwingt das](dev/building.md#der-wächter-für-pfade).
- **Keine nativen OS-Dialoge, keine modalen Ketten, keine Sackgassen.** Panels wirken sofort; Meldungen erscheinen an Ort und Stelle.
- **Fehler als Dialog, nie in der Statusleiste.** Eingaben (Umbenennen, neuer Ordner) werden vorab geprüft; ein Fehler erscheint als Hinweis an der Eingabe, die offen bleibt.
- **Ein Tab ändert seine Einstellungen nie von selbst.** Nur der Nutzer, ein Befehl oder ein Preset ändert sie.
- Code, Kommentare und Bezeichner sind englisch.
- **Texte der Oberfläche** stehen im Code auf Englisch und laufen über `internal/i18n` (`T`, `Tf`, `N`, `C`; Fehler, die der Nutzer sehen kann: `i18n.Errorf`). Neue Texte brauchen ihre deutsche Übersetzung in `internal/i18n/lang/de.po`, siehe [Übersetzungen](dev/building.md#übersetzungen).
- Go-Dateien haben LF als Zeilenende und sind mit `gofmt` formatiert.
- Plattformcode gehört hinter Build-Tags; Pakete ohne Oberfläche müssen für Linux bauen.
- Dateien, die über etwa 1000 Zeilen wachsen, nach Zuständigkeit aufteilen; zusammengehörigen Zustand in eingebettete Structs legen.

## Dokumentation

Die Doku gibt es auf Englisch und Deutsch, in `docs/en/` und `docs/de/` mit denselben Dateinamen. Die Seiten für Entwickler liegen in `docs/en/dev/` und `docs/de/dev/`.

- Beide Sprachen im selben Pull Request ändern. Wer kein Deutsch schreibt, sagt es im Pull Request, dann wird der deutsche Text ergänzt.
- Die erste Zeile jeder Seite verweist auf das Gegenstück in der anderen Sprache. Abgesehen davon verlinkt jede Sprache nur in sich.
- Texte der Oberfläche stehen in Anführungszeichen und so, wie die Oberfläche sie in der Sprache der Seite zeigt: “Settings” auf englischen Seiten, „Einstellungen“ auf deutschen, wörtlich aus `internal/i18n/lang/de.po`. Dasselbe gilt für Tasten: Ctrl+Shift+P, Strg+Umschalt+P. Befehle und der Inhalt von Dateien bleiben englisch.
- Die Nutzerseiten beschreiben nur das heutige Verhalten: kein Verlauf, kein „seit Version …“. Änderungen über die Zeit gehören in den Changelog.
- Links auf Abschnitte anderer Seiten nennen die Datei: `keymap.md#…`. Wer einen Abschnitt verschiebt, lässt seine Überschrift gleich, damit der Anker bleibt.
- Markdown-Dateien haben CRLF als Zeilenende.

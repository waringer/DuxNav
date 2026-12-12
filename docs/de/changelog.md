[English](../../CHANGELOG.md) | Deutsch

# Änderungen

Was sich für Nutzer ändert, neueste oben. Versionen heißen `Alpha-<Datum>.<Nummer>`, etwa `Alpha-2026-12-09.01` für die erste Version dieses Tages.

## Alpha-2026-12-12.01: Hardlinks, symbolische Links und Junctions

- **Hardlinks erkennen:** Dateien mit mehr als einem Namen tragen unten links am Icon eine kleine Kette. Die neue Spalte „Links“ („Hard links“ im Menü des Spaltenkopfs, `Column SHOW=links`) zeigt die Zahl der Namen; nur in Ordnern, nicht sortierbar, auf Netzlaufwerken leer ([Links](links.md#hardlinks-erkennen)).
- **Springen:** Das Kontextmenü einer Datei mit Hardlinks hat ein Untermenü „Other hard links“ mit ihren anderen Namen; ein Klick zeigt deren Ordner mit dem Cursor auf dem Namen. An symbolischen Links und Junctions öffnet „Go to link target“ das Ziel. Neuer Befehl `Open LINKTARGET`; `Open CONTAINING` nimmt `PATH=` und geht damit überall, nicht nur in Suchergebnissen ([Befehle](commands.md#navigation)).
- **Links anlegen:** „Paste as link ▸“ im Kontextmenü eines Ordners bzw. des Ordnerhintergrunds legt Verknüpfungen, Hardlinks, symbolische Links oder Junctions auf die Einträge der Zwischenablage an; beim Ziehen mit der rechten Maustaste bietet „Create links here ▸“ dasselbe und ersetzt „Create shortcuts here“. Einträge, die nicht gehen können, fehlen. Befehl `Clipboard PASTELINK TYPE=shortcut|hard|symbolic|junction`, mit `RELATIVE` für relative symbolische Links. Ohne Entwicklermodus bietet ein gescheiterter symbolischer Link „Retry as admin“ an. Rückgängig entfernt nur den Link ([Links anlegen](links.md#hardlinks-anlegen)).
- **Hardlinks beim Kopieren erhalten:** neue Seite „Jobs“ in den [Einstellungen](settings.md#jobs) mit „Keep hard links when copying“ (`jobs.keepHardLinks`, Standard aus). Mehrere Namen einer Datei, die ein Job kopiert, bleiben im Ziel Hardlinks auf eine Kopie. `Settings PAGE=jobs` öffnet die Seite.
- **Update-Kanal:** neue Auswahl „Versions to look for“ auf der Seite „Updates“: „Pre-releases and releases“ oder „Releases only“ (`update.channel`). Ohne Wert sucht ein Alpha-Build wie bisher auch Pre-Releases. Ob eine Version ein Pre-Release ist, entscheidet ihre Markierung auf GitHub ([Kanal](updates.md#kanal)).
- **Dateipfad in der Pfadleiste:** Ein Dateipfad (auch ein Datei-Vorschlag oder `Go PATH=…`) öffnet den Ordner der Datei mit dem Cursor auf ihr, statt einen fehlenden Ordner zu zeigen. Ausgeführt wird nichts.
- **WSL:** `\\wsl.localhost` und `\\wsl$` listen die WSL-Distributionen, statt „The network path was not found“ zu melden.
- **Fokus:** Schließt man ein Job-Fenster, das vorn ist, bekommt das Hauptfenster den Fokus zurück statt eines anderen Programms.

## Alpha-2026-12-10.02: Updates von GitHub

- **Prüfung auf neue Versionen:** DuxNav kann einmal am Tag auf GitHub nachsehen, ob es ein neueres Release gibt ([Updates](updates.md)). Beim ersten Start fragt eine Leiste unter den Toolbars, ob es das tun soll; die Antwort lässt sich jederzeit auf der neuen Seite „Updates“ der [Einstellungen](settings.md#updates) ändern. GitHub sieht dabei nur die IP-Adresse und die Version von DuxNav.
- **Neue Version gefunden:** eine Leiste „DuxNav … is available“ mit „Update“, „What's new“ und ×. × blendet sie für diese Version aus; ein Punkt am Zahnrad der Toolbar, an „About“ in dessen Menü und an der Seite „Updates“ bleibt, bis sie installiert ist. Der Dialog „About DuxNav“ (F1) und die Seite „Updates“ zeigen den Stand der Prüfung mit „Check now“.
- **Update:** „Update“ lädt die neue Version mit Fortschritt, prüft ihre SHA256, schließt DuxNav, ersetzt `duxnav.exe` und startet neu; die Sitzung stellt sich wieder her. Laufende Jobs fragen vorher wie beim Schließen. Mit der Einstellung „Install at the next start“ lädt DuxNav eine neue Version im Hintergrund, und der nächste Start installiert sie; bis dahin bietet die Leiste „Restart now“ an. Nach einem Update sagt eine Leiste einmal, welche Version installiert wurde.
- **Neuer Befehl** [`Update`](commands.md#diagnose-und-information): `CHECK` prüft sofort, `PAGE` öffnet die Seite des Releases, `INSTALL` wirkt wie der Knopf „Update“.
- Ältere Versionen können sich nicht selbst aktualisieren: Diese Version einmal von Hand von den [Releases](https://github.com/waringer/DuxNav/releases) laden.

## Alpha-2026-12-10.01: Log mit Uhrzeit und Absturzberichten

- **Log:** Jede Zeile in `duxnav.log` beginnt mit Datum und Uhrzeit (mit Mikrosekunden), auch im Log des Helfers mit Admin-Rechten (`duxnav-helper.log`).
- **Absturzberichte:** Stürzt DuxNav ab, landet der Bericht (etwa ein Panic mit Stack) auch in `duxnav.log`; ein Build ohne Konsole verlor ihn bisher.

## Alpha-2026-12-09.01: erster öffentlicher Stand

Der erste öffentliche Stand von DuxNav. Er umfasst:

- **Layout:** zwei Lister nebeneinander oder übereinander, jeder mit Tabs; der zweite lässt sich ausblenden. Tabs lassen sich duplizieren, umsortieren, sperren, in den anderen Lister ziehen sowie als Tab-Gruppen speichern und laden. Die Sitzung wird beim Start wiederhergestellt.
- **Lister:** gestreamtes Listing, virtualisierte Ansichten (Details, List, Medium icons, Large icons), Sortierung über bis zu drei Spalten mit Zahlen als Zahlen, wählbare und verschiebbare Spalten, Auswahl per Gummiband und per Muster, Schnellfilter, versteckte und System-Dateien auf Wunsch, Live-Aktualisierung, Ordnergrößen auf Wunsch, „This PC“ und UNC-Freigaben, relative Datumsangaben.
- **Navigation:** Ordnerbaum mit Favoriten (mit eigenen Icons), Benutzerordnern, This PC, Netzwerk und Papierkorb; Pfadleiste mit Ordnermenüs; Pfadeditor mit Vervollständigung; Verlauf.
- **Dateioperationen:** Kopieren, Verschieben, Löschen und Papierkorb als parallele Jobs im Hintergrund, mit Job-Fenster, Warteschlange je Ziel-Laufwerk, Konfliktfragen, Wiederholen fehlgeschlagener Einträge, Rückgängig für die letzten 20 Jobs und „Retry as admin“. Eigene Kopier-Engine mit langen Pfaden. Zwischenablage und Drag & Drop mit dem Explorer und anderen Programmen in beide Richtungen; Windows-Kontextmenü.
- **Befehle:** Befehlszeile mit Vervollständigung und Platzhaltern; frei belegbare Tasten und Mausklicks; eigene Toolbars und Kontextmenü-Einträge; Panel „Settings“ mit Suche.
- **Massen-Umbenennen** mit Mustern, Schritten und Presets.
- **Filter und Suche:** Panel „Filter“ und benannte Filter; rekursive Suche nach Name, Kriterien und Dateiinhalt, Treffer in einem eigenen Tab.
- **Ansichts-Presets**, **Themes** (System, Dark, Light sowie eigene Farben und Icons), einstellbare Schriftgröße.
- **Portable-Modus** und eine Instanz je Konfigurationsordner.

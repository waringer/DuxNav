[English](../en/settings.md) | Deutsch

# Einstellungen

Die Einstellungen stehen in `settings.json` im [Konfigurationsordner](configuration.md). Man ändert sie im Panel „Einstellungen“ oder mit dem Befehl `Settings <Pfad>=<Wert>`; die Datei von Hand zu bearbeiten geht ebenfalls, DuxNav übernimmt die Änderung sofort.

## Panel „Einstellungen“

**Strg+,** (Befehl `Settings`) öffnet das Panel. Es nimmt den Platz der Lister ein, bis man es schließt; die Toolbars bleiben, der Ordnerbaum ist so lange ausgeblendet.

- **Kopfzeile:** „Einstellungen“, der Pfad von `settings.json`, der Knopf ⓘ für den Dialog „Über DuxNav“ und ×.
- **Links** steht die Liste der Seiten, **rechts** die Einstellungen der gewählten Seite: je eine mit Name, einer Zeile Erklärung und ihren Optionen. Der Balken dazwischen ändert die Breite der Seitenliste.
- **Seiten:** „Lister“, „Tabs“, „Baum“, „Jobs“, „Darstellung“, „Diagnose“, „Updates“, „System“, „Backup“, dann [Tastatur und Maus](keymap.md#seiten-tastatur-und-maus), [Toolbars](toolbars.md#seite-toolbars), [Kontextmenü](contextmenu.md#seite-kontextmenü) und [Favoriten](favorites.md#seite-favoriten).
- **Eine Änderung gilt sofort** für alle Lister, Tab-Leisten und den Ordnerbaum und wird im Hintergrund gespeichert. In der Datei wird nur der geänderte Wert ersetzt; unbekannte Felder bleiben, Kommentare gehen verloren. Scheitert das Speichern, nennt ein Dialog den Grund.
- Ist `settings.json` nicht lesbar, sagt das eine rote Zeile. Beim Start gelten dann die Standardwerte, nach einer Änderung von außen bleiben die bisherigen. Die Einstellungen sind grau, und nichts wird geschrieben, damit die Datei nicht überschrieben wird. Ist sie wieder lesbar, gilt sie sofort.

### Suche

Das Feld „Suchen:“ über der Seitenliste durchsucht alle Seiten: Seitennamen, Namen der Einstellungen, Erklärungen und Optionen, ohne Rücksicht auf Groß- und Kleinschreibung. Die Suche findet den deutschen und den englischen Text: „schwed“ und „swed“ finden „Namen nach Sprache sortieren“, „baum“ und „tree“ alle Einstellungen der Seite „Baum“.

- Solange Text im Feld steht, zeigt die rechte Seite alle Treffer, nach Seiten gruppiert; sie wirken wie auf ihrer Seite. „Keine Einstellung passt.“ heißt, nichts passt.
- Für „Tastatur“, „Maus“, „Toolbars“, „Kontextmenü“ und „Favoriten“ erscheint ein Knopf wie „7 Tasten anzeigen“; er öffnet die Seite mit dem Suchtext als Filter.
- Strg+F springt von überall im Panel ins Feld. Tippen in der Seitenliste schreibt dort weiter. Esc leert die Suche.
- `Settings SEARCH=<Text>` öffnet das Panel mit einem Suchtext.

### Tasten

| Taste | Wirkung |
|---|---|
| Tab, Umschalt+Tab | Seitenliste → Einstellungen der Seite → Suchfeld → Seitenliste |
| ↑ ↓ Pos1 Ende | Seite bzw. Option wählen |
| Leertaste | Checkbox umschalten; in einer Liste wie „Gruppen“: Eintrag ein- oder ausblenden |
| Alt+↑, Alt+↓ | Eintrag in „Gruppen“ bzw. „Benutzerordner“ verschieben |
| Strg+Tab, Strg+Umschalt+Tab | Nächste / vorige Seite |
| Strg+F | Ins Suchfeld |
| Esc | Einen Filter leeren, dann die Suche; sonst das Panel schließen |

Strg+, bei offenem Panel gibt der Seitenliste den Fokus; Strg+K und Strg+Umschalt+B wechseln zu ihren Seiten. Von den Tasten der Lister wirken im Panel nur die mit `Keymap`, `Toolbars` oder `Settings`.

Einstellungen mit vielen Optionen (Sprache, Schrift) haben ein Filterfeld über einer Liste: Tippen filtert, ↑ ↓ Bild↑ Bild↓ Pos1 Ende bewegen sich in der Liste, Eingabe oder ein Klick wählt.

## Lister

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Tippen in einer Liste | **Liste filtern (Schnellfilter)** / Zum nächsten Namen springen, der mit dem getippten Text beginnt. Siehe [Schnellfilter](interface.md#schnellfilter) | `lister.typeAhead`: `"filter"` / `"jump"` |
| Auswahl in der Ansicht „Details“ | **Die ganze Zeile** / Nur Icon und Name. Bei der zweiten Option ist der Platz neben dem Namen freie Fläche: Ein Klick dorthin hebt die Auswahl auf, Ziehen zieht ein Gummiband, ein Rechtsklick öffnet das Menü des Ordners | `lister.fullRowSelect`: `true` / `false` |
| Rechtsklick in der Ansicht „Details“ | **Das Menü des Eintrags in der Zeile** / Das Menü des Ordners, wie auf freier Fläche (nur der Name ist der Eintrag). Nur bei „Die ganze Zeile“ | `lister.rowRightClick`: `"row"` / `"name"` |
| Langsamer Doppelklick auf einen Namen | Aus / Innerhalb von 1 Sekunde / Innerhalb von 2,5 Sekunden / Innerhalb von 5 Sekunden / **Ohne Zeitgrenze (wie im Explorer)**: wie lange nach dem vorigen Klick auf einen ausgewählten Eintrag ein zweiter Klick noch das Umbenennen startet | `lister.slowClick`: `0` (aus), Millisekunden oder fehlt (ohne Grenze) |
| Vor dem Start eines Programms für viele Dateien fragen | Nie / Ab 2, 5, **10**, 25 oder 100 Dateien: ab wie vielen Einträgen `Run … EACH` vorher fragt | `lister.runEachAsk`: `0` (nie) oder eine Zahl |
| Öffnen von Namen mit Punkt oder Leerzeichen am Ende | **Ablehnen** / Direkt starten: Windows hält `name.` für `name` und würde den falschen Eintrag öffnen. Mit „Direkt starten“ startet DuxNav das Programm selbst mit dem genauen Pfad; manche Programme öffnen auch dann ohne Hinweis den falschen Eintrag. Gilt auch für Einträge in Ordnern mit solchen Namen. Siehe [Trotzdem öffnen](file-operations.md#trotzdem-öffnen) | `lister.inexactNames`: `"refuse"` / `"direct"` |
| Verschieben in den Papierkorb | **Ohne Nachfrage** / Vorher fragen. Umschalt+Entf fragt immer | `lister.confirmRecycle`: `false` / `true` |
| Löschen ohne Papierkorb | **Vorher fragen** / Ohne Nachfrage: ob Entf und das Rückgängigmachen einer Kopie fragen, bevor sie endgültig löschen, was nicht in den Papierkorb kann, etwa in WSL. Ohne Frage ist es sofort weg und kommt nicht zurück. Umschalt+Entf fragt immer. Gilt ab dem nächsten Job. Siehe [Löschen](file-operations.md#löschen) | `lister.confirmNoBin`: `true` / `false` |
| Datum in Listen | **Immer das Datum** / Heute, Gestern, Vorgestern: Für die letzten drei Tage zeigen die Datumsspalten „Heute 14:03“ usw. Sortiert wird weiter nach der Zeit | `lister.relativeDates`: `false` / `true` |
| Leerzeichen am Anfang oder Ende von Namen | **Kennzeichnen** / Nicht kennzeichnen: ob Listen, Ordnerbaum, die Vorschau des Panels „Umbenennen“, die Felder für Namen, der Schnellfilter und die Leiste zum Auswählen nach Muster solche Leerzeichen mit kleinen Klammern markieren. Siehe [Leerzeichen in Namen](interface.md#leerzeichen-in-namen) | `lister.markBlanks`: `true` / `false` |
| Leerzeichen vor der Endung | **Kennzeichnen** / Nicht kennzeichnen: dasselbe für Leerzeichen zwischen dem Namen einer Datei und ihrer Endung, wie in `name .txt`, in Listen, ihrem Feld für einen neuen Namen und der Vorschau des Panels „Umbenennen“ | `lister.markExtBlanks`: `true` / `false` |
| Freier Speicher auf lokalen Laufwerken | Nie / Alle 5 Sekunden / **Alle 10 Sekunden** / Alle 30 Sekunden / Jede Minute / Alle 5 Minuten: wie oft der freie Platz in der [Statusleiste](interface.md#statusleiste) und in „Dieser PC“ neu gelesen wird, damit er dem folgt, was andere Programme schreiben und löschen. USB-Laufwerke zählen als lokal. Nur für die sichtbaren Listen und nicht bei minimiertem Fenster. „Nie“ liest ihn nur beim Laden eines Ordners, mit F5 und nach Jobs | `lister.freeSpaceLocal`: `"never"` / `"5s"` / `"10s"` / `"30s"` / `"1m"` / `"5m"` |
| Freier Speicher auf Netzlaufwerken | Dasselbe für Netzlaufwerke und Freigaben, **Alle 30 Sekunden**. Regelmäßiges Lesen kann eine Verbindung oder einen Server wach halten; „Nie“ oder ein langes Intervall vermeidet das | `lister.freeSpaceNetwork`: Werte wie oben |
| Kopien von als Admin geöffneten Dateien anbieten | Checkbox, **aus**. In einem als Administrator geöffneten Ordner bietet die Rückfrage vor dem [Öffnen einer Datei](interface.md#dateien-dort-öffnen) dann auch „Kopie öffnen“ an, eine schreibgeschützte Kopie im Temp-Ordner. Alle Programme des eigenen Benutzerkontos können diese Kopie lesen, bis DuxNav endet, auch wenn das Original vor ihnen geschützt ist; davor warnt der Rahmen „Sicherheitsrisiko“ unter der Checkbox. Der Schreibschutz verhindert nur versehentliches Ändern. Ausschalten entfernt die Kopien; was ein Programm noch festhält, geht beim Beenden oder beim nächsten Start | `lister.adminCopies`: `true` / `false` |
| Namen nach Sprache sortieren | **Systemsprache** / Neutral (Unicode-Reihenfolge) / eine Sprache, auch Varianten wie „Deutsch, Telefonbuch“: entscheidet z. B., ob „ä“ bei „a“ (Deutsch) oder nach „z“ (Schwedisch) steht. Zahlen in Namen zählen immer nach ihrem Wert | `lister.sortLanguage`: ein Sprach-Tag wie `"sv"` oder `"de-u-co-phonebk"`, `"und"` (neutral) oder fehlt |

### Miniaturansichten

Der Abschnitt „Miniaturansichten“ unten auf der Seite „Lister“.

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Miniaturansichten in den Icon-Ansichten und in „Power“ anzeigen | Checkbox, **an**: In den Kachelansichten (Mittelgroße bis Riesige Icons) und in Power zeigen Bilder ein kleines Bild statt des Icons ihres Typs, siehe [Miniaturansichten](interface.md#miniaturansichten) | `thumbnails.show`: `true` / `false` |
| Ordner des Caches der Miniaturansichten | Feld „Ordner:“, **leer**: wo die Miniaturansichten auf der Platte liegen. Beim Tippen schlägt eine Liste Ordner vor wie in der Pfadleiste. Leer heißt der Ordner `thumbs` im [Cache-Ordner](configuration.md#cache-ordner) von DuxNav; ein relativer Pfad gilt ab dem Konfigurationsordner. Darunter zeigt „In Verwendung: …“ den benutzten Ordner bzw. rot, warum keiner benutzt wird. Ein neuer Ordner gilt sofort; der alte bleibt, wo er ist | `thumbnails.cacheDir`: ein Pfad oder fehlt |
| Größe des Caches der Miniaturansichten | 128 / 256 / **512** / 1024 / 4096 MB: Darüber entfernt DuxNav die ältesten Miniaturansichten; ein kleinerer Wert räumt sofort auf | `thumbnails.cacheSize`: Zahl in MB, 1 bis 65536 |

- **Cache leeren** (ein Knopf, keine Einstellung) löscht die Miniaturansichten auf der Platte und im Speicher; die sichtbaren entstehen neu. Darunter steht die Belegung, z. B. „12,3 MB von 512,0 MB belegt.“
- Die Miniaturansichten liegen im Unterordner `v1` des Cache-Ordners. Andere Dateien darin werden weder gezählt noch gelöscht.
- Mit dem Cache sind die Miniaturansichten beim nächsten Mal sofort da. Größe und Änderungszeit der Datei gehören zum Schlüssel: Eine geänderte Datei bekommt eine neue Miniaturansicht.
- Ist der Ordner nicht nutzbar (z. B. eine Datei oder ohne Schreibrecht), sagt ein Dialog, warum; die Miniaturansichten entstehen dann jedes Mal ohne Cache.

### Viewer

Der Abschnitt „Viewer“ unter „Miniaturansichten“ auf der Seite „Lister“. Was der Viewer zeigt, steht unter [Viewer](viewer.md).

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Platz des Viewers | **Unter den Listen** / Zwischen den Listen / Rechts von den Listen / Links von den Listen / Anstelle der anderen Liste, siehe [Ort](viewer.md#ort) | `viewer.position`: `"bottom"` / `"between"` / `"right"` / `"left"` / `"other"` |
| Zeilen umbrechen | Checkbox, **an**: Lange Textzeilen brechen an der Breite des Panels um. Aus laufen sie nach rechts weiter und scrollen seitlich | `viewer.wrap`: `true` / `false` |
| Höchstens gelesener Text | 256 KB / **1 MB** / 4 MB / 16 MB: wie viel einer Textdatei der Viewer liest. Eine neue Grenze liest die gezeigte Datei neu | `viewer.textLimit`: Zahl in KB, bis 65536 |

## Tabs

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Mausrad über der Tab-Leiste | **Tabs weiter links zeigen** / … rechts | `tabs.wheelDown`: `"left"` / `"right"` |
| Laufwerk im Tab-Namen | **Laufwerk anzeigen** (`F: Projects`, `share: docs`) / Nur der Ordnername. Der Fenstertitel zeigt immer den ganzen Pfad | `tabs.showDrive`: `true` / `false` |
| Suchergebnisse | **In neuem Tab öffnen** / Aktuellen Tab ersetzen | `tabs.searchResults`: `"newTab"` / `"current"` |
| Inhaltssuche: größte Datei | 1 / 16 / **64** / 256 / 1024 MB: Größere Dateien werden nicht nach Inhalt durchsucht (siehe [Inhaltssuche](search.md#inhaltssuche)) | `tabs.searchMaxFileSize`: Zahl in MB |
| Filterhinweis in Suchergebnissen | **Anzeigen** / Nicht anzeigen: ob ein Ergebnis-Tab mit Filter das Banner „Filter aktiv“ zeigt | `tabs.filterBanner`: `true` / `false` |
| Schließen-Knopf an Tabs | **Unter der Maus, über dem Ende des Namens** / Immer, mit eigenem Platz / Nie. Mittelklick, Strg+W und „Schließen“ im Tab-Menü schließen immer | `tabs.closeButton`: `"hover"` / `"always"` / `"never"` |
| Schließen eines gesperrten Tabs | **Ohne Nachfrage** / Vorher fragen: ob das Schließen eines [gesperrten Tabs](interface.md#tabs) mit ×, Mittelklick, Strg+W oder „Schließen“ im Tab-Menü vorher fragt. Ein Tab im Hintergrund kommt für die Frage nach vorn. „Andere schließen“ lässt gesperrte Tabs ohnehin offen | `tabs.confirmCloseLocked`: `false` / `true` |

## Baum

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Dem Lister folgen | Checkbox, **an**; dasselbe wie der Schalter im Baumkopf und `Tree FOLLOW` | `tree.follow`: `true` / `false` |
| Versteckte Ordner anzeigen | Checkbox, **aus** | `tree.showHidden`: `true` / `false` |
| Systemordner anzeigen | Checkbox; ohne eigenen Wert wie „Versteckte Ordner anzeigen“ | `tree.showSystem`: `true` / `false` |
| Papierkorb | **Unter „Benutzerordner“** / Unter „Dieser PC“, nach den Laufwerken / Nicht angezeigt. Auch wenn er nicht gezeigt wird, öffnen ihn `Go RECYCLEBIN` und die Pfadleiste | `tree.recycleBin`: `"userFolders"` / `"thisPC"` / `"none"` |
| Gruppen | „Favoriten“, „Benutzerordner“, „Dieser PC“, „Netzwerk“, je mit Checkbox, dazu „Nach oben“ / „Nach unten“: welche Gruppen der Baum zeigt und in welcher Reihenfolge | `tree.groups`: Liste aus `{"id": …, "show": …}` |
| Benutzerordner | „Desktop“, „Dokumente“, „Downloads“, „Bilder“, „Musik“, „Videos“, „Persönlicher Ordner“, je mit Checkbox: welche Benutzerordner der Baum zeigt und in welcher Reihenfolge | `tree.userFolders`: Liste aus `{"id": …, "show": …}` |

## Jobs

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Job-Fenster öffnen | Nie / Sofort / **Nach 1 Sekunde** / Nach 3 Sekunden / Nach 10 Sekunden: wann sich das [Fenster eines Jobs](file-operations.md#job-fenster) von selbst öffnet, beim Kopieren, Verschieben, Löschen, Papierkorb, Umbenennen, Rückgängig und Wiederherstellen. Prüft eine Kopie oder ein Verschieben noch seine Quellen, wartet das Fenster darauf, höchstens bis 5 Sekunden nach dem Start; reiht sich der Job dann hinter einem ein, dessen Fenster offen ist, bekommt er kein eigenes. Ein Job, der mit Fehlern endet, öffnet sein Fenster immer, auch bei „Nie“; Strg+J oder ein Klick in die Statusleiste öffnet es jederzeit | `jobs.autoOpen`: `"never"` / `"now"` / `"1s"` / `"3s"` / `"10s"` |
| Admin-Helfer nach einem Job behalten | Sofort beenden / **30 Sekunden** / 2 Minuten / 10 Minuten: wie lange der erhöhte Hilfsprozess nach dem letzten Job mit [Als Admin wiederholen](file-operations.md#als-admin-wiederholen) weiterläuft, ebenso nachdem der letzte Tab einen [als Administrator geöffneten Ordner](interface.md#ordner-ohne-zugriff) verlassen hat. Solange er läuft, braucht ein weiteres „Als Admin wiederholen“ oder „Als Admin öffnen“ keine UAC-Abfrage. Er arbeitet nur für DuxNav; ein Programm des eigenen Benutzerkontos, das DuxNav steuert, könnte ihn in dieser Zeit aber mitnutzen ([Grenzen](admin.md#grenzen)). Gilt ab dem Ende des nächsten erhöhten Jobs | `jobs.elevatedIdle`: `"0s"` / `"30s"` / `"2m"` / `"10m"` |
| Hardlinks beim Kopieren erhalten | Checkbox, **aus**. Kopiert ein Job mehrere Namen derselben Datei (Kopieren oder Verschieben auf ein anderes Laufwerk), werden der zweite und jeder weitere Name Hardlinks auf die erste Kopie statt eigener Kopien. Nur für Quellen auf lokalen Laufwerken; gilt ab dem nächsten Job. Siehe [Links](links.md#hardlinks-beim-kopieren-erhalten) | `jobs.keepHardLinks`: `true` / `false` |

## Darstellung

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Sprache | **Systemsprache** / English / Deutsch, danach die Sprachen eigener Dateien: die Sprache der Oberfläche. Systemsprache ist die erste Anzeigesprache von Windows, die DuxNav kennt, sonst Englisch. Siehe [Sprache](language.md) | `appearance.language`: `"en"`, `"de"`, der Sprach-Tag einer eigenen Datei wie `"fr"` oder fehlt (Systemsprache) |
| Theme | **System** / Dunkel / Hell, danach die eigenen Themes. System folgt dem App-Modus von Windows, auch wenn er sich ändert | `appearance.theme`: `"system"`, `"dark"`, `"light"` oder der Ordnername eines eigenen Themes (siehe [Themes und Icons](theme.md)) |
| Schriftgröße | 10 bis 24 pt, **13**: Text in Haupt- und Job-Fenstern. Zeilen- und Leistenhöhen wachsen mit, Icons nicht | `appearance.fontSize`: eine ganze Zahl von 8 bis 32 |
| Schriftart | **Systemstandard** (Segoe UI) / Go (eingebaut) / jede installierte Schrift. Zeichen, die der Schrift fehlen, kommen aus anderen Schriften. Neu installierte Schriften erscheinen nach einem Neustart | `appearance.font`: der Name einer Schriftfamilie wie `"Consolas"` oder fehlt |
| Größe der Toolbar-Icons | **Klein** (16 px) / Groß (24 px) | `appearance.toolbarIcons`: `"small"` / `"large"` |

**Eigene Übersetzungen** (keine Einstellung): Der Knopf „Ordner anzeigen“ öffnet den Ordner `lang` für [eigene Sprachdateien](language.md#eigene-übersetzungen) in einem neuen Tab.

## Diagnose

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Profiling-Server starten (pprof) | Checkbox, **aus**. Startet einen Server auf 127.0.0.1, der zeigt, wo DuxNav gerade steht, auch wenn es hängt | `diagnostics.pprof`: `false` / `true` |
| Port des Profiling-Servers | Feld „Port:“, **6060**, von 1024 bis 65535 | `diagnostics.pprofPort` |
| Protokollstufe | Nur Fehler / **Normal** / Debug: was in `duxnav.log` landet | `diagnostics.logLevel`: `"errors"` / `"normal"` / `"debug"` |

Die Standardoptionen sind **fett**. Ein Wert in der Datei, der keiner der Optionen entspricht (z. B. 17 pt), erscheint als eigene Option „… (settings.json)“. Ein unbekannter Wert gilt als Standard; bei Schrift, Sprache und Theme nennt ihn beim Start ein Dialog.

### Seite „Diagnose“

Die Seite hat drei Abschnitte. Ihre Knöpfe sind keine Einstellungen:

- **Profiling-Server:** die Checkbox mit dem Feld „Port:“, der aktuelle Stand („Läuft unter http://127.0.0.1:6060/debug/pprof/“, „Läuft nicht.“) und die Knöpfe **Im Browser öffnen** und **Link kopieren**.
- **Protokoll:** die Stufe des Logs und die Knöpfe **Protokoll öffnen** (öffnet `duxnav.log`) und **Ordner anzeigen** (öffnet den Konfigurationsordner in einem neuen Tab, der Cursor auf dem Log).
- **Goroutine-Dump:** die Knöpfe **Goroutine-Dump schreiben** (schreibt eine Datei, die zeigt, wo jeder Teil des Programms gerade steht) und **Ordner anzeigen**.

Die Seite hilft, wenn DuxNav sich seltsam verhält oder hängt; die Dateien helfen bei einem Fehlerbericht. Siehe [Fehlersuche](troubleshooting.md).

## Updates

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Auf GitHub nach neuen Versionen suchen | Checkbox. Fragt GitHub 10 Sekunden nach dem Start und dann einmal am Tag nach einem neueren Release. Ohne Wert fragt ein Release-Build beim ersten Start in einer Leiste unter den Toolbars. Ein eigener Build prüft nie | `update.check`: fehlt (noch nicht gefragt) / `true` / `false` |
| Gesuchte Versionen | Vorabversionen und Releases / Nur Releases. Ohne Wert folgt sie dem laufenden Build: Ein Alpha- oder Beta-Build sucht Pre-Releases. Ein Wechsel prüft sofort neu. Siehe [Kanal](updates.md#kanal) | `update.channel`: fehlt / `"prerelease"` / `"release"` |
| Wenn es eine neue Version gibt | **Vor dem Installieren fragen** / Beim nächsten Start installieren: erst bei „Update“ laden, oder sofort im Hintergrund laden und beim nächsten Start installieren | `update.install`: `"ask"` / `"start"` |

Darunter zeigt „Status“ den Stand der Prüfung, mit den Knöpfen **Jetzt prüfen**, **Update** (bzw. **Jetzt neu starten**) und **Neuerungen**. Nicht im Panel: `update.dismissed`, die Version, deren Leiste mit × geschlossen wurde. Siehe [Updates](updates.md).

## System

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Explorer ersetzen | Checkbox, **aus**. Ordner und Laufwerke, die Windows oder andere Programme öffnen, und Win+E öffnen DuxNav. Ist nur ein Teil eingetragen, ist die Checkbox aus, mit einem roten Hinweis, und Einschalten repariert den Eintrag. Siehe [Explorer ersetzen](explorer.md) | nicht in der Datei; per Befehl `shell.replaceExplorer` |
| Mit Windows starten | Checkbox, **aus**. DuxNav startet bei der Anmeldung an Windows; der Task-Manager zeigt es unter den Autostart-Apps. Ist es dort deaktiviert, ist die Checkbox aus, mit einem roten Hinweis, und Einschalten gibt den Eintrag wieder frei | nicht in der Datei; per Befehl `system.autostart` |
| Minimiert starten | Checkbox, **aus**. Startet Windows DuxNav bei der Anmeldung, öffnet sich das Fenster minimiert in der Taskleiste, ohne den Fokus zu nehmen; wiederhergestellt hat es seine gespeicherte Größe. Ein Start von Hand öffnet es wie sonst. Grau, solange „Mit Windows starten“ aus ist | `system.startMinimized`: `true` / `false` |

„Explorer ersetzen“ und „Mit Windows starten“ gibt es nur unter Windows; sie gelten nur für das eigene Benutzerkonto und brauchen keine Administratorrechte. Sie zeigen, was Windows eingetragen hat: DuxNav liest das im Hintergrund beim Start und beim Öffnen der Seite, bis dahin sind sie grau. „Mit Windows starten“ ist der Eintrag `DuxNav` unter `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`; Ausschalten entfernt ihn.

## Backup

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Ordner für Backups | Feld „Ordner:“, **leer**: wohin [Backups](backup.md) kommen. Beim Tippen schlägt eine Liste Ordner vor wie in der Pfadleiste. Leer heißt der Ordner `backups` im [Konfigurationsordner](configuration.md#konfigurationsordner); auch ein relativer Pfad gilt ab dort. Darunter zeigt „In Verwendung: …“ den benutzten Ordner | `backup.dir`: ein Pfad oder fehlt |

Darunter, keine Einstellungen:

- **Jetzt sichern** (ein Knopf) schreibt alle Einstellungen in eine neue ZIP-Datei, wie [`Backup SAVE`](backup.md#sichern).
- **Backup wiederherstellen:** die Liste der Backups in diesem Ordner, neueste zuerst. Eingabe, ein Doppelklick oder der Knopf **Wiederherstellen…** stellt das gewählte wieder her; DuxNav fragt vorher und startet neu. Siehe [Wiederherstellen](backup.md#wiederherstellen).

## Einstellungen per Befehl

`Settings` mit Pfaden ändert Einstellungen von einem Toolbar-Button, einer Taste oder der Befehlszeile aus, ohne das Panel zu öffnen; `Settings` ohne Pfad öffnet es. Pfade gehen nicht zusammen mit `PAGE`, `SEARCH` oder `CLOSE`. Der Schlüssel ist der Pfad in `settings.json` (Groß- und Kleinschreibung egal); mehrere Einstellungen passen in eine Zeile:

```
Settings appearance.theme=light
Settings appearance.theme=dark,light
Settings appearance.fontSize=next
Settings appearance.fontSize=16 tree.showHidden=toggle
Settings appearance.language=de
Settings viewer.position=cycle
```

Bis Version `Alpha-2026-12-13.02` hieß dieser Befehl `Setting`. In eigenen `keymap.json`, `toolbars.json` und `contextmenu.json` `Setting` durch `Settings` ersetzen; alte Zeilen melden beim Laden „unknown command“.

- **Pfade:** alle Einstellungen oben außer den Listen `tree.groups` und `tree.userFolders`. Die Befehlszeile schlägt sie vor, nach `=` auch ihre Werte.
- **Werte:**
  - **Schalter** (`lister.adminCopies`, `tree.follow`, `tree.showHidden`, `tree.showSystem`, `diagnostics.pprof`, `update.check`, `jobs.keepHardLinks`, `thumbnails.show`, `viewer.wrap`, `shell.replaceExplorer`, `system.autostart`, `system.startMinimized`): `toggle`, `on` oder `off`. Bei `shell.replaceExplorer` und `system.autostart` wirken `on` und `off` immer: `on` trägt das laufende Programm ein, auch anstelle einer anderen Kopie von DuxNav, und `off` entfernt auch die Reste eines teilweisen Eintrags.
  - **Ja/Nein als zwei Optionen** (`lister.fullRowSelect`, `lister.confirmRecycle`, `lister.confirmNoBin`, `lister.relativeDates`, `lister.markBlanks`, `lister.markExtBlanks`, `tabs.showDrive`, `tabs.filterBanner`, `tabs.confirmCloseLocked`): `true` oder `false` wie in der Datei, und wie ein Schalter `toggle`, `on` (`true`) oder `off` (`false`).
  - **Auswahl:** ein Wert, wie ihn `settings.json` schreibt, z. B. `light`, `jump`, `start`, der Ordner eines eigenen Themes oder der Name einer Schrift (`appearance.font=` für die Systemschrift, `appearance.language=` für die Systemsprache). Zahlen, soweit die Datei sie erlaubt; `lister.slowClick=nolimit` heißt ohne Zeitgrenze. `thumbnails.cacheDir=` und `backup.dir=` sind der Standardordner; ein Pfad mit Komma geht nur im Panel.
  - **Eine Liste** `a,b,c`: Ist der aktuelle Wert darin, wird der nächste gewählt, nach dem letzten wieder der erste; sonst der erste.
  - **`next`, `prev`:** die nächste bzw. vorige Option des Panels; sie halten am Ende an.
  - **`cycle`:** die nächste Option wie `next`, aber nach der letzten wieder die erste; ist der aktuelle Wert keine der Optionen, die erste. Nie ausgegraut.
- **Für Buttons** `toggle` bei Schaltern und Ja/Nein-Einstellungen, `cycle` bei allen anderen außer den freien Feldern `diagnostics.pprofPort`, `thumbnails.cacheDir` und `backup.dir`. Mit `next` bleibt ein Button am Ende ausgegraut. Ein Button oder Menüeintrag mit `Settings <Pfad>=<Wert>` erscheint gedrückt bzw. mit Haken, solange die Einstellung diesen Wert hat, siehe [Haken und gedrückte Buttons](toolbars.md#haken-und-gedrückte-buttons).
- Die Änderung gilt sofort, wird wie im Panel gespeichert und erscheint im offenen Panel.
- Ein ungültiger Wert ergibt einen Dialog, und keine der Einstellungen der Zeile ändert sich.
- Der Befehl ist grau, wenn er nichts bewirken würde (z. B. `lister.rowRightClick` ohne Ganzzeilenauswahl oder `next` bei der letzten Option). Ist `settings.json` nicht lesbar, ändert er nichts und sagt das.

Als Toolbar-Button schaltet `Settings appearance.theme=dark,light` zwischen dunkel und hell um.

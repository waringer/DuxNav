[English](../../CHANGELOG.md) | Deutsch

# Änderungen

Was sich für Nutzer ändert, neueste oben. Versionen heißen `Alpha-<Datum>.<Nummer>`, etwa `Alpha-2026-12-09.01` für die erste Version dieses Tages.

## Alpha-2026-12-22.01: kein stilles endgültiges Löschen, genaue Namen, Updates an ihr Release gebunden

- **Löschen ohne Papierkorb:** Entf fragt jetzt, bevor es endgültig löscht, etwa unter `\\wsl.localhost`, wo Dateien bisher sofort und ohne Meldung verschwanden; ebenso das Rückgängigmachen einer Kopie. Die neue Einstellung „Deleting without a recycle bin“ auf der Seite „Lister“ schaltet die Frage ab; Shift+Entf fragt immer ([Löschen](file-operations.md#löschen)).
- **Namen mit Punkt oder Leerzeichen am Ende**, wie WSL oder ein NAS sie anlegen können, werden nicht mehr mit dem Eintrag ohne dieses Zeichen verwechselt: `foo.` zeigte den Inhalt von `foo`, und Jobs konnten im falschen Ordner lesen oder schreiben. Windows kann sie nicht in den Papierkorb legen, deshalb fragt Entf, bevor es sie endgültig löscht; Ziehen und Öffnen mit einem Programm werden abgelehnt ([Namen mit Punkt oder Leerzeichen am Ende](file-operations.md#namen-mit-punkt-oder-leerzeichen-am-ende)).
- **Dateien ersetzen:** Kann ein Job nicht feststellen, ob Quelle und Ziel dieselbe Datei sind, etwa weil Rechte fehlen, fragt er, statt zu ersetzen. Eine Datei im Zielordner, die nur ein Administrator sieht, wird nach „Retry as admin“ nicht mehr ohne Frage überschrieben ([Konflikte](file-operations.md#konflikte)).
- **Herkunft der Updates:** Die Prüfung umfasst jetzt auch die Version und den Namen der ZIP-Datei; eine ältere echte Version kann nicht mehr als neuere durchgehen. Es prüft die laufende Version, das gilt also erst für das Update nach diesem ([Herkunft prüfen](updates.md#herkunft-prüfen)).
- **Start mit Pfaden:** Kurz nacheinander geöffnete Ordner bekommen ihre Tabs in dieser Reihenfolge, auch wenn einer auf einem langsamen Laufwerk liegt, und in dem Lister, der dabei aktiv war; der Fokus springt nicht mehr aus dem anderen Lister weg ([Erste Schritte](getting-started.md#duxnav-starten)).
- **Behoben:** F2 auf einen Namen mit Leerzeichen am Ende benannte ihn auch dann um, wenn man ihn unverändert ließ, und Strg+Z konnte einen solchen Namen nach dem Umbenennen vieler Einträge nicht zurückgeben; `duxnav.exe.old` blieb nach einem Update oft bis zum nächsten Start liegen; der erste Start mit einer Datei und ihrem Ordner oder mit mehreren Dateien eines Ordners öffnete den Ordner doppelt.

## Alpha-2026-12-21.01: sichereres Überschreiben, sichtbare Befehle, freier Platz zieht nach

- **Überschreiben und Verschieben:** Ein Link ersetzt nicht mehr die Datei, zu der er führt; dabei ging sie verloren. Der Job meldet „source and target are the same file“. Eine überschriebene Datei behält ihre eigenen Zugriffsrechte, und eine schreibgeschützte, die sich nicht ersetzen lässt, bleibt schreibgeschützt. Beim Verschieben auf ein anderes Laufwerk bleibt die Quelle, wenn DuxNav nicht feststellen kann, ob sie sich während der Kopie geändert hat ([Konflikte](file-operations.md#konflikte)).
- **Symbolische Links** lassen sich im Entwicklermodus von Windows ohne Administratorrechte kopieren und auf ein anderes Laufwerk verschieben; ohne ihn bietet der Fehler „Retry as admin“ an. Kopierte Links und Junctions behalten Zeiten und Attribute, auch beim Kopieren als Administrator ([Links](links.md#symbolische-links-und-junctions-anlegen)).
- **Retry as admin** stellt auch Einträge wieder her, denen mehrere übergeordnete Ordner fehlen, und verschiebt Dateien direkt unter `C:\`, die DuxNav selbst nicht lesen darf. Der erhöhte Hilfsprozess folgt keinen Junctions und Links mehr, die aus den Ordnern des Jobs hinausführen ([Retry as admin](file-operations.md#retry-as-admin)).
- **Wartende Befehle sind sichtbar:** Wartet ein Befehl auf ein langsames Laufwerk, zeigt die Befehlszeile „Running… Esc cancels“, und Esc bricht ihn ab. Bei Tasten, Buttons und Menüs zeigen ihn der Balken über der Liste und der Tab. Mehrfaches Enter oder mehrere Klicks starten den Befehl nicht mehr mehrfach ([Befehle](commands.md#wenn-ein-befehl-warten-muss)).
- **Freier Platz folgt anderen Programmen** in der Statusleiste und in This PC: auf lokalen Laufwerken alle 10 Sekunden, auf Netzlaufwerken alle 30 Sekunden, mit zwei neuen Einstellungen auf der Seite „Lister“ ([Einstellungen](settings.md#lister)).
- **Start mit einer Datei oder mehreren Pfaden:** Eine Datei öffnet ihren Ordner mit dem Cursor auf ihr, und jeder von mehreren Pfaden bekommt einen Tab. Ein im aktiven Lister schon offener Ordner bekommt beim Start keinen zweiten Tab mehr ([Erste Schritte](getting-started.md#duxnav-starten)).
- **Explorer ersetzen:** Ein teilweiser Eintrag erscheint als aus, und Einschalten repariert ihn; `=on` und `=off` wirken immer, auch bei „Start with Windows“. Der Win+E-Befehl eines anderen Programms kommt beim Ausschalten unverändert zurück und bleibt stehen, wenn es Win+E erst später übernommen hat ([Explorer ersetzen](explorer.md)).
- **Jobs mit sehr vielen Dateien** werden nicht mehr langsamer, je mehr Dateien fertig sind, brauchen viel weniger Speicher und lassen das Fenster am Ende nicht mehr stocken.
- **Behoben:** Überschreiben konnte eine fremde Datei treffen, die wie die temporäre Datei von DuxNav hieß; Meldungen zeigten jeden `\` in Pfaden doppelt; war der Server oder das Laufwerk von `TO` nicht erreichbar, meldeten `Copy` und `Move` nach doppelter Wartezeit „not found“; Strg, Shift, Alt oder Win konnten für DuxNav während eines Jobs gedrückt bleiben, sodass Tippen in Filter und Suche nichts bewirkte; hing eine Shell-Erweiterung in einem Untermenü oder beim Schließen eines Menüs, fehlten späteren Kontextmenüs die Windows-Einträge; die `.bak`-Kopie einer Konfigurationsdatei konnte nach einem Fehler unvollständig sein; Beenden wartete nicht auf einen im selben Moment gestarteten Job; Rückfragen und Fehler nach einem Klick auf „Update“ oder „Restart now“ im Dialog „About DuxNav“ blieben verborgen, bis er geschlossen wurde.

## Alpha-2026-12-19.01: Herkunft der Updates geprüft

- **Herkunft der Updates geprüft:** Die Dateien eines Releases tragen jetzt eine signierte Bescheinigung (Attestation) von GitHub, und DuxNav prüft sie, bevor es ein Update lädt: Die ZIP-Datei muss vom Release-Workflow dieses Repositorys gebaut sein. Scheitert die Prüfung oder fehlt die Attestation, fragt „Update“ nach, mit „Install anyway“ und „Cancel“; im Hintergrund wird dann nichts installiert, und der Grund steht im Status. Es prüft die laufende Version, die Prüfung gilt also erst für das Update nach diesem ([Herkunft prüfen](updates.md#herkunft-prüfen)).

## Alpha-2026-12-18.01: Anstelle des Explorers, Start mit Windows, sicherere Dateijobs

- **Explorer ersetzen:** Auf Wunsch öffnen Ordner und Laufwerke, die Windows oder andere Programme öffnen, und Win+E DuxNav. Schalter auf der neuen Seite „System“ der Einstellungen oder `Settings shell.replaceExplorer=on`; nur für das eigene Benutzerkonto, ohne Administratorrechte und jederzeit wieder abschaltbar ([Explorer ersetzen](explorer.md)).
- **Start mit Windows**, auf Wunsch minimiert in der Taskleiste: ebenfalls auf der Seite „System“ ([Einstellungen](settings.md#system)).
- **Ordner von außen** wählen den Tab des aktiven Listers, der sie schon zeigt, statt einen zweiten zu öffnen ([Erste Schritte](getting-started.md#duxnav-starten)).
- **Überschreiben behält die alte Datei, bis die neue vollständig ist:** Eine gescheiterte oder abgebrochene Kopie hinterlässt keine beschädigte Datei mehr ([Konflikte](file-operations.md#konflikte)).
- **Verschieben auf ein anderes Laufwerk** entfernt die Quelle erst, wenn die Kopie auf der Platte steht, und behält sie, wenn sie sich inzwischen geändert hat. Viele kleine Dateien dauern etwas länger ([Auf ein anderes Laufwerk verschieben](file-operations.md#auf-ein-anderes-laufwerk-verschieben)).
- **Rückgängig fragt**, bevor es einen Eintrag zurücknimmt, der sich seit dem Job geändert hat, und „Retry failed“ wiederholt gescheiterte Schritte ([Rückgängig](file-operations.md#rückgängig)).
- **Retry as admin:** Der erhöhte Hilfsprozess endet jetzt 30 Sekunden nach dem letzten Job statt nach 10 Minuten, die UAC-Abfrage kann also öfter kommen; die neue Einstellung „Keep elevated helper after a job“ ändert die Zeit. Außerdem arbeitet er nur in den Ordnern des Jobs ([Retry as admin](file-operations.md#retry-as-admin)).
- **Laufwerke, die nicht antworten:** Ein Befehl wartet höchstens 30 Sekunden darauf und scheitert dann, statt viel später noch etwas zu starten ([Befehle](commands.md#wenn-ein-befehl-nichts-zu-tun-hat)); die Seite „Favorites“ markiert fehlende Ordner einzeln.
- **Hängende Shell-Erweiterungen** halten die Einträge von Windows nicht mehr aus allen späteren Kontextmenüs heraus ([Menüs](interface.md#menüs)).
- **Konfigurationsdateien:** Bevor eine ältere Datei umgestellt wird, bleibt eine Kopie als `.bak`; ältere `.bad`-Kopien der Sitzung bleiben; Dateien über 16 MiB werden nicht gelesen ([Konfiguration](configuration.md#dateien-die-sich-nicht-lesen-lassen)).
- **Sicherheit:** Go und die Bibliotheken für Bilder, Text und Netzwerk sind auf Versionen ohne die bekannten Schwachstellen aktualisiert; ein präpariertes TIFF- oder WebP-Bild konnte DuxNav abstürzen lassen oder viel Speicher belegen. Ein Update wird direkt vor dem Installieren noch einmal gegen seine Prüfsumme geprüft ([Updates](updates.md#update-installieren)).
- **Behoben:** Ein Bild, an dem sein Decoder scheitert, ließ DuxNav abstürzen, jetzt fehlt nur das Bild; eine Konfigurationsdatei mit `null` oder ungültiger `version` ließ DuxNav abstürzen; ein Ordner ließ sich über eine Junction in sich selbst kopieren, wenn es das Ziel noch nicht gab; die Inhaltssuche las Dateien, die während der Suche wuchsen, ohne Grenze; „Clear cache“ konnte scheitern, während der Thumbnail-Cache gezählt oder aufgeräumt wurde oder ein anderes Programm seinen Ordner kurz offen hatte; Release-Tags ohne gültiges Datum zählten als Versionen.

## Alpha-2026-12-17.02: Fehlerbehebungen

- **Behoben:** Das Verschieben von Dateien, die aus einem Packprogramm hereingezogen wurden, konnte die Originale löschen, obwohl sie nicht verschoben waren, wenn ihre Zwischenkopien inzwischen entfernt worden waren; Thumbnails, die noch entstanden, während „Clear cache“ lief, wurden in den geleerten Cache geschrieben; nutzte die Update-Prüfung den Release-Feed, wurde eine auf GitHub vom Pre-Release zum Release umgeschaltete Version bei „Releases only“ nicht angeboten ([Datenschutz](updates.md#datenschutz)).

## Alpha-2026-12-17.01: Zurück behält die Stelle in der Liste

- **Zurück, Vor und Hoch behalten die Stelle:** Zurück und Vor setzen den Cursor wieder auf den Eintrag, auf dem er stand, auf derselben Höhe in der Liste wie vorher, in jeder Ansicht. Hoch tut das ebenso, wenn man von dort heruntergekommen ist ([Pfadleiste](interface.md#pfadleiste)).
- **Name ohne Endung:** In Filtern und Suchen passt ein Name ohne `*`, `?` und `re:` auch auf Namen ohne ihre Endung: `NAME=claude` findet `claude.exe` ([Werte der Filter](commands.md#filter-und-suche)).
- **Esc schließt die Panels:** Esc in der Liste schließt ein offenes Panel „Search“ oder „Filter“, sobald kein Schnellfilter, keine Suche und keine Ordnergröße mehr zu beenden ist ([Tastatur](keyboard.md#lister)).
- **Such-Tabs** zeigen eine Lupe im Tab und in der Pfadleiste ([Ergebnis-Tab](search.md#ergebnis-tab)).
- **Jobs kennen ihre Summen früher:** Kopieren, Verschieben und Löschen zählen alle Dateien und Bytes, sobald die Ordner gelesen sind; Fortschritt und Restzeit stimmen so früh ([Dateioperationen](file-operations.md)).
- **Update-Prüfung hinter einer gemeinsamen IP-Adresse:** Ist GitHubs Grenze für Anfragen verbraucht (60 pro Stunde je IP-Adresse, geteilt von allen Rechnern dahinter), liest DuxNav stattdessen den Release-Feed von `github.com` ([Datenschutz](updates.md#datenschutz)).
- **Eingabefelder:** Strg+Einfg kopiert, Shift+Einfg fügt ein, Shift+Entf schneidet aus ([Eingabefelder](keyboard.md#eingabefelder)).
- **Behoben:** Ein Klick in den Ordnerbaum oder den anderen Lister beendete das Umbenennen, holte den Fokus aber in die Liste zurück; Emoji erschienen als Leerzeichen; manche Schriften mit eingebetteten Bitmaps wurden nicht gezeichnet; manche Unicode-Zeichen ließen sich in Eingabefeldern nicht tippen; Thumbnails, die geschrieben wurden, während der Cache gezählt oder aufgeräumt wurde, fehlten in seiner Größe, sodass der Cache auf einem langsamen Rechner über seine Grenze wachsen konnte.

## Alpha-2026-12-16.01: Viewer, Thumbnails, größere Icon-Ansichten

**Inkompatible Änderungen** für eigene `keymap.json`, `toolbars.json` und `contextmenu.json`; Zeilen, die angepasst werden müssen, werden beim Laden gemeldet:
- **`Setting` heißt jetzt `Settings`:** `Settings appearance.theme=dark`; `Settings` ohne Pfad öffnet weiter das Panel. Alte `Setting`-Zeilen melden „unknown command“ ([Befehle](commands.md#set-oder-settings)).
- **`cycle` statt `next`:** `Set VIEW`, `Set VIEWERMODE` und `Tab LOCK` gehen mit `cycle` im Kreis; `next` und `prev` halten jetzt überall am Ende an. `VIEW=next` und `LOCK=next` melden einen Fehler ([`next`, `prev` und `cycle`](commands.md#next-prev-und-cycle)).
- **`Open NEWTAB`** öffnet den neuen Tab vorn, `Open NEWTAB BACKGROUND` dahinter, wie bei `Go` und `Tree OPEN`. Ein Mittelklick auf einen Ordner öffnet ihn weiter im Hintergrund; „Open in new tab“ im Kontextmenü jetzt vorn.

Neu und geändert:
- **Viewer:** F3 zeigt die Datei am Cursor in einem Panel: Bilder eingepasst, Text mit Erkennung der Kodierung oder Hex, das auch sehr große Dateien sofort zeigt. Shift+F3 wechselt zwischen Auto, Text und Hex. Das Panel steht unter, zwischen, rechts oder links der Lister oder statt des anderen Listers; Ort, Größe, Modus und ob es offen ist, bleiben nach einem Neustart. Neuer Button „Viewer“ und Untermenü „Viewer position“ in der Toolbar „View“; Einstellungen im neuen Abschnitt „Viewer“ der Seite „Lister“ ([Viewer](viewer.md)).
- **Größere Icon-Ansichten:** „Extra large icons“ (Strg+Shift+1) und „Huge icons“, `Set VIEW=xlarge|huge`, auch in Presets; Strg+Mausrad geht bis Huge. Die Kacheln füllen die Breite der Liste, lange Namen zeigen nach „…“ ihr Ende ([Ansichten](interface.md#ansichten)).
- **Thumbnails:** In den Icon-Ansichten zeigen Bilder (JPEG, PNG, GIF, BMP, TIFF, WebP) ein Thumbnail, auch in Suchergebnissen, auf der Platte zwischengespeichert. Jede Zeile ist nur so hoch wie ihr höchstes Bild. Einstellungen im Abschnitt „Thumbnails“ der Seite „Lister“: an/aus, Cache-Ordner, Cache-Größe und „Clear cache“ ([Thumbnails](interface.md#thumbnails)).
- **Haken und gedrückte Buttons:** Buttons und Menüeinträge, deren Befehl schon zutrifft, erscheinen gedrückt bzw. mit Haken: Ansicht, Sortierung, Spalten, versteckte Dateien, Ordnerbaum, Tab-Sperre, Filter, Viewer-Modus, Einstellungen und mehr, auch in eigenen Toolbars und Kontextmenü-Einträgen ([Toolbars](toolbars.md#haken-und-gedrückte-buttons)). Einige Standardeinträge heißen dafür neu („Show hidden files“, „Automatic“, „Stacked“); „Reset to default“ bringt sie in eine vorhandene `toolbars.json`, ebenso den neuen Button „Viewer“.
- **Jede Einstellung auf einem Button:** `Settings <Pfad>=cycle` geht im Kreis, Ja/Nein-Einstellungen nehmen auch `toggle`, `on` und `off` ([Einstellungen per Befehl](settings.md#einstellungen-per-befehl)).
- **Vorschläge für Werte:** Nach `KEY=` schlagen Befehlszeile, die Seiten „Keyboard“ und „Mouse“ und der Toolbar-Editor die Optionen von Einstellungen und die Namen von Presets, Filtern, Rename-Presets, Tab-Gruppen und Toolbars vor ([Vorschläge](commands.md#vorschläge)).
- **Job-Fenster:** neue Einstellung „Open job window“ auf der Seite „Jobs“: nie, sofort oder nach 1, 3 oder 10 Sekunden; ein Job mit Fehlern öffnet es immer ([Einstellungen](settings.md#jobs)).
- **Gesperrten Tab schließen:** neue Einstellung auf der Seite „Tabs“; mit „Ask first“ fragen ×, Mittelklick, Strg+W und „Close“, bevor sie einen gesperrten Tab schließen ([Einstellungen](settings.md#tabs)).
- **Einklappen auf den Seiten „Toolbars“ und „Context menu“:** Zeilen mit Einträgen darunter lassen sich mit ▸/▾, ← und → oder dem Kontextmenü zuklappen; Toolbars starten zugeklappt, der Filter findet trotzdem alles ([Einklappen](toolbars.md#einklappen)).
- **Befehle:** neu `Rename PANEL CLOSE` und `Toolbars FOLD=…`; `Column FIT=all` und `FILL=none` werden jetzt klein vorgeschlagen.
- **Behoben:** Ein Klick auf die letzte Zeile einer Liste in Details ließ die Spalten zucken; aus einem anderen Fenster kommend gab ein Klick in den inaktiven Lister den Fokus an den anderen zurück.
- **Linux:** DuxNav baut jetzt unter Linux, die Oberfläche eingeschlossen; vieles ist dort noch nicht umgesetzt ([Unter Linux bauen](dev/building.md#unter-linux-bauen)).

## Alpha-2026-12-13.02: Version in den Dateieigenschaften

- **Version im Explorer:** Rechtsklick auf `duxnav.exe` → Eigenschaften → Details zeigt jetzt die Version (Produktversion `Alpha-2026-12-13.02`, Dateiversion `2026.12.13.2`), die Beschreibung und das Copyright, ohne DuxNav zu starten. Hilfreich für eine Fehlermeldung, wenn DuxNav nicht startet ([Version](getting-started.md#version)).

## Alpha-2026-12-13.01: Spalten von This PC, Füllspalte, Presets überall

- **Spalten von This PC:** This PC hat eigene Spalten: Name, Type, Total size, Free space, Used (mit Prozent, z. B. `412 GB (82 %)`) und File system. Der freie Platz steht nicht mehr unter „Modified“; die Spalten der Ordner (Size, Modified, Created, Extension, Attributes, Links) gibt es dort nicht. Jede Spalte sortiert richtig, Type nach dem Typnamen des Laufwerks; neue Werte `Set SORT=free|used|fs`. Spalten und Sortierung gelten in allen Tabs mit This PC und bleiben nach einem Neustart erhalten, wie im Papierkorb und in Suchergebnissen.
- **Füllspalte:** Eine Spalte füllt die Breite der Liste, standardmäßig Name. Sie wächst und schrumpft mit dem Fenster, aber nie unter ihre eigene Breite; danach scrollt die Liste waagrecht. Rechtsklick auf einen Spaltenkopf → „Fill width“ wählt die Spalte; erneut gewählt füllt keine. Befehl `Column FILL=<Spalte>|NONE`.
- **Spalten anpassen:** Ein Doppelklick auf den Rand eines Kopfes passt nur noch diese Spalte an und gibt ihr nicht mehr den restlichen Platz. Strg+Doppelklick passt alle Spalten an, ebenso „Size all columns to fit“ im Kopfmenü und `Column FIT=ALL`; „Size column to fit“ und `Column FIT=<Spalte>` passen eine an.
- **Ansichts-Presets überall:** Presets lassen sich jetzt auch im Papierkorb, in Suchergebnissen und in This PC speichern und anwenden, mit den Spalten und Sortierungen dieser Orte; dort wirken sie auf alle Tabs des Ortes. Ein Preset gilt nur für die Art von Ort, an der es gespeichert wurde, und das Untermenü „Presets“ zeigt nur diese. Ein Preset merkt sich auch, welche Spalte die Breite füllt. In `presets.json` sind das die neuen Felder `location` und `fill`; vorhandene Presets gelten wie bisher für Ordner ([Ansichts-Presets](presets.md)).
- **Behoben:** In This PC ließen sich Ordner-Presets anwenden und brachten die Spalten der Laufwerke durcheinander.
- **Wortweise Tasten in Eingabefeldern:** Strg+← / Strg+→ stoppen auch an Satz- und Sonderzeichen, nicht nur an Leerzeichen: in `my-file_v2.txt` vor `-`, `file`, `_`, `v2`, `.` und `txt`, in der Pfadleiste an `\`. Mit Shift wird so markiert; Strg+Rück und Strg+Entf löschen bis dorthin ([Eingabefelder](keyboard.md#eingabefelder)).
- **Umbenennen:** Ende springt zuerst vor die Endung, ein zweites Ende ans Ende; Pos1 in der Endung zuerst an deren Anfang, ein zweites Pos1 an den Anfang (mit Shift wird jeweils markiert). Ein Doppelklick wählt den Teil des Namens unter dem Mauszeiger, nicht nur den zwischen Punkten.
- **Fokus:** Ein Klick in ein Feld des Panels „Search“ oder „Filter“ bzw. in das Filterfeld des anderen Listers setzt den Cursor sofort ins Feld. Bisher bekam die Liste den Fokus, und erst ein zweiter Klick traf das Feld.
- **Log:** Nach dem ersten Bild nennt `duxnav.log`, wie lange der Start in welchem Schritt gedauert hat (`startup: …`). Zwei seltene Störungen von Drag & Drop, die bisher still blieben, stehen jetzt im Log.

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

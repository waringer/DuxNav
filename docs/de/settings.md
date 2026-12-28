[English](../en/settings.md) | Deutsch

# Einstellungen

Die Einstellungen stehen in `settings.json` im [Konfigurationsordner](configuration.md). Man ändert sie im Panel „Settings“ oder mit dem Befehl `Settings <Pfad>=<Wert>`; die Datei von Hand zu bearbeiten geht ebenfalls, DuxNav übernimmt die Änderung sofort.

## Panel „Settings“

**Strg+,** (Befehl `Settings`) öffnet das Panel. Es nimmt den Platz der Lister ein, bis man es schließt; die Toolbars bleiben, der Ordnerbaum ist so lange ausgeblendet.

- **Kopfzeile:** „Settings“, der Pfad von `settings.json`, der Knopf ⓘ für den Dialog „About DuxNav“ und ×.
- **Links** steht die Liste der Seiten, **rechts** die Einstellungen der gewählten Seite: je eine mit Name, einer Zeile Erklärung und ihren Optionen. Der Balken dazwischen ändert die Breite der Seitenliste.
- **Seiten:** „Lister“, „Tabs“, „Tree“, „Jobs“, „Appearance“, „Diagnostics“, „Updates“, „System“, „Backup“, dann [Keyboard und Mouse](keymap.md#seiten-keyboard-und-mouse), [Toolbars](toolbars.md#seite-toolbars), [Context menu](contextmenu.md#seite-context-menu) und [Favorites](favorites.md#seite-favorites).
- **Eine Änderung gilt sofort** für alle Lister, Tab-Leisten und den Ordnerbaum und wird im Hintergrund gespeichert. In der Datei wird nur der geänderte Wert ersetzt; unbekannte Felder bleiben, Kommentare gehen verloren. Scheitert das Speichern, nennt ein Dialog den Grund.
- Ist `settings.json` nicht lesbar, sagt das eine rote Zeile. Beim Start gelten dann die Standardwerte, nach einer Änderung von außen bleiben die bisherigen. Die Einstellungen sind grau, und nichts wird geschrieben, damit die Datei nicht überschrieben wird. Ist sie wieder lesbar, gilt sie sofort.

### Suche

Das Feld „Search:“ über der Seitenliste durchsucht alle Seiten: Seitennamen, Namen der Einstellungen, Erklärungen und Optionen, ohne Rücksicht auf Groß- und Kleinschreibung. „swed“ findet „Sort names by language“, „tree“ alle Einstellungen der Seite „Tree“.

- Solange Text im Feld steht, zeigt die rechte Seite alle Treffer, nach Seiten gruppiert; sie wirken wie auf ihrer Seite. „No settings match.“ heißt, nichts passt.
- Für „Keyboard“, „Mouse“, „Toolbars“, „Context menu“ und „Favorites“ erscheint ein Knopf wie „Show 7 keys“; er öffnet die Seite mit dem Suchtext als Filter.
- Strg+F springt von überall im Panel ins Feld. Tippen in der Seitenliste schreibt dort weiter. Esc leert die Suche.
- `Settings SEARCH=<Text>` öffnet das Panel mit einem Suchtext.

### Tasten

| Taste | Wirkung |
|---|---|
| Tab, Shift+Tab | Seitenliste → Einstellungen der Seite → Suchfeld → Seitenliste |
| ↑ ↓ Pos1 Ende | Seite bzw. Option wählen |
| Leertaste | Checkbox umschalten; in einer Liste wie „Groups“: Eintrag ein- oder ausblenden |
| Alt+↑, Alt+↓ | Eintrag in „Groups“ bzw. „User folders“ verschieben |
| Strg+Tab, Strg+Shift+Tab | Nächste / vorige Seite |
| Strg+F | Ins Suchfeld |
| Esc | Einen Filter leeren, dann die Suche; sonst das Panel schließen |

Strg+, bei offenem Panel gibt der Seitenliste den Fokus; Strg+K und Strg+Shift+B wechseln zu ihren Seiten. Von den Tasten der Lister wirken im Panel nur die mit `Keymap`, `Toolbars` oder `Settings`.

Einstellungen mit vielen Optionen (Sprache, Schrift) haben ein Filterfeld über einer Liste: Tippen filtert, ↑ ↓ Bild↑ Bild↓ Pos1 Ende bewegen sich in der Liste, Enter oder ein Klick wählt.

## Lister

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Typing in a list | **Filter the list** / Jump to the next name. Siehe [Schnellfilter](interface.md#schnellfilter) | `lister.typeAhead`: `"filter"` / `"jump"` |
| Selection in Details view | **The whole row** / Only the icon and the name. Bei der zweiten Option ist der Platz neben dem Namen freie Fläche: Ein Klick dorthin hebt die Auswahl auf, Ziehen zieht ein Gummiband, ein Rechtsklick öffnet das Menü des Ordners | `lister.fullRowSelect`: `true` / `false` |
| Right click in Details view | **The menu of the row's entry** / The menu of the folder (only the name is the entry). Nur bei „The whole row“ | `lister.rowRightClick`: `"row"` / `"name"` |
| Slow double click on a name | Off / Within 1 second / Within 2.5 seconds / Within 5 seconds / **No time limit (like Explorer)**: wie lange nach dem vorigen Klick auf einen ausgewählten Eintrag ein zweiter Klick noch das Umbenennen startet | `lister.slowClick`: `0` (aus), Millisekunden oder fehlt (ohne Grenze) |
| Ask before starting a program for many files | Never / From 2, 5, **10**, 25 oder 100 files: ab wie vielen Einträgen `Run … EACH` vorher fragt | `lister.runEachAsk`: `0` (nie) oder eine Zahl |
| Opening names that end with a dot or a space | **Refuse** / Start directly: Windows hält `name.` für `name` und würde den falschen Eintrag öffnen. Mit „Start directly“ startet DuxNav das Programm selbst mit dem genauen Pfad; manche Programme öffnen auch dann ohne Hinweis den falschen Eintrag. Gilt auch für Einträge in Ordnern mit solchen Namen. Siehe [Trotzdem öffnen](file-operations.md#trotzdem-öffnen) | `lister.inexactNames`: `"refuse"` / `"direct"` |
| Moving to the recycle bin | **Without asking** / Ask first. Shift+Entf fragt immer | `lister.confirmRecycle`: `false` / `true` |
| Deleting without a recycle bin | **Ask first** / Without asking: ob Entf und das Rückgängigmachen einer Kopie fragen, bevor sie endgültig löschen, was nicht in den Papierkorb kann, etwa in WSL. Ohne Frage ist es sofort weg und kommt nicht zurück. Shift+Entf fragt immer. Gilt ab dem nächsten Job. Siehe [Löschen](file-operations.md#löschen) | `lister.confirmNoBin`: `true` / `false` |
| Dates in lists | **Always the date** / Today, Yesterday, 2 days ago: Für die letzten drei Tage zeigen die Datumsspalten „Today 14:03“ usw. Sortiert wird weiter nach der Zeit | `lister.relativeDates`: `false` / `true` |
| Spaces at the start or end of names | **Mark** / Do not mark: ob Listen, Ordnerbaum, die Vorschau des Panels „Rename“, die Felder für Namen, der Schnellfilter und die Leiste zum Auswählen nach Muster solche Leerzeichen mit kleinen Klammern markieren. Siehe [Leerzeichen in Namen](interface.md#leerzeichen-in-namen) | `lister.markBlanks`: `true` / `false` |
| Spaces before the extension | **Mark** / Do not mark: dasselbe für Leerzeichen zwischen dem Namen einer Datei und ihrer Endung, wie in `name .txt`, in Listen, ihrem Feld für einen neuen Namen und der Vorschau des Panels „Rename“ | `lister.markExtBlanks`: `true` / `false` |
| Free space on local drives | Never / Every 5 seconds / **Every 10 seconds** / Every 30 seconds / Every minute / Every 5 minutes: wie oft der freie Platz in der [Statusleiste](interface.md#statusleiste) und in This PC neu gelesen wird, damit er dem folgt, was andere Programme schreiben und löschen. USB-Laufwerke zählen als lokal. Nur für die sichtbaren Listen und nicht bei minimiertem Fenster. „Never“ liest ihn nur beim Laden eines Ordners, mit F5 und nach Jobs | `lister.freeSpaceLocal`: `"never"` / `"5s"` / `"10s"` / `"30s"` / `"1m"` / `"5m"` |
| Free space on network drives | Dasselbe für Netzlaufwerke und Freigaben, **Every 30 seconds**. Regelmäßiges Lesen kann eine Verbindung oder einen Server wach halten; „Never“ oder ein langes Intervall vermeidet das | `lister.freeSpaceNetwork`: Werte wie oben |
| Offer copies of files opened as admin | Checkbox, **aus**. In einem als Administrator geöffneten Ordner bietet die Rückfrage vor dem [Öffnen einer Datei](interface.md#dateien-dort-öffnen) dann auch „Open a copy“ an, eine schreibgeschützte Kopie im Temp-Ordner. Alle Programme des eigenen Benutzerkontos können diese Kopie lesen, bis DuxNav endet, auch wenn das Original vor ihnen geschützt ist; davor warnt der Rahmen „Security risk“ unter der Checkbox. Der Schreibschutz verhindert nur versehentliches Ändern. Ausschalten entfernt die Kopien; was ein Programm noch festhält, geht beim Beenden oder beim nächsten Start | `lister.adminCopies`: `true` / `false` |
| Sort names by language | **System language** / Neutral (Unicode order) / eine Sprache, auch Varianten wie „German, phone book“: entscheidet z. B., ob „ä“ bei „a“ (Deutsch) oder nach „z“ (Schwedisch) steht. Zahlen in Namen zählen immer nach ihrem Wert | `lister.sortLanguage`: ein Sprach-Tag wie `"sv"` oder `"de-u-co-phonebk"`, `"und"` (neutral) oder fehlt |

### Thumbnails

Der Abschnitt „Thumbnails“ unten auf der Seite „Lister“.

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Show thumbnails in the icon and Power views | Checkbox, **an**: In den Kachelansichten (Medium bis Huge icons) und in Power zeigen Bilder ein kleines Bild statt des Icons ihres Typs, siehe [Thumbnails](interface.md#thumbnails) | `thumbnails.show`: `true` / `false` |
| Folder of the thumbnail cache | Feld „Folder:“, **leer**: wo die Thumbnails auf der Platte liegen. Beim Tippen schlägt eine Liste Ordner vor wie in der Pfadleiste. Leer heißt der Ordner `thumbs` im [Cache-Ordner](configuration.md#cache-ordner) von DuxNav; ein relativer Pfad gilt ab dem Konfigurationsordner. Darunter zeigt „In use: …“ den benutzten Ordner bzw. rot, warum keiner benutzt wird. Ein neuer Ordner gilt sofort; der alte bleibt, wo er ist | `thumbnails.cacheDir`: ein Pfad oder fehlt |
| Size of the thumbnail cache | 128 / 256 / **512** / 1024 / 4096 MB: Darüber entfernt DuxNav die ältesten Thumbnails; ein kleinerer Wert räumt sofort auf | `thumbnails.cacheSize`: Zahl in MB, 1 bis 65536 |

- **Clear cache** (ein Knopf, keine Einstellung) löscht die Thumbnails auf der Platte und im Speicher; die sichtbaren entstehen neu. Darunter steht die Belegung, z. B. „12.3 MB of 512.0 MB used.“
- Die Thumbnails liegen im Unterordner `v1` des Cache-Ordners. Andere Dateien darin werden weder gezählt noch gelöscht.
- Mit dem Cache sind die Thumbnails beim nächsten Mal sofort da. Größe und Änderungszeit der Datei gehören zum Schlüssel: Eine geänderte Datei bekommt ein neues Thumbnail.
- Ist der Ordner nicht nutzbar (z. B. eine Datei oder ohne Schreibrecht), sagt ein Dialog, warum; die Thumbnails entstehen dann jedes Mal ohne Cache.

### Viewer

Der Abschnitt „Viewer“ unter „Thumbnails“ auf der Seite „Lister“. Was der Viewer zeigt, steht unter [Viewer](viewer.md).

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Place of the viewer | **Below the lists** / Between the lists / Right of the lists / Left of the lists / Instead of the other list, siehe [Ort](viewer.md#ort) | `viewer.position`: `"bottom"` / `"between"` / `"right"` / `"left"` / `"other"` |
| Wrap lines | Checkbox, **an**: Lange Textzeilen brechen an der Breite des Panels um. Aus laufen sie nach rechts weiter und scrollen seitlich | `viewer.wrap`: `true` / `false` |
| Text read at most | 256 KB / **1 MB** / 4 MB / 16 MB: wie viel einer Textdatei der Viewer liest. Eine neue Grenze liest die gezeigte Datei neu | `viewer.textLimit`: Zahl in KB, bis 65536 |

## Tabs

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Mouse wheel over the tab bar | **Show the tabs further left** / … right | `tabs.wheelDown`: `"left"` / `"right"` |
| Drive in tab name | **Show the drive** (`F: Projects`, `share: docs`) / Only the folder name. Der Fenstertitel zeigt immer den ganzen Pfad | `tabs.showDrive`: `true` / `false` |
| Search results | **Open in a new tab** / Replace the current tab | `tabs.searchResults`: `"newTab"` / `"current"` |
| Content search: largest file | 1 / 16 / **64** / 256 / 1024 MB: Größere Dateien werden nicht nach Inhalt durchsucht (siehe [Inhaltssuche](search.md#inhaltssuche)) | `tabs.searchMaxFileSize`: Zahl in MB |
| Filter banner in search results | **Show** / Do not show: ob ein Ergebnis-Tab mit Filter das Banner „Filter active“ zeigt | `tabs.filterBanner`: `true` / `false` |
| Close button on tabs | **On hover, over the end of the name** / Always, with room of its own / Never. Mittelklick, Strg+W und „Close“ im Tab-Menü schließen immer | `tabs.closeButton`: `"hover"` / `"always"` / `"never"` |
| Closing a locked tab | **Without asking** / Ask first: ob das Schließen eines [gesperrten Tabs](interface.md#tabs) mit ×, Mittelklick, Strg+W oder „Close“ im Tab-Menü vorher fragt. Ein Tab im Hintergrund kommt für die Frage nach vorn. „Close others“ lässt gesperrte Tabs ohnehin offen | `tabs.confirmCloseLocked`: `false` / `true` |

## Tree

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Follow the lister | Checkbox, **an**; dasselbe wie der Schalter im Baumkopf und `Tree FOLLOW` | `tree.follow`: `true` / `false` |
| Show hidden folders | Checkbox, **aus** | `tree.showHidden`: `true` / `false` |
| Show system folders | Checkbox; ohne eigenen Wert wie „Show hidden folders“ | `tree.showSystem`: `true` / `false` |
| Recycle Bin | **Under User Folders** / Under This PC, after the drives / Not shown. Auch wenn er nicht gezeigt wird, öffnen ihn `Go RECYCLEBIN` und die Pfadleiste | `tree.recycleBin`: `"userFolders"` / `"thisPC"` / `"none"` |
| Groups | „Favorites“, „User Folders“, „This PC“, „Network“, je mit Checkbox, dazu „Move up“ / „Move down“: welche Gruppen der Baum zeigt und in welcher Reihenfolge | `tree.groups`: Liste aus `{"id": …, "show": …}` |
| User folders | „Desktop“, „Documents“, „Downloads“, „Pictures“, „Music“, „Videos“, „Home“, je mit Checkbox: welche User Folders der Baum zeigt und in welcher Reihenfolge | `tree.userFolders`: Liste aus `{"id": …, "show": …}` |

## Jobs

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Open job window | Never / At once / **After 1 second** / After 3 seconds / After 10 seconds: wann sich das [Fenster eines Jobs](file-operations.md#job-fenster) von selbst öffnet, beim Kopieren, Verschieben, Löschen, Papierkorb, Umbenennen, Rückgängig und Wiederherstellen. Prüft eine Kopie oder ein Verschieben noch seine Quellen, wartet das Fenster darauf, höchstens bis 5 Sekunden nach dem Start; reiht sich der Job dann hinter einem ein, dessen Fenster offen ist, bekommt er kein eigenes. Ein Job, der mit Fehlern endet, öffnet sein Fenster immer, auch bei „Never“; Strg+J oder ein Klick in die Statusleiste öffnet es jederzeit | `jobs.autoOpen`: `"never"` / `"now"` / `"1s"` / `"3s"` / `"10s"` |
| Keep elevated helper after a job | End at once / **30 seconds** / 2 minutes / 10 minutes: wie lange der erhöhte Hilfsprozess nach dem letzten Job mit [Retry as admin](file-operations.md#retry-as-admin) weiterläuft, ebenso nachdem der letzte Tab einen [als Administrator geöffneten Ordner](interface.md#ordner-ohne-zugriff) verlassen hat. Solange er läuft, braucht ein weiteres „Retry as admin“ oder „Open as admin“ keine UAC-Abfrage. Er arbeitet nur für DuxNav; ein Programm des eigenen Benutzerkontos, das DuxNav steuert, könnte ihn in dieser Zeit aber mitnutzen ([Grenzen](admin.md#grenzen)). Gilt ab dem Ende des nächsten erhöhten Jobs | `jobs.elevatedIdle`: `"0s"` / `"30s"` / `"2m"` / `"10m"` |
| Keep hard links when copying | Checkbox, **aus**. Kopiert ein Job mehrere Namen derselben Datei (Kopieren oder Verschieben auf ein anderes Laufwerk), werden der zweite und jeder weitere Name Hardlinks auf die erste Kopie statt eigener Kopien. Nur für Quellen auf lokalen Laufwerken; gilt ab dem nächsten Job. Siehe [Links](links.md#hardlinks-beim-kopieren-erhalten) | `jobs.keepHardLinks`: `true` / `false` |

## Appearance

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Theme | **System** / Dark / Light, danach die eigenen Themes. System folgt dem App-Modus von Windows, auch wenn er sich ändert | `appearance.theme`: `"system"`, `"dark"`, `"light"` oder der Ordnername eines eigenen Themes (siehe [Themes und Icons](theme.md)) |
| Font size | 10 bis 24 pt, **13**: Text in Haupt- und Job-Fenstern. Zeilen- und Leistenhöhen wachsen mit, Icons nicht | `appearance.fontSize`: eine ganze Zahl von 8 bis 32 |
| Font | **System default** (Segoe UI) / Go (built-in) / jede installierte Schrift. Zeichen, die der Schrift fehlen, kommen aus anderen Schriften. Neu installierte Schriften erscheinen nach einem Neustart | `appearance.font`: der Name einer Schriftfamilie wie `"Consolas"` oder fehlt |
| Toolbar icon size | **Small** (16 px) / Large (24 px) | `appearance.toolbarIcons`: `"small"` / `"large"` |

## Diagnostics

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Profiling server (pprof) | Checkbox, **aus**. Startet einen Server auf 127.0.0.1, der zeigt, wo DuxNav gerade steht, auch wenn es hängt | `diagnostics.pprof`: `false` / `true` |
| Port of the profiling server | Feld „Port:“, **6060**, von 1024 bis 65535 | `diagnostics.pprofPort` |
| Log level | Errors only / **Normal** / Debug: was in `duxnav.log` landet | `diagnostics.logLevel`: `"errors"` / `"normal"` / `"debug"` |

Die Standardoptionen sind **fett**. Ein Wert in der Datei, der keiner der Optionen entspricht (z. B. 17 pt), erscheint als eigene Option „… (settings.json)“. Ein unbekannter Wert gilt als Standard; bei Schrift, Sprache und Theme nennt ihn beim Start ein Dialog.

### Seite „Diagnostics“

Die Seite hat drei Abschnitte. Ihre Knöpfe sind keine Einstellungen:

- **Profiling server:** die Checkbox mit dem Feld „Port:“, der aktuelle Stand („Running at http://127.0.0.1:6060/debug/pprof/“, „Not running.“) und die Knöpfe **Open in browser** und **Copy link**.
- **Log:** die Stufe des Logs und die Knöpfe **Open log** (öffnet `duxnav.log`) und **Show folder** (öffnet den Konfigurationsordner in einem neuen Tab, der Cursor auf dem Log).
- **Goroutine dump:** die Knöpfe **Write goroutine dump** (schreibt eine Datei, die zeigt, wo jeder Teil des Programms gerade steht) und **Show folder**.

Die Seite hilft, wenn DuxNav sich seltsam verhält oder hängt; die Dateien helfen bei einem Fehlerbericht. Siehe [Fehlersuche](troubleshooting.md).

## Updates

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Check for new versions on GitHub | Checkbox. Fragt GitHub 10 Sekunden nach dem Start und dann einmal am Tag nach einem neueren Release. Ohne Wert fragt ein Release-Build beim ersten Start in einer Leiste unter den Toolbars. Ein eigener Build prüft nie | `update.check`: fehlt (noch nicht gefragt) / `true` / `false` |
| Versions to look for | Pre-releases and releases / Releases only. Ohne Wert folgt sie dem laufenden Build: Ein Alpha- oder Beta-Build sucht Pre-Releases. Ein Wechsel prüft sofort neu. Siehe [Kanal](updates.md#kanal) | `update.channel`: fehlt / `"prerelease"` / `"release"` |
| When a new version is found | **Ask before installing** / Install at the next start: erst bei „Update“ laden, oder sofort im Hintergrund laden und beim nächsten Start installieren | `update.install`: `"ask"` / `"start"` |

Darunter zeigt „Status“ den Stand der Prüfung, mit den Knöpfen **Check now**, **Update** (bzw. **Restart now**) und **What's new**. Nicht im Panel: `update.dismissed`, die Version, deren Leiste mit × geschlossen wurde. Siehe [Updates](updates.md).

## System

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Replace the Explorer | Checkbox, **aus**. Ordner und Laufwerke, die Windows oder andere Programme öffnen, und Win+E öffnen DuxNav. Ist nur ein Teil eingetragen, ist die Checkbox aus, mit einem roten Hinweis, und Einschalten repariert den Eintrag. Siehe [Explorer ersetzen](explorer.md) | nicht in der Datei; per Befehl `shell.replaceExplorer` |
| Start with Windows | Checkbox, **aus**. DuxNav startet bei der Anmeldung an Windows; der Task-Manager zeigt es unter den Autostart-Apps. Ist es dort deaktiviert, ist die Checkbox aus, mit einem roten Hinweis, und Einschalten gibt den Eintrag wieder frei | nicht in der Datei; per Befehl `system.autostart` |
| Start minimized | Checkbox, **aus**. Startet Windows DuxNav bei der Anmeldung, öffnet sich das Fenster minimiert in der Taskleiste, ohne den Fokus zu nehmen; wiederhergestellt hat es seine gespeicherte Größe. Ein Start von Hand öffnet es wie sonst. Grau, solange „Start with Windows“ aus ist | `system.startMinimized`: `true` / `false` |

„Replace the Explorer“ und „Start with Windows“ gibt es nur unter Windows; sie gelten nur für das eigene Benutzerkonto und brauchen keine Administratorrechte. Sie zeigen, was Windows eingetragen hat: DuxNav liest das im Hintergrund beim Start und beim Öffnen der Seite, bis dahin sind sie grau. „Start with Windows“ ist der Eintrag `DuxNav` unter `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`; Ausschalten entfernt ihn.

## Backup

| Einstellung | Optionen | `settings.json` |
|---|---|---|
| Folder for backups | Feld „Folder:“, **leer**: wohin [Backups](backup.md) kommen. Beim Tippen schlägt eine Liste Ordner vor wie in der Pfadleiste. Leer heißt der Ordner `backups` im [Konfigurationsordner](configuration.md#konfigurationsordner); auch ein relativer Pfad gilt ab dort. Darunter zeigt „In use: …“ den benutzten Ordner | `backup.dir`: ein Pfad oder fehlt |

Darunter, keine Einstellungen:

- **Back up now** (ein Knopf) schreibt alle Einstellungen in eine neue ZIP-Datei, wie [`Backup SAVE`](backup.md#sichern).
- **Restore a backup:** die Liste der Backups in diesem Ordner, neueste zuerst. Enter, ein Doppelklick oder der Knopf **Restore…** stellt das gewählte wieder her; DuxNav fragt vorher und startet neu. Siehe [Wiederherstellen](backup.md#wiederherstellen).

## Einstellungen per Befehl

`Settings` mit Pfaden ändert Einstellungen von einem Toolbar-Button, einer Taste oder der Befehlszeile aus, ohne das Panel zu öffnen; `Settings` ohne Pfad öffnet es. Pfade gehen nicht zusammen mit `PAGE`, `SEARCH` oder `CLOSE`. Der Schlüssel ist der Pfad in `settings.json` (Groß- und Kleinschreibung egal); mehrere Einstellungen passen in eine Zeile:

```
Settings appearance.theme=light
Settings appearance.theme=dark,light
Settings appearance.fontSize=next
Settings appearance.fontSize=16 tree.showHidden=toggle
Settings viewer.position=cycle
```

Bis Version `Alpha-2026-12-13.02` hieß dieser Befehl `Setting`. In eigenen `keymap.json`, `toolbars.json` und `contextmenu.json` `Setting` durch `Settings` ersetzen; alte Zeilen melden beim Laden „unknown command“.

- **Pfade:** alle Einstellungen oben außer den Listen `tree.groups` und `tree.userFolders`. Die Befehlszeile schlägt sie vor, nach `=` auch ihre Werte.
- **Werte:**
  - **Schalter** (`lister.adminCopies`, `tree.follow`, `tree.showHidden`, `tree.showSystem`, `diagnostics.pprof`, `update.check`, `jobs.keepHardLinks`, `thumbnails.show`, `viewer.wrap`, `shell.replaceExplorer`, `system.autostart`, `system.startMinimized`): `toggle`, `on` oder `off`. Bei `shell.replaceExplorer` und `system.autostart` wirken `on` und `off` immer: `on` trägt das laufende Programm ein, auch anstelle einer anderen Kopie von DuxNav, und `off` entfernt auch die Reste eines teilweisen Eintrags.
  - **Ja/Nein als zwei Optionen** (`lister.fullRowSelect`, `lister.confirmRecycle`, `lister.confirmNoBin`, `lister.relativeDates`, `lister.markBlanks`, `lister.markExtBlanks`, `tabs.showDrive`, `tabs.filterBanner`, `tabs.confirmCloseLocked`): `true` oder `false` wie in der Datei, und wie ein Schalter `toggle`, `on` (`true`) oder `off` (`false`).
  - **Auswahl:** ein Wert, wie ihn `settings.json` schreibt, z. B. `light`, `jump`, `start`, der Ordner eines eigenen Themes oder der Name einer Schrift (`appearance.font=` für die Systemschrift). Zahlen, soweit die Datei sie erlaubt; `lister.slowClick=nolimit` heißt ohne Zeitgrenze. `thumbnails.cacheDir=` und `backup.dir=` sind der Standardordner; ein Pfad mit Komma geht nur im Panel.
  - **Eine Liste** `a,b,c`: Ist der aktuelle Wert darin, wird der nächste gewählt, nach dem letzten wieder der erste; sonst der erste.
  - **`next`, `prev`:** die nächste bzw. vorige Option des Panels; sie halten am Ende an.
  - **`cycle`:** die nächste Option wie `next`, aber nach der letzten wieder die erste; ist der aktuelle Wert keine der Optionen, die erste. Nie ausgegraut.
- **Für Buttons** `toggle` bei Schaltern und Ja/Nein-Einstellungen, `cycle` bei allen anderen außer den freien Feldern `diagnostics.pprofPort`, `thumbnails.cacheDir` und `backup.dir`. Mit `next` bleibt ein Button am Ende ausgegraut. Ein Button oder Menüeintrag mit `Settings <Pfad>=<Wert>` erscheint gedrückt bzw. mit Haken, solange die Einstellung diesen Wert hat, siehe [Haken und gedrückte Buttons](toolbars.md#haken-und-gedrückte-buttons).
- Die Änderung gilt sofort, wird wie im Panel gespeichert und erscheint im offenen Panel.
- Ein ungültiger Wert ergibt einen Dialog, und keine der Einstellungen der Zeile ändert sich.
- Der Befehl ist grau, wenn er nichts bewirken würde (z. B. `lister.rowRightClick` ohne Ganzzeilenauswahl oder `next` bei der letzten Option). Ist `settings.json` nicht lesbar, ändert er nichts und sagt das.

Als Toolbar-Button schaltet `Settings appearance.theme=dark,light` zwischen dunkel und hell um.

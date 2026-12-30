[English](../en/interface.md) | Deutsch

# Die Oberfläche

Das Fenster von DuxNav zeigt von oben nach unten: die Toolbars, darunter links den Ordnerbaum und rechts einen oder zwei Lister, jeder mit Tab-Leiste, Pfadleiste, Dateiliste und Statusleiste. Der [Viewer](viewer.md) (F3) kommt auf Wunsch darunter, zwischen oder neben die Lister. Alle Tasten und Klicks stehen unter [Tastatur und Maus](keyboard.md).

![Ordnerbaum und ein Lister in der Ansicht Details](../images/single-lister.png)

## Lister

Ein Lister zeigt einen Ordner. DuxNav hat zwei davon:
- **F9** blendet den zweiten Lister ein oder aus, **Strg+F9** wechselt zwischen nebeneinander und übereinander.
- **Tab** gibt dem anderen Lister den Fokus. Befehle wie Kopieren und Verschieben nehmen den aktiven Lister als Quelle und den anderen als Ziel.
- Der Balken zwischen den Listern lässt sich ziehen.

![Zwei Lister übereinander](../images/layout-stacked.png)

### Tabs

Jeder Lister hat eigene Tabs.
- **Strg+T** öffnet eine Kopie des aktuellen Tabs, **Strg+W** schließt ihn, **Strg+Tab** und **Strg+Umschalt+Tab** wechseln die Tabs. Ein Doppelklick auf die freie Fläche der Tab-Leiste öffnet einen neuen Tab, ein Mittelklick auf einen Tab schließt ihn.
- Ein Mittelklick auf einen Ordner öffnet ihn in einem Hintergrund-Tab; „In neuem Tab öffnen“ in seinem Kontextmenü öffnet ihn in einem Tab im Vordergrund.
- Ziehen sortiert Tabs um; **Alt+Umschalt+←** und **Alt+Umschalt+→** verschieben den aktuellen Tab (`Tab MOVE`). Auf die Tab-Leiste oder die Liste des anderen Listers gezogen, wandert ein Tab samt Verlauf, Ansicht und Spalten dorthin; mit Strg wird er kopiert. Der letzte Tab eines Listers wird immer kopiert. Esc bricht das Ziehen ab. „In anderen Lister verschieben“ im Tab-Kontextmenü tut dasselbe.
- Das Mausrad blättert eine Tab-Leiste, in die nicht alle Tabs passen.
- Ob ein Tab sein × zeigt und ob der Tab-Name das Laufwerk nennt, stellt man im Panel „Einstellungen“ ein.

**Tabs sperren** (Tab-Kontextmenü „Sperren“):
- **Gesperrt:** Navigieren öffnet einen neuen Tab; der gesperrte Tab behält seinen Ordner.
- **Gesperrt, Ordnerwechsel erlaubt:** Man kann navigieren, aber beim Verlassen des Tabs oder einem erneuten Klick darauf kehrt er in seinen Ordner zurück.
- „Andere schließen“ lässt gesperrte Tabs offen. Steht die Einstellung „Schließen eines gesperrten Tabs“ auf „Vorher fragen“ (Seite „Tabs“ in den [Einstellungen](settings.md#tabs)), fragen ×, Mittelklick, Strg+W und „Schließen“, bevor sie einen gesperrten Tab schließen.

**Tab-Gruppen** (Tab-Kontextmenü „Tab-Gruppen“) speichern die Tabs eines oder beider Lister unter einem Namen. Laden ersetzt die aktuellen Tabs; vorher bietet DuxNav an, sie als Gruppe zu speichern. Im selben Menü lassen sich Gruppen umbenennen und löschen. Sie stehen in `tabgroups.json`; solange diese Datei [nicht lesbar](configuration.md#dateien-die-sich-nicht-lesen-lassen) ist, lassen sich Gruppen nur laden.

### Sitzung

Beim Beenden speichert DuxNav Tabs, Layout, Fensterposition und Baumbreite und stellt sie beim nächsten Start wieder her (siehe [Erste Schritte](getting-started.md)).

## Die Dateiliste

### Ansichten

Sieben Ansichten, je Tab:

| Ansicht | Taste | Zeigt |
|---|---|---|
| Details | Strg+Umschalt+6 | Eine Zeile je Eintrag mit Spalten |
| Power | Strg+Umschalt+4 | Wie Details, mit 48-dp-Icons bzw. [Miniaturansichten](#miniaturansichten) in höheren Zeilen |
| Liste | Strg+Umschalt+5 | Namen spaltenweise von oben nach unten, seitlich gescrollt |
| Mittelgroße Icons | Strg+Umschalt+3 | Kacheln mit 48-dp-Icon und zweizeiligem Namen |
| Große Icons | Strg+Umschalt+2 | Kacheln mit 96-dp-Icon |
| Sehr große Icons | Strg+Umschalt+1 | Kacheln mit 192-dp-Icon |
| Riesige Icons | – | Kacheln mit 256-dp-Icon |

Strg+Mausrad wechselt durch die Ansichten, von Details bis „Riesige Icons“. Auch „Ansicht“ im Tab-Kontextmenü, im Kontextmenü der freien Fläche oder in der Standard-Toolbar „View“ schaltet um, und „Sortieren nach“ dort sortiert auch ohne Spaltenköpfe.

Was in dieser Dokumentation über Details steht, gilt auch für Power: Spalten, Sortieren über die Spaltenköpfe und die Einstellungen „Auswahl in der Ansicht ‚Details‘“ und „Rechtsklick in der Ansicht ‚Details‘“.

Die Kacheln füllen die Breite der Liste: So viele, wie passen, kommen in eine Zeile, der übrige Platz wird gleichmäßig verteilt. Ein Name, der nicht in zwei Zeilen passt, zeigt in der zweiten Zeile „…“ und sein Ende, z. B. Nummer und Endung.

Einträge erscheinen, während ein Ordner noch gelesen wird, und Listen mit Hunderttausenden Einträgen scrollen flüssig. Icons lädt DuxNav im Hintergrund, die sichtbaren Zeilen zuerst. Ändern sich Dateien, aktualisiert sich die Liste von selbst, auch auf Netzlaufwerken.

### Gekürzte Namen

Ruht die Maus auf einem gekürzten Text, erscheint er nach einer halben Sekunde vollständig darüber: in jeder Ansicht des Listers, in Details in jeder Spalte, und im [Ordnerbaum](#ordnerbaum). Auf einem [Tab](#tabs) steht der volle Name über dem Tab, damit sein × frei bleibt. Klicks, Ziehen und Mausrad wirken auf den Eintrag darunter; nach einem Klick bleibt der Text weg, bis die Maus auf einen anderen wechselt. Solange ein sichtbarer Lister die Vorschläge seiner Pfadleiste oder eine [Frage im Tab](#fragen-im-tab) zeigt, erscheint kein solcher Text.

### Leerzeichen in Namen

Leerzeichen am Rand eines Namens übersieht man leicht, und viele Programme können Namen nicht öffnen, die auf eines enden. DuxNav markiert jedes davon mit einer kleinen Klammer (wie `␣`) in der Akzentfarbe:
- **Am Anfang oder Ende eines Namens:** in den Listern, im Ordnerbaum, in der Vorschau des [Panels „Umbenennen“](rename.md#panel-umbenennen) und beim Eintippen eines Namens: mit F2, in diesem Panel und im Dialog „Neue Ordner“. Auch andere Leerzeichen zählen, etwa das geschützte. Endet ein Name auf einen Punkt, sind auch die Leerzeichen davor markiert (`name .`, `name .txt.`).
- **In Pfaden und Filtern:** in den Spalten „Ordner“ (Suchergebnisse) und „Ursprünglicher Ort“ (Papierkorb) am Rand jedes Ordnernamens sowie am Anfang und Ende des Texts im [Schnellfilter](#schnellfilter) und in der Leiste zum Auswählen nach Muster („Auswählen:“, „Abwählen:“), wo ein Leerzeichen mitzählt.
- **Vor der Endung** einer Datei (`name .txt`): in den Listern, beim Umbenennen dort mit F2 und in der Vorschau des Panels „Umbenennen“. Nur der letzte Punkt zählt, `a .tar.gz` hat also keine Klammer.

Zwei [Einstellungen](settings.md#lister) schalten die Klammern ab: eine die vor der Endung, die andere alle übrigen. Im Namen selbst stehen sie nie. Tabs, Pfadleiste und Job-Fenster zeigen keine.

### Miniaturansichten

In den Kachelansichten und in Power zeigen Bilder (JPEG, PNG, GIF, BMP, TIFF, WebP) eine Miniaturansicht statt des Icons ihres Typs, in Ordnern und in Suchergebnissen.
- Die sichtbaren Einträge kommen zuerst; bis seine Miniaturansicht fertig ist, zeigt ein Eintrag das Icon. Fotos vom Handy werden richtig herum gedreht.
- Jede Kachelzeile ist nur so hoch wie ihr höchstes Bild: Zeilen mit Querformaten sind flacher. Die Bilder einer Zeile stehen unten auf einer Linie, die Namen direkt darunter. Ein Klick trifft nur das Bild und seinen Namen. In Power sind alle Zeilen gleich hoch.
- Nicht für Ordner, nicht im Papierkorb und in „Dieser PC“ und nicht für Dateien, die nur online liegen (OneDrive): Sie zu lesen, würde sie herunterladen. Eine Datei, die sich nicht lesen lässt, behält ihr Icon.
- Miniaturansichten werden auf der Platte zwischengespeichert und sind beim nächsten Mal sofort da; eine geänderte Datei bekommt eine neue. Abschalten, Cache-Ordner und seine Größe in den [Einstellungen](settings.md#miniaturansichten).

### Spalten und Sortierung

- Ein Klick auf einen Spaltenkopf sortiert, ein weiterer kehrt die Richtung um. **Umschalt+Klick** hängt eine zweite und dritte Sortierstufe an; per Befehl z. B. `Set SORT=type THEN=size`.
- Ordner stehen immer vorn, in einer [gruppierten](#gruppieren) Liste innerhalb ihrer Gruppe. Namen werden nach den Regeln einer Sprache sortiert (Standard: die Systemsprache; wählbar im Panel „Einstellungen“), Zahlen nach ihrem Wert: `file2` vor `file10`.
- Ein Rechtsklick auf einen Spaltenkopf wählt die Spalten: Name, Größe, Typ, Geändert, Erstellt, Erweiterung, Attribute, Hardlinks (Spalte „Links“, siehe [Links](links.md#hardlinks-erkennen)). „Spalten zurücksetzen“ stellt den Standard her. Papierkorb, Suchergebnisse und „Dieser PC“ haben eigene Spalten, geteilt von allen Tabs dort.
- Einen Spaltenkopf ziehen verschiebt die Spalte (Name bleibt vorn), den Rand eines Kopfes ziehen ändert die Breite. Ein Doppelklick auf den Rand passt diese Spalte an den Inhalt an, Strg+Doppelklick alle Spalten (auch „Alle Spaltenbreiten anpassen“ im Kopfmenü).
- **Füllspalte:** Eine Spalte füllt die Breite der Liste, standardmäßig Name. Sie wächst und schrumpft mit dem Fenster, aber nie unter ihre eigene Breite; danach scrollt die Liste waagrecht. „Breite ausfüllen“ im Kopfmenü wählt die Spalte; erneut gewählt füllt keine.
- Datumsangaben lassen sich als „Heute“, „Gestern“ und „Vorgestern“ zeigen (Panel „Einstellungen“).

### Gruppieren

„Gruppieren nach“ im Tab-Kontextmenü oder im Menü der freien Fläche oder „Nach dieser Spalte gruppieren“ am Spaltenkopf zeigt die Einträge in Gruppen, etwa nach Typ, Größe oder Datum („Heute“, „Gestern“, „Letzte Woche“ …). Ein Klick auf die Kopfzeile einer Gruppe klappt sie zu bzw. auf. Gruppen erscheinen in allen Ansichten außer „Liste“. Mehr unter [Gruppieren](grouping.md).

### Auswählen

- Wie im Explorer: Klick, Strg+Klick, Umschalt+Klick sowie die Cursortasten mit Umschalt.
- **Gummiband:** außerhalb der Spalte Name ziehen (in den anderen Ansichten neben Icon und Name). Umschalt fügt hinzu, Strg kehrt um; am Rand scrollt die Liste.
- **Strg+A** wählt alles, **Strg+I** kehrt die Auswahl um, **Strg+Leertaste** schaltet die Cursorzeile um.
- **Strg+Plus** und **Strg+Minus** wählen per Muster aus bzw. ab: eine Wildcard wie `*.txt` oder `re:` mit einem regulären Ausdruck. Bei einem ungültigen Muster steht der Grund unter dem Feld, das offen bleibt.
- **Strg+Umschalt+S** wählt dieselben Namen wie im anderen Lister.

In der Ansicht Details gehört standardmäßig die ganze Zeile zum Eintrag. Mit „Auswahl in der Ansicht ‚Details‘“ auf „Nur Icon und Name“ ist die Fläche daneben frei: Ein Klick dort hebt die Auswahl auf, Ziehen zieht ein Gummiband, ein Rechtsklick öffnet das Menü des Ordners.

### Schnellfilter

Einfach lostippen: Unter der Liste öffnet sich ein Feld „Filter:“, und die Liste zeigt nur passende Namen. ↑, ↓ und Eingabe wirken weiter auf die Liste, Tab geht zurück in die Liste, Esc leert den Filter. Wer lieber wie im Explorer zum nächsten passenden Namen springt, stellt im Panel „Einstellungen“ „Tippen in einer Liste“ auf „Zum nächsten Namen springen, der mit dem getippten Text beginnt“.

Filter nach Größe, Datum oder Attributen bietet das [Panel „Filter“](filter.md) (Strg+Umschalt+F).

### Versteckte Dateien, Ordnergrößen

- **Strg+H** blendet versteckte Dateien ein oder aus, **Strg+Umschalt+H** System-Dateien.
- **Strg+Alt+S** (oder „Größe berechnen“ im Kontextmenü) berechnet die Größe der ausgewählten Ordner im Hintergrund; die Zahl wächst, während gezählt wird. Die Größen zählen beim Sortieren nach Größe und in den Summen und gelten, bis sich im Ordner etwas ändert oder F5.
- Mit dem Schalter „Ordnergrößen“ im Tab-Kontextmenü rechnet ein Tab die Größen aller Ordner selbst, die sichtbaren zuerst. Das geht nur auf lokalen Laufwerken; neue Tabs erben den Schalter. Wird ein Laufwerksbuchstabe neu vergeben oder erst später verbunden, folgt der Schalter ohne Neustart.

### Netzlaufwerke, die nicht antworten

Bis Windows ein Laufwerk aufgibt, das nicht antwortet, kann es lange dauern. Viewer, Ordnergrößen und Miniaturansichten arbeiten in dieser Zeit auf anderen Laufwerken weiter; nur Anfragen an dasselbe Laufwerk bzw. dieselbe Freigabe warten. Im Ordnerbaum startet mehrmaliges F5 auf so einem Ordner keine weiteren Versuche; antwortet er wieder, liest DuxNav ihn neu.

Ein lokaler Pfad, der über eine Junction oder einen symbolischen Link auf ein Netzlaufwerk führt, zählt hier als lokal und kann das lokale Laufwerk aufhalten.

### Besondere Orte

- **Dieser PC** listet alle Laufwerke mit Bezeichnung und Typ sowie den Spalten Gesamtgröße, Freier Speicher, Belegt (mit Prozent) und Dateisystem. Laufwerke, die nicht bereit sind, haben leere Zellen. Freier und belegter Platz folgen anderen Programmen wie in der [Statusleiste](#statusleiste); ist die Liste danach sortiert, ordnet sie sich um, und der Cursor bleibt auf seinem Laufwerk.
- **`\\server`** listet die Freigaben eines Servers; `\\wsl.localhost` und `\\wsl$` listen die WSL-Distributionen.
- **Papierkorb** zeigt die gelöschten Einträge mit ihrem Ursprungsort und dem Zeitpunkt des Löschens. Er öffnet sich über den Ordnerbaum, mit `Go RECYCLEBIN` oder über „Papierkorb“ in der Pfadleiste. Siehe [Dateioperationen](file-operations.md#papierkorb).

Verknüpfungen (`.lnk`) auf Ordner öffnen den Ordner; Dateien öffnen sich mit ihrem Standardprogramm.

### Ordner ohne Zugriff

Reichen die Rechte für einen Ordner nicht, zeigt die Liste ein Schloss, „Zugriff verweigert“ und den Pfad. Der Tab bleibt auf diesem Pfad, auch nach einem Neustart; Zurück führt zum vorigen Ordner. Die Buttons:

- **Als Admin öffnen** (`Go ADMIN`) zeigt den Ordner nach der UAC-Abfrage von Windows mit Administratorrechten. Seine Zugriffsrechte bleiben, wie sie sind.
  - Das gilt auch für die Unterordner, für F5, Zurück und Vor, bis der Tab den Ordner verlässt oder geschlossen wird. Die Statusleiste zeigt „als Admin“. Änderungen durch andere Programme erscheinen von selbst, solange der [Hilfsprozess](admin.md#grenzen) läuft.
  - War der Pfad der einer Datei, öffnet sich ihr Ordner mit dem Cursor auf ihr.
  - DuxNav tut das nie von sich aus, weder beim Start noch mit F5. Ein neuer Tab zeigt wieder den Hinweis.
  - Der [Viewer](viewer.md) funktioniert dort. Ordnerbaum, Ordnergrößen, Suche und Miniaturansichten nutzen weiter die normalen Rechte.
  - Kopieren, Verschieben und Löschen fragen dort mit [Als Admin wiederholen](file-operations.md#als-admin-wiederholen).
  - Sperrt eine Richtlinie der Organisation Administratorrechte für DuxNav, sagt der Hinweis das nach dem Versuch.
- **Zugriff gewähren…** (`Go GRANT`) gibt dem eigenen Konto nach einer Rückfrage dauerhaft das Recht, den Ordner und alles zu lesen, was seine Rechte erbt, und dort Programme auszuführen. Alle Programme, die man startet, bekommen dieses Recht auch; für Ordner von Windows ist „Als Admin öffnen“ deshalb die bessere Wahl.
  - An der Wurzel eines Laufwerks oder einer Netzfreigabe gilt das Recht für das ganze Laufwerk oder die ganze Freigabe; davor warnt die Rückfrage.
  - Führt der Pfad über eine Junction oder einen Link, nennt die Rückfrage auch den Ort, an dem der Ordner wirklich liegt. Geändert wird nur dieser Ordner; liegt inzwischen ein anderer an seiner Stelle, meldet der Job einen Fehler.
  - UAC fragt nur, wenn das Konto die Rechte nicht selbst ändern darf. Bleibt der Zugriff danach verweigert, durch einen anderen Eintrag, einen Ordner darüber oder die Netzfreigabe, nimmt DuxNav das neue Recht zurück und meldet das.
  - [Rückgängig](file-operations.md#rückgängig) nimmt das Recht zurück, solange DuxNav läuft und der Job zu den letzten 20 gehört, später geht es über die Seite „Sicherheit“ der Windows-Eigenschaften.
  - Bei manchen Ordnern, etwa `WindowsApps`, dürfen auch Administratoren die Rechte nicht ändern. DuxNav übernimmt den Besitz eines Ordners nicht.
- **Wiederholen**, **Übergeordneter Ordner** und **Tab schließen**.

Wie die Administratorrechte begrenzt sind, steht unter [Administratorrechte](admin.md).

### Dateien dort öffnen

In einem als Administrator geöffneten Ordner können die normalen Programme die Dateien nicht lesen. Doppelklick, Eingabe und `Open` fragen deshalb vorher:

- **Als Administrator öffnen** startet das Programm der Datei mit Administratorrechten, mit dem Original. UAC fragt jedes Mal. Die Rückfrage nennt das Programm mit vollem Pfad und die Parameter, die sein Dateityp ergänzt. Führt das Programm die Datei aus, etwa ein Skript, sagt sie das und warnt vor Dateien aus dem Internet. Geht dieser Weg nicht, etwa bei Store-Apps, nennt sie den Grund.
- **Kopie öffnen** öffnet eine schreibgeschützte Kopie im Temp-Ordner mit normalen Rechten. Das gibt es nur mit der Einstellung „Kopien von als Admin geöffneten Dateien anbieten“ (Seite „Lister“ in den [Einstellungen](settings.md#lister)), weil alle Programme des eigenen Kontos die Kopie lesen können, bis DuxNav endet, oder bis zu seinem nächsten Start, wenn ein Programm die Kopie dann noch offen hält. Mehr unter [Administratorrechte](admin.md#eine-kopie-mit-kopie-öffnen).
- **Programme** (`.exe`, `.com`, `.bat`, `.cmd`) starten nur als Administrator. Liegt das Programm woanders, als der Tab zeigt, nennt die Rückfrage den echten Ort. Liegt nach der Rückfrage eine andere Datei an seiner Stelle, startet nichts. Batch-Dateien mit einem `%` im Pfad und Programme auf Laufwerken wie FAT, wo Windows eine Datei nicht sicher bestimmen kann, lassen sich so nicht starten; eine Meldung nennt den Grund. Dasselbe gilt für Programme, deren Name auf Punkt oder Leerzeichen endet, etwa `p.exe.`.
- **Verknüpfungen** werden ohne Rückfrage verfolgt: Ordner öffnen sich im Tab, alles andere startet mit normalen Rechten. Verlangt eine Verknüpfung selbst Administratorrechte, zeigt eine Rückfrage vorher Ziel und Parameter. Aus dem Internet geladene führen nur zu Ordnern.

Läuft ein Programm schon mit normalen Rechten und erlaubt nur eine Instanz, kann es die Datei übernehmen und dann nicht öffnen. In dem Fall das Programm vorher schließen.

## Statusleiste

Unter jeder Liste: die Zahl der Ordner und Dateien, die Gesamtgröße und der freie Platz des Laufwerks. Der freie Platz wird alle 10 Sekunden neu gelesen, auf Netzlaufwerken alle 30 Sekunden; zwei [Einstellungen](settings.md#lister) ändern das. Laufende Jobs zeigen dort Fortschritt und Durchsatz; ein Klick oder Strg+J öffnet das Job-Fenster. Ein aktiver erweiterter Filter erscheint als „Filter: … ▾“, mit einem Menü zum Bearbeiten, Speichern oder Aufheben.

Fehler erscheinen nie in der Statusleiste, sondern als Dialog.

## Ordnerbaum

Der Baum links hat die Gruppen „Favoriten“, „Benutzerordner“, „Dieser PC“ und „Netzwerk“. Er folgt dem aktiven Lister.
- Ein Klick öffnet einen Ordner im aktiven Lister, ein Doppelklick oder ein Klick auf ▸ klappt ihn auf, ein Mittelklick öffnet ihn in einem Hintergrund-Tab.
- Die Kopfzeile über dem Baum klappt alles ein, schaltet das Folgen ein und aus und blendet den Baum aus. **F8** blendet den Baum ein oder aus, **Strg+Umschalt+E** gibt ihm den Fokus.
- Im Panel „Einstellungen“ wählt man, welche Gruppen in welcher Reihenfolge erscheinen, ob versteckte und System-Ordner zu sehen sind und wo der Papierkorb steht.
- F2 benennt einen Ordner oder Favoriten um, Entf und Umschalt+Entf löschen einen Ordner bzw. entfernen einen Favoriten. Favoriten [folgen](favorites.md#umbenannte-und-verschobene-ordner) Ordnern, die DuxNav umbenennt oder verschiebt.

## Pfadleiste

- Jedes Segment des Pfads ist klickbar. ❯ hinter einem Segment öffnet ein Menü seiner Unterordner.
- **Strg+L**, **F4** oder ein Klick auf die freie Fläche der Pfadleiste bearbeitet den Pfad. Beim Tippen erscheinen Vorschläge; ↓ ↑ wählen, Tab oder → übernehmen, Eingabe geht hin, Esc schließt. `%VAR%` und `~` werden aufgelöst, außer in dem Teil, der schon den aktuellen Ordner nennt. Ein Dateipfad öffnet den Ordner der Datei mit dem Cursor auf ihr; ausgeführt wird nichts.
- Ein relativer Pfad wie `sub` oder `..\anderer` gilt ab dem Ordner des Listers, `\x` ab der Wurzel seines Laufwerks (siehe [Relative Pfade](commands.md#relative-pfade)).
- ← → ↑ ⟳ gehen zurück, vor, eine Ebene hoch und laden neu. Ein Rechtsklick auf ← oder → zeigt den Verlauf. Die Maustasten 4 und 5 gehen ebenfalls zurück und vor.
- Zurück und Vor setzen den Cursor wieder auf den Eintrag, auf dem er stand, und die Liste dahin, wo sie stand, auch in den Icon-Ansichten. Hoch tut das ebenso, wenn man aus dem übergeordneten Ordner durch diesen Ordner heruntergekommen ist; sonst kommt der Cursor auf den Ordner, aus dem man kommt.
- ★ öffnet das Favoritenmenü; ein Rechtsklick auf ★ oder **Strg+D** nimmt den aktuellen Ordner in die Favoriten auf bzw. entfernt ihn (siehe [Favoriten](favorites.md)).

## Menüs

DuxNav zeichnet seine Menüs selbst. Das Kontextmenü von Dateien und Ordnern verbindet die Einträge von DuxNav mit dem echten Windows-Kontextmenü (Senden an, Öffnen mit, Neu und Erweiterungen anderer Programme). Umschalt+Rechtsklick zeigt die erweiterten Einträge von Windows. Menüs haben keine Buchstabentasten; man bedient sie mit den Cursortasten und Eingabe.

Hängt eine Shell-Erweiterung eines anderen Programms, fehlen meist nur ihre eigenen Einträge („… antwortet nicht…“). Hält sie den ganzen Windows-Teil auf, zeigt das Menü neben den Einträgen von DuxNav „Shell-Erweiterungen antworten nicht…“; schließt man es und hängt die Abfrage seit 10 Sekunden, fragt das nächste Menü Windows neu. Das gilt auch, wenn eine Erweiterung in einem Untermenü oder beim Schließen eines Menüs hängt. Hängen vier solche Abfragen noch, zeigen Menüs diese Zeile sofort.

## Fragen im Tab

Bestätigungen und Meldungen, die von einem Tab ausgehen (Löschen, Papierkorb leeren, gescheiterte Navigation, ein Konflikt in einem Job ohne Job-Fenster), erscheinen nur über diesem Tab. Der andere Lister und die anderen Tabs bleiben bedienbar.
- Ein Tab mit offener Frage zeigt ein gelbes „?“ und eine gelbe Linie. Liegt er außerhalb des sichtbaren Bereichs, wird der Pfeil auf seiner Seite der Tab-Leiste gelb.
- **Strg+Umschalt+Q** springt zum nächsten Tab mit Frage.
- Eingabe, ←/→ und Esc wirken wie in jedem Dialog; die Tab-Tasten (Tab, Strg+Tab, Strg+W) gehen weiterhin, so verlässt man den Tab auch ohne Maus.
- Schließt man den Tab, enden seine Fragen mit „Abbrechen“. Die Frage eines laufenden Jobs erscheint dann als Fenster-Dialog, und der Job läuft weiter.

Fragen aus dem Ordnerbaum und solche, deren Tab es nicht mehr gibt, erscheinen als Fenster-Dialog.

## Zeilen in Arbeit

Solange ein Kopieren oder Verschieben an Einträgen arbeitet, sind ihre Zeilen blass und gesperrt: Sie lassen sich nicht auswählen, und Befehle, Ziehen und Umbenennen lassen sie aus. Gesperrte Ordner lassen sich trotzdem öffnen.

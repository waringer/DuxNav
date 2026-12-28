[English](../en/file-operations.md) | Deutsch

# Dateioperationen

## Jobs

Kopieren, Verschieben, Löschen und Papierkorb laufen als **Jobs** im Hintergrund. Mehrere Jobs können gleichzeitig laufen, und man arbeitet währenddessen weiter. Die Statusleiste zeigt Fortschritt und Durchsatz.

DuxNav kopiert mit einer eigenen Engine: Lange Pfade gehen, Links werden als Links kopiert, Hardlinks lassen sich erhalten (siehe [Links](links.md#hardlinks-beim-kopieren-erhalten)), und je nach Laufwerk (SSD, Festplatte, Netzwerk) werden mehrere Dateien parallel kopiert.

Jobs, die auf dasselbe Laufwerk schreiben, warten in einer **Warteschlange** aufeinander und laufen der Reihe nach; Jobs auf verschiedene Laufwerke laufen parallel.

Beim Schließen von DuxNav mit laufenden Jobs kommt eine Nachfrage.

## Job-Fenster

Ein Job, der länger als etwa eine Sekunde dauert, bekommt ein eigenes Fenster, wie bei Directory Opus. **Strg+J** oder ein Klick auf die Job-Anzeige in der Statusleiste öffnet es ebenfalls. Die Einstellung „Open job window“ (Seite „Jobs“ in den [Einstellungen](settings.md#jobs)) ändert, wann sich das Fenster von selbst öffnet: nie, sofort oder nach 1 (Standard), 3 oder 10 Sekunden. Ein Job, der mit Fehlern endet, öffnet sein Fenster immer.

- **Progress:** aktuelle Datei (bei mehreren gleichzeitig die zuerst begonnene) und Gesamtfortschritt mit Balken, verstrichene und verbleibende Zeit, ein Durchsatz-Graph. Das Zählen der Dateien und Bytes läuft der Arbeit voraus; Summen und Restzeit stehen so früh fest, auch bei großen Bäumen.
- **Skip** überspringt die aktuelle Datei, **Pause** hält an und setzt fort, **Cancel** bricht den Job ab.
- **Queue** listet die Jobs, die auf dasselbe Ziel-Laufwerk warten, in der Reihenfolge, in der sie laufen. Umsortieren per Ziehen am Griff oder mit Strg+↑ / Strg+↓, mit ▶ (Strg+Enter) sofort parallel starten, mit × (Entf) abbrechen. Ein angehaltener Job in der Warteschlange zeigt „Paused“: Er behält seinen Platz und hält an, sobald er an der Reihe ist; die Jobs dahinter warten, bis er fortgesetzt oder abgebrochen wird.
- **Errors** listet nach dem Ende, was fehlgeschlagen ist. **Retry failed** wiederholt nur die fehlgeschlagenen Einträge im selben Fenster, **Close** räumt den Job weg. Zeigt der Tab noch den Zielordner, sind die nachgeholten Einträge danach ausgewählt. Nach Strg+X wird die Zwischenablage geleert, sobald alles Ausgeschnittene verschoben ist, auch wenn ein Teil erst mit „Retry failed“ gelang.

Das Fenster liegt immer über DuxNav. Schließen blendet es nur aus; der Job läuft weiter. Seine Position wird gespeichert. Endet ein Job, übernimmt das Fenster den nächsten wartenden.

Jobs lassen sich auch ohne das Fenster steuern, mit dem Befehl [`Jobs`](commands.md#jobs), etwa `Jobs PAUSE` für alle Jobs. Die Tasten im Job-Fenster stehen unter [Tastatur und Maus](keyboard.md#job-fenster).

## Konflikte

Gibt es eine Datei am Ziel schon, fragt DuxNav: **Overwrite**, **Only if newer**, **Only if larger**, **Skip** oder **Keep both**. „Do this for all further conflicts of this job“ (Alt+A) gilt für den Rest des Jobs.

**Overwrite** ersetzt die alte Datei erst, wenn die neue vollständig ist: DuxNav kopiert in eine temporäre Datei `<Name>.~duxnav<n>` daneben und tauscht beide in einem Schritt. Scheitert die Kopie oder wird sie abgebrochen, bleibt die alte Datei, wie sie war. Sind Quelle und Ziel in Wahrheit dieselbe Datei (über einen Hardlink, eine Junction oder eine Freigabe) oder ist die Quelle ein Link, der zum Ziel führt, meldet der Job „source and target are the same file“ und ändert nichts. Dasselbe gilt für einen Ordner, der über einen anderen Pfad schon am Ziel liegt („source and target are the same folder“).

Kann DuxNav nicht feststellen, ob es dieselbe Datei ist, etwa weil es das Ziel eines Links nicht lesen darf oder dessen Server nicht erreicht, fragt es: **Replace anyway**, **Retry**, **Retry as admin** (wenn Rechte fehlen), **Skip** (vorausgewählt), **Skip all** oder **Cancel job**. Ist es doch dieselbe Datei, geht sie mit „Replace anyway“ verloren. Bei gewöhnlichen Dateien kommt die Frage nur, wenn auch Größe und Zeiten gleich sind.

Liegt im Zielordner eine Datei dieses Namens, die DuxNav nicht sehen darf, meldet der Job „Access denied“; nach [Retry as admin](#retry-as-admin) folgt die übliche Konfliktfrage. Kann DuxNav aus einem anderen Grund nicht nach dem Ziel sehen, etwa weil der Server nicht erreichbar ist, fragt es wie bei jedem anderen Fehler.

Hat die alte Datei eigene Zugriffsrechte (Vererbung aus oder zusätzliche Einträge), behält die neue sie. Lassen sich diese Rechte nicht lesen oder erlauben sie kein Schreiben, fragt DuxNav wie bei jedem anderen Fehler. Der Besitzer wird nicht übernommen. Eine schreibgeschützte Datei, die sich nicht ersetzen lässt, bleibt schreibgeschützt.

Kopieren in denselben Ordner legt „Name - Copy“ an.

## Auf ein anderes Laufwerk verschieben

Verschieben auf ein anderes Laufwerk kopiert zuerst und entfernt dann die Quelle. DuxNav entfernt eine Quelldatei erst, wenn ihre Kopie auf der Platte steht, nicht nur im Cache; viele kleine Dateien dauern deshalb etwas länger. Hat sich die Quelle seit Beginn der Kopie geändert, bleibt sie, und der Job meldet „source changed since the copy started; it was kept“. Sie bleibt auch, wenn DuxNav nicht feststellen kann, ob sie sich geändert hat.

Lässt sich eine Quelldatei nicht entfernen, etwa weil ein anderes Programm sie festhält, prüft DuxNav sie vor jedem weiteren Versuch erneut, bei „Retry“ ebenso wie bei „Retry failed“. Eine inzwischen geänderte Datei bleibt also. „Retry failed“ wiederholt dann das ganze Verschieben, mit der [Konfliktfrage](#konflikte) zur schon vorhandenen Kopie.

Ein Ordner lässt sich nicht in sich selbst kopieren oder verschieben, auch nicht auf dem Umweg über eine Junction. Kann DuxNav das nicht prüfen, fragt es wie bei jedem anderen Fehler, statt zu kopieren.

## Fehler

Scheitert ein Eintrag, fragt DuxNav sofort: **Retry**, **Skip**, **Skip all** oder **Cancel job**. Der Rest des Jobs läuft währenddessen weiter, auch Dateien, die vorhandene ersetzen, wenn die [Konfliktfrage](#konflikte) schon für alle beantwortet ist. Auf einer Festplatte (HDD), wo Dateien nacheinander kopiert werden, wartet der Job auf die Antwort.

Dateien, die scheitern, während eine Frage offen ist, warten auf ihre. **Retry** gilt für alle, auch für die mit einem anderen Grund: Sie versuchen es zuerst noch einmal, und DuxNav fragt nur nach dem, was dann noch scheitert. Blockiert etwa ein laufendes Programm mehrere Dateien, genügt es, es zu beenden und einmal „Retry“ zu wählen.

Scheitert eine Kopie, entfernt DuxNav die unvollständige Datei sofort. **Retry** sieht wieder nach dem Ziel: Liegt dort inzwischen eine Datei, etwa von einem anderen Programm, folgt die [Konfliktfrage](#konflikte). Ließ sich die unvollständige Datei nicht entfernen, etwa weil das Netz weg war, kommt die Frage auch für sie.

Konflikt- und Fehlerfragen erscheinen im Job-Fenster, solange der Job eines hat. Sonst erscheinen sie über dem Tab, aus dem der Job gestartet wurde, auch nach „Retry failed“ (siehe [Fragen im Tab](interface.md#fragen-im-tab)).

## Retry as admin

Scheitert eine Operation mit „Access denied“, bietet die Fehlerfrage **Retry as admin** an. Das geht bei jeder Dateioperation, auch beim Rückgängigmachen, und auch, wenn Rechte an der Quelle fehlen, etwa beim Kopieren aus einem [als Administrator geöffneten Ordner](interface.md#ordner-ohne-zugriff). Nach der Bestätigung der UAC-Abfrage von Windows läuft der Rest des Jobs über einen erhöhten Hilfsprozess, und das Job-Fenster zeigt „(admin)“.

Der Hilfsprozess bleibt 30 Sekunden nach dem letzten erhöhten Job bestehen und solange ein Tab einen als Administrator geöffneten Ordner zeigt; ein weiteres „Retry as admin“ in dieser Zeit fragt nicht noch einmal per UAC. Die Einstellung „Keep elevated helper after a job“ (Seite „Jobs“ in den [Einstellungen](settings.md#jobs)) ändert diese Zeit. Der Hilfsprozess arbeitet für einen Job nur in den Ordnern, die zu diesem Job gehören; beim Kopieren, Verschieben und Löschen von den Quellen nur an den Einträgen selbst. Er folgt darin keiner Junction und keinem Link, etwa beim Anlegen eines Ordners hinter einer Junction: Der Job meldet dann einen Fehler. Der Link selbst lässt sich weiter umbenennen, verschieben und löschen.

- **Verschobene Ordner:** Der Hilfsprozess arbeitet nur dort, wohin die Pfade des Jobs beim Start geführt haben. Wird ein Ordner des Jobs verschoben oder durch einen Link ersetzt, solange eine Frage offen ist, meldet der Job einen Fehler, auch nach „Retry“. Dann den Job neu starten. Eine Ausnahme ist ein Laufwerksbuchstabe, der inzwischen mit einer anderen Netzfreigabe verbunden wurde (siehe [Grenzen](admin.md#grenzen)).
- **Netz:** Kopien innerhalb einer Freigabe laufen über den eigenen Rechner statt nur auf dem Server und können länger dauern.
- **Kopierte Links:** Eine so kopierte Junction oder ein symbolischer Link gilt für Windows nicht als von einem Administrator angelegt. Besonders geschützte Programme folgen ihm nicht.
- **Verschobene Dateien** behalten auf demselben Laufwerk ihre Zugriffsrechte und können am neuen Ort weiter gesperrt sein. Kopien bekommen die des Zielordners.

Mehr dazu unter [Administratorrechte](admin.md).

## Rückgängig

**Strg+Z** macht die letzten 20 Jobs rückgängig:

| Job | Rückgängig |
|---|---|
| Umbenennen | Benennt zurück |
| Neuer Ordner, neue Datei, neue Verknüpfung | Entfernt sie |
| Verschieben | Verschiebt zurück an den alten Ort |
| Kopieren | Legt die neuen Kopien in den Papierkorb; wo es keinen gibt, fragt es wie [Entf](#löschen) |
| Löschen in den Papierkorb | Stellt am alten Ort wieder her, mit den Rechten des Ordners, wie „Wiederherstellen“ im Explorer |
| Wiederherstellen aus dem Papierkorb | Legt zurück in den Papierkorb |
| [Grant access](interface.md#ordner-ohne-zugriff) | Nimmt das Recht zurück; fragt vorher, wenn sich die Rechte des eigenen Kontos an dem Ordner seitdem geändert haben |

Hat sich ein Eintrag seit dem Job geändert, etwa eine Kopie, die man inzwischen bearbeitet hat, fragt das Rückgängigmachen vorher („changed since the job“): **Skip** (vorausgewählt) lässt ihn, wie er ist, **Undo anyway** nimmt ihn trotzdem zurück. Scheitert ein Schritt dabei, wiederholt ihn **Retry failed** im Job-Fenster.

Endgültig Gelöschtes und überschriebene Dateien kommen nicht zurück.

## Umbenennen und neue Ordner

- **F2** benennt in der Liste um. Ein weiteres F2 markiert Name, Endung oder alles. Tab und ↓ / ↑ übernehmen und springen zum nächsten bzw. vorigen Eintrag (bei Mehrfachauswahl nur unter den ausgewählten). Enter oder ein Klick außerhalb übernimmt, Esc bricht ab.
- Ein **langsamer Doppelklick** auf den Namen eines ausgewählten Eintrags benennt ebenfalls um, wie im Explorer. Das Zeitfenster lässt sich im Panel „Settings“ einstellen oder abschalten.
- **Strg+N** legt einen neuen Ordner an. `a\b` legt verschachtelte Ordner an. „Multiple folders, one per line“ (Alt+M) legt mehrere auf einmal an; Shift+Enter legt sie dann an. Strg+Enter legt den Ordner an und öffnet ihn.
- Namen gelten wie eingegeben, auch mit Leerzeichen am Anfang und Ende und mit [Punkt oder Leerzeichen am Ende](#namen-mit-punkt-oder-leerzeichen-am-ende). Kleine Klammern [markieren solche Leerzeichen](interface.md#leerzeichen-in-namen) schon beim Tippen. Bei „Multiple folders“ werden leere Zeilen und solche nur aus Leerzeichen übersprungen.
- Ungültige Namen (verbotene Zeichen, Gerätenamen wie `CON`), leere und solche nur aus Leerzeichen werden abgewiesen, bevor etwas passiert; der Grund steht an der Eingabe, die offen bleibt. Ein Ordner, den es schon gibt, gilt als angelegt. Scheitert das Anlegen im Job, kommt der Dialog mit dem Ordner und dem Grund zurück.
- Viele Dateien nach Muster umbenennen: Panel „Rename“ (Shift+F2).

## Löschen

- **Entf** legt die Auswahl in den Papierkorb. Standardmäßig ohne Nachfrage; wer eine möchte, stellt im Panel „Settings“ „Moving to the recycle bin“ auf „Ask first“.
- **Shift+Entf** löscht endgültig, immer mit Nachfrage.
- **Ohne Papierkorb:** Manche Orte haben keinen, etwa WSL (`\\wsl.localhost`). Dort legt Entf zuerst in den Papierkorb, was hineingeht, und fragt dann zum Rest: **Delete permanently**, **Delete all permanently** (wenn weitere Einträge folgen), **Skip** (vorausgewählt), **Skip all** oder **Cancel job**. Wer die Frage nicht möchte, stellt im Panel „Settings“ „Deleting without a recycle bin“ auf „Without asking“; Entf löscht solche Einträge dann sofort, und sie kommen nicht zurück.
- Lässt sich ein Eintrag nicht lesen, etwa weil Rechte fehlen oder ein Server weg ist, und auch nicht in den Papierkorb legen, [fragt](#fehler) DuxNav wie bei jedem anderen Fehler.

## Namen mit Punkt oder Leerzeichen am Ende

WSL, ein NAS oder andere Systeme können Namen wie `foo.` oder `foo ` (mit Leerzeichen am Ende) anlegen, und DuxNav auch: [Neue Namen](#umbenennen-und-neue-ordner) gelten wie eingegeben. Windows selbst hält sie oft für `foo`, und der Explorer und viele Programme können sie nicht öffnen.

In DuxNav meint ein Pfad immer genau den Eintrag, den er nennt, beim Auflisten, Kopieren, Verschieben, Umbenennen und Löschen ebenso wie in der Pfadleiste, bei Favoriten und in Befehlen. Gibt es `C:\foo.` nicht, meldet DuxNav „Not found“ und öffnet nicht ersatzweise `C:\foo`. Ein Pfad mit einem Punkt oder Leerzeichen zu viel am Ende wird deshalb nicht gefunden.

Einiges läuft über die Shell von Windows, die solche Namen nicht ansprechen kann, und ist deshalb eingeschränkt. Das gilt auch für Einträge in einem Ordner mit so einem Namen:

- **Papierkorb:** Sie lassen sich nur endgültig löschen; Entf fragt wie an Orten [ohne Papierkorb](#löschen). Kann ein Ordner wegen eines solchen Namens darin nicht in den Papierkorb, nennt die Frage diesen Eintrag.
- **Öffnen und Starten** wird abgelehnt, und die Meldung nennt den Grund; siehe unten.
- **Kontextmenü:** Die Einträge von Windows fehlen, die eigenen von DuxNav bleiben.
- **Ziehen** mit der Maus geht nicht, auch nicht zwischen den Listern.
- **Verknüpfungen** auf so einen Eintrag werden abgelehnt, weil sie zu `foo` führen würden. [Symbolische Links](links.md#symbolische-links-und-junctions-anlegen) gehen.
- **Zwischenablage:** Kopieren und Einfügen in DuxNav geht; der Explorer kann ein eingefügtes `foo.` für `foo` halten.
- **Icons:** DuxNav zeigt das Icon des Typs, kein eigenes des Eintrags.

### Trotzdem öffnen

Steht die Einstellung „Opening names that end with a dot or a space“ (Seite „Lister“ in den [Einstellungen](settings.md#lister)) auf „Start directly“, startet DuxNav das Programm selbst, ohne die Shell und mit dem genauen Pfad. Das gilt für Doppelklick, `Open`, `Run` und Dateien, die man auf ein Programm zieht, auch wenn so eine Datei nur ein Parameter oder das Ziel einer Verknüpfung ist. Alle anderen Dateien öffnen sich weiter über Windows.

- **Nicht jedes Programm macht mit:** Manche, etwa Visual Studio Code, öffnen auch dann ohne Hinweis `foo`. DuxNav kann das nicht erkennen. Sicher ist nur, die Datei umzubenennen.
- **Auch dann nicht möglich:** der Start als Administrator, Batch-Dateien (`.bat`, `.cmd`), Dateien ohne Endung und Typen, deren Programm nur Windows starten kann, etwa manche Store-Apps. Die Meldung nennt den Grund.
- **Arbeitsordner:** Kein Programm kann einen Ordner wie `foo.` als Arbeitsordner nutzen. `Run` braucht dort mit `DIR=` einen anderen.
- Die Windows-Warnung für Dateien aus dem Internet erscheint bei direkt gestarteten Dateien nicht.

## Papierkorb

Der Papierkorb ist in DuxNav ein Ort wie ein Ordner. Er zeigt Name, Original location, Date deleted, Size und Type, die zuletzt gelöschten Einträge oben. Ändern andere Programme ihn, aktualisiert er sich von selbst.

- **Restore** (Kontextmenü, erster Eintrag) legt die Auswahl an ihren Ursprungsort zurück. Fehlende Ordner werden angelegt; liegt dort ein gleichnamiger Eintrag, kommt die Konfliktfrage. **Restore to other lister** legt sie stattdessen in den Ordner des anderen Listers. Lässt sich ein Eintrag im Papierkorb nicht lesen, [fragt](#fehler) DuxNav wie bei jedem anderen Fehler.
- **Ziehen** mit der linken Maustaste aus dem Papierkorb auf einen Ordner in DuxNav stellt die Einträge dort wieder her. Über einem anderen Programm losgelassen, passiert nichts.
- **Entf** und **Shift+Entf** löschen endgültig, nach einer Frage, die den Originalnamen nennt.
- **Empty recycle bin** steht im Kontextmenü der freien Fläche im Papierkorb und am Baum-Knoten „Recycle Bin“.

## Zwischenablage

Strg+C, Strg+X und Strg+V (auch Strg+Einfg und Shift+Einfg) kopieren, schneiden aus und fügen ein, in beide Richtungen mit dem Explorer. **Strg+Shift+V** fügt stattdessen Verknüpfungen ein. „Paste as link ▸“ im Kontextmenü legt Verknüpfungen, Hardlinks, symbolische Links oder Junctions an (siehe [Links](links.md)).

Text oder ein Bild aus der Zwischenablage wird beim Einfügen zu `Clipboard.txt` bzw. `Clipboard.png`.

Namen mit defekten Unicode-Zeichen (halbes Surrogatpaar), wie manche Programme sie anlegen, bleiben beim Kopieren, Ausschneiden und Einfügen sowie beim Wiederherstellen aus dem Papierkorb erhalten. Zu Namen, die wie eine Variable aussehen, etwa `%TEMP%.txt`, siehe [Platzhalter](commands.md#platzhalter).

## Drag & Drop

### Nach DuxNav

Dateien aus dem Explorer oder anderen Programmen lassen sich auf die Liste, eine Ordnerzeile, ein Segment der Pfadleiste, einen Tab oder einen Knoten des Ordnerbaums ziehen:
- Ohne Taste wie im Explorer: auf demselben Laufwerk verschieben, auf ein anderes kopieren.
- **Shift** verschiebt, **Strg** kopiert, **Strg+Shift** oder **Alt** legt Verknüpfungen an.
- Mit der **rechten Maustaste** erscheint ein Menü: kopieren, verschieben, „Create links here ▸“ (Verknüpfungen, Hardlinks, symbolische Links, Junctions, soweit sie passen; siehe [Links](links.md)), abbrechen.

Ein Drop läuft als normaler Job, mit Konfliktfrage und Rückgängig.

**Aus dem Temp-Ordner verschieben:** Dateien, die aus `%TEMP%` gezogen werden, wie Archivprogramme sie anbieten, hält DuxNav zuerst in einem eigenen Ordner fest, weil ihre Quelle sie sofort löschen kann. Am Ende eines Verschiebens entfernt es nur die Originale, die sich seit dem Drop nicht geändert haben. Was dort inzwischen geändert, ersetzt oder neu angelegt wurde, bleibt, und der Job meldet es („changed since the drop; it was kept“, „added since the drop; it was kept“), auch wenn DuxNav es nicht feststellen kann („cannot tell whether it changed since the drop; it was kept“).

Beim Ziehen scrollen Liste und Baum am Rand mit. Kurzes Verweilen über einem zugeklappten Baumknoten klappt ihn auf, über einem Hintergrund-Tab wird er aktiv.

### Aus DuxNav

Aus der Liste (die Auswahl oder die Zeile unter dem Zeiger), dem Baum oder der Pfadleiste in den Explorer, in andere Programme oder in den anderen Lister ziehen. Ziehen mit der rechten Maustaste geht auch; wie im Explorer öffnet sich das Kontextmenü beim Loslassen.

Aus einem [als Administrator geöffneten Ordner](interface.md#ordner-ohne-zugriff) bekommen andere Programme nur den Pfad und brauchen eigene Rechte. In DuxNav abgelegt, fragt der Job mit [Retry as admin](#retry-as-admin).

### Auf Programme

Dateien auf ein Programm (`.exe`, `.com`, `.bat`, `.cmd`) oder eine Verknüpfung zu einem Programm in der Liste ziehen startet es mit den Dateien als Parameter („Open with …“). Eine Verknüpfung wirkt wie im Explorer: Ihre eigenen Parameter stehen vorn, ihr Arbeitsordner gilt, und „Als Administrator ausführen“ fragt per UAC. Mit Strg oder Shift werden die Dateien stattdessen in den Ordner kopiert bzw. verschoben.

Dateien, die aus einem Archivprogramm wie 7-Zip gezogen werden, lassen sich keinem Programm übergeben; man entpackt sie zuerst. Zu Namen mit Punkt oder Leerzeichen am Ende siehe [Trotzdem öffnen](#trotzdem-öffnen).

### Links aus dem Browser

Einen Link oder die Adresse aus Chrome, Edge oder Firefox auf einen Ordner ziehen legt dort eine Internetverknüpfung `<Seitentitel>.url` an.

## Windows-Kontextmenü

„Einfügen“, „Verknüpfung einfügen“, „Löschen“ und „Umbenennen“ aus dem Windows-Kontextmenü laufen statt über Windows über die eigenen Jobs von DuxNav.

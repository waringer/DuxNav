[English](../en/file-operations.md) | Deutsch

# Dateioperationen

## Jobs

Kopieren, Verschieben, Löschen und Papierkorb laufen als **Jobs** im Hintergrund. Mehrere Jobs können gleichzeitig laufen, und man arbeitet währenddessen weiter. Die Statusleiste zeigt Fortschritt und Durchsatz.

DuxNav kopiert mit einer eigenen Engine: Lange Pfade gehen, Links werden als Links kopiert, Hardlinks lassen sich erhalten (siehe [Links](links.md#hardlinks-beim-kopieren-erhalten)), und je nach Laufwerk (SSD, Festplatte, Netzwerk) werden mehrere Dateien parallel kopiert.

Jobs, die auf dasselbe Laufwerk schreiben, warten in einer **Warteschlange** aufeinander und laufen der Reihe nach; Jobs auf verschiedene Laufwerke laufen parallel.

Beim Schließen von DuxNav mit laufenden Jobs kommt eine Nachfrage.

## Job-Fenster

Ein Job, der länger als etwa eine Sekunde dauert, bekommt ein eigenes Fenster, wie bei Directory Opus. Ein Klick auf die Job-Anzeige in der Statusleiste öffnet es ebenfalls. Die Einstellung „Open job window“ (Seite „Jobs“ in den [Einstellungen](settings.md#jobs)) ändert, wann sich das Fenster von selbst öffnet: nie, sofort oder nach 1 (Standard), 3 oder 10 Sekunden. Ein Job, der mit Fehlern endet, öffnet sein Fenster immer.

- **Progress:** aktuelle Datei und Gesamtfortschritt mit Balken, verstrichene und verbleibende Zeit, ein Durchsatz-Graph. Das Zählen der Dateien und Bytes läuft der Arbeit voraus; Summen und Restzeit stehen so früh fest, auch bei großen Bäumen.
- **Skip** überspringt die aktuelle Datei, **Pause** hält an und setzt fort, **Cancel** bricht den Job ab.
- **Queue** listet die Jobs, die auf dasselbe Ziel-Laufwerk warten, in der Reihenfolge, in der sie laufen. Umsortieren per Ziehen am Griff oder mit Strg+↑ / Strg+↓, mit ▶ (Strg+Enter) sofort parallel starten, mit × (Entf) abbrechen.
- **Errors** listet nach dem Ende, was fehlgeschlagen ist. **Retry failed** wiederholt nur die fehlgeschlagenen Einträge im selben Fenster, **Close** räumt den Job weg.

Das Fenster liegt immer über DuxNav. Schließen blendet es nur aus; der Job läuft weiter. Seine Position wird gespeichert. Endet ein Job, übernimmt das Fenster den nächsten wartenden.

Die Tasten im Job-Fenster stehen unter [Tastatur und Maus](keyboard.md#job-fenster).

## Konflikte

Gibt es eine Datei am Ziel schon, fragt DuxNav: **Overwrite**, **Only if newer**, **Only if larger**, **Skip** oder **Keep both**. „Do this for all further conflicts of this job“ (Alt+A) gilt für den Rest des Jobs.

**Overwrite** ersetzt die alte Datei erst, wenn die neue vollständig ist: DuxNav kopiert in eine temporäre Datei `<Name>.~duxnav<n>` daneben und tauscht beide in einem Schritt. Scheitert die Kopie oder wird sie abgebrochen, bleibt die alte Datei, wie sie war. Sind Quelle und Ziel in Wahrheit dieselbe Datei (über einen Hardlink, eine Junction oder eine Freigabe) oder ist die Quelle ein Link, der zum Ziel führt, meldet der Job „source and target are the same file“ und ändert nichts.

Kann DuxNav nicht feststellen, ob es dieselbe Datei ist, etwa weil es das Ziel eines Links nicht lesen darf, fragt es: **Replace anyway**, **Retry**, **Retry as admin** (wenn Rechte fehlen), **Skip** (vorausgewählt), **Skip all** oder **Cancel job**. Ist es doch dieselbe Datei, geht sie mit „Replace anyway“ verloren. Bei gewöhnlichen Dateien kommt die Frage nur, wenn auch Größe und Zeiten gleich sind.

Liegt im Zielordner eine Datei dieses Namens, die DuxNav nicht sehen darf, meldet der Job „Access denied“; nach [Retry as admin](#retry-as-admin) folgt die übliche Konfliktfrage.

Hat die alte Datei eigene Zugriffsrechte (Vererbung aus oder zusätzliche Einträge), behält die neue sie. Lassen sich diese Rechte nicht lesen oder erlauben sie kein Schreiben, fragt DuxNav wie bei jedem anderen Fehler. Der Besitzer wird nicht übernommen. Eine schreibgeschützte Datei, die sich nicht ersetzen lässt, bleibt schreibgeschützt.

Kopieren in denselben Ordner legt „Name - Copy“ an.

## Auf ein anderes Laufwerk verschieben

Verschieben auf ein anderes Laufwerk kopiert zuerst und entfernt dann die Quelle. DuxNav entfernt eine Quelldatei erst, wenn ihre Kopie auf der Platte steht, nicht nur im Cache; viele kleine Dateien dauern deshalb etwas länger. Hat sich die Quelle während der Kopie geändert, bleibt sie, und der Job meldet „source changed during the copy; it was kept“. Sie bleibt auch, wenn DuxNav nicht feststellen kann, ob sie sich geändert hat.

Ein Ordner lässt sich nicht in sich selbst kopieren oder verschieben, auch nicht auf dem Umweg über eine Junction. Kann DuxNav das nicht prüfen, fragt es wie bei jedem anderen Fehler, statt zu kopieren.

## Fehler

Scheitert ein Eintrag, fragt DuxNav sofort: **Retry**, **Skip**, **Skip all** oder **Cancel job**. Der Rest des Jobs läuft währenddessen weiter.

Konflikt- und Fehlerfragen erscheinen im Job-Fenster, solange der Job eines hat. Sonst erscheinen sie über dem Tab, aus dem der Job gestartet wurde (siehe [Fragen im Tab](interface.md#fragen-im-tab)).

## Retry as admin

Scheitert eine Operation mit „Access denied“, bietet die Fehlerfrage **Retry as admin** an. Das geht bei jeder Dateioperation, auch beim Rückgängigmachen. Nach der Bestätigung der UAC-Abfrage von Windows läuft der Rest des Jobs über einen erhöhten Hilfsprozess, und das Job-Fenster zeigt „(admin)“.

Der Hilfsprozess bleibt 30 Sekunden nach dem letzten erhöhten Job bestehen; ein weiteres „Retry as admin“ in dieser Zeit fragt nicht noch einmal per UAC. Die Einstellung „Keep elevated helper after a job“ (Seite „Jobs“ in den [Einstellungen](settings.md#jobs)) ändert diese Zeit. Der Hilfsprozess arbeitet für einen Job nur in den Ordnern, die zu diesem Job gehören; beim Kopieren, Verschieben und Löschen von den Quellen nur an den Einträgen selbst. Er folgt keiner Junction und keinem Link, der aus ihnen hinausführt, etwa beim Anlegen eines Ordners hinter einer Junction: Der Job meldet dann „path is not part of the job“. Der Link selbst lässt sich weiter umbenennen, verschieben und löschen.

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

Hat sich ein Eintrag seit dem Job geändert, etwa eine Kopie, die man inzwischen bearbeitet hat, fragt das Rückgängigmachen vorher („changed since the job“): **Skip** (vorausgewählt) lässt ihn, wie er ist, **Undo anyway** nimmt ihn trotzdem zurück. Scheitert ein Schritt dabei, wiederholt ihn **Retry failed** im Job-Fenster.

Endgültig Gelöschtes und überschriebene Dateien kommen nicht zurück.

## Umbenennen und neue Ordner

- **F2** benennt in der Liste um. Ein weiteres F2 markiert Name, Endung oder alles. Tab und ↓ / ↑ übernehmen und springen zum nächsten bzw. vorigen Eintrag (bei Mehrfachauswahl nur unter den ausgewählten). Enter oder ein Klick außerhalb übernimmt, Esc bricht ab.
- Ein **langsamer Doppelklick** auf den Namen eines ausgewählten Eintrags benennt ebenfalls um, wie im Explorer. Das Zeitfenster lässt sich im Panel „Settings“ einstellen oder abschalten.
- **Strg+N** legt einen neuen Ordner an. `a\b` legt verschachtelte Ordner an. „Multiple folders, one per line“ (Alt+M) legt mehrere auf einmal an; Shift+Enter legt sie dann an. Strg+Enter legt den Ordner an und öffnet ihn.
- Ungültige Namen (verbotene Zeichen, Gerätenamen wie `CON`) und leere werden abgewiesen, bevor etwas passiert; der Grund steht an der Eingabe, die offen bleibt. Ein Ordner, den es schon gibt, gilt als angelegt. Scheitert das Anlegen im Job, kommt der Dialog mit dem Ordner und dem Grund zurück.
- Viele Dateien nach Muster umbenennen: Panel „Rename“ (Shift+F2).

## Löschen

- **Entf** legt die Auswahl in den Papierkorb. Standardmäßig ohne Nachfrage; wer eine möchte, stellt im Panel „Settings“ „Moving to the recycle bin“ auf „Ask first“.
- **Shift+Entf** löscht endgültig, immer mit Nachfrage.
- **Ohne Papierkorb:** Manche Orte haben keinen, etwa WSL (`\\wsl.localhost`). Dort legt Entf zuerst in den Papierkorb, was hineingeht, und fragt dann zum Rest: **Delete permanently**, **Delete all permanently** (wenn weitere Einträge folgen), **Skip** (vorausgewählt), **Skip all** oder **Cancel job**. Wer die Frage nicht möchte, stellt im Panel „Settings“ „Deleting without a recycle bin“ auf „Without asking“; Entf löscht solche Einträge dann sofort, und sie kommen nicht zurück.

## Namen mit Punkt oder Leerzeichen am Ende

WSL, ein NAS oder andere Systeme können Namen wie `foo.` oder `foo ` (mit Leerzeichen am Ende) anlegen. Windows selbst hält sie oft für `foo`; DuxNav unterscheidet sie beim Auflisten, Kopieren, Verschieben, Umbenennen und Löschen. Einiges läuft über die Shell von Windows, die solche Namen nicht ansprechen kann, und ist deshalb eingeschränkt:

- **Papierkorb:** Sie lassen sich nur endgültig löschen; Entf fragt wie an Orten [ohne Papierkorb](#löschen).
- **Kontextmenü:** Die Einträge von Windows fehlen, die eigenen von DuxNav bleiben.
- **Nicht möglich:** Ziehen mit der Maus, auch zwischen den Listern, und Öffnen mit dem zugeordneten Programm.
- **Verknüpfungen** auf so einen Eintrag funktionieren nicht: Windows speichert den Namen ohne den Punkt oder das Leerzeichen, eine Verknüpfung auf `foo.` führt also zu `foo`.
- **Zwischenablage:** Kopieren und Einfügen in DuxNav geht; der Explorer kann ein eingefügtes `foo.` für `foo` halten.
- **Neue Namen** dürfen nicht mit Punkt oder Leerzeichen enden. F2 lässt einen solchen Namen, wie er ist, wenn man ihn nicht ändert.
- **In der Pfadleiste** öffnet ein eingetippter Pfad mit einem Punkt oder Leerzeichen zu viel den Ordner ohne dieses Zeichen, wenn es keinen genau passenden Eintrag gibt: `C:\Windows.` öffnet `C:\Windows`.

## Papierkorb

Der Papierkorb ist in DuxNav ein Ort wie ein Ordner. Er zeigt Name, Original location, Date deleted, Size und Type, die zuletzt gelöschten Einträge oben. Ändern andere Programme ihn, aktualisiert er sich von selbst.

- **Restore** (Kontextmenü, erster Eintrag) legt die Auswahl an ihren Ursprungsort zurück. Fehlende Ordner werden angelegt; liegt dort ein gleichnamiger Eintrag, kommt die Konfliktfrage. **Restore to other lister** legt sie stattdessen in den Ordner des anderen Listers.
- **Ziehen** mit der linken Maustaste aus dem Papierkorb auf einen Ordner in DuxNav stellt die Einträge dort wieder her. Über einem anderen Programm losgelassen, passiert nichts.
- **Entf** und **Shift+Entf** löschen endgültig, nach einer Frage, die den Originalnamen nennt.
- **Empty recycle bin** steht im Kontextmenü der freien Fläche im Papierkorb und am Baum-Knoten „Recycle Bin“.

## Zwischenablage

Strg+C, Strg+X und Strg+V (auch Strg+Einfg und Shift+Einfg) kopieren, schneiden aus und fügen ein, in beide Richtungen mit dem Explorer. **Strg+Shift+V** fügt stattdessen Verknüpfungen ein. „Paste as link ▸“ im Kontextmenü legt Verknüpfungen, Hardlinks, symbolische Links oder Junctions an (siehe [Links](links.md)).

Text oder ein Bild aus der Zwischenablage wird beim Einfügen zu `Clipboard.txt` bzw. `Clipboard.png`.

## Drag & Drop

### Nach DuxNav

Dateien aus dem Explorer oder anderen Programmen lassen sich auf die Liste, eine Ordnerzeile, ein Segment der Pfadleiste, einen Tab oder einen Knoten des Ordnerbaums ziehen:
- Ohne Taste wie im Explorer: auf demselben Laufwerk verschieben, auf ein anderes kopieren.
- **Shift** verschiebt, **Strg** kopiert, **Strg+Shift** oder **Alt** legt Verknüpfungen an.
- Mit der **rechten Maustaste** erscheint ein Menü: kopieren, verschieben, „Create links here ▸“ (Verknüpfungen, Hardlinks, symbolische Links, Junctions, soweit sie passen; siehe [Links](links.md)), abbrechen.

Ein Drop läuft als normaler Job, mit Konfliktfrage und Rückgängig.

Beim Ziehen scrollen Liste und Baum am Rand mit. Kurzes Verweilen über einem zugeklappten Baumknoten klappt ihn auf, über einem Hintergrund-Tab wird er aktiv.

### Aus DuxNav

Aus der Liste (die Auswahl oder die Zeile unter dem Zeiger), dem Baum oder der Pfadleiste in den Explorer, in andere Programme oder in den anderen Lister ziehen. Ziehen mit der rechten Maustaste geht auch; wie im Explorer öffnet sich das Kontextmenü beim Loslassen.

### Auf Programme

Dateien auf ein Programm (`.exe`, `.com`, `.bat`, `.cmd`) oder eine Verknüpfung zu einem Programm in der Liste ziehen startet es mit den Dateien als Parameter („Open with …“). Eine Verknüpfung wirkt wie im Explorer: Ihre eigenen Parameter stehen vorn, ihr Arbeitsordner gilt, und „Als Administrator ausführen“ fragt per UAC. Mit Strg oder Shift werden die Dateien stattdessen in den Ordner kopiert bzw. verschoben.

Dateien, die aus einem Archivprogramm wie 7-Zip gezogen werden, lassen sich keinem Programm übergeben; man entpackt sie zuerst.

### Links aus dem Browser

Einen Link oder die Adresse aus Chrome, Edge oder Firefox auf einen Ordner ziehen legt dort eine Internetverknüpfung `<Seitentitel>.url` an.

## Windows-Kontextmenü

„Einfügen“, „Verknüpfung einfügen“, „Löschen“ und „Umbenennen“ aus dem Windows-Kontextmenü laufen statt über Windows über die eigenen Jobs von DuxNav.

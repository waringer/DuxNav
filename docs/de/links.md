[English](../en/links.md) | Deutsch

# Links

Was DuxNav mit Hardlinks, symbolischen Links und Junctions macht. Verknüpfungen (`.lnk`) legen [`Clipboard PASTELINK`](commands.md#dateien) (Strg+Umschalt+V) oder Ziehen mit Strg+Umschalt bzw. Alt an.

## Hardlinks erkennen

Eine Datei mit Hardlinks hat mehrere Namen, in einem oder mehreren Ordnern desselben Laufwerks. Alle Namen sind gleichwertig; ein Original gibt es nicht.

- **Markierung:** Eine Datei mit mehr als einem Namen trägt unten links am Icon eine kleine Kette, an jedem ihrer Namen (Icon `list.hardlink`, siehe [Themes und Icons](theme.md)).
- **Spalte „Links“** („Hardlinks“ im Menü des Spaltenkopfs, `Column SHOW=links`): die Zahl der Namen der Datei, `1` bei gewöhnlichen Dateien. Leer bei Ordnern, symbolischen Links, Junctions und Cloud-Dateien, die nicht auf der Platte liegen. Die Spalte gibt es nur in Ordnern, nicht im Papierkorb und in Suchergebnissen, und sie sortiert nicht.
- Windows nennt die Zahl nicht beim Auflisten eines Ordners; DuxNav fragt sie deshalb im Hintergrund ab, nur für die Zeilen, die zu sehen sind. Bis die Antwort da ist, fehlen Zahl und Markierung. Nach 10 Sekunden gilt eine Zahl als alt und wird beim nächsten Neuzeichnen erneut abgefragt, denn ein neuer oder gelöschter Name in einem anderen Ordner ändert an diesem nichts. F5 fragt alles neu ab.

### Grenzen
- Netzlaufwerke (Freigaben, verbundene Laufwerke) werden nicht abgefragt: Spalte leer, keine Markierung.
- FAT- und exFAT-Laufwerke kennen keine Hardlinks: Dort steht überall `1`.

## Springen

Im Kontextmenü einer einzelnen Datei bzw. eines einzelnen Links:

- **Andere Hardlinks ▸:** die anderen Namen der Datei als volle Pfade, höchstens 20, danach ein grauer Eintrag „… N weitere“. Ein Klick zeigt den Ordner dieses Namens mit dem Cursor darauf (`Open CONTAINING PATH=…`); „Zurück“ führt zurück. Die Namen kommen mit der Linkzahl; solange sie fehlt, fehlt auch das Untermenü. Nur in Ordnern, nicht in Suchergebnissen und nicht auf Netzlaufwerken.
- **Zum Linkziel** an einem symbolischen Link oder einer Junction, auch in Suchergebnissen: öffnet den Zielordner bzw. zeigt die Zieldatei in ihrem Ordner (`Open LINKTARGET`). Fehlt das Ziel, ist das ein Fehler, ebenso ein Ziel wie `C:foo` ohne `\` nach dem Doppelpunkt.

## Hardlinks anlegen

Ein Hardlink ist ein weiterer Name derselben Datei: Er belegt keinen Platz, und eine Änderung über einen Namen sieht man unter allen.

- **Kontextmenü:** „Als Link einfügen ▸ Hardlink“ im Menü des Ordnerhintergrunds bzw. „Als Link in Ordner einfügen ▸ Hardlink“ im Menü eines Ordners gibt den Dateien der Zwischenablage dort einen weiteren Namen (`Clipboard PASTELINK TYPE=hard`).
- **Ziehen mit der rechten Maustaste:** „Hier Links erstellen ▸ Hardlinks“ im Menü nach dem Loslassen, wenn alle Einträge auf dem Laufwerk des Zielordners liegen.
- Der neue Name ist der Name der Quelle; ist er belegt, wird ohne Rückfrage nummeriert („a (2).txt“).
- **Rückgängig** entfernt nur den neuen Namen; die Datei bleibt unter ihren anderen Namen erhalten.
- Fehlen Rechte im Ziel, bietet die Fehlerfrage „Als Admin wiederholen“ an wie bei anderen Jobs.

### Grenzen
- Nur Dateien: Ein Ordner scheitert mit „Hardlinks auf Ordner sind nicht möglich“.
- Nur innerhalb eines Laufwerks, sonst „Hardlinks gehen nur innerhalb eines Laufwerks“. FAT/exFAT und manche Freigaben kennen keine Hardlinks; Windows meldet dann einen Fehler.
- Wurden nur Ordner kopiert bzw. gezogen, fehlt der Eintrag: beim Einfügen nur, wenn sie in DuxNav kopiert wurden (Strg+C bzw. Strg+X), beim Ziehen immer. Eine Zwischenablage aus einem anderen Programm (Explorer) verrät DuxNav nicht, was darin liegt; der Eintrag steht dann da, und der Job meldet Ordner als Fehler. Bei Dateien und Ordnern gemischt werden die Dateien verlinkt und die Ordner als Fehler gemeldet.
- Dateien, die aus einem Archivprogramm gezogen werden, bekommen keine Hardlinks.

## Symbolische Links und Junctions anlegen

Ein **symbolischer Link** verweist auf eine Datei oder einen Ordner, auch auf einem anderen Laufwerk oder einer Freigabe. Eine **Junction** verweist auf einen lokalen Ordner und braucht keine besonderen Rechte.

- **Kontextmenü:** „Als Link einfügen ▸ Symbolischer Link“ bzw. „▸ Junction“ im Menü des Ordnerhintergrunds (bzw. „Als Link in Ordner einfügen ▸ …“ im Menü eines Ordners) legt Links auf die Einträge der Zwischenablage an (`Clipboard PASTELINK TYPE=symbolic|junction`). Das Untermenü enthält auch „Verknüpfung“ und „Hardlink“; „Als Verknüpfung einfügen“ (Strg+Umschalt+V) steht weiter direkt im Menü.
- **Ziehen mit der rechten Maustaste:** „Hier Links erstellen ▸“ mit „Verknüpfungen“, „Hardlinks“, „Symbolische Links“ und „Junctions“, soweit sie passen.
- Wie bei Hardlinks bekommt der Link den Namen der Quelle, bei Belegung nummeriert. **Rückgängig** entfernt nur den Link; der Inhalt des Ziels bleibt.
- Menüs legen symbolische Links mit dem vollen Pfad der Quelle an. Mit `RELATIVE` am Befehl zeigen sie relativ (`..\Daten\a.txt`), solange Quelle und Link auf einem Laufwerk liegen; sie bleiben gültig, wenn beide gemeinsam verschoben werden.
- **Rechte:** Symbolische Links brauchen den Entwicklermodus von Windows oder Administratorrechte. Ohne beides bietet die Fehlerfrage „Als Admin wiederholen“ an. Das gilt auch, wenn ein Job vorhandene symbolische Links kopiert oder auf ein anderes Laufwerk verschiebt; ihr Ziel bleibt unverändert, auch ein relatives, das dann ins Leere führen kann.

### Welche Einträge erscheinen
- „Hardlink“ fehlt, wenn nur Ordner kopiert bzw. gezogen wurden, „Junction“, wenn nur Dateien. Beim Einfügen weiß DuxNav das nur bei eigener Kopie (Strg+C bzw. Strg+X in DuxNav); sonst stehen alle Einträge da, und der Job meldet, was nicht passt.
- Beim Ziehen fehlt „Junctions“ auch, wenn eine Quelle auf einem Netzlaufwerk liegt, „Hardlinks“, wenn eine auf einem anderen Laufwerk liegt.
- Dateien aus einem Archivprogramm bekommen nur „Verknüpfungen“.

### Grenzen
- Junctions nur zu Ordnern und nicht zu Netzwerkordnern; sie dürfen auf ein anderes lokales Laufwerk zeigen.
- Relative Ziele nur über den Befehl, nicht über die Menüs.
- Einträge, deren Name [auf Punkt oder Leerzeichen endet](file-operations.md#namen-mit-punkt-oder-leerzeichen-am-ende), bekommen keine Verknüpfungen (`.lnk`); ein symbolischer Link auf sie geht.

## Hardlinks beim Kopieren erhalten

Mit der Einstellung **„Hardlinks beim Kopieren erhalten“** (Seite „Jobs“ des [Panels „Einstellungen“](settings.md#jobs), `jobs.keepHardLinks`, Standard aus): Kopiert ein Job mehrere Namen derselben Datei, etwa einen Ordner, in dem eine Datei zwei Namen hat, bekommt die Datei im Ziel einmal ihren Inhalt, und der zweite und jeder weitere Name werden Hardlinks auf diese Kopie. Ohne die Einstellung wird jeder Name eine eigene Kopie.

- Gilt für Kopieren und für Verschieben auf ein anderes Laufwerk. Verschieben auf demselben Laufwerk benennt nur um; die Links bleiben dabei immer erhalten.
- Konflikte im Ziel (Überschreiben, Überspringen, Beide behalten) werden je Name wie sonst gelöst. Wird der erste Name übersprungen, wird der nächste kopiert, und die anderen werden Links darauf.
- Ändert sich eine Datei, während ihre Namen verschoben werden, werden die folgenden Namen kopiert statt verlinkt.
- **Rückgängig** entfernt alle angelegten Namen.

### Grenzen
- Nur Namen, die derselbe Job kopiert: Ein Name außerhalb der Auswahl wird nicht mitverlinkt, und getrennte Jobs wissen nichts voneinander.
- Nur Quellen auf lokalen Laufwerken; von Netzlaufwerken kopiert DuxNav normal.
- Kennt das Ziel keine Hardlinks (FAT/exFAT, manche Freigaben), kopiert DuxNav normal, ohne Meldung.
- Mit der Einstellung wird jede Datei der Quelle einmal zusätzlich geöffnet (ohne ihren Inhalt zu lesen), um Linkzahl und Identität zu erfahren.

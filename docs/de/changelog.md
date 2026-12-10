[English](../../CHANGELOG.md) | Deutsch

# Änderungen

Was sich für Nutzer ändert, neueste oben. Versionen heißen `Alpha-<Datum>.<Nummer>`, etwa `Alpha-2026-12-09.01` für die erste Version dieses Tages.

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

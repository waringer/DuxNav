[English](../en/explorer.md) | Deutsch

# Explorer ersetzen

DuxNav kann für das eigene Benutzerkonto an die Stelle des Windows Explorers treten: Ordner und Laufwerke, die Windows oder andere Programme öffnen, und Win+E öffnen dann DuxNav. Das lässt sich jederzeit wieder ausschalten. Standardmäßig ist es aus, und es geht nur unter Windows.

## Einschalten und ausschalten

- **Panel „Einstellungen“:** die Checkbox „Explorer ersetzen“ auf der [Seite „System“](settings.md#system) (`Settings PAGE=system`).
- **Befehl:** `Settings shell.replaceExplorer=on`, `=off` oder `=toggle`, auch auf Tasten und Toolbar-Buttons (siehe [Einstellungen per Befehl](settings.md#einstellungen-per-befehl)).
- Die Einstellung steht nicht in `settings.json`. Sie zeigt, was Windows eingetragen hat; DuxNav liest das im Hintergrund beim Start und beim Öffnen der Seite. Bis dahin ist die Checkbox grau.
- Unter der Checkbox steht der Stand: „Registriert für ….“ mit dem Pfad des Programms, rot „Nur teilweise registriert …“, wenn ein Teil fehlt, keinen Befehl hat oder ein anderes Programm startet, oder rot ein Fehler beim Lesen. Ist nur ein Teil eingetragen, ist die Checkbox aus, und Einschalten repariert den Eintrag. Scheitert das Ein- oder Ausschalten, nennt ein Dialog den Grund.
- `=on` trägt immer das laufende Programm ein, auch wenn eine andere Kopie von DuxNav eingetragen war; `=off` räumt auch die Reste eines teilweisen Eintrags weg.
- Es braucht keine Administratorrechte und gilt nur für das eigene Benutzerkonto.

## Was DuxNav übernimmt

- **Ordner und Laufwerke:** Doppelklick auf einen Ordner auf dem Desktop oder ein Laufwerk in „Dieser PC“, „Öffnen“ im Kontextmenü des Explorers und Programme, die Windows einen Ordner öffnen lassen. Der Ordner öffnet sich als neuer Tab im aktiven Lister, und das Fenster kommt nach vorn. Zeigt ein Tab des aktiven Listers den Ordner schon, wird stattdessen dieser Tab aktiv. Läuft DuxNav noch nicht, startet es mit der letzten Sitzung und dem Ordner.
- **Win+E** holt das Fenster von DuxNav nach vorn, ohne einen Tab zu öffnen. Läuft DuxNav nicht, startet es mit der letzten Sitzung.
- Im Windows-Kontextmenü eines Ordners steht dann fett „In DuxNav öffnen“. Er folgt der [Sprache](language.md) der Oberfläche. In DuxNav selbst öffnet dieser Eintrag den Ordner in einem neuen Tab.

## Was beim Explorer bleibt

- Virtuelle Orte wie Systemsteuerung, Papierkorb, Bibliotheken und „Dieser PC“ selbst.
- **„Im Ordner anzeigen“** vieler Programme, etwa für Downloads im Browser: Das läuft über eine Funktion des Explorers, die sich nicht umleiten lässt.
- `explorer.exe` mit einem Pfad, auch der Toolbar-Button „Explorer“ von DuxNav.
- Programme, die einen Ordner ausdrücklich mit dem Verb `open` oder `explore` öffnen. DuxNav ist nur das Standard-Verb und fängt diese beiden bewusst nicht ab.

## Eine andere Kopie von DuxNav

Zeigen die Einträge auf eine andere `duxnav.exe` als die gerade gestartete (eine zweite portable Kopie, oder DuxNav wurde verschoben), fragt DuxNav: „Ordner und Win+E öffnen sich in …. Stattdessen diese Kopie (…) verwenden?“

- **Diese Kopie verwenden** trägt das laufende Programm ein, wie die Checkbox.
- **Beibehalten** (auch Esc) lässt die Einträge, wie sie sind. Nach dieser anderen Kopie fragt DuxNav nicht wieder; zeigen die Einträge später auf eine dritte, fragt es erneut.
- DuxNav prüft das nur beim Start. Ein Update behält den Pfad und fragt nicht.
- Dieselbe Frage kommt, wenn [„Mit Windows starten“](settings.md#system) auf eine andere Kopie zeigt. Zeigen beide auf dieselbe andere Kopie, kommt eine Frage für beide. Ein im Task-Manager deaktivierter Eintrag fragt nicht.

## Andere Dateimanager

Manche Dateimanager hängen sich in den Explorer selbst (ein ShellExecute-Hook), etwa Directory Opus mit seinem Explorer-Ersatz (`dopuslib.dll`). Ein solcher Hook sieht Win+E und das Öffnen von Ordnern, bevor Windows die Einträge von DuxNav liest. Win+E öffnet dann weiter das andere Programm, auch wenn es nicht läuft, und mit Einträgen für den eigenen Benutzer kann DuxNav daran nichts ändern.

- DuxNav erkennt solche Hooks. Ist der Ersatz an, zeigt die Seite rot „Ein anderes Programm klinkt sich in den Explorer ein und behält womöglich Win+E: …“ mit der DLL des Hooks.
- **Abhilfe:** im anderen Programm dessen Explorer-Ersatz abschalten, danach den Explorer neu starten oder sich neu anmelden, damit die DLL aus dem Explorer verschwindet.
- Ordner und Laufwerke kommen meist trotzdem bei DuxNav an, weil seine Einträge für `Directory` und `Drive` vor dem allgemeineren `Folder` gelten, das andere Programme nutzen.
- Eingetragen sind die Hooks unter `…\Explorer\ShellExecuteHooks` in HKCU oder HKLM. Windows lädt sie nur, wenn `EnableShellExecuteHooks` unter `…\Policies\Explorer` gesetzt ist.

## Was eingetragen wird

Alles liegt unter `HKEY_CURRENT_USER\Software\Classes`:

- **`Directory\shell` und `Drive\shell`:** das Verb `duxnav` („In DuxNav öffnen“, Befehl `"<Programm>" "%V"`) als Standard-Verb. War dort ein anderes Standard-Verb gesetzt, stellt das Ausschalten es wieder her.
- **`CLSID\{52205fd8-5dfb-447d-801a-d0b52f2e83e1}\shell\opennewwindow\command`:** `"<Programm>"` mit leerem `DelegateExecute`, für Win+E. Hatte dort ein anderes Programm Win+E übernommen, stellt das Ausschalten dessen Befehl unverändert wieder her. Übernimmt ein anderes Programm Win+E erst später, lässt das Ausschalten dessen Befehl stehen. Dafür hält DuxNav am Schlüssel `opennewwindow` die Werte `DuxNav`, `Command`, `PreviousCommand` und `PreviousDelegate`.

Ausschalten entfernt nur, was DuxNav eingetragen hat.

## Wenn das Programm fehlt

Wird DuxNav verschoben oder gelöscht, ohne den Ersatz vorher auszuschalten, zeigen die Einträge ins Leere, und ein Doppelklick auf einen Ordner bringt eine Fehlermeldung von Windows. Dann entweder DuxNav von seinem neuen Ort starten und „Diese Kopie verwenden“ wählen oder dort `Settings shell.replaceExplorer=on` ausführen. Von Hand entfernen diese Zeilen in einer Eingabeaufforderung die Einträge:

```
reg delete "HKCU\Software\Classes\Directory\shell\duxnav" /f
reg delete "HKCU\Software\Classes\Drive\shell\duxnav" /f
reg delete "HKCU\Software\Classes\Directory\shell" /ve /f
reg delete "HKCU\Software\Classes\Drive\shell" /ve /f
reg delete "HKCU\Software\Classes\CLSID\{52205fd8-5dfb-447d-801a-d0b52f2e83e1}" /f
```

Die beiden Zeilen mit `/ve` entfernen das Standard-Verb. War dort vorher ein eigenes gesetzt, muss man es danach neu setzen.

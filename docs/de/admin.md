[English](../en/admin.md) | Deutsch

# Administratorrechte

DuxNav läuft mit normalen Rechten. Reichen sie nicht, bietet es Wege mit Administratorrechten an und fragt dafür per UAC. DuxNav selbst behält dabei die normalen Rechte.

## Normal starten

- **„Als Admin öffnen“** ([`Go ADMIN`](commands.md#navigation)) öffnet einen [Ordner ohne Zugriff](interface.md#ordner-ohne-zugriff) samt Unterordnern, bis der Tab ihn verlässt. DuxNav liest dort nur.
- **„Als Admin wiederholen“** führt einen [Job](file-operations.md#als-admin-wiederholen) nach „Zugriff verweigert“ weiter. Der ganze Rest dieses Jobs läuft dann mit Administratorrechten.
- **Der Hilfsprozess** erledigt beides. Er arbeitet nur an den Ordnern des Tabs oder Jobs und lehnt einen Schritt ab, wenn ihn ein Link woandershin führen würde (Ausnahmen unter [Grenzen](#grenzen)). Danach läuft er noch 30 Sekunden weiter ([einstellbar](settings.md#jobs)); so lange fragt UAC nicht noch einmal.
- **„Als Administrator öffnen“** startet ein Programm oder Dokument aus einem mit „Als Admin öffnen“ geöffneten Ordner. Die Rückfrage nennt vorher die Datei und ihren Pfad, wenn nötig auch den echten Ort und die Parameter. Bei einem Dokument nennt sie das Programm, das es öffnet; welches das ist, bestimmen die Dateitypen des eigenen Kontos.
- **Verknüpfungen** in einem solchen Ordner starten ohne Rückfrage mit normalen Rechten. Verlangt eine selbst Administratorrechte, zeigt eine Rückfrage vorher Ziel und Parameter.
- **Unsichtbare Zeichen** in Namen und Pfaden zeigen die Rückfragen vor „Als Administrator öffnen“ und „Zugriff gewähren“ als Code, etwa `[U+202E]`. Dieses Zeichen dreht die Schreibrichtung um und kann ein Programm wie ein Textdokument aussehen lassen. Auch harmlose Namen können Codes zeigen, etwa mit zusammengesetzten Emojis oder geschützten Leerzeichen.

## Dauerhafter Zugriff mit „Zugriff gewähren…“

„Zugriff gewähren…“ ([`Go GRANT`](commands.md#navigation)) ändert die Rechte des Ordners, statt ihn nur einmal zu öffnen:

- Das eigene Konto bekommt dauerhaft das Recht „Lesen, Ausführen“, und damit jedes Programm, das man startet.
- Es gilt für alles, was die Rechte von dem Ordner erbt. An der Wurzel kann das ein ganzes Laufwerk oder eine ganze Netzfreigabe sein; davor warnt die Rückfrage.
- `Undo` nimmt das Recht zurück, solange DuxNav läuft und der Job zu den letzten 20 gehört. Danach geht es nur über die Seite „Sicherheit“ der Windows-Eigenschaften.

Für Ordner von Windows ist „Als Admin öffnen“ die bessere Wahl, weil es keine Rechte ändert.

## Eine Kopie mit „Kopie öffnen“

Mit der Einstellung [„Kopien von als Admin geöffneten Dateien anbieten“](settings.md#lister) (Standard: aus) öffnet DuxNav Dokumente aus einem als Administrator geöffneten Ordner auch als Kopie im Temp-Ordner:

- Alle Programme des eigenen Kontos können die Kopie lesen, auch wenn das Original vor ihnen geschützt ist.
- Der Schreibschutz der Kopie verhindert nur versehentliches Ändern. Programme des eigenen Kontos können ihn aufheben.
- Die Kopie wird gelöscht, wenn DuxNav endet. Hält ein Programm sie dann noch offen, löscht sie der nächste Start.

Programme und Verknüpfungen bekommen keine Kopie.

## DuxNav ganz als Administrator starten

Davon ist abzuraten („Als Administrator ausführen“ im Explorer):

- Jeder Schritt läuft dann mit Administratorrechten, ohne Rückfrage und ohne die Prüfungen des Hilfsprozesses. Ein anderes Programm des eigenen Kontos kann Pfade im falschen Moment umlenken.
- DuxNav liest auch dann die eigene [Konfiguration](configuration.md), die jedes Programm des Kontos ändern kann, etwa die Befehle der [Toolbars](toolbars.md).
- Programme, die man daraus öffnet, bekommen ebenfalls Administratorrechte.
- Es installiert keine [Updates](updates.md#grenzen). Eine schon geladene Version installiert der nächste normale Start. Ausnahme: Ist UAC in Windows ganz ausgeschaltet, installiert DuxNav wie gewohnt.

## Wo `duxnav.exe` liegen sollte

Am besten in einem Ordner, in den nur Administratoren schreiben dürfen, etwa `C:\Program Files\DuxNav`. Sonst kann jedes Programm des eigenen Kontos die Datei ersetzen und auf die nächste UAC-Bestätigung warten. `duxnav.exe` ist nicht signiert, die UAC-Abfrage zeigt also keinen Unterschied.

Updates kann DuxNav dort nicht selbst installieren:

1. Die ZIP-Datei von den [Releases](https://github.com/waringer/DuxNav/releases) laden („Neuerungen“ führt zur neuen Version).
2. DuxNav beenden.
3. Den Inhalt mit Administratorrechten in den Ordner kopieren, zum Beispiel im Explorer, der danach fragt.

Die Einstellung [„Wenn es eine neue Version gibt“](updates.md#update-installieren) bleibt dann am besten auf „Vor dem Installieren fragen“; sonst lädt DuxNav neue Versionen, die es nicht installieren kann.

## Grenzen

- **Programme des eigenen Kontos:** Der Hilfsprozess arbeitet nur für DuxNav. Ein Programm des eigenen Kontos kann aber DuxNav selbst steuern und so auch einen laufenden Hilfsprozess nutzen.
- **Links, die in andere Ordner führen:** Zusätzlich zu den eigenen Prüfungen nutzt der Hilfsprozess einen Schutz von Windows. Der fehlt vor Windows 10 22H2 und gilt nicht für Netzfreigaben. Ohne ihn könnte ein Programm des eigenen Kontos den Hilfsprozess beim Lesen in einen anderen Ordner lenken; sichtbar würden dann Namen, Größen und Zeiten. Fehlt der Schutz, steht in `duxnav.log` „no protection from foreign junctions“.
- **Verbundene Laufwerke:** Wird ein Laufwerksbuchstabe während der UAC-Abfrage mit einer anderen Netzfreigabe verbunden, kann der Job dort weiterarbeiten.
- **Umgelenkte Programmstarts:** Programme des eigenen Kontos können festlegen, womit Windows einen Dateityp startet. Bei [`Run … ADMIN`](commands.md#programme) umgeht DuxNav das nur für `.exe`, `.bat` und `.cmd` mit vollem Pfad, nicht für andere Dateitypen wie `.com` oder `.msi`, für Verknüpfungen und für bloße Namen wie `regedit.exe`.
- **Ende des Hilfsprozesses:** Endet er, während ein Tab einen als Administrator geöffneten Ordner zeigt, bleibt die Liste stehen, und die Statusleiste zeigt „nicht überwacht“. F5 führt dann zum Hinweis „Zugriff verweigert“.

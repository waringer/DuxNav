[English](../en/admin.md) | Deutsch

# Administratorrechte

DuxNav läuft mit normalen Rechten. Braucht ein einzelner Schritt mehr, fragt DuxNav per UAC, und nur dieser Schritt bekommt Administratorrechte.

## Normal starten

- **„Open as admin“** ([`Go ADMIN`](commands.md#navigation)) öffnet einen [Ordner ohne Zugriff](interface.md#ordner-ohne-zugriff), **„Retry as admin“** führt einen [Job](file-operations.md#retry-as-admin) nach „Access denied“ weiter. Beides erledigt ein eigener Hilfsprozess. Er arbeitet nur an den Ordnern, für die er erlaubt wurde, und lehnt einen Schritt ab, wenn ihn ein Link woandershin führen würde.
- **„Open as administrator“** startet ein Programm oder Dokument aus einem so geöffneten Ordner. Die Rückfrage nennt vorher die Datei und ihren Pfad, wenn nötig auch den echten Ort, das Programm und seine Parameter.
- **Unsichtbare Zeichen** in Namen und Pfaden zeigen die Rückfragen vor „Open as administrator“ und „Grant access“ als Code, etwa `[U+202E]`. Dieses Zeichen dreht die Schreibrichtung um und kann ein Programm wie ein Textdokument aussehen lassen. Auch harmlose Namen können Codes zeigen, etwa mit zusammengesetzten Emojis oder geschützten Leerzeichen.

## DuxNav ganz als Administrator starten

Davon ist abzuraten („Als Administrator ausführen“ im Explorer):

- Jeder Schritt läuft dann mit Administratorrechten, ohne Rückfrage und ohne die Prüfungen des Hilfsprozesses. Ein anderes Programm des eigenen Kontos kann Pfade im falschen Moment umlenken.
- DuxNav liest auch dann die eigene [Konfiguration](configuration.md), die jedes Programm des Kontos ändern kann, etwa die Befehle der [Toolbars](toolbars.md).
- Programme, die man daraus öffnet, bekommen ebenfalls Administratorrechte.
- Es installiert keine [Updates](updates.md#grenzen).

## Wo `duxnav.exe` liegen sollte

Am besten in einem Ordner, in den nur Administratoren schreiben dürfen, etwa `C:\Program Files\DuxNav`. Sonst kann jedes Programm des eigenen Kontos die Datei ersetzen und auf die nächste UAC-Bestätigung warten. `duxnav.exe` ist nicht signiert, die UAC-Abfrage zeigt also keinen Unterschied.

Updates kann DuxNav dort nicht selbst installieren:

1. Die ZIP-Datei von den [Releases](https://github.com/waringer/DuxNav/releases) laden („What's new“ führt zur neuen Version).
2. DuxNav beenden.
3. Den Inhalt mit Administratorrechten in den Ordner kopieren, zum Beispiel im Explorer, der danach fragt.

Die Einstellung [„When a new version is found“](updates.md#update-installieren) bleibt dann am besten auf „Ask before installing“; sonst lädt DuxNav neue Versionen, die es nicht installieren kann.

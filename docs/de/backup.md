[English](../en/backup.md) | Deutsch

# Backup der Einstellungen

DuxNav sichert seine Einstellungen in eine ZIP-Datei und stellt sie daraus wieder her, ganz oder in Teilen. Das hilft auch beim Umzug auf einen anderen Rechner oder in den [Portable-Modus](getting-started.md#portable-modus).

## Sichern

- **Panel „Einstellungen“**, Seite „Backup“, Knopf „Jetzt sichern“ (siehe [Einstellungen](settings.md#backup)).
- **Befehl:** `Backup SAVE`, auch auf Tasten und Toolbar-Buttons. Eine Standardtaste gibt es nicht.

Die Datei heißt `duxnav-backup-JJJJMMTT-hhmmss.zip`; ist der Name schon vergeben, kommt `-2`, `-3` und so weiter dazu. Ein Backup ersetzt nie eine vorhandene Datei, und DuxNav löscht keine alten Backups. Danach nennt ein Dialog den Pfad; „Im Ordner anzeigen“ zeigt die Datei in einem neuen Tab.

DuxNav sichert nur auf Klick oder Befehl und vor jedem Wiederherstellen, nicht regelmäßig von selbst.

### Ordner

- Ohne eigene Einstellung liegen Backups im Unterordner `backups` des [Konfigurationsordners](configuration.md#konfigurationsordner).
- **Ordner für Backups** (`backup.dir`) legt einen anderen Ordner fest. Ein relativer Pfad gilt ab dem Konfigurationsordner. Fehlt der Ordner, legt DuxNav ihn beim Sichern an. Ein Ordner auf einer anderen Platte schützt auch dann, wenn die erste ausfällt.
- **Einmal woanders hin:** `Backup SAVE TO=…` nimmt einen vorhandenen Ordner oder einen neuen Dateinamen mit `.zip`, relativ zum Ordner des Listers.

### Inhalt

| In der ZIP-Datei | Inhalt |
|---|---|
| `settings.json`, `keymap.json`, `toolbars.json`, `contextmenu.json`, `presets.json`, `rename-presets.json`, `filters.json`, `favorites.json`, `tabgroups.json` | Unverändert, mit Kommentaren, auch wenn DuxNav sie nicht lesen kann. Was es nicht gibt, fehlt auch im Backup |
| `session.json` | Fenster, Tabs und Ordnerbaum, wie sie beim Sichern sind |
| `themes/<name>/` | `theme.json` und die SVG-Dateien [eigener Themes](theme.md#theme-dateien), ohne andere Dateien und ohne Links |
| `lang/<sprache>.po` | [Eigene Übersetzungen](language.md#eigene-übersetzungen), ohne die Vorlage `duxnav.pot` |
| `backup.json` | Version von DuxNav, Plattform und Zeitpunkt |

- **Nicht dabei:** Protokolle, Goroutine-Dumps, JSON-Schemas, der Cache der Miniaturansichten, `.bak`- und `.bad`-Dateien und frühere Backups. Von Icons aus Dateien außerhalb des Konfigurationsordners steht nur der Pfad darin.
- **Nicht verschlüsselt:** Pfade, Favoriten, offene Tabs und die Befehle der Buttons sind darin lesbar. Daran denken, bevor man ein Backup weitergibt.
- Lässt sich eine vorhandene Datei nicht lesen, etwa weil ein Programm sie sperrt, entsteht kein Backup, und ein Dialog nennt die Datei und den Grund.
- Antwortet der Zielordner nicht, meldet DuxNav das nach 30 Sekunden. Die Datei kann dann trotzdem noch entstehen.

## Wiederherstellen

- **Panel „Einstellungen“**, Seite „Backup“: Die Liste zeigt die Backups im [Ordner für Backups](#ordner), neueste zuerst. Eingabe, ein Doppelklick oder der Knopf „Wiederherstellen…“ nimmt das gewählte.
- **Befehl:** das Backup im Lister auswählen und `Backup RESTORE` ausführen, oder `Backup RESTORE FROM=…` mit seinem Pfad, relativ zum Ordner des Listers. Eine Standardtaste gibt es nicht.

Zur Liste:
- Sie enthält nur Dateien mit einem Namen, wie DuxNav ihn vergibt. Für selbst benannte Backups (`TO=mein.zip`) ist der Befehl da.
- „Vor dem Wiederherstellen“ kennzeichnet Backups, die DuxNav vor einem Wiederherstellen angelegt hat.
- Ändert ein anderes Programm den Ordner, zeigt die Liste das erst, wenn man die Seite wieder öffnet.

So läuft es ab:

1. DuxNav prüft die ganze Datei. Eine andere oder beschädigte ZIP-Datei und ein Backup in einem neueren Format lehnt es mit dem Grund ab, und nichts ändert sich.
2. Der Dialog „Einstellungen wiederherstellen“ nennt Zeitpunkt und DuxNav-Version des Backups und was dabei zu beachten ist ([Hinweise](#hinweise)). Jeder [Teil](#teile) hat eine Checkbox; anfangs sind alle an.
3. „Wiederherstellen und neu starten“ sichert zuerst alle jetzigen Einstellungen in den [Ordner für Backups](#ordner), als `duxnav-backup-…-before-restore.zip`. Geht das nicht, wird nichts wiederhergestellt.
4. DuxNav schließt sich, tauscht die Dateien aus und startet neu. Laufen noch Jobs, fragt es vorher wie beim Schließen; „Weiterlaufen lassen“ bricht das Wiederherstellen ab.
5. Nach dem Start nennt ein Dialog das Ergebnis und das Backup der vorigen Einstellungen. Ließ sich eine Datei nicht ersetzen, gelten die vorigen Einstellungen weiter, und der Dialog nennt den Grund.

Wartet eine geladene neue Version auf den nächsten Start, installiert dieser Neustart sie mit (siehe [Updates](updates.md#update-installieren)).

**Rückgängig:** das Backup `…-before-restore.zip` wiederherstellen. Es entfernt auch Konfigurationsdateien, die es vor dem Wiederherstellen nicht gab. Es enthält immer alles; wer seitdem etwas anderes geändert hat, wählt nur die Teile, die zurück sollen.

### Teile

| Checkbox | Taste | Name für `ONLY` | Datei |
|---|---|---|---|
| Einstellungen | Alt+S | `settings` | `settings.json` |
| Tasten und Maus | Alt+K | `keymap` | `keymap.json` |
| Toolbars | Alt+O | `toolbars` | `toolbars.json` |
| Kontextmenü | Alt+M | `contextmenu` | `contextmenu.json` |
| Presets | Alt+P | `presets` | `presets.json` |
| Umbenennen-Presets | Alt+R | `rename-presets` | `rename-presets.json` |
| Filter | Alt+F | `filters` | `filters.json` |
| Favoriten | Alt+V | `favorites` | `favorites.json` |
| Tab-Gruppen | Alt+G | `tabgroups` | `tabgroups.json` |
| Eigene Themes | Alt+H | `themes` | alles unter `themes` |
| Sprachdateien | Alt+L | `languages` | die `.po`-Dateien unter `lang` |
| Tabs und Fensteraufteilung | Alt+T | `session` | `session.json` |

- Der Dialog zeigt nur, was das Backup enthält. Was nicht gewählt ist, bleibt, wie es ist.
- „Alles im Backup“ (Alt+A oder Leertaste) schaltet alle Checkboxen an oder aus. Ohne einen gewählten Teil bleibt der Dialog offen.
- In einem kleinen Fenster scrollt der Dialog, mit dem Mausrad oder ↑ ↓ Bild↑ Bild↓.
- **Vorauswahl:** `Backup RESTORE ONLY=keymap,toolbars` schaltet nur diese Checkboxen an; gefragt wird trotzdem. Einen unbekannten Namen lehnt der Befehl ab, ebenso ein Backup, das keinen der genannten Teile enthält.
- Teile können sich aufeinander beziehen: Die Einstellungen nennen das Theme, ein Toolbar-Button vielleicht ein Preset oder einen Filter. DuxNav prüft nicht, ob das Genannte da ist.
- Die Buchstaben mit Alt sind in jeder Sprache gleich.

### Hinweise

Was der Dialog bei Bedarf nennt; Hinweise zum Inhalt eines abgewählten Teils verschwinden:

| Text | Bedeutung |
|---|---|
| Von ONLY genannt, aber nicht im Backup | `ONLY` nennt diese Teile, das Backup enthält sie aber nicht |
| Nicht im Backup, bleibt unverändert | Die Datei dieses Teils gibt es hier, aber nicht im Backup. Sie bleibt unverändert |
| Gab es damals nicht, wird entfernt | Nur bei `…-before-restore.zip`: Die Datei dieses Teils gab es damals nicht; sie wird gelöscht |
| Für diese Version von DuxNav nicht lesbar | Die Datei ist fehlerhaft oder von einer neueren Version. Sie wird trotzdem übernommen, und DuxNav meldet sie beim Start; eine solche Sitzung bleibt draußen |
| Dieser Version unbekannt, wird ausgelassen | Diese Dateien übernimmt DuxNav nicht |
| Ordner aus den Einstellungen des Backups, den es hier nicht gibt | Der Ordner für Miniaturansichten oder Backups aus dem Backup fehlt auf diesem Rechner. Die Einstellung wird trotzdem übernommen |

- **Eigene Themes** aus dem Backup kommen dazu oder ersetzen gleichnamige Dateien. Gelöscht wird in `themes` nichts. Dasselbe gilt für Sprachdateien in `lang`. Versionen bis `Alpha-2026-12-28.02` kennen Sprachdateien nicht und lassen sie aus.
- **[Explorer ersetzen](explorer.md) und „Mit Windows starten“** stehen in Windows, nicht im Backup, und bleiben unverändert.

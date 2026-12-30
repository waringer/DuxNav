[English](../en/language.md) | Deutsch

# Sprache

DuxNav bringt Englisch und Deutsch mit. Weitere Sprachen kommen als Datei dazu, ebenso eigene Fassungen einzelner Texte.

## Sprache wählen

- **Panel „Einstellungen“**, Seite „Darstellung“, „Sprache“ (siehe [Einstellungen](settings.md#darstellung)). Der Wechsel wirkt sofort.
- **Befehl:** `Settings appearance.language=de`, für die Systemsprache `Settings appearance.language=`.
- **Ohne Wahl** gilt die „Systemsprache“: die erste Sprache aus der Liste der Anzeigesprachen von Windows, die es in DuxNav oder als eigene Datei gibt, sonst Englisch.

In jeder Sprache englisch bleiben Befehle samt Syntaxfehlern, das Log, die technischen Gründe zu Konfigurationsdateien und die Namen der [Standard-Toolbars](toolbars.md#standard-toolbars).

## Eigene Übersetzungen

Sie liegen im Ordner `lang` des [Konfigurationsordners](configuration.md#konfigurationsordner). „Ordner anzeigen“ unter „Eigene Übersetzungen“ (Seite „Darstellung“) öffnet ihn in einem Tab.

| Datei | Inhalt |
|---|---|
| `lang/duxnav.pot` | Vorlage mit allen Texten. DuxNav schreibt sie beim Start, sobald sich Texte geändert haben; eigene Änderungen darin gehen verloren |
| `lang/<sprache>.po` | Eine Übersetzung im PO-Format |

Der Dateiname nennt die Sprache: `fr.po`, `pt-BR.po` oder `pt_BR.po`. Dateien mit anderen Namen übergeht DuxNav. Gibt es zwei Dateien für dieselbe Sprache, gilt eine davon; welche wegfällt, steht im Log.

### Neue Sprache mit Poedit

1. DuxNav einmal starten, damit die Vorlage zur Version passt.
2. In [Poedit](https://poedit.net) aus `duxnav.pot` eine neue Übersetzung anlegen und die Sprache wählen.
3. Im Ordner `lang` speichern, zum Beispiel als `fr.po`.
4. In DuxNav unter „Sprache“ „français (lang/fr.po)“ wählen.

Jedes Speichern wirkt sofort. Was noch nicht übersetzt ist, erscheint in der allgemeineren Sprache (`pt` bei `pt-BR`), sonst auf Englisch. Andere Editoren für PO-Dateien und ein Texteditor gehen ebenso; die Datei muss UTF-8 sein.

### Nach einem Update von DuxNav

Neue Texte erscheinen auf Englisch, bis sie übersetzt sind. In Poedit die eigene Datei öffnen und aus der Vorlage `duxnav.pot` aktualisieren. Poedit kann dabei ähnliche Texte als ungeprüft („fuzzy“) markieren; DuxNav nimmt sie erst, wenn die Markierung weg ist.

### Einzelne Texte ändern

Eine eigene `de.po` ersetzt nur die Texte, die sie enthält; alle anderen bleiben die eingebauten. Zum Beispiel:

```
msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"

msgid "Refresh"
msgstr "Neu einlesen"
```

`msgid` ist der englische Text, genau wie in der Vorlage. Mit `en.po` lassen sich ebenso englische Texte ändern.

### Regeln

- **Platzhalter** wie `%s`, `%d` und `%v` müssen erhalten bleiben. Ändert sich die Reihenfolge, bekommen sie Nummern: Aus `%s of %s` wird `%[2]s … %[1]s`. Eine Breite hat höchstens zwei Stellen (`%20s`), eine Genauigkeit wie in `%.1f` geht nur, wenn der englische Text dort auch eine hat.
- **Länge und Zeichen:** höchstens 10.000 Zeichen je Text, keine Steuerzeichen außer Zeilenumbruch (`\n`) und Tab (`\t`).
- **Mehrzahl:** Texte mit `msgid_plural` brauchen jede Form, die `Plural-Forms` im Kopf verlangt. Poedit trägt die Regel der Sprache ein.
- **Kontext:** `msgctxt` unterscheidet gleiche englische Texte mit verschiedener Bedeutung und gehört zum Eintrag.
- **Tasten** in Menüs heißen, wie sie übersetzt sind. In `keymap.json` bleiben sie englisch.

### Fehler

- **Ein Eintrag passt nicht**, etwa weil ein Platzhalter fehlt: Nur dieser Text fällt weg. Ein Dialog nennt Datei, Zeile und Grund, höchstens zehn Einträge einzeln.
- **Die Datei ist kaputt**, etwa weil ein Anführungszeichen fehlt: Die ganze Datei fällt weg, bis der Fehler behoben ist.
- Der Dialog erscheint nur für die gewählte Sprache und einmal, bis die Datei wieder fehlerfrei ist. Dann verschwindet er von selbst. Fehler in allen Dateien stehen im [Log](troubleshooting.md#das-log).
- **Die gewählte Sprache hat keine Datei mehr:** Die Oberfläche ist englisch, und ein Dialog sagt es. Kommt die Datei zurück, gilt sie wieder.

### Dateien von anderen

Eine Sprachdatei kann jeden Text der Oberfläche ändern, auch den von Rückfragen und Knöpfen. Was ein Knopf tut, ändert sie nicht, aber sie kann es falsch beschreiben. Deshalb nur Dateien aus vertrauenswürdiger Quelle nehmen.

### Backup

[Backups](backup.md) enthalten die eigenen Übersetzungen als Teil „Sprachdateien“, ohne die Vorlage.

## Grenzen

- Die Oberfläche läuft immer von links nach rechts, auch auf Arabisch oder Hebräisch.
- Zeichen, die der gewählten Schrift fehlen, kommen aus anderen Schriften des Systems.

English | [Deutsch](../de/language.md)

# Language

DuxNav comes with English and German. Further languages can be added as files, and so can your own wording of single texts.

## Choosing the language

- **Settings panel**, page “Appearance”, “Language” (see [Settings](settings.md#appearance)). The change applies at once.
- **Command:** `Settings appearance.language=de`, or `Settings appearance.language=` for the system language.
- **Without a choice** the “System language” applies: the first of the Windows display languages that exists in DuxNav or as a file of your own, otherwise English.

Some things are English in every language: commands and their syntax errors, the log, the technical reasons for configuration files, and the names of the [default toolbars](toolbars.md#default-toolbars).

## Your own translations

They are in the folder `lang` of the [configuration folder](configuration.md#configuration-folder). “Show folder” under “Own translations” (page “Appearance”) opens it in a tab.

| File | Contents |
|---|---|
| `lang/duxnav.pot` | Template with all texts. DuxNav writes it at start when texts have changed; your own changes in it are lost |
| `lang/<language>.po` | A translation in PO format |

The file name gives the language: `fr.po`, `pt-BR.po` or `pt_BR.po`. DuxNav ignores files with other names. If there are two files for the same language, one of them applies; the log says which one is left out.

### A new language with Poedit

1. Start DuxNav once, so that the template fits the version.
2. In [Poedit](https://poedit.net), create a new translation from `duxnav.pot` and choose the language.
3. Save it in the folder `lang`, for example as `fr.po`.
4. In DuxNav, choose “français (lang/fr.po)” under “Language”.

Every time you save, the change applies at once. What is not translated yet appears in the more general language (`pt` for `pt-BR`), otherwise in English. Other editors for PO files and a text editor work as well; the file must be UTF-8.

### After an update of DuxNav

New texts appear in English until they are translated. Open your file in Poedit and update it from the template `duxnav.pot`. Poedit may mark similar texts as unchecked (“fuzzy”); DuxNav uses them only once the mark is gone.

### Changing single texts

Your own `de.po` replaces only the texts it contains; all others stay the built-in ones. For example:

```
msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"

msgid "Refresh"
msgstr "Neu einlesen"
```

`msgid` is the English text, exactly as in the template. In the same way, `en.po` changes English texts.

### Rules

- **Placeholders** such as `%s`, `%d` and `%v` must be kept. If their order changes, they get numbers: `%s of %s` becomes `%[2]s … %[1]s`. A width has at most two digits (`%20s`); a precision as in `%.1f` works only where the English text has one too.
- **Length and characters:** at most 10,000 characters per text, no control characters except line break (`\n`) and tab (`\t`).
- **Plural:** texts with `msgid_plural` need every form that `Plural-Forms` in the header asks for. Poedit fills in the rule of the language.
- **Context:** `msgctxt` tells apart equal English texts with different meanings and belongs to the entry.
- **Keys** in menus have the names given in the translation. In `keymap.json` they stay English.

### Errors

- **An entry does not fit**, for example because a placeholder is missing: only this text is left out. A dialog names file, line and reason, for at most ten entries.
- **The file is broken**, for example because a quotation mark is missing: the whole file is left out until the error is fixed.
- The dialog appears only for the chosen language, and once until the file is free of errors again. Then it goes away by itself. Errors in all files are in the [log](troubleshooting.md#the-log).
- **The chosen language no longer has a file:** the interface is in English, and a dialog says so. When the file comes back, it applies again.

### Files from others

A language file can change every text of the interface, including questions and buttons. It does not change what a button does, but it can describe it wrongly. So use only files from a source you trust.

### Backup

[Backups](backup.md) contain your own translations as the part “Language files”, without the template.

## Limits

- The interface always runs from left to right, also in Arabic or Hebrew.
- Characters missing from the chosen font come from other fonts of the system.

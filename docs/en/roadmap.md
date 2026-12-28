English | [Deutsch](../de/roadmap.md)

# Roadmap

What is planned, roughly in this order. Plans can change; nothing here is a promise of a date.

## Backing up the settings

- Save all settings to a file and restore them, as a whole or in parts, for example only keys and toolbars. Before restoring, DuxNav backs up the current state.

## Translating the interface

- The interface can be translated. English stays built in and is the fallback; further languages come as files in the configuration folder (`lang/<language>.json`), without building DuxNav again. German will be the first translation.
- The language follows the Windows display language, or is chosen in the settings. Text missing in a translation appears in English.
- Plural forms and placeholders follow the rules of each language, so translators can reorder sentences.
- Not translated: commands, their arguments and placeholders (they are input and stand in configuration files), paths and file names, your own texts such as toolbar buttons, named filters and presets, and texts that Windows supplies, such as file types and system error messages.

## Scripting

- A script engine (JavaScript) with type definitions.
- Script rules that apply view presets automatically, for example by path or by the kind of files in a folder.

## Plugins

- A plugin host and an SDK.
- Plugins as icon sources and for indexed search.

## Later

- More columns: file metadata, images and media, documents, checksums.
- Archives as folders (zip, 7z, tar) with pack and unpack jobs.
- Remote locations (SFTP, FTP, WebDAV, cloud storage).
- Sync jobs, a job journal, hash verification and job priorities.
- Linux and macOS: DuxNav already builds on Linux; still missing are the platform layer, recycle bin, clipboard, drag & drop, single instance, icons and a permissions column.

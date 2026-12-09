English | [Deutsch](../de/roadmap.md)

# Roadmap

What is planned, roughly in this order. Plans can change; nothing here is a promise of a date.

## Lister: columns and grouping

- This PC: columns for used and free space and for the file system.
- Grouping as in Explorer: by a column such as type, date in steps (“Today”, “Yesterday”, …) or size in steps; groups with a header that can be collapsed; set per tab.
- More columns: file metadata, images and media, documents, checksums.

## Preview

- A viewer panel for text, images and hex.
- Thumbnails with a disk cache.

## Scripting and plugins

- A script engine (JavaScript) with type definitions, a plugin host and an SDK.
- Plugins as icon sources and for indexed search.
- Script rules that apply view presets automatically, for example by path or by the kind of files in a folder.

## Translating the interface

- The interface can be translated. English stays built in and is the fallback; further languages come as files in the configuration folder (`lang/<language>.json`), without building DuxNav again. German will be the first translation.
- The language follows the Windows display language, or is chosen in the settings. Text missing in a translation appears in English.
- Plural forms and placeholders follow the rules of each language, so translators can reorder sentences.
- Not translated: commands, their arguments and placeholders (they are input and stand in configuration files), paths and file names, your own texts such as toolbar buttons, named filters and presets, and texts that Windows supplies, such as file types and system error messages.

## Later

- Archives as folders (zip, 7z, tar) with pack and unpack jobs.
- Remote locations (SFTP, FTP, WebDAV, cloud storage).
- Sync jobs, a job journal, hash verification and job priorities.
- Taking over Win+E.
- Linux and macOS: platform layer, recycle bin, clipboard, drag & drop, single instance, icons, permissions column.

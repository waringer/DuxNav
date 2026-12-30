English | [Deutsch](../de/contextmenu.md)

# Context menu

You can add your own entries to the context menus of DuxNav, for example “Convert to PNG” for images or “Open in VS Code” for source files. You manage them on the page “Context menu” of the [Settings panel](settings.md#the-settings-panel) or in `contextmenu.json`.

Your own entries look the same in every [language](language.md), as they are written in the file. The exception is an entry with the text and command of an entry of the default toolbars: DuxNav shows it translated.

## Where your entries appear

Your entries appear after a separator below DuxNav's own entries and before the entries of Windows, in these menus:

| Menu | Entries shown | The command acts on |
|---|---|---|
| Entry in the list (right click, Shift+F10) | Entries that match every selected entry, or the clicked entry without a selection | The selected entries |
| Free space in the list | Entries for folders | The current folder |
| Node in the folder tree | Entries for folders, on real folders, drives, shares and favorites | The node |
| Segment of the path bar | Entries for folders, except “This PC” and servers | The segment |
| Hits in search results | As for entries in the list; patterns check the name | The hits |

The Recycle Bin shows no entries of your own. An entry is greyed out when its command has nothing to do there. An entry with exactly one command line that already holds shows a check mark, as in the toolbars, see [Check marks and pressed buttons](toolbars.md#check-marks-and-pressed-buttons).

On the free space, `{file}` is the current folder, `{name}` its name and `{dir}` its parent. In the tree and the path bar `{file}` is the node or segment; the selection in the lister does not count. See [Placeholders](commands.md#placeholders).

The “This PC” node in the tree, the “This PC” segment of the path bar and the free space of the This PC view also show Windows' entries for “This PC”, such as “Manage”, “Map network drive…” and “Properties”.

## The Context menu page

`Settings PAGE=contextmenu` or a click on “Context menu” in the page list opens the page. It works like the [Toolbars page](toolbars.md#the-toolbars-page): the same table, keys, editing, dragging and [command list](toolbars.md#command-list).

- The **table** shows the entries in the order of the file, submenu entries indented below. Columns: Name, Kind, For, Command, Icon. Entries with a submenu can be [collapsed](toolbars.md#collapsing); when the panel opens, they are collapsed.
- **For** says for what a top-level entry appears: “Files” (all files), patterns such as “*.jpg *.webp”, with “, folders” for folders too, “Folders” (folders only) or “Nothing”.
- **Fields** when editing: Text, Icon, Tip and Command; a submenu has Text and Icon. Top-level entries also have their filter:
  - **Files** (switch): show the entry for files.
  - **Patterns:** name patterns separated by spaces, such as `*.jpg *.png`; empty means every file. Patterns with spaces go in quotes.
  - **Folders** (switch): show the entry for folders and drives as well.
- **New entries** (Ins): Item, Submenu or Separator. New top-level entries apply to every file.
- **Dropping a file or folder** onto the table adds an entry for it: a program (`.exe`, `.com`, `.bat`, `.cmd`) becomes `Run PATH=… {selpaths}` and starts with the entries the menu was opened for; another file becomes `Open PATH=…`, a folder `Go PATH=…`.
- If a top-level entry is moved into a submenu, its filter is dropped; the status line says so.

## contextmenu.json

The entries are stored in `contextmenu.json` in the [configuration folder](configuration.md). Without the file there are no entries of your own. DuxNav reads it at start and after every change; the next menu you open shows the new state. The page writes the file when you change something there; otherwise DuxNav never writes it.

```jsonc
{
  "$schema": "./schemas/contextmenu.schema.json",
  "version": 1,
  "entries": [
    { "text": "Convert to PNG", "icon": "tabler:photo", "match": ["*.jpg", "*.webp"],
      "command": "Run EACH PATH=magick.exe {file} {dir}\\{name}.png" },
    { "text": "Open in VS Code", "folders": true, "match": ["*.go", "*.md"],
      "command": "Run PATH=code.exe {selpaths}" },
    { "separator": true },
    { "text": "Git", "folders": true, "match": [], "menu": [
      { "text": "Log", "command": "Run PATH=cmd.exe DIR={file}" } ] }
  ]
}
```

- **Fields** as for the entries of a [dropdown menu](toolbars.md#dropdown-buttons): `text` (required), `icon`, `tip`, `command` (one line or a list as a [command sequence](toolbars.md#command-sequences)), `menu` (a submenu) or `separator`.
- Only on the top level:
  - **`match`:** a list of name patterns for files, with wildcards (`*.jpg`, `a?.txt`) or as a regular expression with `re:`; case does not matter. Without `match` every file matches; `[]` matches no file.
  - **`folders`:** `true` also shows the entry for folders and drives; default `false`.
- Add the `"$schema"` line yourself until the page writes the file for the first time; editors such as VS Code then suggest fields, commands and icons.

**Errors** are listed in the “Configuration” dialog at start and in a “Context menu” dialog after a change, for example `entry 2 (Convert): match: "re:(": invalid regular expression …`. Faulty entries are left out, the rest apply. If the file cannot be read, there are no entries of your own at start (after a change the previous entries stay) and editing on the page is off.

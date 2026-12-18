English | [Deutsch](../de/favorites.md)

# Favorites

Favorites are folders you reach quickly: from the menu of ★ in the path bar, from the group “Favorites” at the top of the folder tree, and from the “Go to” toolbar menu. The command `Favorite` is in [Commands](commands.md#favorites-and-menus).

## Adding and removing

- **Ctrl+D** or a right click on ★ adds the current folder to the favorites, or removes it if it is one already. ★ is filled while the current folder is a favorite.
- In the folder tree, Ctrl+D or the node's context menu does the same for the node; Del removes a favorite node.
- In the tree you can rename a favorite with F2, move it with the context menu (“Move up”, “Move down”) and give it an icon (“Change icon…”).
- A favorite whose folder is missing (for example an unplugged drive) is shown in the tree as missing.

## The Favorites page

“Manage favorites…” in the menu of ★, the command `Favorite MANAGE` or `Settings PAGE=favorites` open the last page of the [Settings panel](settings.md#the-settings-panel). The cursor is on the favorite of the current folder, if it is one.

- The **table** lists the favorites in their order, with Name (with icon) and Path. It follows at once when favorites are added or removed via ★ or the tree.
- **Missing folders** are shown in red, with “Error: Not found” in the details. DuxNav checks this in the background when the page opens, each favorite on its own, so a server that does not answer does not hold up the others. Missing also means a drive that is not plugged in or a server that cannot be reached.
- **Details** below the table show Name, Path and Icon.
- **Typing** filters by name and path; Esc first clears the filter, then closes the panel.

| Key / mouse | Effect |
|---|---|
| Enter, F2, double click | Edit the fields of the row |
| Ins | New favorite after the cursor row |
| Del | Remove the favorite, without a question |
| Alt+↑, Alt+↓, dragging | Move the favorite |
| Shift+F10, right click | Context menu: “Move up”, “Move down”, “Remove”, “Edit”, “Open”, “New” ▸ “Favorite” |

These keys are the same as on the pages “Toolbars” and “Context menu” and can be rebound in the area “Menus” (see [Custom keys and clicks](keymap.md)).

**Editing:** Tab / Shift+Tab or a click switch between the fields and accept the current one; Enter accepts, Esc discards the open field. A reason next to a field says what is wrong; the field stays open.

- **Name:** empty restores the folder name.
- **Path:** a full path (`D:\Projects`, `\\server\share`, `This PC`), also in quotes. Not allowed: empty, relative, or a folder that already is a favorite. While you type, a list suggests subfolders (↓ ↑ choose, Tab or Enter take, Ctrl+Space opens it). If the name was the folder name, it follows the new path. A folder that does not exist is still accepted, but the row turns red.
- **Icon:** empty for the folder's own icon, `tabler:<name>` for a built-in icon, or `<file>,<index>` for an icon from an `.ico`, `.exe` or `.dll` file. Ctrl+Space or “...” opens the icon panel next to it.

**A new favorite** (Ins, or “New” ▸ “Favorite”) starts as a draft with the focus in Path. Enter accepts it once it has a folder that is not a favorite yet; an empty name becomes the folder name. Esc discards the draft. Switching pages or closing the panel accepts it like Enter.

**Open** in the context menu opens the folder in the active lister and closes the panel.

The search of the Settings panel finds favorites by name and path.

## favorites.json

The favorites are stored in `favorites.json` in the [configuration folder](configuration.md), in their order: `name`, `path` and, if chosen, `icon`. DuxNav writes the file after every change. Changes made to the file from outside are read at the next start.

```json
{
  "version": 1,
  "items": [
    { "name": "Projects", "path": "D:\\Projects" },
    { "name": "Downloads", "path": "C:\\Users\\me\\Downloads", "icon": "tabler:download" }
  ]
}
```

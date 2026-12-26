English | [Deutsch](../de/theme.md)

# Themes and icons

DuxNav comes with the themes “Dark” and “Light”; “System” follows the Windows app mode. You choose the theme on the page “Appearance” of the [Settings panel](settings.md#appearance) or with [`Settings appearance.theme`](settings.md#changing-settings-by-command). Your own themes change colors and the icons of the interface.

## Theme files

Your own themes live in the [configuration folder](configuration.md) under `themes/<folder>/theme.json`; DuxNav creates `themes` on start. The folder name is the value for `appearance.theme`. The names `system`, `dark` and `light` are reserved and such folders are skipped.

A theme file lists only the colors that differ from its base, and the [icons](#icons) it replaces:

```jsonc
{
  "$schema": "../../schemas/theme.schema.json",
  "version": 1,
  "name": "Mine",        // name on the page "Appearance"; without it the folder name
  "base": "light",       // "dark" (default) or "light"
  "colors": {
    "fgDir": "#c00000",
    "overlay": "#00000060"
  },
  "icons": {
    "nav.favorite": "tabler:heart",
    "tab.close": "icons/close.svg"
  }
}
```

- **Colors** are `#rrggbb` or `#rrggbbaa` (with opacity). The schema `schemas/theme.schema.json` lists all tokens with the Dark value as an example.
- **Changes apply at once:** new, deleted or renamed theme folders appear in the list right away, and changes to the chosen theme show immediately in the main and job windows.
- **Errors:** unknown tokens and fields and values that are not colors are skipped (the base color applies there), and a dialog lists them. If the file is not valid JSON, is missing or has an unknown `base`, the colors stay as they were and a dialog says why. Only errors of the chosen theme show a dialog; the others are written to the log and appear when you choose that theme.

### Color tokens

| Token | Used for |
|---|---|
| `bg` | Background of lists, tree and panels |
| `bgAlt` | Background of every second row |
| `bar` | Toolbars, column header, tab bars, status bar, menus |
| `barHover` | Bar or button under the mouse |
| `barPressed` | Button while pressed or while its menu is open |
| `border` | Lines between and around areas |
| `sel` | Selected rows of the active lister |
| `selInactive` | Selected rows of the inactive lister |
| `cursor` | Frame of the cursor row |
| `cursorInactive` | Frame of the cursor row of the inactive lister |
| `fg` | Text and single-color icons |
| `fgDim` | Secondary text, hidden files |
| `fgDir` | Folder names |
| `fgOff` | Disabled controls |
| `accent` | Highlights: focus, default button, job progress |
| `contrastFg` | Text on the accent color |
| `error` | Error texts and marks |
| `attention` | A tab with a waiting [question](interface.md#questions-in-a-tab) |
| `meterBg` | Level meter, empty part |
| `meterFull` | Level meter above 90 % |
| `graph` | Background of a job's throughput graph |
| `graphGrid` | Grid lines of the throughput graph |
| `overlay` | Veil behind dialogs; usually translucent (`#rrggbbaa`) |
| `hover` | Over the entry under the mouse (lists, tree); usually translucent |

## Icons

`icons` replaces single interface icons. Each value is either

- `tabler:<name>`: another built-in [Tabler](https://tabler.io/icons) icon, for example `tabler:heart` (the same names as for toolbar buttons), or
- an SVG file in the theme folder, as a relative path with `/` (for example `icons/close.svg`, at most 256 KB).

Icons are single-colored and drawn in the theme's colors; colors in the SVG are ignored. An SVG that cannot be read or draws nothing is reported, and the built-in icon stays. Filters, masks and text in an SVG are not drawn. Changes to SVG files directly in the theme folder apply at once; files in subfolders when `theme.json` is saved or DuxNav restarts.

Toolbar buttons, favorites and file icons have icons of their own and do not follow `icons`.

The IDs name the element the icon belongs to; the schema suggests them with the built-in icon.

| ID | Built-in |
|---|---|
| `nav.back`, `nav.forward`, `nav.up` | `tabler:arrow-left`, `arrow-right`, `arrow-up` |
| `nav.refresh` | `tabler:refresh` |
| `nav.favorite`, `nav.favorite.on` | `tabler:star`, `star-filled` |
| `tab.new`, `tab.close` | `tabler:plus`, `x` |
| `tab.scroll.left`, `tab.scroll.right` | `tabler:chevron-left`, `chevron-right` |
| `tab.locked`, `tab.locked.soft` | `tabler:lock`, `lock-open` |
| `tab.question` | `tabler:help-circle` |
| `tree.collapsed`, `tree.expanded` | `tabler:chevron-right`, `chevron-down` |
| `tree.group.favorites` | `tabler:star` |
| `tree.group.known` | `tabler:folders` |
| `tree.group.thispc` | `tabler:device-desktop` |
| `tree.group.network` | `tabler:network` |
| `tree.collapse.all` | `tabler:fold` |
| `tree.follow` | `tabler:current-location` |
| `tree.hide` | `tabler:layout-sidebar-left-collapse` |
| `crumb.separator` | `tabler:chevron-right` |
| `list.sort.asc`, `list.sort.desc` | `tabler:chevron-up`, `chevron-down` |
| `list.missing` | `tabler:folder-x` |
| `list.denied` | `tabler:lock` |
| `list.filter` | `tabler:alert-triangle` |
| `list.hardlink` | `tabler:link` |
| `location.search` | `tabler:search` |
| `job.up`, `job.down` | `tabler:arrow-up`, `arrow-down` |
| `job.start`, `job.cancel` | `tabler:player-play`, `x` |
| `job.grip` | `tabler:grip-vertical` |
| `settings.about` | `tabler:info-circle` |
| `settings.warning` | `tabler:alert-triangle` |
| `menu.check`, `menu.submenu` | `tabler:check`, `chevron-right` |
| `menu.scroll.up`, `menu.scroll.down` | `tabler:chevron-up`, `chevron-down` |
| `menu.open`, `menu.open.tab`, `menu.open.other` | `tabler:folder-open`, `browser-plus`, `layout-sidebar-right` |
| `menu.cut`, `menu.copy`, `menu.paste` | `tabler:scissors`, `copy`, `clipboard` |
| `menu.copy.other`, `menu.move.other` | `tabler:arrow-bar-right`, `arrow-bar-to-right` |
| `menu.rename` | `tabler:pencil` |
| `menu.delete`, `menu.delete.permanent` | `tabler:trash`, `trash-x` |
| `menu.restore`, `menu.recyclebin.empty` | `tabler:arrow-back-up`, `trash-x` |
| `menu.refresh` | `tabler:refresh` |
| `menu.copy.path` | `tabler:clipboard-text` |
| `menu.new.folder` | `tabler:folder-plus` |
| `menu.select.all` | `tabler:select-all` |
| `menu.tab.lock`, `menu.tab.duplicate`, `menu.tab.close` | `tabler:lock`, `copy`, `x` |
| `menu.favorite.add`, `menu.favorite.remove` | `tabler:star`, `star-off` |
| `menu.favorite.manage`, `menu.favorite.icon` | `tabler:settings`, `icons` |
| `menu.move.up`, `menu.move.down` | `tabler:arrow-up`, `arrow-down` |
| `menu.tree.hide` | `tabler:layout-sidebar-left-collapse` |
| `menu.group.one`, `menu.group.both` | `tabler:square`, `layout-columns` |
| `menu.view`, `menu.sort`, `menu.groupby` | `tabler:layout-grid`, `arrows-sort`, `layout-rows` |
| `menu.filter`, `menu.filter.clear` | `tabler:filter`, `filter-off` |
| `menu.search` | `tabler:search` |
| `menu.presets`, `menu.save` | `tabler:bookmark`, `device-floppy` |
| `menu.tab.groups` | `tabler:folders` |
| `menu.size` | `tabler:calculator` |
| `menu.expand`, `menu.collapse` | `tabler:chevron-right`, `chevron-down` |
| `menu.remove`, `menu.reset` | `tabler:x`, `arrow-back-up` |

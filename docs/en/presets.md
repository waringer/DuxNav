English | [Deutsch](../de/presets.md)

# View presets

A view preset is a named combination of view, columns (order and widths) and sort (all levels). It only acts when you apply it, and only on one tab: a tab never changes its view by itself, not even when entering a folder. The commands `Preset …` are in [Commands](commands.md#tabs-and-layout).

## Using presets

- **Apply:** “Presets” in the tab menu or the menu of the free space applies a preset to that tab. A toolbar button, a key or the command line (`Preset APPLY=<name>`) apply it to the current tab.
- **Save:** “Presets” ▸ “Save as preset…” (`Preset SAVE`) saves view, columns and sort of the tab under a name. The checkboxes “View”, “Columns” and “Sort” (Alt+V, Alt+C, Alt+S) choose which parts the preset contains; at least one is needed. Parts that are missing stay as they are when the preset is applied. If a preset of that name exists, a note says so; “Save” again replaces it.
- **Rename and delete:** the submenus “Rename” and “Delete” in “Presets” (`Preset RENAME=<name>`, `Preset DELETE=<name>`, with a question).
- Presets apply to folders only. They are not available in the Recycle Bin, which has its own columns and sort.

## presets.json

The presets are stored in `presets.json` in the [configuration folder](configuration.md). The values are named as in the commands:

```json
{
  "$schema": "./schemas/presets.schema.json",
  "version": 1,
  "presets": [
    { "name": "Photos", "view": "large",
      "columns": [{"id": "name", "width": 320}, {"id": "modified"}],
      "sort": [{"by": "modified", "desc": true}, {"by": "name"}] },
    { "name": "By size", "sort": [{"by": "size", "desc": true}] }
  ]
}
```

| Field | Values |
|---|---|
| `name` | Name of the preset, required and unique (case does not matter) |
| `view` | `details`, `list`, `medium`, `large` (as for `Set VIEW`) |
| `columns` | Columns in their order: `id` as for `Column` (`name`, `size`, `type`, `modified`, `created`, `ext`, `attr`), `width` in dp, default width without it. `name` always comes first |
| `sort` | Up to three levels: `by` as for `Set SORT`, `desc` for descending |

- At least one of `view`, `columns` and `sort` must be present.
- Changes to the file apply at once. DuxNav rewrites the file when you save, rename or delete a preset; comments are lost.
- **Errors:** the file is checked strictly. An unknown field or value, a duplicate name, column or sort level, a negative width or more than three levels make the whole file unusable, and a dialog says why. At start there are then no presets (the menu says “Presets cannot be read”); if the file breaks while DuxNav runs, the previous presets can still be applied, but saving, renaming and deleting are locked until the file can be read again.

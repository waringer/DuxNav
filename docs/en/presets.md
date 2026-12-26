English | [Deutsch](../de/presets.md)

# View presets

A view preset is a named combination of view, columns (order and widths), sort (all levels) and [grouping](grouping.md). It only acts when you apply it, and only on one tab: a tab never changes its view by itself, not even when entering a folder. The commands `Preset …` are in [Commands](commands.md#tabs-and-layout).

## Using presets

- **Apply:** “Presets” in the tab menu or the menu of the free space applies a preset to that tab. A toolbar button, a key or the command line (`Preset APPLY=<name>`) apply it to the current tab.
- **Save:** “Presets” ▸ “Save as preset…” (`Preset SAVE`) saves view, columns, sort and grouping of the tab under a name. The checkboxes “View”, “Columns”, “Sort” and “Group” (Alt+V, Alt+C, Alt+S, Alt+G) choose which parts the preset contains; at least one is needed. Parts that are missing stay as they are when the preset is applied. If a preset of that name exists, a note says so; “Save” again replaces it.
- **Rename and delete:** the submenus “Rename” and “Delete” in “Presets” (`Preset RENAME=<name>`, `Preset DELETE=<name>`, with a question).
- **Places:** a preset applies to the kind of place where it was saved: folders, Recycle Bin, search results or This PC, each with the columns, sorts and groupings of that place. The submenu “Presets” lists only the matching presets; another one applied with `Preset APPLY` says which place it is for. In the Recycle Bin, in search results and in This PC a preset acts on all tabs there, because they share columns, sort and grouping; the view changes only in the tab itself.
- **Grouping:** with “Group”, a preset also remembers that the tab is not grouped, and then removes a grouping when it is applied. Which groups are collapsed is not stored.
- With the columns, a preset also remembers the [fill column](interface.md#columns-and-sorting): which column fills the width, or that none does.

## presets.json

The presets are stored in `presets.json` in the [configuration folder](configuration.md). The values are named as in the commands:

```json
{
  "$schema": "./schemas/presets.schema.json",
  "version": 1,
  "presets": [
    { "name": "Photos", "view": "large",
      "columns": [{"id": "name", "width": 320}, {"id": "modified"}],
      "sort": [{"by": "modified", "desc": true}, {"by": "name"}], "group": "modified" },
    { "name": "By size", "sort": [{"by": "size", "desc": true}] },
    { "name": "Drives", "location": "thisPC", "fill": "used",
      "columns": [{"id": "name"}, {"id": "free"}, {"id": "used"}],
      "sort": [{"by": "free", "desc": true}] }
  ]
}
```

| Field | Values |
|---|---|
| `name` | Name of the preset, required and unique (case does not matter) |
| `location` | Where the preset applies: `folders` (also when missing), `recycleBin`, `search`, `thisPC` |
| `view` | `details`, `power`, `list`, `medium`, `large`, `xlarge`, `huge` (as for `Set VIEW`) |
| `columns` | Columns in their order: `id` as for `Column`, only columns of the place (folders: `name`, `size`, `type`, `modified`, `created`, `ext`, `attr`, `links`), `width` in dp, default width without it. `name` always comes first |
| `fill` | The column that fills the width (as for `Column FILL`): a column from `columns` or `name`, `none` for none. Only together with `columns`. Without it (older presets), the tab keeps its fill column if the preset shows it |
| `sort` | Up to three levels: `by` as for `Set SORT`, only sorts of the place, `desc` for descending |
| `group` | The column to group by, as for `Set GROUP`, only [groupings of the place](grouping.md#groups-per-column); `none` for no grouping. Without it, the tab keeps its grouping |

- At least one of `view`, `columns`, `sort` and `group` must be present.
- Presets without `location` apply to folders. Names are unique across all places.
- Changes to the file apply at once. DuxNav rewrites the file when you save, rename or delete a preset; comments are lost.
- **Errors:** the file is checked strictly. An unknown field or value (also a column, sort or grouping the place does not have), a duplicate name, column or sort level, a negative width or more than three levels make the whole file unusable, and a dialog says why. At start there are then no presets (the menu says “Presets cannot be read”); if the file breaks while DuxNav runs, the previous presets can still be applied, but saving, renaming and deleting are locked until the file can be read again.

English | [Deutsch](../de/filter.md)

# Filter

Besides the [quick filter](interface.md#quick-filter) (just type in the list), each tab can have an extended filter by name, extension, size, attributes and dates. It stays when you change folders. You set it with the “Filter” panel, the command `Filter` or a named filter. The criteria and their syntax are listed under [Filter values](commands.md#filter-and-search).

## The Filter panel

**Ctrl+Shift+F** (`Filter PANEL`) opens a panel below the tab's list.

- **Fields:** Name, Extensions, Size, Attributes, Modified and Created, with the same syntax as the criteria of `Filter` (`NAME`, `EXT`, `SIZE`, `ATTR`, `MODIFIED`, `CREATED`); below them Show (All · Files · Folders). A line shows the syntax of the field with the focus.
- **Changes apply at once.** An invalid value changes nothing; the field shows the reason after Enter or Tab. An empty field removes its criterion.
- **“Filters ▾”** applies a [named filter](#named-filters), saves the current filter as one (“Save as named filter…”), renames or deletes named filters.
- **“Clear”** empties all fields and removes the filter and the quick filter (`Filter CLEAR`); the panel stays open.
- **Keys:** Tab / Shift+Tab go through the fields and buttons; in Show ← → choose. Enter goes to the list and leaves the panel open. Esc or × closes the panel; the filter stays.
- The panel belongs to the tab and stays open when you change folders. Only one of the panels “Filter” and “Search” is open at a time.

While a filter is active, the status bar shows it; its menu offers the named filters and “Save filter as…”.

## Named filters

A named filter is an extended filter with a name. `Filter PRESET=<name>` applies it; the tab menu (“Filter”), the filter button in the status bar and “Filters ▾” in the panel offer them too, with a check mark at the one that matches the tab's filter.

Applying copies the criteria into the tab. As long as the tab's filter matches a named one, the status bar shows its name (“Filter: Photos ▾”).

### filters.json

The named filters are stored in `filters.json` in the [configuration folder](configuration.md). `filter` has the same keys as the criteria of `Filter`, in capitals, with the same values:

```json
{
  "$schema": "./schemas/filters.schema.json",
  "version": 1,
  "filters": [
    { "name": "Photos", "filter": { "EXT": "jpg,jpeg,png", "SIZE": ">100KB" } },
    { "name": "This week", "filter": { "MODIFIED": "<7d", "SHOW": "files" } }
  ]
}
```

- A filter needs a unique `name` and at least one criterion (`SHOW: "all"` alone does not count). The menus list the filters by name.
- Changes to the file apply at once; tabs keep the filter they have. When you save, rename or delete, DuxNav rewrites the file sorted by name.
- **Errors:** the file is checked strictly. An unknown field or criterion, or an empty or invalid value makes the whole file unusable, and a dialog names filter and reason, for example `filter "Photos": SIZE: invalid size "x"`. At start there are then no named filters (the menus say “Filters cannot be read”); if the file breaks while DuxNav runs, the previous filters stay usable, but saving, renaming and deleting are locked until the file can be read again.

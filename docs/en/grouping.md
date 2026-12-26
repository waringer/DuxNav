English | [Deutsch](../de/grouping.md)

# Grouping

A tab can show its entries in groups, each with a header that gives its name and the number of entries, for example all pictures under “JPG File (12)”. The commands `Set GROUP` and `Group` are in [Commands](commands.md#view).

## Switching it on and off

- **Tab menu** and the menu of the free area: “Group by” with the columns and “None”; the check mark shows the current choice.
- **Column header:** right click, “Group by this column”; chosen again, it removes the grouping.
- **Command:** `Set GROUP=type` or `Set GROUP=none`, also for keys and toolbars.

All views show groups except List. In the icon views each group starts a new row of tiles. In List “Group by” is greyed out; the tab remembers its grouping and shows it again in the other views.

## Groups per column

| Column | `GROUP=` | Groups |
|---|---|---|
| Name | `name` | “Other” (special characters), “0–9”, then one per first letter (Ä under A) |
| Type | `type` | “Folders”, then one per type; in This PC one per kind of drive |
| Extension | `ext` | “Folders”, “No extension”, then one per extension |
| Size | `size` | “Folders”, “Empty”, “Up to 16 KB”, “16 KB – 1 MB”, “1 – 128 MB”, “128 MB – 1 GB”, “1 – 4 GB”, “Over 4 GB” |
| Modified, Created | `modified`, `created` | [Date steps](#date-steps) |
| Date deleted | `deleted` | [Date steps](#date-steps); only in the Recycle Bin |
| Original location | `origin` | One per original location; only in the Recycle Bin |
| Folder | `folder` | One per folder; only in search results. “Folder of the search” is the folder the search started in |
| File system | `fs` | One per file system; only in This PC. “Not ready” for drives without a medium |

The other columns cannot be used for grouping. This PC can be grouped only by name, type and file system.

### Date steps

“Future” (from tomorrow), “Today”, “Yesterday”, “Earlier this week”, “Last week”, “Earlier this month”, “Last month”, “Earlier this year”, “Last year”, “Older” and “No date”. An entry is in the first step that fits: the day before yesterday is under “Earlier this week” if the week had already begun then, otherwise under “Last week”. Weeks begin on Monday.

At midnight the groups rearrange themselves. The setting “Dates in lists” changes only the columns, not the groups.

## Sorting

- Entries are sorted within their group. A click on a column header changes only the sort; the grouping stays.
- Grouped by name or date, folders are in the group of their letter or date, before the files. Grouped by type, extension or size, they have the group “Folders”, always at the top.
- Groups are in ascending order, date steps with the newest first. If the list is sorted by the column it is grouped by, the groups follow that direction: “Modified” ascending begins with the oldest.

## Working with groups

- The cursor skips the headers. The selection, Ctrl+A and PgUp / PgDn go across groups.
- In the icon views, ↑ and ↓ move by one row of tiles, also into the next group. If that row is shorter, the cursor goes to its last tile and returns to its column afterwards.
- A rubber band may start on a header. The middle click and the mouse buttons 4 and 5 act there as on the free area of the list.
- A large list shows its groups only once it is completely loaded and sorted.

## Collapsing and expanding

- **Mouse:** a click on a header collapses the group (▸) or expands it (▾). A right click opens a menu with “Collapse group” or “Expand group”, “Collapse all”, “Expand all” and “Group by”.
- **Command:** `Group COLLAPSE` collapses the group at the cursor, `Group COLLAPSE ALL` and `Group EXPAND ALL` act on all groups. `Group EXPAND` and `Group TOGGLE` reopen the group last collapsed at the cursor, as long as the cursor has not moved since. There is no default key; you can [assign one](keymap.md).
- **Selection:** entries in a collapsed group cannot be selected, and collapsing deselects them. Ctrl+A and all commands leave them out.
- **Cursor:** if it was in the group, it goes to the next visible entry, or to the last one before the group.
- **Number:** the header still counts all entries of the group. Collapsed entries do not count as filtered out.
- **Opening by itself:** a group opens when DuxNav has to show an entry in it: a new or renamed one, the result of a job, or one you jump to.
- **How long:** a group stays collapsed as long as the tab keeps its place and the column it is grouped by, also when it is reloaded or sorted differently. Another place, another column or a restart expands everything.

## Where it applies

The grouping belongs to the tab and is kept after a restart. Duplicated tabs, and tabs opened from a tab, take it over. In the Recycle Bin, in search results and in This PC it applies to all tabs there, like the sort. A [view preset](presets.md) can set or remove it.

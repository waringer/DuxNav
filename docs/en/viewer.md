English | [Deutsch](../de/viewer.md)

# Viewer

The viewer is a panel that shows the file at the cursor of the active lister: images as a picture, other files as text or hex. **F3** (command `Set VIEWER=toggle`, button “Viewer” in the default toolbar “View”) opens and closes it.

## What it shows

The viewer follows the cursor of the active lister. It waits until the cursor has stayed on a file for a moment, so that scrolling quickly does not load every file. If a network drive does not answer, files on other drives still appear.

- **Images** (JPEG, PNG, GIF (first frame), BMP, TIFF, WebP) are fitted into the panel and centered, never enlarged; photos from phones are turned the right way up. Below: name, size in pixels and file size. Files over 256 MB and images over 100 megapixels are not shown.
- **Text:** all other files are read as text, in a monospaced font, with tabs at 4 characters. The encoding is detected as in the [content search](search.md#content-search): a BOM (UTF-8, UTF-16 LE/BE), otherwise UTF-8 if valid, otherwise Windows-1252. Below: name, encoding, number of lines and size.
  - Large files are read only up to the setting “Text read at most” (default 1 MB); the info line then says how much is shown.
  - With “Wrap lines” (default on) long lines wrap at the width of the panel. Off, they continue to the right; Shift+mouse wheel, a horizontal wheel and a scroll bar at the bottom scroll sideways.
- **Hex:** 16 bytes per line with the offset, the bytes in two groups, and the characters in Windows-1252 (“.” for characters that cannot be printed). It shows the whole file, also a very large one, without waiting: only the visible part is read.
- **Folders opened as admin:** in a [folder opened as admin](interface.md#folders-without-access) the viewer reads with administrator rights, without another UAC prompt. Files that another program has locked stay unreadable there too.
- **Notes instead of errors:** folders, files that are only online (they are not downloaded), images that cannot be read, This PC and the Recycle Bin show a note in the panel.

The mouse wheel scrolls text and hex. The panel takes no focus and no keys; the list keeps the focus, also when you click the buttons. There is no zoom.

## Modes

The buttons **Auto**, **Text** and **Hex** at the right of the info line choose the mode; so do **Shift+F3** (`Set VIEWERMODE=cycle`, round) and `Set VIEWERMODE=auto|text|hex`.

| Mode | Shows |
|---|---|
| Auto | Images as a picture, binary files as hex, everything else as text. A file with a NUL byte in its first 8 KB counts as binary |
| Text | Every file as text, without detecting binary files (UTF-8 if valid, otherwise Windows-1252); control characters as “·” |
| Hex | Every file as hex |

The mode applies to all following files until you change it, and stays after a restart.

## Place

The setting “Place of the viewer” (page “Lister” of the [Settings](settings.md#viewer), `Settings viewer.position=…`) decides where the panel stands. The default toolbar “View” also has the submenu “Viewer position” in the menu of “Second lister”; the current place has a check mark.

| Place | `viewer.position` | Where |
|---|---|---|
| Below the lists | `bottom` (default) | A strip below the listers over the full width |
| Between the lists | `between` | Between the two listers: a column side by side, a strip one above the other. It takes its room equally from both listers; when it closes, they are as before. The divider before the viewer moves it, the one after it changes its size. With only one lister it stands below |
| Right of the lists | `right` | A column to the right of the listers |
| Left of the lists | `left` | A column between the folder tree and the listers |
| Instead of the other list | `other` | The window is split as for two listers, and the viewer takes the place of the other lister while it is open. The other lister cannot become active meanwhile; when the viewer closes, both listers are as before |

Drag the divider to change the size. Width (left, right) and height (below) are kept separately, and whether the viewer is open stays after a restart. When the panel changes size, the image scales at once and is drawn sharp at the new size shortly after.

## Settings

| Setting | Default | `settings.json` |
|---|---|---|
| Place of the viewer | Below the lists | `viewer.position` |
| Wrap lines | on | `viewer.wrap` |
| Text read at most | 1 MB (256 KB to 16 MB) | `viewer.textLimit` (KB) |

See [Settings → Viewer](settings.md#viewer).

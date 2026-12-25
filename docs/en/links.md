English | [Deutsch](../de/links.md)

# Links

What DuxNav does with hard links, symbolic links and junctions. Shortcuts (`.lnk`) are created with [`Clipboard PASTELINK`](commands.md#files) (Ctrl+Shift+V) or by dragging with Ctrl+Shift or Alt.

## Recognizing hard links

A file with hard links has several names, in one or more folders of the same drive. All names are equal; there is no original.

- **Mark:** a file with more than one name has a small chain at the bottom left of its icon, on each of its names (icon `list.hardlink`, see [Themes and icons](theme.md)).
- **Column “Links”** (“Hard links” in the column header menu, `Column SHOW=links`): the number of names of the file, `1` for ordinary files. Empty for folders, symbolic links, junctions and cloud files that are not on the disk. The column exists only in folders, not in the Recycle Bin or in search results, and it does not sort.
- Windows does not report the number when listing a folder, so DuxNav asks for it in the background, only for the rows you can see. Until the answer arrives, number and mark are missing. After 10 seconds a number counts as old and is asked again at the next redraw, since a new or deleted name in another folder changes nothing in this one. F5 asks again for all.

### Limits
- Network drives (shares, mapped drives) are not asked: empty column, no mark.
- FAT and exFAT drives have no hard links: every file shows `1`.

## Jumping

In the context menu of a single file or link:

- **Other hard links ▸:** the other names of the file as full paths, at most 20, then a grey entry “… N more”. A click shows the folder of that name with the cursor on it (`Open CONTAINING PATH=…`); Back returns. The names come with the link count; while it is not there yet, the submenu is missing. Only in folders, not in search results and not on network drives.
- **Go to link target** on a symbolic link or a junction, also in search results: opens the target folder, or shows the target file in its folder (`Open LINKTARGET`). A missing target is an error, and so is one such as `C:foo` without `\` after the colon.

## Creating hard links

A hard link is another name of the same file: it takes no space, and a change through one name shows under all of them.

- **Context menu:** “Paste as link ▸ Hard link” in the menu of the folder background, or “Paste as link into folder ▸ Hard link” in the menu of a folder, gives the files on the clipboard another name there (`Clipboard PASTELINK TYPE=hard`).
- **Dragging with the right mouse button:** “Create links here ▸ Hard links” in the menu after the drop, if all entries lie on the drive of the target folder.
- The new name is the name of the source; if it is taken, a number is added (“a (2).txt”) without asking.
- **Undo** removes only the new name; the file stays under its other names.
- If rights are missing in the target, the error question offers “Retry as admin”, as for other jobs.

### Limits
- Files only: a folder fails with “cannot create a hard link to a folder”.
- Within one drive only, otherwise “hard links only work within one drive”. FAT/exFAT and some shares have no hard links; Windows then reports an error.
- If only folders were copied or dragged, the entry is missing: when pasting only if they were copied in DuxNav (Ctrl+C or Ctrl+X), when dragging always. A clipboard from another program (Explorer) does not tell DuxNav what it holds; the entry is there, and the job reports folders as errors. With files and folders mixed, the files are linked and the folders reported as errors.
- Files dragged out of an archive program get no hard links.

## Creating symbolic links and junctions

A **symbolic link** points to a file or folder, also on another drive or a share. A **junction** points to a local folder and needs no special rights.

- **Context menu:** “Paste as link ▸ Symbolic link” or “▸ Junction” in the menu of the folder background (or “Paste as link into folder ▸ …” in the menu of a folder) creates links to the entries on the clipboard (`Clipboard PASTELINK TYPE=symbolic|junction`). The submenu also holds “Shortcut” and “Hard link”; “Paste as shortcut” (Ctrl+Shift+V) stays in the menu directly.
- **Dragging with the right mouse button:** “Create links here ▸” with “Shortcuts”, “Hard links”, “Symbolic links” and “Junctions”, as far as they fit.
- As with hard links, the link gets the name of the source, numbered if taken. **Undo** removes only the link; the content of the target stays.
- Menus create symbolic links with the full path of the source. With `RELATIVE` on the command they point relatively (`..\Data\a.txt`), as long as source and link lie on one drive; they stay valid when both are moved together.
- **Rights:** symbolic links need the Windows developer mode or administrator rights. Without either, the error question offers “Retry as admin”. The same applies when a job copies existing symbolic links or moves them to another drive; their target stays unchanged, also a relative one, which may then lead nowhere.

### Which entries appear
- “Hard link” is missing if only folders were copied or dragged, “Junction” if only files. When pasting, DuxNav knows this only for its own copy (Ctrl+C or Ctrl+X in DuxNav); otherwise all entries are there and the job reports what does not fit.
- When dragging, “Junctions” is also missing if a source lies on a network drive, “Hard links” if one lies on another drive.
- Files from an archive program get only “Shortcuts”.

### Limits
- Junctions only to folders and not to network folders; they may point to another local drive.
- Relative targets only with the command, not from the menus.
- Entries whose name [ends with a dot or a space](file-operations.md#names-that-end-with-a-dot-or-a-space) get no shortcuts (`.lnk`); a symbolic link to them works.

## Keeping hard links when copying

With the setting **“Keep hard links when copying”** (page “Jobs” of the [Settings panel](settings.md#jobs), `jobs.keepHardLinks`, off by default): if a job copies several names of the same file, for example a folder in which a file has two names, the file gets its content once in the target, and the second and every further name become hard links to that copy. Without the setting each name becomes a copy of its own.

- Applies to copying and to moving to another drive. Moving on the same drive only renames, and the links always stay.
- Conflicts in the target (Overwrite, Skip, Keep both) are resolved per name as usual. If the first name is skipped, the next one is copied and the others become links to it.
- If a file changes while its names are being moved, the names that follow are copied instead of linked.
- **Undo** removes all names created.

### Limits
- Only names copied by the same job: a name outside the selection is not linked, and separate jobs know nothing of each other.
- Only sources on local drives; from network drives DuxNav copies normally.
- If the target has no hard links (FAT/exFAT, some shares), DuxNav copies normally, without a message.
- With the setting, each source file is opened once more (without reading its content) to learn its link count and identity.

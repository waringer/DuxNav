English | [Deutsch](../de/file-operations.md)

# File operations

## Jobs

Copy, move, delete and recycle run as **jobs** in the background. Several jobs can run at the same time, and you keep working while they run. The status bar shows their progress and throughput.

DuxNav copies with its own engine: long paths work, links are copied as links, hard links can be kept (see [Links](links.md#keeping-hard-links-when-copying)), and several files are copied in parallel depending on the drive (SSD, hard disk, network).

Jobs that write to the same drive wait for each other in a **queue** and run in order; jobs to different drives run in parallel.

If you close DuxNav while jobs are running, it asks first.

## Job window

A job that takes longer than about a second gets a window of its own, as in Directory Opus. **Ctrl+J** or a click on the job display in the status bar opens it as well. The setting “Open job window” (page “Jobs” in [Settings](settings.md#jobs)) changes when the window opens by itself: never, at once, or after 1 (default), 3 or 10 seconds. A job that ends with errors always opens its window.

- **Progress:** current file (with several at once, the one that started first) and overall progress with bars, elapsed and remaining time, a throughput graph. Counting files and bytes runs ahead of the work, so the totals and the remaining time are known early, even for large trees.
- **Skip** skips the current file, **Pause** pauses and resumes, **Cancel** stops the job.
- **Queue** lists the jobs waiting for the same target drive, in the order they will run. Reorder them by dragging the handle or with Ctrl+↑ / Ctrl+↓, start one at once in parallel with ▶ (Ctrl+Enter), cancel one with × (Del). A paused job in the queue shows “Paused”: it keeps its place and stops when its turn comes; the jobs behind it wait until it is resumed or cancelled.
- **Errors** lists what failed once the job is done. **Retry failed** repeats only the failed entries in the same window, **Close** dismisses the job. If the tab still shows the target folder, the entries that worked this time are selected. After Ctrl+X the clipboard is cleared once everything cut has been moved, even if part of it needed “Retry failed”.

The window stays on top of DuxNav. Closing it only hides it; the job continues. Its position is saved. When a job ends, the window takes over the next waiting job.

Jobs can also be controlled without the window, with the command [`Jobs`](commands.md#jobs), for example `Jobs PAUSE` for all jobs. Keys in the job window are listed in [Keys and mouse](keyboard.md#job-window).

## Conflicts

If a file already exists at the destination, DuxNav asks: **Overwrite**, **Only if newer**, **Only if larger**, **Skip** or **Keep both**. “Do this for all further conflicts of this job” (Alt+A) applies the answer to the rest of the job.

**Overwrite** replaces the old file only once the new one is complete: DuxNav copies to a temporary file `<name>.~duxnav<n>` next to it and swaps the two in one step. If the copy fails or is cancelled, the old file stays as it was. If source and target turn out to be the same file (through a hard link, a junction or a share), or the source is a link that leads to the target, the job reports “source and target are the same file” and changes nothing. The same goes for a folder that is already at the target by another path (“source and target are the same folder”).

If DuxNav cannot tell whether they are the same file, for example because it may not read the target of a link or cannot reach its server, it asks: **Replace anyway**, **Retry**, **Retry as admin** (if access is missing), **Skip** (preselected), **Skip all** or **Cancel job**. If they are the same file after all, “Replace anyway” loses it. For ordinary files the question comes only if size and times are the same too.

If the target folder holds a file of that name which DuxNav may not see, the job reports “Access denied”; after [Retry as admin](#retry-as-admin) the usual conflict question follows. If DuxNav cannot look at the target for another reason, for example because the server cannot be reached, it asks like for any other error.

If the old file has access rights of its own (inheritance switched off or additional entries), the new one keeps them. If these rights cannot be read or do not let you write, DuxNav asks like for any other error. The owner is not carried over. A read-only file that cannot be replaced stays read-only.

Copying into the same folder creates “Name - Copy”.

## Moving to another drive

Moving to another drive copies first and then removes the source. DuxNav removes a source file only once its copy is written to the disk, not just to the cache, so many small files take somewhat longer. If the source changed since the copy started, it stays, and the job reports “source changed since the copy started; it was kept”. It also stays if DuxNav cannot tell whether it changed.

If a source file cannot be removed, for example because another program holds it, DuxNav checks it again before each further try, with “Retry” as well as with “Retry failed”. A file you edited meanwhile therefore stays. “Retry failed” then repeats the whole move, with the [conflict question](#conflicts) about the copy that is already there.

A folder cannot be copied or moved into itself, also not by way of a junction. If DuxNav cannot check this, it asks like for any other error instead of copying.

## Errors

If an entry fails, DuxNav asks at once: **Retry**, **Skip**, **Skip all** or **Cancel job**. The rest of the job keeps running meanwhile, also files that replace existing ones if the [conflict question](#conflicts) is already answered for all. On a hard disk, where files are copied one after another, the job waits for the answer.

Files that fail while a question is open wait for theirs. If you choose **Retry**, it applies to all of them, also to those that failed for another reason: they try again first, and DuxNav asks only about what still fails. If a running program blocks several files, for example, it is enough to close it and choose “Retry” once.

If a copy fails, DuxNav removes the incomplete file at once. **Retry** looks at the target again: if there is a file by now, for example from another program, the [conflict question](#conflicts) follows. If the incomplete file could not be removed, for example because the network was away, the question comes for that file too.

Conflict and error questions appear in the job window while the job has one. Otherwise they appear over the tab the job was started from, also after “Retry failed” (see [Questions in a tab](interface.md#questions-in-a-tab)).

## Retry as admin

When an operation fails with “Access denied”, the error question offers **Retry as admin**. This works for every file operation, including undo, and also if access to the source is missing, for example when you copy out of a [folder opened as admin](interface.md#folders-without-access). After you confirm the Windows UAC prompt, the rest of the job runs through an elevated helper process, and the job window shows “(admin)”.

The helper stays for 30 seconds after the last elevated job, and as long as a tab shows a folder opened as admin, so another “Retry as admin” within that time does not ask UAC again. The setting “Keep elevated helper after a job” (page “Jobs” in [Settings](settings.md#jobs)) changes this time. For a job, the helper works only in the folders that belong to that job; when copying, moving and deleting, of the sources only on the entries themselves. It does not follow a junction or link inside them, for example when creating a folder behind a junction: the job then reports an error. The link itself can still be renamed, moved and deleted.

- **Moved folders:** the helper works only where the paths of the job led when it started. If a folder of the job is moved, or replaced by a link, while a question is open, the job reports an error, also after “Retry”. Start the job again then. A drive letter mapped to another network share meanwhile is an exception (see [Limits](admin.md#limits)).
- **Network:** copies within one share run through your computer instead of only on the server and can take longer.
- **Copied links:** a junction or symbolic link copied this way does not count as created by an administrator for Windows. Specially protected programs do not follow it.
- **Moved files** keep their access rights on the same drive, so they can still be locked for you at the new place. Copies get those of the target folder.

More about this in [Administrator rights](admin.md).

## Undo

**Ctrl+Z** undoes the last 20 jobs:

| Job | Undo |
|---|---|
| Rename | Renames back |
| New folder, new file, new shortcut | Removes it |
| Move | Moves back to the old place |
| Copy | Moves the new copies to the recycle bin; where there is none, asks as for [Del](#delete) |
| Delete to the recycle bin | Restores at the old place, with the folder's permissions, as Explorer's “Restore” does |
| Restore from the recycle bin | Moves back to the recycle bin |
| [Grant access](interface.md#folders-without-access) | Takes the right back; asks first if the rights of your account on the folder changed since |

If an entry changed since the job, for example a copy you have edited meanwhile, undo asks first (“changed since the job”): **Skip** (preselected) leaves it as it is, **Undo anyway** takes it back all the same. If a step of the undo fails, **Retry failed** in the job window repeats it.

Entries deleted permanently and files that were overwritten cannot be restored.

## Rename and new folders

- **F2** renames in the list. F2 again selects name, extension or all. Tab and ↓ / ↑ accept and move to the next or previous entry (with several selected, only among the selected). Enter or a click outside accepts, Esc cancels.
- A **slow double click** on the name of a selected entry also renames, as in Explorer. The time window can be set or switched off in the panel “Settings”.
- **Ctrl+N** creates a new folder. `a\b` creates nested folders. “Multiple folders, one per line” (Alt+M) creates several at once; Shift+Enter then creates them. Ctrl+Enter creates the folder and opens it.
- Names apply as typed, including spaces at the start and end and a [dot or space at the end](#names-that-end-with-a-dot-or-a-space). Small brackets [mark such spaces](interface.md#spaces-in-names) while you type. With “Multiple folders”, lines that are empty or hold only spaces are skipped.
- Invalid names (forbidden characters, device names such as `CON`) and names that are empty or consist only of spaces are rejected before anything happens; the reason appears at the input, which stays open. A folder that already exists counts as created. If creating a folder fails in the job, the dialog comes back with the folder and the reason.
- For renaming many files by pattern see the panel “Rename” (Shift+F2).

## Delete

- **Del** moves the selection to the recycle bin. By default it does not ask; set “Moving to the recycle bin” to “Ask first” in the panel “Settings” if you want a confirmation.
- **Shift+Del** deletes permanently, always with a confirmation.
- **Without a recycle bin:** some places have none, for example WSL (`\\wsl.localhost`). There, Del first moves what it can to the recycle bin and then asks about the rest: **Delete permanently**, **Delete all permanently** (if more entries follow), **Skip** (preselected), **Skip all** or **Cancel job**. If you do not want the question, set “Deleting without a recycle bin” to “Without asking” in the panel “Settings”; Del then deletes such entries at once, and they cannot be restored.
- If an entry cannot be read, for example for want of access or because a server is away, and cannot be moved to the recycle bin either, DuxNav [asks](#errors) like for any other error.

## Names that end with a dot or a space

WSL, a NAS or other systems can create names such as `foo.` or `foo ` (with a space at the end), and so can DuxNav: [new names](#rename-and-new-folders) apply as typed. Windows itself often takes them for `foo`, and Explorer and many programs cannot open them.

In DuxNav a path always means exactly the entry it names, when listing, copying, moving, renaming and deleting as well as in the path bar, in favorites and in commands. If `C:\foo.` does not exist, DuxNav reports “Not found” and does not open `C:\foo` instead. A path with a dot or space too many at the end is therefore not found.

Some things go through the Windows shell, which cannot address such names, so they are limited. This also applies to entries inside a folder with such a name:

- **Recycle bin:** they can only be deleted permanently; Del asks as in places [without a recycle bin](#delete). If a folder cannot go to the recycle bin because of such a name inside it, the question names that entry.
- **Opening and starting** is refused, and the message says why; see below.
- **Context menu:** the entries of Windows are missing, DuxNav's own remain.
- **Dragging** with the mouse is not possible, also not between the listers.
- **Shortcuts** to such an entry are refused, because they would lead to `foo`. [Symbolic links](links.md#creating-symbolic-links-and-junctions) work.
- **Clipboard:** copy and paste in DuxNav works; Explorer may take a pasted `foo.` for `foo`.
- **Icons:** DuxNav shows the icon of the type, not one of the entry's own.

### Opening them anyway

If the setting “Opening names that end with a dot or a space” (page “Lister” in [Settings](settings.md#lister)) is “Start directly”, DuxNav starts the program itself, without the shell and with the exact path. This applies to double click, `Open`, `Run` and files dropped on a program, also if such a file is only a parameter or the target of a shortcut. All other files still open through Windows.

- **Not every program plays along:** some, for example Visual Studio Code, open `foo` even then, without a notice. DuxNav cannot detect that. Renaming the file is the safe way.
- **Not possible even then:** starting as administrator, batch files (`.bat`, `.cmd`), files without an extension, and types whose program only Windows can start, such as some store apps. The message names the reason.
- **Working folder:** no program can use a folder like `foo.` as its working folder. There, `Run` needs another one with `DIR=`.
- The Windows warning for files from the internet does not appear for files started directly.

## Recycle Bin

The Recycle Bin is a place in DuxNav like a folder. It shows Name, Original location, Date deleted, Size and Type, the most recently deleted entries first. It updates by itself when other programs change it.

- **Restore** (context menu, first entry) puts the selection back where it came from. Missing folders are created; if an entry of the same name is there, the conflict question appears. **Restore to other lister** puts it into the folder of the other lister instead. If an entry in the bin cannot be read, DuxNav [asks](#errors) like for any other error.
- **Dragging** entries out of the Recycle Bin with the left mouse button onto a folder in DuxNav restores them there. Dropped onto another program, nothing happens.
- **Del** and **Shift+Del** delete permanently, after a question that names the original name.
- **Empty recycle bin** is in the context menu of the free area in the Recycle Bin and of the tree node “Recycle Bin”.

## Clipboard

Ctrl+C, Ctrl+X and Ctrl+V (also Ctrl+Ins and Shift+Ins) copy, cut and paste files, in both directions with Explorer. **Ctrl+Shift+V** pastes shortcuts instead. “Paste as link ▸” in the context menu creates shortcuts, hard links, symbolic links or junctions (see [Links](links.md)).

Pasting text or an image from the clipboard creates `Clipboard.txt` or `Clipboard.png`.

Names with broken Unicode characters (half a surrogate pair), as some programs create them, survive copy, cut and paste as well as restoring from the Recycle Bin. For names that look like a variable, such as `%TEMP%.txt`, see [Placeholders](commands.md#placeholders).

## Drag & drop

### Into DuxNav

Drop files from Explorer or other programs onto the list, a folder row, a segment of the path bar, a tab or a node of the folder tree:
- Without a key, as in Explorer: move on the same drive, copy to another drive.
- **Shift** moves, **Ctrl** copies, **Ctrl+Shift** or **Alt** creates shortcuts.
- With the **right mouse button** a menu appears: copy, move, “Create links here ▸” (shortcuts, hard links, symbolic links, junctions, as far as they fit; see [Links](links.md)), cancel.

A drop runs as a normal job, with conflict questions and undo.

**Moving out of the temp folder:** files dragged from `%TEMP%`, as archive programs offer them, are first held in a folder of DuxNav's own, because their source may delete them at once. At the end of a move DuxNav removes only those originals that have not changed since the drop. What was changed, replaced or added there meanwhile stays, and the job reports it (“changed since the drop; it was kept”, “added since the drop; it was kept”), also if DuxNav cannot tell (“cannot tell whether it changed since the drop; it was kept”).

While dragging, the list and the tree scroll at their edge. Resting over a collapsed tree node expands it; resting over a background tab activates it.

### Out of DuxNav

Drag from the list (the selection, or the row under the pointer), the tree or the path bar into Explorer, other programs, or the other lister. Dragging with the right mouse button works too; as in Explorer, the context menu opens when you release the button.

From a [folder opened as admin](interface.md#folders-without-access), other programs get only the path and need rights of their own. Dropped in DuxNav, the job asks with [Retry as admin](#retry-as-admin).

### Onto programs

Drop files onto a program (`.exe`, `.com`, `.bat`, `.cmd`) or a shortcut to a program in the list to start it with the files as parameters (“Open with …”). A shortcut works as in Explorer: its own parameters come first, its working folder is used, and “Run as administrator” asks for UAC. With Ctrl or Shift the files are copied or moved into the folder instead.

Files dragged out of an archive program such as 7-Zip cannot be handed to a program; extract them first. For names that end with a dot or a space see [Opening them anyway](#opening-them-anyway).

### Links from a browser

Drag a link or the address from Chrome, Edge or Firefox onto a folder to create an internet shortcut `<page title>.url` there.

## Shell context menu

“Paste”, “Paste shortcut”, “Delete” and “Rename” from the Windows context menu run through DuxNav's own jobs instead of Windows.

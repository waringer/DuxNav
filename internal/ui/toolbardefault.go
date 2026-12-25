package ui

// defaultToolbars are the toolbars without toolbars.json: three in one
// row. Buttons without a text say what they do in their tip.
func defaultToolbars() []toolbarDef {
	return []toolbarDef{
		{Name: "Files", Buttons: defaultFilesBar()},
		{Name: "View", Row: rowSame, Buttons: defaultViewBar()},
		{Name: "Tools", Row: rowSame, Align: alignRight, Buttons: defaultToolsBar()},
	}
}

// defaultFilesBar are the buttons that work on the selection.
func defaultFilesBar() []toolButton {
	sep := toolButton{Separator: true}
	return []toolButton{
		{Text: "Copy", Icon: "tabler:arrow-bar-right", Tip: "Copy to the other lister", Command: cmdLines{"Copy"}, Menu: []toolButton{
			defItem("Copy to…", "Copy TO={prompt:Copy to}"),
		}},
		{Text: "Move", Icon: "tabler:arrow-bar-to-right", Tip: "Move to the other lister", Command: cmdLines{"Move"}, Menu: []toolButton{
			defItem("Move to…", "Move TO={prompt:Move to}"),
		}},
		{Text: "Rename", Icon: "tabler:pencil", Command: cmdLines{"Rename"}, Menu: []toolButton{
			defItem("Rename panel…", "Rename PANEL"),
			defItem("Rename panel with subfolders…", "Rename PANEL RECURSIVE"),
		}},
		{Text: "New Folder", Icon: "tabler:folder-plus", Command: cmdLines{"CreateFolder"}},
		{Text: "Delete", Icon: "tabler:trash", Tip: "Delete to the recycle bin", Command: cmdLines{"Delete"}, Menu: []toolButton{
			defItem("Delete permanently…", "Delete PERMANENT"),
			sep,
			defItem("Restore", "Restore"),
			defItem("Restore to other lister", "Restore OTHER"),
			sep,
			defItem("Open recycle bin", "Go RECYCLEBIN"),
			defItem("Empty recycle bin…", "Delete RECYCLEBIN"),
		}},
		sep,
		{Icon: "tabler:scissors", Tip: "Cut", Command: cmdLines{"Clipboard CUT"}},
		{Icon: "tabler:copy", Tip: "Copy to the clipboard", Command: cmdLines{"Clipboard COPY"}, Menu: []toolButton{
			defItem("Copy paths", "Clipboard COPYPATHS"),
			defItem("Copy names", "Clipboard COPYNAMES"),
		}},
		{Icon: "tabler:clipboard", Tip: "Paste", Command: cmdLines{"Clipboard PASTE"}, Menu: []toolButton{
			defItem("Paste shortcuts", "Clipboard PASTELINK"),
		}},
		sep,
		{Icon: "tabler:arrow-back-up", Tip: "Undo", Command: cmdLines{"Undo"}},
	}
}

// defaultViewBar are the buttons for what the listers show.
func defaultViewBar() []toolButton {
	sep := toolButton{Separator: true}
	return []toolButton{
		{Icon: "tabler:search", Tip: "Search this folder and below", Command: cmdLines{"Search PANEL"}, Menu: []toolButton{
			defItem("Stop search", "Search STOP"),
		}},
		{Icon: "tabler:filter", Tip: "Filter", Command: cmdLines{"Filter PANEL"}, Menu: []toolButton{
			defItem("Clear filter", "Filter CLEAR"),
			defItem("Save filter as…", "FilterPreset SAVE"),
		}},
		{Icon: "tabler:select-all", Tip: "Select", Menu: []toolButton{
			defItem("All", "Select ALL"),
			defItem("None", "Select NONE"),
			defItem("Invert", "Select INVERT"),
			sep,
			defItem("By pattern…", "Select PROMPT"),
			defItem("Deselect by pattern…", "Select PROMPT DESELECT"),
			sep,
			defItem("Same as other lister", "Select SAMEASOTHER"),
		}},
		{Icon: "tabler:layout-grid", Tip: "View", Menu: []toolButton{
			defItem("Details", "Set VIEW=details"),
			defItem("Power", "Set VIEW=power"),
			defItem("List", "Set VIEW=list"),
			defItem("Medium icons", "Set VIEW=medium"),
			defItem("Large icons", "Set VIEW=large"),
			defItem("Extra large icons", "Set VIEW=xlarge"),
			defItem("Huge icons", "Set VIEW=huge"),
			sep,
			{Text: "Sort by", Menu: []toolButton{
				defItem("Name", "Set SORT=name"),
				defItem("Size", "Set SORT=size"),
				defItem("Type", "Set SORT=type"),
				defItem("Modified", "Set SORT=modified"),
				defItem("Created", "Set SORT=created"),
				defItem("Extension", "Set SORT=ext"),
				sep,
				defItem("Reverse order", "Set SORTORDER=toggle"),
			}},
			{Text: "Columns", Menu: []toolButton{
				defItem("Size", "Column TOGGLE=size"),
				defItem("Type", "Column TOGGLE=type"),
				defItem("Modified", "Column TOGGLE=modified"),
				defItem("Created", "Column TOGGLE=created"),
				defItem("Extension", "Column TOGGLE=ext"),
				defItem("Attributes", "Column TOGGLE=attr"),
				sep,
				defItem("Reset", "Column RESET"),
			}},
			sep,
			defItem("Show hidden files", "Set HIDDEN=toggle"),
			defItem("Show system files", "Set SYSTEM=toggle"),
			sep,
			defItem("Save as preset…", "Preset SAVE"),
		}},
		{Icon: "tabler:calculator", Tip: "Calculate folder sizes", Command: cmdLines{"Sizes"}, Menu: []toolButton{
			defItem("Cancel", "Sizes CANCEL"),
			defItem("Automatic", "Set FOLDERSIZES=toggle"),
		}},
		sep,
		{Icon: "tabler:layout-sidebar-left-collapse", Tip: "Folder tree", Command: cmdLines{"Set TREE=toggle"}},
		{Icon: "tabler:layout-columns", Tip: "Second lister", Command: cmdLines{"Set DUAL=toggle"}, Menu: []toolButton{
			{Text: "Stacked", Icon: "tabler:layout-rows", Command: cmdLines{"Set HORIZONTAL=toggle"}},
			sep,
			defItem("This folder in other lister", "Go PATH={source} OTHER"),
			defItem("Other lister's folder here", "Go PATH={dest}"),
			sep,
			defItem("Copy tab to other lister", "Tab COPYTOOTHER"),
			defItem("Move tab to other lister", "Tab MOVETOOTHER"),
			sep,
			{Text: "Viewer position", Menu: viewerPlaceItems()},
		}},
		{Icon: "tabler:layout-sidebar-right", Tip: "Viewer", Command: cmdLines{"Set VIEWER=toggle"}},
		{Icon: "tabler:browser-plus", Tip: "Tabs", Menu: []toolButton{
			defItem("New tab", "Tab NEW"),
			defItem("Duplicate tab", "Tab DUPLICATE"),
			defItem("Close other tabs", "Tab CLOSEOTHERS"),
			sep,
			{Text: "Lock", Menu: []toolButton{
				defItem("Off", "Tab LOCK=off"),
				defItem("Locked", "Tab LOCK=locked"),
				defItem("Locked, changes allowed", "Tab LOCK=changes"),
			}},
			sep,
			defItem("Save tab group…", "TabGroup SAVE"),
			defItem("Save tab group of both listers…", "TabGroup SAVE BOTH"),
		}},
	}
}

// Programs of the default toolbars.
const (
	defPowerShell = `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe`
	defCmd        = `%SystemRoot%\System32\cmd.exe`
)

// defaultToolsBar are the buttons for places, programs, commands and
// settings.
func defaultToolsBar() []toolButton {
	sep := toolButton{Separator: true}
	return []toolButton{
		{Icon: "tabler:home", Tip: "Go to", Menu: []toolButton{
			{Text: "This PC", Icon: "tabler:device-desktop", Command: cmdLines{"Go THISPC"}},
			{Text: "Recycle bin", Icon: "tabler:trash", Command: cmdLines{"Go RECYCLEBIN"}},
			sep,
			defItem("Home", "Go PATH=~"),
			defItem("AppData", "Go PATH=%APPDATA%"),
			defItem("Local AppData", "Go PATH=%LOCALAPPDATA%"),
			defItem("Temp", "Go PATH=%TEMP%"),
			defItem("ProgramData", "Go PATH=%ProgramData%"),
			defItem("Program Files", "Go PATH=%ProgramFiles%"),
			defItem("Windows", "Go PATH=%SystemRoot%"),
			sep,
			{Text: "Favorites…", Icon: "tabler:star", Command: cmdLines{"Favorite MENU"}},
		}},
		// Programs by their full path: the shell looks for a bare name in
		// the working folder first, so a file there would start instead.
		// DIRECT (wt.exe) searches PATH only. The folder is
		// only ever the working folder, as wt.exe splits its parameters at
		// semicolons and explorer.exe at commas.
		{Icon: "tabler:brand-powershell", Tip: "PowerShell here", Command: cmdLines{"Run PATH=" + defPowerShell + " DIR={source}"}, Menu: []toolButton{
			defItem("Windows Terminal", "Run PATH=wt.exe DIRECT DIR={source} -d ."),
			{Text: "Command Prompt", Icon: "tabler:terminal-2", Command: cmdLines{"Run PATH=" + defCmd + " DIR={source}"}},
			sep,
			// Elevated, Windows starts both in System32, whatever DIR says.
			{Text: "PowerShell as administrator", Icon: "tabler:shield", Command: cmdLines{"Run PATH=" + defPowerShell + " ADMIN"}},
			{Text: "Command Prompt as administrator", Icon: "tabler:shield", Command: cmdLines{"Run PATH=" + defCmd + " ADMIN"}},
			sep,
			{Text: "Explorer", Icon: "tabler:folder", Command: cmdLines{`Run PATH=%SystemRoot%\explorer.exe DIR={source} .`}},
			{Text: "Notepad", Icon: "tabler:notebook", Command: cmdLines{`Run PATH=%SystemRoot%\System32\notepad.exe {file}`}},
		}},
		{Icon: "tabler:terminal-2", Tip: "Command line", Command: cmdLines{"CommandLine"}},
		{Icon: "tabler:settings", Tip: "Settings", Command: cmdLines{"Settings"}, Menu: []toolButton{
			{Text: "Keys and mouse buttons", Icon: "tabler:keyboard", Command: cmdLines{"Keymap"}},
			{Text: "Toolbars", Icon: "tabler:tools", Command: cmdLines{"Toolbars"}},
			defItem("Context menu", "Settings PAGE=contextmenu"),
			sep,
			{Text: "Light or dark", Icon: "tabler:palette", Command: cmdLines{"Settings appearance.theme=dark,light"}},
			sep,
			{Text: "About", Icon: "tabler:info-circle", Command: cmdLines{"About"}},
		}},
	}
}

// defItem returns a menu item with text running line.
func defItem(text, line string) toolButton {
	return toolButton{Text: text, Command: cmdLines{line}}
}

// viewerPlaceItems are the places of the viewer as menu entries of its
// button, labelled as in the settings panel.
func viewerPlaceItems() []toolButton {
	items := make([]toolButton, len(viewerPositions))
	for i, p := range viewerPositions {
		items[i] = defItem(viewerPositionLabels[i], "Settings viewer.position="+p)
	}
	return items
}

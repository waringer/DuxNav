package main

// names are the places that hold names instead of words: commands and
// their arguments, values as saved, keys and icons. They stay the same in
// every language, so the search for texts ends there, even where the
// window shows them.
var names = []sink{
	{modulePath + "/internal/app", "GroupLabel", 0},
	{modulePath + "/internal/i18n", "Languages", firstResult},
	{modulePath + "/internal/i18n", "Files.Tags", firstResult},
	{modulePath + "/internal/i18n", "Match", firstResult},
	{modulePath + "/internal/i18n", "File.Name", whole},
	// The mistakes in a file with translations are in English, as in the log.
	{modulePath + "/internal/i18n", "Problem.String", firstResult},
	{modulePath + "/internal/job", "Error.Path", whole},
	{modulePath + "/internal/command", "ArgSpec.Name", whole},
	{modulePath + "/internal/command", "ArgSpec.Values", whole},
	{modulePath + "/internal/command", "Spec.Name", whole},
	{modulePath + "/internal/ui", "binding.name", whole},
	{modulePath + "/internal/ui", "binding.line", whole},
	{modulePath + "/internal/ui", "Window.cmdError", 1},
	{modulePath + "/internal/ui", "Window.suggestValues", firstResult},
	{modulePath + "/internal/ui", "Window.runCommandOn", 2},
	{modulePath + "/internal/ui", "gesture", firstResult},
	{modulePath + "/internal/ui", "languageValue", firstResult},
	{modulePath + "/internal/ui", "settingDef.get", firstResult},
	{modulePath + "/internal/ui", "settingDef.set", 1},
	{modulePath + "/internal/ui", "settingDef.path", whole},
	{modulePath + "/internal/ui", "settingDef.values", whole},
	{modulePath + "/internal/ui", "toolButton.Command", whole},
	{modulePath + "/internal/ui", "toolButton.Icon", whole},
	{modulePath + "/internal/ui/uiicons", "FavoriteIcons", whole},
}

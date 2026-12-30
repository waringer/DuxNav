[English](../en/theme.md) | Deutsch

# Themes und Icons

DuxNav bringt die Themes „Dunkel“ und „Hell“ mit; „System“ folgt dem App-Modus von Windows. Das Theme wählt man auf der Seite „Darstellung“ des [Panels „Einstellungen“](settings.md#darstellung) oder mit [`Settings appearance.theme`](settings.md#einstellungen-per-befehl). Eigene Themes ändern Farben und die Icons der Oberfläche.

## Theme-Dateien

Eigene Themes liegen im [Konfigurationsordner](configuration.md) unter `themes/<ordner>/theme.json`; DuxNav legt `themes` beim Start an. Der Ordnername ist der Wert für `appearance.theme`. Die Namen `system`, `dark` und `light` sind vergeben; solche Ordner werden übergangen.

Eine Theme-Datei nennt nur die Farben, die von ihrer Basis abweichen, und die [Icons](#icons), die sie ersetzt:

```jsonc
{
  "$schema": "../../schemas/theme.schema.json",
  "version": 1,
  "name": "Mine",        // Name auf der Seite "Darstellung"; fehlt er, der Ordnername
  "base": "light",       // "dark" (Standard) oder "light"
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

- **Farben** sind `#rrggbb` oder `#rrggbbaa` (mit Deckkraft). Das Schema `schemas/theme.schema.json` nennt alle Tokens mit dem Wert von „Dunkel“ als Beispiel.
- **Änderungen wirken sofort:** Neue, gelöschte oder umbenannte Theme-Ordner erscheinen gleich in der Auswahl, und Änderungen am gewählten Theme zeigen sich sofort in Haupt- und Job-Fenstern.
- **Fehler:** Unbekannte Tokens und Felder und Werte, die keine Farbe sind, werden ausgelassen (dort gilt die Farbe der Basis), und ein Dialog nennt sie. Ist die Datei kein gültiges JSON, fehlt sie oder ist `base` unbekannt, bleiben die Farben, wie sie sind, und ein Dialog nennt den Grund. Per Dialog melden sich nur Fehler des gewählten Themes; die anderen stehen im Log und erscheinen, sobald man das Theme wählt.

### Farb-Tokens

| Token | Wofür |
|---|---|
| `bg` | Hintergrund von Listen, Baum und Panels |
| `bgAlt` | Hintergrund jeder zweiten Zeile |
| `bar` | Toolbars, Spaltenkopf, Tab-Leisten, Statusleiste, Menüs |
| `barHover` | Leiste oder Knopf unter der Maus |
| `barPressed` | Knopf, solange er gedrückt ist oder sein Menü offen ist |
| `border` | Linien zwischen und um Bereiche |
| `sel` | Ausgewählte Zeilen des aktiven Listers |
| `selInactive` | Ausgewählte Zeilen des inaktiven Listers |
| `cursor` | Rahmen der Cursorzeile |
| `cursorInactive` | Rahmen der Cursorzeile des inaktiven Listers |
| `fg` | Text und einfarbige Icons |
| `fgDim` | Nebentext, versteckte Dateien |
| `fgDir` | Ordnernamen |
| `fgOff` | Gesperrte Bedienelemente |
| `accent` | Hervorhebungen: Fokus, Standardknopf, Fortschritt von Jobs |
| `contrastFg` | Text auf der Akzentfarbe |
| `error` | Fehlertexte und -markierungen |
| `attention` | Ein Tab mit einer wartenden [Frage](interface.md#fragen-im-tab) |
| `meterBg` | Füllstandsanzeige, leerer Teil |
| `meterFull` | Füllstandsanzeige über 90 % |
| `graph` | Hintergrund der Durchsatz-Grafik eines Jobs |
| `graphGrid` | Gitterlinien der Durchsatz-Grafik |
| `overlay` | Schleier hinter Dialogen; meist durchscheinend (`#rrggbbaa`) |
| `hover` | Über dem Eintrag unter der Maus (Listen, Baum); meist durchscheinend |

## Icons

`icons` ersetzt einzelne Icons der Oberfläche. Jeder Wert ist eines von beiden:

- `tabler:<name>`: ein anderes mitgeliefertes [Tabler](https://tabler.io/icons)-Icon, z. B. `tabler:heart` (dieselben Namen wie bei Toolbar-Buttons);
- eine SVG-Datei im Ordner des Themes, als relativer Pfad mit `/` (z. B. `icons/close.svg`, höchstens 256 KB).

Die Icons sind einfarbig und werden in den Farben des Themes gezeichnet; Farben in der SVG zählen nicht. Eine SVG, die sich nicht lesen lässt oder nichts zeichnet, meldet ein Dialog, und es bleibt beim eingebauten Icon. Filter, Masken und Text in einer SVG zeichnet DuxNav nicht. Änderungen an SVG-Dateien direkt im Theme-Ordner wirken sofort, Dateien in Unterordnern erst, wenn `theme.json` gespeichert oder DuxNav neu gestartet wird.

Toolbar-Buttons, Favoriten und Datei-Icons haben eigene Icons und folgen `icons` nicht.

Die IDs nennen das Element, zu dem das Icon gehört; das Schema schlägt sie mit dem eingebauten Icon vor.

| ID | Eingebaut |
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

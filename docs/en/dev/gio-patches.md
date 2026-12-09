English | [Deutsch](../../de/dev/gio-patches.md)

# Patches to Gio

DuxNav uses [Gio](https://gioui.org) through a fork, included as the submodule `gio/`: repository `github.com/waringer/gio`, branch `DuxNav-Fixes`, wired up in `go.mod` with `replace gioui.org => ./gio`. The fork is upstream `main` (at `140e82ce`) plus the patches below.

The patches are independent of each other. Each fixes something DuxNav needs: a bug, a hang or a missing function. None of them has been reported upstream yet. Upstream tickets go to <https://todo.sr.ht/~eliasnaur/gio>, patches to the Gio mailing list on sourcehut.

| # | Commit | Package | Kind | Summary |
|---|---|---|---|---|
| 1 | `78140c01` | `text` | missing function | COLR color glyphs (emoji) are not drawn |
| 2 | `1f0d7589` | `widget` | missing function | CUA clipboard keys in the editor |
| 3 | `7a66994e` | `app` | bug, Windows | moving the mouse over a window takes the focus |
| 4 | `03f1b16b` | `app` | bug, Windows | typed spaces other than U+0020 are lost |
| 5 | `9c9f96a9` | `text` | bug | fonts with embedded black and white bitmaps show no text |

When the submodule is moved to a newer upstream, the patches are rebased onto it, and `go test` in `gio/` (packages `app`, `text`, `widget`) and in DuxNav must pass.

## 1. COLR color glyphs are drawn as blank space

**Files:** `text/colr.go` (new), `text/gotext.go`

**Symptom:** Emoji from fonts with a `COLR` table, such as Segoe UI Emoji on Windows, appear as empty space. Font selection and shaping work and the glyph has a width; it is just not drawn.

**Cause:** go-text returns color glyphs as `font.GlyphColor`, a paint tree of COLRv0/COLRv1. `shaperImpl.Shape` only handles `font.GlyphOutline` and `font.GlyphSVG`; `GlyphColor` ends in `default: continue`.

**Change:** a monochrome silhouette as a first step. `colrSilhouette` walks the paint tree (at most 32 levels deep) and collects the outlines of all layers into one `font.GlyphOutline`, which is drawn in the text color like any glyph. Fills, colors and gradients are ignored.
- Supported: `PaintColrLayersResolved`, `PaintColrLayers`, `PaintGlyph`, `PaintColrGlyph`, `PaintComposite` (backdrop and source), and the affine transforms `PaintTransform` and `PaintTranslate` with their `Var` variants.
- Not applied yet: scale, rotate and skew. Their child paints are still collected, so the glyph stays visible.

**Limits:** Emoji are recognizable as one-color shapes. ZWJ sequences such as 👨‍👩‍👧 are distorted, because scale, rotate and skew are missing. Flags show as letters (“DE”), as in Windows itself, because Segoe UI Emoji has no flags. Scrolling costs nothing measurable.

**Test:** none in the fork.

**Before reporting:** Upstream probably wants real color rendering; the silhouette could be offered as an interim step. Scale, rotate and skew should be added first, and a test with a small COLR font or a golden image is missing.

## 2. CUA clipboard keys in the editor

**File:** `widget/editor.go`

**Symptom:** On Windows, Ctrl+Insert (copy), Shift+Insert (paste) and Shift+Delete (cut) work in every input field. Gio's `widget.Editor` only knows Ctrl+C, Ctrl+V and Ctrl+X. Shift+Delete even deletes the character after the cursor instead of cutting the selection.

**Change:** two more key filters, `key.NameInsert` with `ModShortcut` and with `ModShift`. Ctrl+Insert copies, Shift+Insert pastes, Shift+Delete (Shift alone) cuts, through the same code as Ctrl+C/V/X. Without a selection, copy and cut do nothing.

**Test:** `TestEditorCUAKeys` in DuxNav (`internal/ui/cuakeys_test.go`), through `input.Router` and its clipboard, not the real one. It fails without the patch.

## 3. Windows: moving the mouse over a window takes the focus

**File:** `app/os_windows.go` (`pointerUpdate`)

**Symptom:** Two Gio windows that have a third Gio window as owner (in DuxNav: job windows): moving the mouse over the one without focus activates it. Moving back and forth makes the focus follow the mouse.

**Cause:** `pointerUpdate` calls `SetFocus` for every pointer event except `Leave` while the window has no focus, including plain moves. This was meant to get the focus back after a click. Every Gio window has its own thread, and `SetFocus` on another thread's window normally does nothing. With an owner on another thread, however, the input queues are attached, and `SetFocus` activates the window.

**Change:** `SetFocus` only on `pointer.Press`. Windows activates a window on click anyway.

**Test:** cannot be tested automatically (real windows on several threads); checked by hand.

## 4. Windows: typed spaces other than U+0020 are lost

**File:** `app/os_windows.go` (`windowProc`, `WM_CHAR`)

**Symptom:** A no-break space (U+00A0, typed with Alt+0160) does not arrive in any input field, nor does any other Unicode space such as U+2003 or the ideographic space U+3000 from an input method. Pasting them works.

**Cause:** `WM_CHAR` passes a character to the editor only if `unicode.IsPrint` accepts it. `IsPrint` lets only U+0020 through from the category Zs.

**Change:** a helper `isTextRune` with `unicode.IsGraphic`, which accepts all Zs spaces and still rejects control characters such as Tab, CR and Backspace (they arrive as keys).

Linux (`app/internal/xkb/xkb_unix.go`), macOS (`app/os_macos.go`) and JS (`app/os_js.go`) filter the same way and are not changed yet, because DuxNav does not run there; a report upstream should include them.

**Test:** `TestIsTextRune` (`app/textrune_windows_test.go`) fails with `IsPrint`. That Windows sends `WM_CHAR` with 0xA0 for Alt+0160 can only be checked by hand.

## 5. Fonts with embedded black and white bitmaps show no text

**Files:** `text/gotext.go` (`Shape`, `glyphOutline`, `imageBitmap`), `text/bitmap_test.go` (new)

**Symptom:** With Calibri, Cambria or Cambria Math (Windows) all text disappears: the glyphs have width and position but are not drawn.

**Cause:** These fonts have embedded black and white bitmaps (`EBLC`/`EBDT`) for all sizes. go-text returns their glyphs as `font.GlyphBitmap` with the outline in addition. `Shape` skips every bitmap glyph, and `Bitmaps` draws only PNG, JPG and TIFF, so neither path draws the glyph.

**Change:** The choice of the outline moves to `glyphOutline`. For a bitmap glyph that `Bitmaps` cannot draw and that has an outline, `Shape` uses the outline. PNG, JPG and TIFF bitmaps are still drawn by `Bitmaps`.

**Test:** `TestGlyphOutlineOfBitmapGlyph` (`text/bitmap_test.go`): the “H” of Calibri at 13 ppem is a bitmap glyph and gets an outline. Without Calibri the test is skipped; without the change it fails.

## Already upstream

- Font fallback by script (`SetScript`): Gio commit `3397eb8f`, ticket <https://todo.sr.ht/~eliasnaur/gio/711>.
- Deadlock when closing a window that is invalidated from another goroutine: Gio commit `1ee76820` (“app: don't deliver events after DestroyEvent”).

Gio's own file drops (`input.DropEvent` through `WM_DROPFILES`) are only switched on while a frame has a `transfer.TargetFilter` for `text/uri-list`. DuxNav registers none and uses its own OLE drop target (`internal/platform/dnd`).

## Candidates (not done)

Only patches that DuxNav really needs go into the fork. Cosmetic issues are only noted here.

**Windows error sound on Alt+letter:** Every Alt+letter plays the Windows default sound; the shortcuts themselves work. Alt+letter arrives as `WM_SYSKEYDOWN`, `TranslateMessage` makes a `WM_SYSCHAR` of it, Gio does not handle it, and `DefWindowProc` looks for a menu mnemonic, finds none without a menu bar, and beeps. A possible fix: handle `WM_SYSCHAR` in `windowProc` and return 0, except for Alt+Space (system menu).

<p align="center">
  <img src="internal/app/resources/icon.png" width="96" alt="Mory icon">
</p>

<h1 align="center">Mory</h1>

<p align="center">A calm, local writing space for macOS.</p>

<p align="center"><a href="README.zh-CN.md">简体中文</a></p>

Mory is a native macOS writing app for Markdown, MDX, and Feishu/Lark DocxXML documents. Your library stays on this Mac: no account or background server is required.

![Mory showing a document with tasks, highlighted Go code, a callout, a table, and an outline](resources/screenshots/mory-overview.png)

<details>
<summary>Watch Mory switch between Write, Source, Split, and Read</summary>

![Mory's four document modes in the native macOS app](resources/screenshots/mory-modes.gif)

</details>

## Highlights

- Four modes: **Write**, **Source**, **Split**, and **Read**; cycle with **Cmd+/**.
- Headings, lists, tasks, tables, code, LaTeX, callouts, columns, images, attachments, and document links.
- Static Docusaurus and MDX support. React components and JavaScript remain source text and are not executed.
- Folder cards and document previews, nested notes, search, favorites, batch actions, and a resizable sidebar.
- Full-width covers fixed above the scrolling document, with an offline gallery and local uploads.
- Persistent toolbar visibility, startup restoration, and Markdown/MDX/DocxXML creation preferences.
- Optional first-paragraph-to-title merging and automatic Chinese/Latin spacing in Write mode; selected-text web search with browser and search-engine preferences.
- The **yuluo** theme, custom CSS, light and dark appearance, and English and Simplified Chinese UI.
- Import files or folders; export Markdown, DocxXML, self-contained HTML, or PDF.

Open **Help → Open welcome guide** for the editor tour, or read the [English guide](internal/app/resources/welcome.md) and [Chinese guide](internal/app/resources/welcome.zh-CN.md). Use **Settings** to customize the editor, theme, and keyboard shortcuts.

## Native boards (development version)

In Write mode, choose **Drawing** from the insert menu to draw shapes, connected arrows, freehand strokes, text, and local images inside a document. Boards support selection, movement, resizing, rotation, ordering, duplication, undo/redo, and expanded editing. Drag corner handles to resize selected objects. Lines and arrows have draggable endpoints and interior nodes; drag a segment midpoint to add a bend. Text uses a nearby native input field with system input-method support, and imported images initially fit the visible canvas. The **Eraser** removes whole objects by clicking or dragging, with undo support. The board menu provides **Reset canvas** and **Canvas background**; resetting preserves the background, and both actions support undo.

Choosing **Drawing** from the insert menu or `/` opens the expanded editor immediately, with a centered tool strip and a subtle dot grid. Completed edits autosave; **Done**, **Collapse**, and **Back to document** save and return to a clean preview. Hover over the preview to reveal **Edit drawing** and a bottom-right resize handle. Drag the handle to change its document width and height; double-click the preview, or focus it and press Enter, to edit again. The editable Mory scene is embedded in its PNG resource, which travels with document copies and exports. Keep the original PNG: external image tools may remove its scene metadata when re-encoding it. HTML/PDF exports show a static preview. Boards use Mory's own scene format; Excalidraw file import and online collaboration are not supported. The implementation uses Go and native drawing without a WebView.

## Get started

Download **Mory 0.0.4** for your Mac:

| Mac | Installer |
| --- | --- |
| Apple Silicon (M-series) | [macOS arm64](https://github.com/yuluo-yx/mory/releases/download/v0.0.4/mory-0.0.4-macos-arm64.dmg) |
| Intel (x86_64) | [macOS amd64](https://github.com/yuluo-yx/mory/releases/download/v0.0.4/mory-0.0.4-macos-amd64.dmg) |

[Release notes](https://github.com/yuluo-yx/mory/releases/tag/v0.0.4) · [SHA-256 checksums](https://github.com/yuluo-yx/mory/releases/download/v0.0.4/SHA256SUMS). Open the DMG and drag Mory to Applications. Packages are ad-hoc signed and not notarized by Apple; if macOS blocks the first launch, confirm **Open Anyway** in **System Settings → Privacy & Security**.

Open Mory to create a local library. Font and artwork notices are in [THIRD_PARTY.md](THIRD_PARTY.md).

## Library and recovery

The default library is `~/Documents/Mory`. Set `MORY_LIBRARY` to use another directory.

| Path | Contents |
| --- | --- |
| `notes/` | One Markdown or DocxXML file per Mory document, with embedded metadata |
| `assets/` | Local images and attachments |
| `history/` | Saved document revisions |
| `recovery/` | Recoverable content from failed or interrupted saves |
| `themes/` | Custom document themes and CSS |
| `plugins/` | Local JavaScript transforms |
| `settings.json` | Preferences and keyboard shortcuts |

Imports keep their original filenames. New notes use their titles, with numbered suffixes for name collisions. Sidebar folders are logical groups; **Open storage folder in Finder** opens the shared `notes/` directory.

Local images and attachments are copied into `assets/` without changing their bytes, up to **128 MiB per file**. Remote image downloads are limited to **32 MiB**. Markdown/XML exports copy local resources; HTML/PDF exports embed them. Remote URLs are not downloaded for export.

Mory autosaves after editing and offers recovery when saving fails. **Settings → Editor → Document history** controls revisions; defaults are a 5-minute interval, 30 days, 100 versions, and 64 MiB per document. Deleted folders and notes stay in Trash for 30 days; external originals remain on disk.

Back up the library before upgrading from older releases. Legacy JSON records and ID-based filenames migrate to readable Markdown/XML files while preserving contents and metadata. Older imports without filename metadata use their titles. To undo a storage migration, restore both the old application and the library backup.

## Plugins

Mory includes plugins for cleaning whitespace, reading statistics, and inserting a table of contents. To add a local plugin, place an ES module ending in `.js` in the library's `plugins/` directory and choose **Reload plugins** in Mory:

```js
export function transform({ title, markdown }) {
  return {
    markdown: markdown.replace(/TODO:/g, "- [ ]"),
    message: `Updated ${title}`,
  };
}
```

A plugin receives `{ title, markdown }` and may return `{ markdown }`, `{ message }`, or both. Plugins run locally in an isolated `moejs` runtime. Each source file is limited to 1 MiB, each run has a 750 ms deadline and 32 MiB memory limit, and file, network, environment, and Node.js APIs are unavailable.

## Build from source

Mory requires macOS 13 or later. Go is pinned in [`mise.toml`](mise.toml), and dependency versions are locked in [`go.mod`](go.mod) and [`go.sum`](go.sum). Install `mise`, then run:

```sh
mise exec -- make test    # Unit and package tests
mise exec -- make check   # Tests, vet, native E2E, and combined coverage
mise exec -- make race    # Race detector
mise exec -- make bench   # Benchmarks
mise exec -- make run     # Development app
mise exec -- make build ARCH=arm64  # Apple Silicon app, DMG, and checksum
mise exec -- make build ARCH=amd64  # Intel app, DMG, and checksum
```

Build output is written to `build/darwin-arm64/` or `build/darwin-amd64/`; omitting `ARCH` selects the current Go architecture. GitHub Actions builds and tests macOS ARM64 on pushes to `main` and pull requests. To publish a release, open **Actions → macOS → Run workflow**, select the source branch, and enter the required `version` as `1.2.3` or `v1.2.3`. The workflow applies that version to the application, creates the `v1.2.3` tag at the selected commit if it does not exist, and publishes only `mory-1.2.3-macos-arm64.dmg` and `SHA256SUMS`, with automatically generated release notes. Use a new version for each release. Local packages are ad-hoc signed. Native E2E tests and real-window performance measurements require a logged-in macOS desktop session.

`make check` runs unit tests, static checks, native E2E, and the 90% combined coverage gate. Tests use a temporary library. Real-window performance measurements can be run with `mise exec -- make perf`. Workloads are generated in a temporary directory and removed after the run; measurements are emitted as JSONL to standard output.

## Source layout

- `main.go` embeds the packaging metadata and starts the application.
- `internal/app/` owns the native windows, editor interactions, settings, and their tests. Embedded icons, translations, and welcome guides live in `internal/app/resources/`.
- Other `internal/` packages own document parsing, block models, drawing scenes, library storage, exports, plugins, and platform integrations. They do not depend on the application package.
- `scripts/` contains native E2E and performance tools; `resources/` contains README screenshots and license notices.

Run build and test commands from the repository root. Tests live next to their implementation; the root entry point remains compatible with `go run .` and the MyGo packager.

## License

Mory is released under the [MIT License](LICENSE). Dependency and artwork notices are listed in [`THIRD_PARTY.md`](THIRD_PARTY.md) and included in the application bundle.

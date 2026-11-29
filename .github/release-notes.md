Mory 0.0.4 improves document browsing, table editing, image imports, and everyday writing in the native macOS Markdown editor.

- Browse a redesigned home with folder stacks and portrait document previews. Resize the sidebar and start with only the latest document's folder path expanded.
- Edit tables with hover controls, edge insertion, row and column operations, and a table-size picker.
- Use full-width covers that scroll with the document, an offline cover gallery, and local cover uploads.
- Import images and attachments while preserving their original bytes. Keep imported document filenames and use readable titles for new document files, with numbered suffixes for collisions.
- Delete and restore folders through Trash while preserving their structure and references to external documents. Recover documents after failed saves.
- Improve empty-block deletion, document-link hover and opening, document actions, and Finder navigation.
- Use the unified built-in yuluo writing style while keeping custom CSS. Navigate settings from sidebar categories and view application details in About.

## Downloads

- **arm64**: Apple Silicon Macs (M-series).
- **amd64**: Intel Macs (x86_64).
- **SHA256SUMS**: SHA-256 checksums for both disk images.

Requires macOS 13 or later. Open the matching DMG and drag Mory to Applications. These packages are ad-hoc signed and are not notarized by Apple; macOS may require confirmation in **System Settings → Privacy & Security → Open Anyway** after the first launch attempt.

## Library migration and rollback

Back up the complete document library before opening it in this version. Existing ID-based document filenames are converted to readable names while preserving contents and metadata. Imported documents retain recorded filenames; older imports without filename metadata use their titles. Name collisions receive numbered suffixes. Legacy JSON document, history, recovery, and trash records are also converted to Markdown or DocxXML when upgrading from releases that used JSON storage; conflicting storage-conversion destinations are not overwritten.

The built-in document styles are consolidated into yuluo. Custom CSS files remain available; resetting a yuluo override preserves it as a separately selectable custom stylesheet.

To roll back, reinstall the previous application and restore the complete library backup created before upgrading. Reinstalling the app alone does not reverse filename, storage, or preference changes.

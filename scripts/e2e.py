#!/usr/bin/env python3
"""Exercise a real macOS MyGo window using its opt-in automation socket."""
import argparse
import base64
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import threading
import json
import os
from pathlib import Path
import socket
import signal
import subprocess
import sys
import tempfile
import time
import struct
import zlib

from editor_e2e import exercise_editor
from clipboard_e2e import exercise_clipboard, exercise_attachments
from workspace_e2e import exercise_workspace
from preferences_e2e import exercise_preferences
from web_search_e2e import exercise_web_search
from writing_e2e import exercise_writing
from find_e2e import exercise_find
from table_e2e import exercise_tables
from export_e2e import exercise_export
from board_e2e import exercise_board
from selection_e2e import exercise_selection
from task_controls_e2e import exercise_task_controls
from library_records import note_paths, read_note


def exercise(binary, root, suite="all"):
    sock_path = root / "app.sock"
    fixtures = root / "fixtures"
    fixtures.mkdir()
    (fixtures / "Fixture import.md").write_text("# Imported heading\n\nA portable Markdown document.\n")
    (fixtures / "Personal.css").write_text(':root{--theme-name:"Personal"}.page{font-size:17px;color:#334433;background-color:#fffefa}h1{font-size:2em}')
    (fixtures / "collection").mkdir()
    (fixtures / "collection" / "Structured.xml").write_text('<title>Imported collection</title><figure view-type="Preview"><source path="image.png" name="Image attachment"/></figure><p>Local folder document</p><table><tr><td><p>One</p></td><td><p>Two</p></td></tr></table><latex>x^2</latex>')
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 6, 0, 0, 0))
    png += chunk(b"IDAT", zlib.compress(b"\0\x66\x7c\x54\xff")) + chunk(b"IEND", b"")
    (fixtures / "image.png").write_bytes(png)
    (fixtures / "collection" / "image.png").write_bytes(png)
    # Install the generic example only for its isolated export suite.
    if suite == "export":
        plugin_dir = root / "library" / "plugins"
        plugin_dir.mkdir(parents=True)
        example = Path(__file__).resolve().parent.parent / "examples" / "plugins" / "Static site.js"
        (plugin_dir / example.name).write_text(example.read_text())
        (fixtures / "site" / "content" / "articles" / "notes").mkdir(parents=True)
    env = dict(os.environ, MORY_LIBRARY=str(root / "library"), MYGO_AUTOMATION=str(sock_path), MORY_E2E_PDF=str(root / "export.pdf"), MORY_E2E_FIXTURES=str(fixtures))
    class ReleaseHandler(BaseHTTPRequestHandler):
        mode = "new"

        def do_GET(self):
            status = 400 if type(self).mode == "error" else 200
            version = "0.0.1" if type(self).mode == "old" else "9999.0.0"
            data = json.dumps({
                "tag_name": "v" + version,
                "draft": False,
                "prerelease": False,
                "assets": [{"name": f"mory-{version}-macos-{arch}.dmg",
                            "browser_download_url": f"https://github.com/yuluo-yx/mory/releases/download/v{version}/mory-{version}-macos-{arch}.dmg"}
                           for arch in ("arm64", "amd64")],
            }).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def log_message(self, *_args):
            pass

    update_server = ThreadingHTTPServer(("127.0.0.1", 0), ReleaseHandler)
    threading.Thread(target=update_server.serve_forever, daemon=True).start()
    env["MORY_E2E_UPDATE_ENDPOINT"] = f"http://127.0.0.1:{update_server.server_port}/latest"
    process = subprocess.Popen([str(binary)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    channel = None
    try:
        deadline = time.monotonic() + 20
        while not sock_path.exists():
            if process.poll() is not None:
                raise RuntimeError(process.communicate()[1].decode())
            if time.monotonic() > deadline:
                raise TimeoutError("Native app did not start")
            time.sleep(0.05)
        channel = socket.socket(socket.AF_UNIX)
        channel.settimeout(20)
        channel.connect(str(sock_path))
        stream = channel.makefile("rwb")

        def call(method, **params):
            if method in {"input", "act", "menu", "tree", "capture"}:
                # Synthetic input and native menu commands both need a key
                # window. Activate by PID so language changes do not break
                # focus restoration and other Mory instances stay untouched.
                # Observation also needs activation: macOS hides accessibility
                # focus while a window is inactive, even with the caret intact.
                def content_focused():
                    return any(w["kind"] == "content" and w["focused"] for w in call("windows")["windows"])

                if not content_focused():
                    # The e2e-only signal handler calls App.Focus/Window.Focus;
                    # it never selects a document or repairs an editor's caret.
                    os.kill(process.pid, signal.SIGUSR1)
                    deadline = time.monotonic() + 5
                    next_activation = time.monotonic() + 0.25
                    while not content_focused():
                        if time.monotonic() > deadline:
                            raise AssertionError(f"Native content window did not activate: {call('windows')}")
                        if time.monotonic() >= next_activation:
                            os.kill(process.pid, signal.SIGUSR1)
                            next_activation = time.monotonic() + 0.25
                        time.sleep(0.02)
            stream.write((json.dumps(dict(id=1, method=method, params=params)) + "\n").encode())
            stream.flush()
            result = json.loads(stream.readline())
            if "error" in result:
                raise RuntimeError(result["error"])
            if method == "menu" and params.get("path") == ["Mory", "Quit Mory"]:
                return result.get("result", {})
            # Input is consumed during rendering. Force a native frame even
            # when the window is occluded before the next command reads or saves.
            if method in {"act", "input", "menu"}:
                call("capture")
            if method in {"act", "input", "menu"}:
                # Actions can schedule another frame to transfer focus or
                # update undo history; observe that frame before asserting.
                call("idle", timeout=5000)
            return result.get("result", {})

        def nodes():
            # Native surfaces may suspend their display link while occluded.
            # Capture builds an actual native frame before reading accessibility.
            call("capture")
            return call("tree")["nodes"]

        def act(label, action="press", **params):
            deadline = time.monotonic() + 5
            while True:
                tree = nodes()
                candidates = [n for n in tree if n.get("label") == label and action in n.get("actions", [])]
                # An open menu can repeat a toolbar label, such as Choose cover.
                # Target its foreground item instead of the obscured page control.
                node = next((n for n in candidates if n.get("role", "").startswith("menuItem")),
                            candidates[0] if candidates else None)
                if node is not None or time.monotonic() >= deadline:
                    break
                time.sleep(0.05)
            if node is None:
                raise AssertionError(f"Missing {action} control: {label}; visible: {[n.get('label') for n in tree]}")
            call("act", id=node["id"], action=action, **params)
            # Tree reads the last completed frame; let the main loop render it.
            time.sleep(0.04)

        def key(name):
            call("input", events=[dict(type="key", key=name)])
            time.sleep(0.04)

        def native_space():
            # Match macOS: keydown followed by TextInputClient.ReplaceText,
            # bypassing InputText observers. Target only the already focused
            # field, avoiding global keyboard focus and modifier interference.
            focused = call("tree")["focus"]
            key("Space")
            assert call("tree")["focus"] == focused, "Space moved editor focus"
            call("act", id=focused, action="insertText", text=" ")

        def wait_editor_text(label, text):
            # Input events are queued by the native surface. A capture alone can
            # precede their consumption; observe the editor before invoking Save.
            deadline = time.monotonic() + 5
            while True:
                field = next((n for n in nodes() if n.get("label") == label), {})
                if text in field.get("value", ""):
                    return
                if time.monotonic() >= deadline:
                    tree = call("tree")
                    focused = next((n for n in tree["nodes"] if n["id"] == tree.get("focus")), None)
                    raise AssertionError(f"Editor did not receive input: {label}: {field}; focused={focused}")
                time.sleep(0.05)

        def restart():
            nonlocal process, channel, stream
            call("menu", path=["Mory", "Quit Mory"])
            process.wait(timeout=10)
            assert process.returncode == 0, process.communicate()[1].decode()
            stream.close()
            channel.close()
            sock_path.unlink(missing_ok=True)
            process = subprocess.Popen([str(binary)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            deadline = time.monotonic() + 20
            while not sock_path.exists():
                if process.poll() is not None:
                    raise RuntimeError(process.communicate()[1].decode())
                if time.monotonic() > deadline:
                    raise TimeoutError("Native app did not restart")
                time.sleep(0.05)
            channel = socket.socket(socket.AF_UNIX)
            channel.settimeout(20)
            channel.connect(str(sock_path))
            stream = channel.makefile("rwb")
            nodes()

        windows = call("windows")["windows"]
        assert any(w["kind"] == "content" for w in windows), "Editor is not a native window"
        pdf_deadline = time.monotonic() + 25
        while not (root / "export.pdf").exists():
            if time.monotonic() > pdf_deadline:
                raise AssertionError("Native PDF export did not finish")
            time.sleep(0.1)
        assert (root / "export.pdf").read_bytes().startswith(b"%PDF-"), "Invalid PDF export"
        if suite in {"all", "board"}:
            exercise_board(call, nodes, act, key, root, restart)
        if suite in {"all", "workspace"}:
            exercise_workspace(call, nodes, act, key, root, restart)
        if suite in {"all", "preferences"}:
            exercise_preferences(call, nodes, act, key, root, restart)
            exercise_web_search(call, nodes, act, key, root)
        if suite in {"all", "writing"}:
            exercise_writing(call, nodes, act, key, root, fixtures)
        if suite in {"all", "selection"}:
            exercise_selection(call, nodes, act, key, root, fixtures)
        if suite in {"all", "task-controls"}:
            exercise_task_controls(call, nodes, act, key, root, fixtures)
        if suite in {"all", "find"}:
            exercise_find(call, nodes, act, key, root, fixtures)
        if suite == "editor":
            exercise_editor(call, nodes, act, key, root, fixtures, native_space)
        if suite in {"all", "table"}:
            exercise_tables(call, nodes, act, key, root, fixtures)
        if suite == "attachment":
            exercise_attachments(call, nodes, act, key, root, fixtures)
        if suite == "export":
            exercise_export(call, nodes, act, root, fixtures, png)
        if suite != "all":
            call("menu", path=["Mory", "Quit Mory"])
            process.wait(timeout=10)
            assert process.returncode == 0, process.communicate()[1].decode()
            return
        call("menu", path=["Help", "Open welcome guide"])
        welcome_deadline = time.monotonic() + 5
        while not any(n.get("label") == "Document title" and n.get("value") == "Welcome to Mory" for n in nodes()):
            if time.monotonic() > welcome_deadline:
                raise AssertionError("Welcome guide did not finish opening")
            time.sleep(0.05)
        guide = next(read_note(p) for p in note_paths(root / "library" / "notes")
                     if read_note(p)["title"] == "Welcome to Mory")
        assert guide["source"] == (Path(__file__).resolve().parent.parent / "internal" / "app" / "resources" / "welcome.md").read_text()
        assert (root / "library" / "assets" / "mory-welcome.png").read_bytes().startswith(b"\x89PNG")
        call("menu", path=["File", "New note"])
        time.sleep(0.1)
        title = "Native E2E 世界 🌱"
        act("Document title", "setValue", text=title)
        act("Document editor", "focus")
        call("input", events=[dict(type="text", text="Hello 世界 — native editing")])
        wait_editor_text("Document editor", "Hello 世界 — native editing")
        key("Cmd+A")
        act("Bold")
        call("menu", path=["File", "Save"])
        time.sleep(0.1)
        notes = [read_note(p) for p in note_paths(root / "library" / "notes")]
        note = next(n for n in notes if n["title"] == title)
        assert "**Hello 世界 — native editing**" in note["source"], note
        act("Source")
        act("Split")
        act("Read")
        act("Write")
        act("Settings")
        act("Plugins")
        act("Manage")
        act("Run Reading statistics")
        act("Back from settings")
        # Exercise real HTTP checks and the native About UI without public network access.
        call("menu", path=["Mory", "Check for updates…"])
        act("Download update")
        expected_arch = "arm64" if os.uname().machine == "arm64" else "amd64"
        expected_download = f"https://github.com/yuluo-yx/mory/releases/download/v9999.0.0/mory-9999.0.0-macos-{expected_arch}.dmg"
        assert expected_download in (fixtures / "opened-links.txt").read_text().splitlines()
        assert next(n for n in nodes() if n.get("label") == "Update status")["value"] == "New version 9999.0.0 is available"
        image_dir = os.environ.get("MORY_TEST_IMAGES")
        if image_dir:
            image_path = Path(image_dir)
            image_path.mkdir(parents=True, exist_ok=True)
            (image_path / "about-update.png").write_bytes(base64.b64decode(call("capture")["png"]))
            act("General")
            act("Application language")
            act("简体中文")
            act("关于")
            assert next(n for n in nodes() if n.get("label") == "更新状态")["value"] == "新版本 9999.0.0 可用"
            (image_path / "about-update-zh.png").write_bytes(base64.b64decode(call("capture")["png"]))
            act("通用")
            act("应用语言")
            act("English")
            act("About")
        act("Back from settings")
        act("Show available update")
        ReleaseHandler.mode = "error"
        call("menu", path=["Mory", "Check for updates…"])
        deadline = time.monotonic() + 5
        while not any(n.get("label") == "Retry" for n in nodes()):
            if time.monotonic() > deadline:
                raise AssertionError("Update failure did not offer retry")
            time.sleep(0.02)
        ReleaseHandler.mode = "old"
        act("Retry")
        deadline = time.monotonic() + 5
        while not any(n.get("label") == "Update status" and n.get("value") == "Mory is up to date." for n in nodes()):
            if time.monotonic() > deadline:
                raise AssertionError("Update retry did not report the latest installed version")
            time.sleep(0.02)
        assert not any(n.get("label") == "Show available update" for n in nodes())
        print("Native updates passed: About status / architecture-specific download / badge navigation / failure retry / up-to-date result.")
        act("Back from settings")
        act("Toggle favorite")
        act("Toggle focus mode")
        act("Toggle focus mode")
        act("Document actions")
        act("Move to Trash")
        active_path = root / "library" / "notes" / note["fileName"]
        trash_path = root / "library" / "trash" / note["fileName"]
        assert not active_path.exists() and trash_path.exists(), "Delete did not move the library record"
        assert read_note(trash_path).get("deletedAt"), "Deletion time is missing"
        act("Trash")
        act("Actions " + title)
        assert not any(n.get("label") in {"Note name", "Rename", "Move to Trash"} for n in nodes()), "Trash exposed ordinary document details"
        act("Restore note")
        assert active_path.exists() and not trash_path.exists(), "Restore did not return the library record"
        act("Favorites")
        act("Note " + title)
        # A quote starts empty, receives authored text, and preserves its syntax.
        call("menu", path=["File", "New note"])
        act("Document title", "setValue", text="Native empty quote")
        act("Insert block")
        act("Insert Quote")
        call("menu", path=["File", "Save"])
        quote_path = next(p for p in note_paths(root / "library" / "notes")
                          if read_note(p)["title"] == "Native empty quote")
        assert read_note(quote_path)["source"].strip() == ">", "Quote contains sample text"
        field = next(n for n in nodes() if n.get("label", "").startswith("Block text "))
        assert not field.get("value"), "Empty quote exposes authored content"
        box = field["bounds"]
        call("input", events=[dict(type="click", x=box["x"]+20, y=box["y"]+12)])
        call("input", events=[dict(type="text", text="My quotation 世界")])
        wait_editor_text(field["label"], "My quotation 世界")
        call("menu", path=["File", "Save"])
        nodes()
        assert "> My quotation 世界" in read_note(quote_path)["source"]
        # Deleting the last slash-inserted callout must leave a live caret.
        call("menu", path=["File", "New note"])
        act("Document title", "setValue", text="Native block deletion")
        act("Document editor", "focus")
        call("input", events=[dict(type="text", text="/")])
        act("Insert Callout")
        act("Block actions callout")
        # Accessibility press does not move keyboard focus like a pointer click.
        act("Block actions callout", "focus")
        key("Cmd+A")
        key("Backspace")
        empty_field = next(n for n in nodes() if n.get("label", "").startswith("Block text "))
        assert not empty_field.get("value"), "Deleted callout still contains text"
        call("input", events=[dict(type="text", text="Continue")])
        wait_editor_text(empty_field["label"], "Continue")
        call("input", events=[dict(type="text", text=" after deletion 世界")])
        wait_editor_text(empty_field["label"], "Continue after deletion 世界")
        call("menu", path=["File", "Save"])
        nodes()
        after_delete = next(read_note(p) for p in note_paths(root / "library" / "notes")
                            if read_note(p)["title"] == "Native block deletion")
        assert "Continue after deletion 世界" in after_delete["source"] and "[!NOTE]" not in after_delete["source"], after_delete["source"]
        # Code editing and structural edits use one undo history, including
        # when keyboard shortcuts and the native Edit menu are mixed.
        call("menu", path=["File", "New note"])
        act("Document title", "setValue", text="Native code undo")
        act("Insert block")
        act("Insert Code block")
        act("Code editor", "focus")
        call("input", events=[dict(type="text", text="package main")])
        wait_editor_text("Code editor", "package main")
        key("Cmd+A")
        key("Backspace")
        key("Cmd+Z")
        wait_editor_text("Code editor", "package main")
        call("menu", path=["Edit", "Redo"])
        assert next(n.get("value", "") for n in nodes() if n.get("label") == "Code editor") == ""
        call("menu", path=["Edit", "Undo"])
        wait_editor_text("Code editor", "package main")
        key("Cmd+Shift+Z")
        assert next(n.get("value", "") for n in nodes() if n.get("label") == "Code editor") == ""
        call("menu", path=["Edit", "Undo"])
        call("menu", path=["Edit", "Undo"])
        call("menu", path=["Edit", "Undo"])
        assert not any(n.get("label") == "Code editor" for n in nodes()), "Empty code swallowed insertion undo"
        # Keyboard and mouse can both leave code without changing its contents.
        act("Insert block")
        act("Insert Code block")
        act("Code editor", "focus")
        call("input", events=[dict(type="text", text="package main")])
        wait_editor_text("Code editor", "package main")
        key("Down")
        prose = next(n for n in nodes() if n.get("label", "").startswith("Block text "))
        call("input", events=[dict(type="text", text="Outside")])
        wait_editor_text(prose["label"], "Outside")
        call("input", events=[dict(type="text", text=" code")])
        wait_editor_text(prose["label"], "Outside code")
        act("Write below code")
        fresh_prose = next(n for n in nodes() if n.get("label", "").startswith("Block text ") and not n.get("value"))
        call("input", events=[dict(type="text", text="Mouse paragraph")])
        wait_editor_text(fresh_prose["label"], "Mouse paragraph")
        call("menu", path=["File", "Save"])
        nodes()
        code_note = next(read_note(p) for p in note_paths(root / "library" / "notes")
                         if read_note(p)["title"] == "Native code undo")
        fenced_parts = code_note["source"].split("```")
        assert len(fenced_parts) == 3 and "package main" in fenced_parts[1] and "Mouse paragraph" in fenced_parts[2] and "Outside code" in fenced_parts[2], code_note["source"]
        exercise_clipboard(call, nodes, act, key, root, fixtures)
        exercise_attachments(call, nodes, act, key, root, fixtures)
        exercise_editor(call, nodes, act, key, root, fixtures, native_space)
        act("All notes")
        act("Grid view")
        act("Note Native code undo")
        act("Settings")
        act("Editor")
        act("Larger text")
        act("Smaller text")
        assert not any(n.get("label") == "Document editor" for n in nodes()), "Settings is still an overlay"
        act("General")
        act("Application language")
        act("简体中文")
        assert any(n.get("label") == "应用语言" for n in nodes()), "Chinese interface did not activate"
        assert json.loads((root / "library" / "settings.json").read_text())["language"] == "zh-CN"
        act("应用语言")
        act("English")
        act("Keyboard shortcuts")
        act("Enable global quick note")
        act("Global quick note shortcut", "setValue", text="Ctrl+Alt+Shift+Space")
        act("Shortcut New note", "setValue", text="Cmd+Alt+J")
        act("Save shortcuts")
        saved_settings = json.loads((root / "library" / "settings.json").read_text())
        assert saved_settings["keys"]["New note"] == "Cmd+Alt+J"
        assert saved_settings["quickNote"] == "Ctrl+Alt+Shift+Space"
        act("Outline on Left")
        assert json.loads((root / "library" / "settings.json").read_text())["outlineSide"] == "Left"
        act("Outline on Right")
        # Clear the global hotkey again and verify that no Alt+Space fallback is saved.
        act("Settings")
        act("Keyboard shortcuts")
        act("Restore defaults")
        act("Save shortcuts")
        assert not json.loads((root / "library" / "settings.json").read_text()).get("quickNote")
        call("menu", path=["File", "Import…"])
        time.sleep(0.2)
        assert any(n.get("value") == "Fixture import" for n in nodes()), "Import did not open the document"
        act("Insert block")
        act("Image or attachment…")
        time.sleep(0.2)
        for format_name, extension in [("Markdown", "md"), ("DocxXML", "xml"), ("HTML", "html"), ("PDF", "pdf")]:
            act("Export note")
            act("Export " + format_name)
            exported = fixtures / ("Fixture import." + extension)
            deadline = time.monotonic() + 25
            while not exported.exists() or (extension == "md" and "assets/" not in exported.read_text()):
                if time.monotonic() > deadline:
                    raise AssertionError("Export did not finish: " + extension)
                time.sleep(0.1)
        assert "data:image/" in (fixtures / "Fixture import.html").read_text()
        assert (fixtures / "Fixture import.pdf").read_bytes().startswith(b"%PDF-")
        act("Settings")
        act("Themes")
        act("Import CSS…")
        act("Apply stylesheet")
        act("Document actions")
        act("Choose cover…")
        act("Upload")
        act("Choose local image…")
        deadline = time.monotonic() + 5
        while not any(n.get("label") == "Remove cover" for n in nodes()):
            if time.monotonic() > deadline:
                raise AssertionError("Cover import did not finish")
            time.sleep(0.05)
        act("Remove cover")
        act("Document actions")
        act("Document details")
        act("Rename")
        call("menu", path=["File", "Save"])
        call("menu", path=["File", "Open local file"])
        act("Document title", "setValue", text="Original file editing")
        act("Source")
        # This path verifies saving to the original file. Set the source through
        # its native accessibility action so window focus cannot swallow input;
        # native keyboard editing is exercised separately above.
        source = next(n["value"] for n in nodes() if n.get("label") == "Source editor")
        act("Source editor", "setValue", text=source + "\nSaved to original file.")
        wait_editor_text("Source editor", "Saved to original file.")
        call("menu", path=["File", "Save"])
        nodes()
        assert "Saved to original file." in (fixtures / "Fixture import.md").read_text(), "Original file not updated"
        original_bytes = (fixtures / "Fixture import.md").read_bytes()
        act("Document actions")
        act("Remove from list")
        assert (fixtures / "Fixture import.md").read_bytes() == original_bytes, "Remove from list changed original"
        assert not any(read_note(p).get("external") for p in note_paths(root / "library" / "trash"))

        # A vanished external file must not trap the editor in repeated errors.
        call("menu", path=["File", "Open local file"])
        act("Source")
        external_path = fixtures / "Fixture import.md"
        moved_path = fixtures / "Fixture import.moved.md"
        # Establish pending edits before removing the file: the native watcher
        # may immediately display its missing-file dialog and hide the editor.
        act("Source editor", "setValue", text="Pending content from a missing file")
        wait_editor_text("Source editor", "Pending content from a missing file")
        external_path.rename(moved_path)
        # Autosave may have run before the move; recovery must preserve the bytes
        # that actually existed when the external path disappeared.
        moved_bytes = moved_path.read_bytes()
        call("menu", path=["File", "Save"])
        act("Dismiss")
        deadline = time.monotonic() + 2.2
        while time.monotonic() < deadline:
            assert not any(n.get("label") == "Original file is missing" for n in nodes()), "Dismissed error reopened"
            time.sleep(0.05)
        call("menu", path=["File", "Save"])
        act("Close document")
        act("Recover as a copy")
        call("menu", path=["File", "Save"])
        recovered = [read_note(p) for p in note_paths(root / "library" / "notes")
                     if read_note(p)["source"] == "Pending content from a missing file"]
        assert len(recovered) == 1 and not recovered[0].get("external"), recovered
        assert not external_path.exists() and moved_path.read_bytes() == moved_bytes
        moved_path.rename(external_path)
        print("Native missing-file recovery passed: dismiss stays closed, close preserves edits, recovered copy is durable.", flush=True)
        act("▱   Import folder")
        act("Document title", "setValue", text="Structured import")
        deadline = time.monotonic() + 15
        while not any(n.get("label") == "Attachment thumbnail Image attachment" for n in nodes()):
            if time.monotonic() > deadline:
                raise AssertionError("Quick Look thumbnail did not finish")
            time.sleep(0.05)
        call("menu", path=["File", "Save"])
        call("menu", path=["File", "Print"])
        deadline = time.monotonic() + 25
        while not (fixtures / "print.pdf").exists():
            if time.monotonic() > deadline:
                raise AssertionError("Native print renderer did not finish")
            time.sleep(0.05)
        assert (fixtures / "print.pdf").read_bytes().startswith(b"%PDF-")
        # Static Docusaurus components render in the actual native window and
        # their view state must not rewrite front matter or MDX wrappers.
        docusaurus = ('---\ntitle: Native guide\n---\n\n# Native guide {#guide}\n\n'
                      ':::tip Remember\nPreserve this text.\n:::\n\n'
                      '<details><summary>More</summary>\n\nHidden detail.\n\n</details>\n\n'
                      '<Tabs><TabItem value="a" label="First">First body.</TabItem>\n'
                      '<TabItem value="b" label="Second">Second body.</TabItem></Tabs>\n')
        (fixtures / "Fixture import.md").write_text(docusaurus)
        call("menu", path=["File", "Import…"])
        act("Document title", "setValue", text="Native Docusaurus")
        act("Write")
        act("Settings")
        act("General")
        assert any(n.get("label") == "Make Mory the default Markdown app" for n in nodes())
        act("Themes")
        act("Writing style")
        act("yuluo")
        act("Back from settings")
        act("Toggle details More")
        assert any(n.get("value", "").strip() == "Hidden detail." for n in nodes())
        act("Tab Second")
        assert any(n.get("value", "").strip() == "Second body." for n in nodes())
        call("menu", path=["File", "Save"])
        native_guide = next(read_note(p) for p in note_paths(root / "library" / "notes")
                            if read_note(p)["title"] == "Native Docusaurus")
        assert native_guide["source"] == docusaurus, "Docusaurus preview changed source"
        # Independent windows keep separate edit buffers and version stamps.
        call("menu", path=["File", "Open in new window"])
        time.sleep(0.15)
        window_list = call("windows")["windows"]
        assert len([w for w in window_list if w["kind"] == "content"]) >= 2
        call("menu", path=["File", "Quick note"])
        time.sleep(0.15)
        assert any(w["title"] == "Mory Quick Note" for w in call("windows")["windows"])
        call("menu", path=["File", "Quick note"])
        call("menu", path=["File", "Save"])
        call("menu", path=["Mory", "Quit Mory"])
        process.wait(timeout=10)
        assert process.returncode == 0, process.communicate()[1].decode()
        saved = read_note(root / "library" / "notes" / note["fileName"])
        assert not saved.get("deleted", False) and saved["starred"]
        print("Native E2E passed: launch, Unicode editing, formatting, save, modes, plugin, favorite, trash file moves, restore, empty quote editing, external removal, settings, native PDF, quit.")
    finally:
        update_server.shutdown()
        update_server.server_close()
        if channel and process.poll() is None:
            try:
                # Let the app restore the original clipboard even if an
                # assertion fails; terminate only when graceful quit fails.
                call("menu", path=["Mory", "Quit Mory"])
                process.wait(timeout=10)
            except (OSError, RuntimeError, ValueError, AssertionError, subprocess.TimeoutExpired):
                pass
        if channel:
            channel.close()
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                # A failed save can veto native termination; kill only this test process.
                process.kill()
                process.wait(timeout=10)
        diagnostic = process.communicate()[1].decode()
        if diagnostic:
            print(diagnostic, file=sys.stderr)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--suite", choices=["all", "board", "workspace", "preferences", "writing", "selection", "task-controls", "find", "editor", "table", "attachment", "export"], default="all")
    args = parser.parse_args()
    binary = args.binary.resolve()
    output = Path(f".cache/{args.suite}-regression" if args.suite in {"find", "selection"} else ".test-output")
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="e2e-", dir=output) as folder:
        exercise(binary, Path(folder).resolve(), args.suite)

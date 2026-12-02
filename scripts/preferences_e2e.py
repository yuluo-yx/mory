"""Verify persisted writing preferences through a real native editor window."""
import base64
import json
import os
from pathlib import Path
import time

from library_records import note_paths, read_note


def exercise_preferences(call, nodes, act, key, root, restart):
    library = root / "library"

    def wait(description, predicate):
        deadline = time.monotonic() + 5
        while True:
            tree = nodes()
            result = predicate(tree)
            if result:
                return result
            if time.monotonic() >= deadline:
                raise AssertionError(f"{description}: {[(n.get('label'), n.get('value'), n.get('states')) for n in tree]}")
            time.sleep(0.03)

    def control(label):
        return wait("Missing " + label, lambda tree: next((n for n in tree if n.get("label") == label
                    and "offscreen" not in n.get("states", [])), None))

    def pointer(label):
        target = next((n for n in nodes() if n.get("label") == label), None)
        if target and "offscreen" in target.get("states", []):
            pane = control("Settings content")["bounds"]
            for _ in range(8):
                direction = 240 if target["bounds"]["y"] > pane["y"] else -240
                call("input", events=[dict(type="wheel", x=pane["x"] + pane["width"] / 2,
                                           y=pane["y"] + pane["height"] / 2, dy=direction, precise=True)])
                target = next((n for n in nodes() if n.get("label") == label), None)
                if target and "offscreen" not in target.get("states", []):
                    break
        box = control(label)["bounds"]
        call("input", events=[dict(type="click", x=box["x"] + box["width"] / 2,
                                   y=box["y"] + box["height"] / 2)])

    def title(value):
        return wait("Wrong document title", lambda tree: next((n for n in tree if n.get("label") == "Document title"
                    and n.get("value") == value), None))

    def body(value):
        return wait("Wrong body text", lambda tree: next((n for n in tree if
                    (n.get("label") == "Document editor" or n.get("label", "").startswith("Block text "))
                    and n.get("value", "") == value), None))

    def settings():
        return json.loads((library / "settings.json").read_text())

    def choice(label, value):
        pointer(label)
        pointer(value)

    def configure():
        pointer("Settings")
        pointer("General")

    def screenshot(name):
        destination = os.environ.get("MORY_TEST_IMAGES")
        if destination:
            path = Path(destination)
            path.mkdir(parents=True, exist_ok=True)
            (path / name).write_bytes(base64.b64decode(call("capture")["png"]))

    screenshot("preferences-home.png")
    configure()
    choice("Open at startup", "Last document")
    choice("Default new document type", "Markdown")
    pointer("Backspace to title")
    pointer("Automatic CJK spacing")
    screenshot("preferences-settings.png")
    pointer("Back from settings")
    assert settings()["backspaceToTitle"] and settings()["autoSpace"]

    for document_type in ("Markdown", "MDX", "DocxXML"):
        call("menu", path=["File", "New document type", "New " + document_type + " document"])
        original = "Preference " + document_type
        pointer("Document title")
        call("input", events=[dict(type="key", key="Cmd+A"), dict(type="text", text=original)])
        key("Enter")
        # InsertText uses the native TextInputClient, matching an IME commit
        # without sending an InputText event to the application's observer.
        focused = call("tree")["focus"]
        call("act", id=focused, action="insertText", text="Hello中文World")
        body("Hello 中文 World")
        key("Cmd+Home")
        key("Backspace")
        merged = original + "Hello 中文 World"
        title(merged)
        body("")
        call("menu", path=["Edit", "Undo"])
        title(original)
        body("Hello 中文 World")
        call("menu", path=["Edit", "Redo"])
        title(merged)
        body("")
        call("menu", path=["File", "Save"])
        saved = [read_note(path) for path in note_paths(library / "notes") if read_note(path)["title"] == merged]
        assert len(saved) == 1, saved
        expected_format = "xml" if document_type == "DocxXML" else "markdown"
        assert saved[0]["format"] == expected_format, saved
        extension = {"Markdown": ".md", "MDX": ".mdx", "DocxXML": ".xml"}[document_type]
        assert saved[0]["fileName"].endswith(extension), saved
        restart()
        title(merged)
        body("")
        assert settings()["backspaceToTitle"] and settings()["autoSpace"]
        print("Preferences E2E passed: " + document_type + " / native commit spacing / title merge / native Undo-Redo / restart", flush=True)

    configure()
    choice("Open at startup", "Library")
    choice("Default new document type", "Markdown")
    pointer("Backspace to title")
    pointer("Automatic CJK spacing")
    pointer("Back from settings")
    assert not settings().get("backspaceToTitle", False) and not settings().get("autoSpace", False)
    assert settings()["startupView"] == "Library" and settings()["newNoteType"] == "Markdown"
    print("Preferences E2E passed: settings restored", flush=True)

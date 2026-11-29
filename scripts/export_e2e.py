"""Exercise an optional export plugin through the real native window."""
import base64
import os
from pathlib import Path
import time

from library_records import note_paths, read_note


def exercise_export(call, nodes, act, root, fixtures, png):
    call("menu", path=["File", "Import…"])
    deadline = time.monotonic() + 5
    while not any(n.get("value") == "Fixture import" for n in nodes()):
        if time.monotonic() > deadline:
            raise AssertionError("Export fixture did not open")
        time.sleep(0.05)
    act("Insert block")
    act("Image or attachment…")
    call("menu", path=["File", "Save"])
    original = next(read_note(p) for p in note_paths(root / "library" / "notes")
                    if read_note(p).get("title") == "Fixture import")
    act("Export note")
    capture = call("capture")
    if os.environ.get("MORY_TEST_IMAGES"):
        image_dir = Path(os.environ["MORY_TEST_IMAGES"])
        image_dir.mkdir(parents=True, exist_ok=True)
        (image_dir / "plugin-export-menu.png").write_bytes(base64.b64decode(capture["png"]))
    act("Export Static site")
    target = fixtures / "site" / "content" / "articles" / "notes" / "Fixture import.md"
    deadline = time.monotonic() + 10
    while not target.exists():
        if time.monotonic() > deadline:
            visible = [n.get("value") or n.get("label") for n in nodes()]
            raise AssertionError(f"Plugin export did not finish: {visible}; files={list(target.parent.glob('*'))}")
        time.sleep(0.05)
    source = target.read_text()
    assert "# Imported heading" in source, source
    assert "/media/" in source, source
    assets = list((fixtures / "site" / "static" / "media").rglob("*.png"))
    assert len(assets) == 1 and assets[0].read_bytes() == png
    exported = next(read_note(p) for p in note_paths(root / "library" / "notes")
                    if read_note(p).get("id") == original["id"])
    assert exported["source"] == original["source"], "Export changed the original note"
    act("Export note")
    act("Export Static site")
    call("idle", timeout=5000)
    assert target.read_text() == source, "Repeated export changed metadata"
    assert len(list((fixtures / "site" / "static" / "media").rglob("*.png"))) == 1
    print("Native export E2E passed: dynamic menu, title, images, unchanged source, repeat export.", flush=True)

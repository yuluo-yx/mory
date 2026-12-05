"""Native pointer regressions for task markers and quote toolbar toggling."""
import base64
import os
from pathlib import Path
import time
from library_records import note_paths, read_note


def exercise_task_controls(call, nodes, act, key, root, fixtures):
    def control(label):
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            found = next((node for node in nodes() if node.get("label") == label), None)
            if found:
                return found
            time.sleep(.02)
        raise AssertionError("Missing control " + label)

    def click(node):
        box = node["bounds"]
        call("input", events=[dict(type="click", x=box["x"]+box["width"]/2,
                                   y=box["y"]+box["height"]/2)])

    def saved(title):
        call("menu", path=["File", "Save"])
        return next(read_note(path) for path in note_paths(root / "library" / "notes")
                    if read_note(path)["title"] == title)["source"]

    for structured in (False, True):
        title = "Task pointer regression " + str(structured)
        source = '<checkbox>Task text</checkbox>' if structured else '- [ ] Task text'
        path = fixtures / "Fixture import.md"
        previous = path.read_bytes()
        try:
            path.write_text(source)
            call("menu", path=["File", "Import…"])
            control("Document title")
            act("Document title", "setValue", text=title)
        finally:
            path.write_bytes(previous)
        marker = control("Toggle task Task text")
        box = marker["bounds"]
        x, y = box["x"]+box["width"]/2, box["y"]+box["height"]/2
        # All clicks use one captured screen point; no accessibility activation
        # or re-locating the checkbox may conceal a layout or multi-click bug.
        for index in range(6):
            if index >= 4:
                time.sleep(.65)
            call("input", events=[dict(type="click", x=x, y=y)])
            current = control("Toggle task Task text")
            assert ("checked" in current.get("states", [])) == (index % 2 == 0), current
            text = next(n for n in nodes() if n.get("value") == "Task text"
                        and n.get("label", "").startswith(("Block text ", "Document editor")))
            selection = text.get("selection", [0, 0])
            assert selection[0] == selection[1], selection
        assert "[ ]" in saved(title), "Repeated clicks did not uncheck the task"
        text = next(n for n in nodes() if n.get("value") == "Task text"
                    and n.get("label", "").startswith(("Block text ", "Document editor")))
        click(text)
        key("Cmd+a")
        for index in range(6):
            click(control("Quote"))
            content = saved(title)
            assert content.count(">") == (index+1) % 2, content
            assert content.count("Task text") == 1 and "[ ]" in content, content
        # Continue typing into the quoted selection, then turn the quote off.
        click(control("Quote"))
        call("input", events=[dict(type="text", text="Updated task")])
        content = saved(title)
        assert content.count(">") == 1 and "[ ]" in content and "Updated task" in content and "Task text" not in content, content
        click(control("Quote"))
        content = saved(title)
        assert ">" not in content and "[ ]" in content and "Updated task" in content, content
        if image_dir := os.environ.get("MORY_TEST_IMAGES"):
            screenshot = Path(image_dir) / ("task-controls-" + str(structured) + ".png")
            screenshot.parent.mkdir(parents=True, exist_ok=True)
            screenshot.write_bytes(base64.b64decode(call("capture")["png"]))
        print("Task controls E2E passed: same-coordinate rapid/slow checkbox clicks / exact selection / quote toggle / continued typing: " + str(structured))

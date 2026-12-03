"""Cross-block selections driven by real native pointer and text-client input."""
import base64
import json
from pathlib import Path
import subprocess
import time

from library_records import note_paths, read_note


def exercise_selection(call, nodes, act, key, root, fixtures):
    heading = "Heading alpha bravo charlie"
    middle = "The complete intervening paragraph."
    item = "List delta echo foxtrot golf"
    retained = "Keep the following list item."
    source = (f"<h1>{heading}</h1><p>{middle}</p>"
              f"<ul><li>{item}</li><li>{retained}</li></ul>")
    replacement = "Replacement 世界"
    screenshot = Path(__file__).resolve().parent.parent / ".cache" / "selection-e2e.png"
    screenshot.parent.mkdir(parents=True, exist_ok=True)
    results = []
    failures = []

    def wait(description, predicate):
        deadline = time.monotonic() + 5
        while True:
            tree = nodes()
            result = predicate(tree)
            if result:
                return result
            if time.monotonic() >= deadline:
                raise AssertionError(f"{description}; body={body(tree)}")
            time.sleep(0.03)

    def body(tree):
        return [node.get("value", "") for node in tree
                if node.get("label", "").startswith("Block text ")]

    def field(value):
        return wait("Missing block text " + repr(value), lambda tree: next((node for node in tree
                    if node.get("label", "").startswith("Block text ")
                    and node.get("value", "") == value), None))

    def saved(title):
        call("menu", path=["File", "Save"])
        nodes()
        matches = [read_note(path) for path in note_paths(root / "library" / "notes")
                   if read_note(path)["title"] == title]
        assert len(matches) == 1, (title, matches)
        return matches[0]["source"]

    def imported(title):
        path = fixtures / "Fixture import.md"
        previous = path.read_bytes()
        try:
            path.write_text(source, encoding="utf-8")
            call("menu", path=["File", "Import…"])
            wait("Import did not open", lambda tree: any(node.get("label") == "Document title"
                 and node.get("value") == "Fixture import" for node in tree))
            act("Document title", "setValue", text=title)
            act("Write")
            for text in (heading, middle, item, retained):
                field(text)
        finally:
            path.write_bytes(previous)

    def midpoint(value):
        # Locate a character through native hit testing, without selecting text
        # through accessibility or assuming a font, DPI, or fixed glyph width.
        node = field(value)
        box = node["bounds"]
        assert box["width"] > 0 and box["height"] > 0, node
        low, high = box["x"] + 1, box["x"] + box["width"] - 1
        y = box["y"] + min(12, box["height"] / 2)
        wanted = len(value) // 2
        for _ in range(14):
            x = (low + high) / 2
            call("input", events=[dict(type="click", x=x, y=y)])
            selection = field(value).get("selection")
            assert selection and selection[0] == selection[1], (value, selection)
            offset = selection[0]
            if offset == wanted:
                return x, y, offset
            if offset < wanted:
                low = x
            else:
                high = x
        raise AssertionError(f"Could not locate middle caret: {value!r}, {selection}")

    def drag():
        end_x, end_y, end = midpoint(item)
        start_x, start_y, start = midpoint(heading)
        # Separate frames preserve the down/move/up lifecycle and exercise
        # cross-block hit testing after the origin editor acquires its caret.
        call("input", events=[dict(type="pointerDown", x=start_x, y=start_y)])
        for step in range(1, 7):
            fraction = step / 6
            call("input", events=[dict(type="pointerMove",
                                       x=start_x + (end_x - start_x) * fraction,
                                       y=start_y + (end_y - start_y) * fraction)])
        call("input", events=[dict(type="pointerUp", x=end_x, y=end_y)])
        return start, end

    for input_path in ("native insertText", "text event"):
        title = "Selection cross-block " + input_path
        result = {"input": input_path}
        try:
            imported(title)
            original = saved(title)
            start, end = drag()
            expected_copy = "\n".join((heading[start:], middle, item[:end]))
            call("menu", path=["Edit", "Copy"])
            copied = subprocess.run(["pbpaste"], check=True, capture_output=True,
                                    text=True, encoding="utf-8").stdout
            result.update(start=start, end=end, copied=copied, expected_copy=expected_copy)
            if input_path == "native insertText":
                screenshot.write_bytes(base64.b64decode(call("capture")["png"]))
                result["screenshot"] = str(screenshot)
            assert copied == expected_copy, ("Incomplete cross-block copy", expected_copy, copied)
            result["copy"] = "passed"
            tree = call("tree")
            focused = next((node for node in tree["nodes"] if node["id"] == tree.get("focus")), None)
            assert focused and focused.get("label", "").startswith("Block text "), focused
            result["focused_before_input"] = focused["label"]
            if input_path == "native insertText":
                # Target the field that already owns focus. This invokes the
                # native TextInputClient.ReplaceText path, not InputText.
                call("act", id=focused["id"], action="insertText", text=replacement)
            else:
                call("input", events=[dict(type="text", text=replacement)])
            actual = body(nodes())
            expected = [heading[:start] + replacement + item[end:], retained]
            result.update(expected_body=expected, actual_body=actual)
            result["replacement"] = "passed" if actual == expected else "failed"
            # Even a failed replacement must be checked for one-step undo.
            call("menu", path=["Edit", "Undo"])
            undone = saved(title)
            result["undo"] = "passed" if undone == original else "failed"
            assert actual == expected, ("Cross-block replacement", expected, actual)
            assert undone == original, ("One undo did not restore the complete document", original, undone)
        except (AssertionError, RuntimeError) as error:
            result["error"] = str(error)
            failures.append(input_path + ": " + str(error))
        results.append(result)
        print("Selection E2E result: " + json.dumps(result, ensure_ascii=False), flush=True)

    print("Selection E2E IME: not exercised; automation has no marked-text composition API. "
          "Unicode insertText is a committed native text-client probe, not an IME session.", flush=True)
    if failures:
        raise AssertionError("Selection E2E failed:\n" + "\n".join(failures))
    act("All notes")
    print("Native selection E2E passed: exact cross-block copy / native insertText / "
          "text event replacement / single-step undo.", flush=True)
    return results

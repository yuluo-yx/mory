"""Exercise native board insertion, drawing, text, history and reopening."""

import base64
import os
from pathlib import Path


def exercise_board(call, nodes, act, key, root, restart):
    def control(label):
        matches = [n for n in nodes() if n.get("label") == label and not n.get("offscreen")]
        assert matches, f"Missing visible control: {label}; tree={nodes()}"
        return matches[0]

    def canvas_point(x, y):
        box = control("Board canvas")["bounds"]
        return box["x"] + x, box["y"] + y

    def drag(x1, y1, x2, y2):
        x1, y1 = canvas_point(x1, y1)
        x2, y2 = canvas_point(x2, y2)
        call("input", events=[dict(type="pointerMove", x=x1, y=y1),
                              dict(type="pointerDown", x=x1, y=y1)])
        call("input", events=[dict(type="pointerMove", x=x2, y=y2)])
        call("input", events=[dict(type="pointerUp", x=x2, y=y2)])

    call("menu", path=["File", "New note"])
    act("Document title", "setValue", text="Native board journey")
    key("Cmd+P")
    act("Search blocks", "setValue", text="Drawing")
    act("Insert Drawing")
    control("Board canvas")
    control("Back to document")
    act("Rectangle")
    drag(90, 90, 280, 220)
    act("Ellipse")
    drag(350, 110, 510, 220)
    act("Arrow")
    drag(280, 155, 350, 165)
    act("Select")
    # Drag the segment midpoint to add a bend, then move that new vertex.
    drag(315, 160, 315, 250)
    drag(315, 250, 325, 235)
    image_dir = os.environ.get("MORY_TEST_IMAGES")
    if image_dir:
        Path(image_dir).mkdir(parents=True, exist_ok=True)
        (Path(image_dir) / "native-board-line-nodes.png").write_bytes(base64.b64decode(call("capture")["png"]))
    act("Text")
    x, y = canvas_point(140, 280)
    call("input", events=[dict(type="click", x=x, y=y)])
    act("Board text", "setValue", text="原生画板 Native drawing")
    text_box = control("Board text")["bounds"]
    assert y < text_box["y"] < y + 100, "Text input is detached from the canvas text"
    image_dir = os.environ.get("MORY_TEST_IMAGES")
    if image_dir:
        Path(image_dir).mkdir(parents=True, exist_ok=True)
        (Path(image_dir) / "native-board-text-input.png").write_bytes(base64.b64decode(call("capture")["png"]))
    act("Apply text")
    act("Eraser")
    drag(80, 120, 110, 120)
    act("Undo")
    act("Select")
    act("Board menu")
    act("Canvas background")
    act("Light blue")
    act("Board menu")
    act("Reset canvas")
    act("Undo")
    act("Image")
    act("Fit")
    image_dir = os.environ.get("MORY_TEST_IMAGES")
    if image_dir:
        Path(image_dir).mkdir(parents=True, exist_ok=True)
        (Path(image_dir) / "native-board-expanded.png").write_bytes(base64.b64decode(call("capture")["png"]))
    act("Done")
    preview_before = control("Drawing preview")["bounds"]
    resize = control("Resize drawing")["bounds"]
    x, y = resize["x"] + resize["width"] / 2, resize["y"] + resize["height"] / 2
    call("input", events=[dict(type="pointerMove", x=x, y=y), dict(type="pointerDown", x=x, y=y)])
    call("input", events=[dict(type="pointerMove", x=x-80, y=y+40)])
    call("input", events=[dict(type="pointerUp", x=x-80, y=y+40)])
    preview_after = control("Drawing preview")["bounds"]
    assert preview_after["width"] < preview_before["width"] - 60, "Preview width did not resize"
    assert preview_after["height"] > preview_before["height"] + 30, "Preview height did not resize"
    assets = list((root / "library" / "assets").glob("*.png"))
    assert any(b"mory.board" in path.read_bytes() for path in assets), "Editable scene was not saved"
    act("Edit drawing")
    control("Board canvas")
    act("Done")
    restart()
    act("Open Native board journey")
    control("Drawing preview")
    act("Edit drawing")
    control("Board canvas")
    act("Done")

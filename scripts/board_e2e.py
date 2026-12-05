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
    act("Text")
    x, y = canvas_point(140, 280)
    call("input", events=[dict(type="click", x=x, y=y)])
    act("Board text", "setValue", text="原生画板 Native drawing")
    act("Apply text")
    act("Image")
    act("Fit")
    image_dir = os.environ.get("MORY_TEST_IMAGES")
    if image_dir:
        Path(image_dir).mkdir(parents=True, exist_ok=True)
        (Path(image_dir) / "native-board-expanded.png").write_bytes(base64.b64decode(call("capture")["png"]))
    act("Done")
    control("Drawing preview")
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

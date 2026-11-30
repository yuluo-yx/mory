"""Find, replacement history and creation destinations in the native window."""
import base64
import json
import os
from pathlib import Path
import time

from library_records import note_paths, read_note


def exercise_find(call, nodes, act, key, root, fixtures):
    image_dir = os.environ.get("MORY_TEST_IMAGES")

    def check(name, predicate):
        try:
            result = predicate()
            assert result is not False, name
        except AssertionError as error:
            print("Find E2E FAILED: " + name + ": " + str(error), flush=True)
            capture("failure", failure=True)
            raise
        else:
            print("Find E2E passed: " + name, flush=True)

    def wait(description, predicate):
        deadline = time.monotonic() + 3
        while True:
            result = predicate(nodes())
            if result:
                return result
            if time.monotonic() >= deadline:
                raise AssertionError(description)
            time.sleep(0.03)

    def control(label):
        return wait("Missing control " + label, lambda tree: next((n for n in tree
                    if n.get("label") == label and "offscreen" not in n.get("states", [])), None))

    def pointer(node, offset=None, kind="click"):
        box = node["bounds"]
        call("input", events=[dict(type=kind, x=box["x"] + (offset if offset is not None else box["width"] / 2),
                                   y=box["y"] + min(12, box["height"] / 2))])

    def click(label):
        pointer(control(label))

    def type_text(text):
        call("input", events=[dict(type="text", text=text)])

    def replace(label, text):
        click(label)
        call("input", events=[dict(type="key", key="Cmd+A"), dict(type="key", key="Backspace"),
                               *([dict(type="text", text=text)] if text else [])])
        assert control(label).get("value", "") == text

    def capture(name, failure=False):
        if not image_dir and not failure:
            return
        destination = Path(image_dir) if image_dir else Path(__file__).resolve().parent.parent / ".cache" / "find-regression" / "failures" / root.name
        destination.mkdir(parents=True, exist_ok=True)
        (destination / (name + ".png")).write_bytes(base64.b64decode(call("capture")["png"]))
        (destination / (name + ".json")).write_text(json.dumps(call("tree"), ensure_ascii=False, indent=2), encoding="utf-8")

    def saved(title):
        call("menu", path=["File", "Save"])
        nodes()
        matches = [read_note(path) for path in note_paths(root / "library" / "notes")
                   if read_note(path)["title"] == title]
        assert len(matches) == 1, (title, matches)
        return matches[0]

    def close_find():
        if any(n.get("label") == "Close find" for n in nodes()):
            replace("Find text", "")
            click("Close find")

    def imported(title, source):
        close_find()
        path = fixtures / "Fixture import.md"
        previous = path.read_bytes()
        try:
            path.write_text(source, encoding="utf-8")
            call("menu", path=["File", "Import…"])
            wait("Import did not open", lambda tree: any(n.get("label") == "Document title"
                 and n.get("value") == "Fixture import" for n in tree))
            replace("Document title", title)
            click("Write")
        finally:
            path.write_bytes(previous)

    def body_nodes():
        return [n for n in nodes() if n.get("label") == "Document editor"
                or n.get("label", "").startswith("Block text ")]

    def focused_find():
        tree = call("tree")
        return any(n.get("label") == "Find text" and n["id"] == tree.get("focus") for n in tree["nodes"])

    def count(expected):
        return wait("Search matches did not show " + expected, lambda tree: any(
            n.get("label") == "Search matches" and expected in {n.get("value"), n.get("text")}
            for n in tree))

    def selected(query):
        for node in body_nodes():
            start, end = sorted(node.get("selection", [0, 0]))
            if start != end and node.get("value", "")[start:end] == query:
                return node
        raise AssertionError("No body selection for " + repr(query) + ": " + repr([
            (n.get("label"), n.get("value"), n.get("selection")) for n in body_nodes()]))

    def position():
        return [(n.get("label"), n.get("selection")) for n in body_nodes()
                if len(set(n.get("selection", [0, 0]))) == 2]

    def opened_find(query):
        key("Cmd+F")
        replace("Find text", query)

    # 首次快捷键后直接发送真实输入，不能通过可访问性动作预先修复搜索焦点。
    for structured in (False, True):
        mode = "xml" if structured else "markdown"
        title = "Find navigation " + mode
        source = "<p>前言 猫咪 one 猫咪 two 猫咪 end</p>" if structured else "前言 猫咪 one 猫咪 two 猫咪 end"
        imported(title, source)
        # all 套件可能保留其他场景的查询，先清理，再从正文焦点验证快捷键。
        opened_find("")
        close_find()
        pointer(body_nodes()[0])
        key("Cmd+Home")
        key("Cmd+F")
        type_text("猫咪")
        capture(mode + "-shortcut")
        check(mode + " Cmd+F accepts immediate input", lambda: control("Find text").get("value") == "猫咪")
        check(mode + " query keeps find focus", focused_find)
        check(mode + " initial match counter", lambda: count("1/3"))
        check(mode + " initial selection", lambda: selected("猫咪"))
        first = position()
        click("Next")
        check(mode + " Next counter", lambda: count("2/3"))
        check(mode + " Next selection", lambda: bool(selected("猫咪")) and position() != first)
        second = position()
        check(mode + " Previous button", lambda: click("Previous"))
        check(mode + " Previous counter", lambda: count("1/3"))
        check(mode + " Previous selection", lambda: position() == first and bool(first))
        click("Find text")
        key("Enter")
        check(mode + " Enter counter", lambda: count("2/3"))
        check(mode + " Enter selection", lambda: position() == second and bool(second))
        check(mode + " Enter preserves find focus", focused_find)
        key("Shift+Enter")
        check(mode + " Shift+Enter counter", lambda: count("1/3"))
        check(mode + " Shift+Enter selection", lambda: position() == first and bool(first))
        key("Shift+Enter")
        check(mode + " Previous wraps", lambda: count("3/3"))
        key("Enter")
        check(mode + " Next wraps", lambda: count("1/3"))
        capture(mode + "-navigation")
        replace("Find text", "missing-query")
        check(mode + " no matches", lambda: count("0/0"))
        replace("Find text", "")
        check(mode + " empty query", lambda: count("0/0"))

        # 搜索词横跨普通文字与加粗片段，选区按可见文字计算。
        title = "Find formatting " + mode
        source = "<p>Before 猫<strong>咪</strong> after</p>" if structured else "Before 猫**咪** after"
        imported(title, source)
        opened_find("猫咪")
        check(mode + " cross-format counter", lambda: count("1/1"))
        check(mode + " cross-format selection", lambda: selected("猫咪"))

        # 点击替换按钮后立即撤销，不先关闭搜索栏，也不先执行保存或焦点修复。
        for action in ("Replace", "Replace all"):
            title = "Find history " + mode + " " + action
            source = "<p>猫 cat 猫</p>\n\n<p>猫 stays here</p>" if structured else "猫 cat 猫\n\n猫 stays here"
            imported(title, source)
            original = saved(title)["source"]
            original_body = [n.get("value", "") for n in body_nodes()]
            opened_find("猫")
            replace("Replace text", "小狗🌱")
            click(action)
            applied_body = [n.get("value", "") for n in body_nodes()]
            expected_count = 3 if action == "Replace all" else 1
            check(mode + " " + action + " applies replacement",
                  lambda: "\n".join(applied_body).count("小狗🌱") == expected_count
                  and "\n".join(applied_body).count("猫") == 3 - expected_count)
            capture(mode + "-" + action.lower().replace(" ", "-") + "-applied")
            key("Cmd+Z")
            check(mode + " " + action + " immediate undo with find open",
                  lambda: [n.get("value", "") for n in body_nodes()] == original_body)
            check(mode + " " + action + " undo keeps find open", lambda: bool(control("Find text")))
            key("Cmd+Shift+Z")
            check(mode + " " + action + " restores exact rendered body",
                  lambda: [n.get("value", "") for n in body_nodes()] == applied_body)
            changed = saved(title)["source"]
            check(mode + " " + action + " immediate redo", lambda: changed.count("小狗🌱") == expected_count
                  and changed.count("猫") == 3 - expected_count)
            if not structured:
                check(mode + " " + action + " exact source", lambda: changed == original.replace("猫", "小狗🌱", expected_count))
            else:
                check(mode + " " + action + " preserves surrounding text", lambda: "cat" in changed and "stays here" in changed)

        # 足够长的文档使目标初始位于屏幕之外，查找后选区必须滚动到可见区域。
        title = "Find distant " + mode
        paragraphs = ["Opening paragraph"] + ["Filler paragraph " + str(i) for i in range(90)] + ["Distant 远处目标 tail"]
        source = "\n\n".join("<p>" + p + "</p>" for p in paragraphs) if structured else "\n\n".join(paragraphs)
        imported(title, source)
        pointer(body_nodes()[0])
        key("Cmd+Home")
        capture(mode + "-distant-before")
        opened_find("远处目标")
        check(mode + " distant count", lambda: count("1/1"))
        check(mode + " distant selection", lambda: selected("远处目标"))
        def visible_target():
            target = selected("远处目标")
            box = target["bounds"]
            return "offscreen" not in target.get("states", []) and box["height"] > 0 and box["y"] >= 0
        check(mode + " distant target visible", visible_target)
        capture(mode + "-distant-after")
        if not structured:
            # 富文本可访问性节点覆盖整个视口，通过屏幕底部真实点击验证滚动后的文字位置。
            def scrolled_rich_view():
                target = control("Document editor")
                box = target["bounds"]
                call("input", events=[dict(type="click", x=box["x"] + 100,
                                           y=box["y"] + box["height"] - 25)])
                current = control("Document editor")
                return min(current.get("selection", [0, 0])) > len(current.get("value", "")) // 2
            check(mode + " distant viewport scrolled", scrolled_rich_view)

    close_find()
    click("All notes")
    folder = "Find regression folder"
    click("New folder")
    type_text(folder)
    key("Enter")
    pointer(control("Folder " + folder), offset=50)
    row = control("Folder " + folder)
    pointer(row, offset=50, kind="pointerMove")

    def new_note_buttons():
        return [n for n in nodes() if n.get("label") == "New note" and n.get("role") == "button"
                and "offscreen" not in n.get("states", [])]

    # 同名按钮按原生几何位置区分：顶栏按钮在最上方，文件夹按钮位于对应行内。
    buttons = new_note_buttons()
    pointer(min(buttons, key=lambda n: n["bounds"]["y"]))
    replace("Document title", "Find root destination")
    check("header plus creates root note after opening folder", lambda: saved("Find root destination").get("folder", "") == "")
    pointer(control("Folder " + folder), offset=50)
    pointer(control("Folder " + folder), offset=50, kind="pointerMove")
    capture("folder-plus-controls")
    row_box = control("Folder " + folder)["bounds"]
    folder_buttons = [n for n in new_note_buttons() if row_box["y"] <= n["bounds"]["y"] < row_box["y"] + row_box["height"]]
    if folder_buttons:
        assert len(folder_buttons) == 1, folder_buttons
        pointer(folder_buttons[0])
    else:
        # 原生树会折叠父按钮的子按钮；使用已读图确认的行尾加号位置点击。
        pointer(control("Folder " + folder), offset=row_box["width"] - 37)
    replace("Document title", "Find folder destination")
    check("folder plus preserves folder destination", lambda: saved("Find folder destination").get("folder") == folder)
    capture("creation-destinations")
    close_find()
    act("All notes")
    print("Native find E2E passed: focus / counters / navigation / formatting / replacement history / scrolling / creation destinations.", flush=True)

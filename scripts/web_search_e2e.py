"""Verify native selection searches while fixture hooks capture browser launches."""
import json
import time
from urllib.parse import parse_qs, urlsplit


def exercise_web_search(call, nodes, act, key, root):
    settings_path = root / "library" / "settings.json"
    fixtures = root / "fixtures"
    selected_log = fixtures / "opened-web-links.jsonl"
    system_log = fixtures / "opened-links.txt"
    original = json.loads(settings_path.read_text())
    previous_browser = original.get("linkBrowser") or "System"
    previous_engine = original.get("searchEngine") or "Google"
    query = "cats & dogs + 中文? #/ 100%"
    source = "Unselected prefix\n\n" + query

    def wait(description, predicate):
        deadline = time.monotonic() + 5
        while True:
            tree = nodes()
            result = predicate(tree)
            if result:
                return result
            if time.monotonic() >= deadline:
                raise AssertionError(f"{description}: {[(n.get('label'), n.get('states')) for n in tree]}")
            time.sleep(0.03)

    def control(label):
        return wait("Missing " + label, lambda tree: next((n for n in tree if n.get("label") == label
                    and "offscreen" not in n.get("states", [])), None))

    def pointer(label):
        # Accessibility marks partially clipped controls as visible. Ensure the
        # whole settings control is inside the scroll viewport before clicking.
        if label in {"Open web links with", "Web search engine"}:
            for _ in range(12):
                tree = nodes()
                target = next((n for n in tree if n.get("label") == label), None)
                pane = control("Settings content")["bounds"]
                if target is None:
                    raise AssertionError("Missing settings control: " + label)
                box = target["bounds"]
                top, bottom = pane["y"] + 8, pane["y"] + pane["height"] - 8
                if top <= box["y"] and box["y"] + box["height"] <= bottom:
                    break
                direction = max(80, box["y"] + box["height"] - bottom + 24) if box["y"] < bottom else 240
                if box["y"] < top:
                    direction = -max(80, top - box["y"] + 24)
                call("input", events=[dict(type="wheel", x=pane["x"] + pane["width"] / 2,
                                           y=pane["y"] + pane["height"] / 2, dy=direction, precise=True)])
            else:
                raise AssertionError(f"Settings control remained clipped: {label}: {box}, viewport={pane}")
        box = control(label)["bounds"]
        call("input", events=[dict(type="click", x=box["x"] + box["width"] / 2,
                                   y=box["y"] + box["height"] / 2)])

    def configure(browser, engine):
        if not any(n.get("label") == "Back from settings" for n in nodes()):
            pointer("Settings")
        pointer("General")
        for label, value in (("Open web links with", browser), ("Web search engine", engine)):
            pointer(label)
            pointer(value)
        pointer("Back from settings")
        saved = json.loads(settings_path.read_text())
        assert (saved.get("linkBrowser") or "System") == browser, saved
        assert (saved.get("searchEngine") or "Google") == engine, saved

    def records(path):
        return path.read_text().splitlines() if path.exists() else []

    def counts():
        return len(records(system_log)), len(records(selected_log))

    def assert_disabled(label):
        before = counts()
        # The automation menu command invokes native menu actions; an empty
        # selection must remain harmless even if the native driver invokes it.
        call("menu", path=["Edit", "Web search"])
        assert counts() == before, "Empty selection launched a browser"
        # The OS menu is outside the surface accessibility tree. The fixture
        # publishes the actual persistent MenuItem state, not a copied predicate.
        state = fixtures / "web-search-menu-enabled.txt"
        wait("Native search menu stayed enabled", lambda tree: state.exists() and state.read_text() == "false")
        assert counts() == before, "Disabled search launched a browser"

    try:
        # Safari is bundled with the macOS host. Browser discovery stays real;
        # only the final launch is captured by the fixture hook.
        configure("System", "Google")
        # Import Markdown independently of the user's preferred new-note type.
        fixture = fixtures / "Fixture import.md"
        previous_fixture = fixture.read_bytes()
        try:
            fixture.write_text(source)
            call("menu", path=["File", "Import…"])
            wait("Search fixture did not open", lambda tree: any(n.get("label") == "Document title"
                 and n.get("value") == "Fixture import" for n in tree))
        finally:
            fixture.write_bytes(previous_fixture)
        act("Document title", "setValue", text="Web search native verification")

        for mode, engine, browser, host in (
            ("Write", "Google", "System", "www.google.com"),
            ("Source", "Bing", "Safari", "www.bing.com"),
            ("Split", "DuckDuckGo", "Safari", "duckduckgo.com"),
        ):
            configure(browser, engine)
            call("menu", path=["View", mode + " mode"])
            if mode == "Write":
                field = wait("Missing writing editor", lambda tree: next((n for n in tree
                             if n.get("label") == "Document editor"
                             or n.get("label", "").startswith("Block text ")), None))
                label = field["label"]
            else:
                label = "Source editor"
            pointer(label)
            key("Cmd+End")
            key("Shift+Home")
            state = fixtures / "web-search-menu-enabled.txt"
            wait("Native search menu stayed disabled", lambda tree: state.exists() and state.read_text() == "true")
            before = counts()
            call("menu", path=["Edit", "Web search"])
            index = 0 if browser == "System" else 1
            wait("Search launch was not captured", lambda tree: counts()[index] == before[index] + 1)
            after = counts()
            assert after[1 - index] == before[1 - index], (before, after)
            if browser == "System":
                raw = records(system_log)[-1]
            else:
                record = json.loads(records(selected_log)[-1])
                assert record["browser"] == browser, record
                raw = record["url"]
            parsed = urlsplit(raw)
            assert parsed.scheme == "https" and parsed.netloc == host and not parsed.fragment, raw
            assert parse_qs(parsed.query) == {"q": [query]}, (query, raw)
            assert "Unselected" not in raw and "%26" in raw and "%2B" in raw and "%23" in raw, raw
            key("Right")
            assert_disabled(label)
            print(f"Web search E2E passed: {mode} / {engine} / {browser} / exact selection encoding / disabled empty selection", flush=True)
    finally:
        key("Escape")
        configure(previous_browser, previous_engine)
    print("Web search E2E passed: browser and search preferences restored", flush=True)

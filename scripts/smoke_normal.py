#!/usr/bin/env python3
"""Smoke test of a NORMAL build of Strom (without STROM_EXPERIMENTAL=1) in a browser.

A normal build works with folders and has the tree, but no language models, no chat, no agents and no Pilot.
This checks exactly that, through the real page, on a private temporary home and config:

    python3 scripts/smoke_normal.py --binary dist/.../strom-server [--browser webkit]

Without --binary it builds the engine from source (go build). Exit status 0 = all passed.
"""
import argparse, json, os, re, shutil, subprocess, sys, tempfile, time, urllib.parse
from pathlib import Path

try:
    from playwright.sync_api import sync_playwright
except ImportError:
    print("playwright is not installed (pip3 install playwright; python3 -m playwright install webkit)"); sys.exit(3)

ROOT = Path(__file__).resolve().parent.parent
results = []


def check(name, fn):
    t = time.time()
    try:
        fn(); results.append((name, True)); print(f"  PASS  {name}")
    except Exception as e:  # noqa
        results.append((name, False)); print(f"  FAIL  {name}: {(str(e).splitlines() or [repr(e)])[0][:200]}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--binary", default="")
    ap.add_argument("--browser", default="chromium", choices=["chromium", "webkit"])
    a = ap.parse_args()
    base = Path(tempfile.mkdtemp(prefix="strom-normal-"))
    home = base / "home"
    for d, names in {"Documents/Payroll": ["Wage types.xlsx", "Plan.docx", "Cutover.pdf"], "Documents/Legal": ["Rules.pdf", "Notes.txt"],
                     "Desktop": ["todo.txt"], "Downloads": ["setup.zip", "report.pdf"]}.items():
        (home / d).mkdir(parents=True, exist_ok=True)
        for n in names:
            (home / d / n).write_text("x" * 100)
    (home / "Documents/Legal/Memo 7.txt").write_text("Agreement about the harbour bridge with Example Ltd.")   # found by meaning only
    binary = a.binary
    if not binary:
        binary = str(base / "strom-normal")
        b = subprocess.run(["go", "build", "-o", binary, "."], cwd=ROOT, capture_output=True, text=True)
        if b.returncode:
            print(b.stderr); sys.exit(2)
    env = dict(os.environ, HOME=str(home), STROM_CONFIG=str(base / "config"), STROM_TRASH=str(base / "trash"),
               STROM_SETTINGS_FILE="1", STROM_AI_FILE_KEYS="1", STROM_OLLAMA_LAUNCH="off")
    proc = subprocess.Popen([binary, "--no-browser", "--test", "--idle", "0", "--port", "0", "--start", str(home / "Documents")],
                            env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    url = None
    t0 = time.time()
    while time.time() - t0 < 60 and not url:
        line = proc.stdout.readline()
        if not line and proc.poll() is not None:
            break
        m = re.search(r"STROM_URL=(\S+)", line or "")
        if m:
            url = m.group(1)
    if not url:
        print("server did not start"); proc.kill(); sys.exit(2)

    # agents: a normal build refuses to run as an MCP server
    def t_no_mcp():
        r = subprocess.run([binary, "--mcp"], env=env, input="", capture_output=True, text=True, timeout=20)
        assert r.returncode != 0 and "not part of this build" in r.stderr, (r.returncode, r.stderr[:200])
    check("no agents: --mcp is refused", t_no_mcp)

    errors = []
    try:
        with sync_playwright() as p:
            browser = p.webkit.launch() if a.browser == "webkit" else p.chromium.launch()
            page = browser.new_page(viewport={"width": 1280, "height": 800})
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.goto(url)
            page.wait_for_selector(".row", timeout=15000)
            api = lambda m, path, body=None: page.evaluate("([m, p, b]) => window.strom.api(m, p, b === null ? undefined : b).then(r => ({ok: true, r}), e => ({ok: false, status: e && e.status, msg: String(e && e.message || e)}))", [m, path, body])

            def t_system():
                for _ in range(20):
                    r = api("GET", "/api/system")
                    if r["ok"]:
                        break
                    page.wait_for_timeout(300)
                assert r["ok"] and r["r"]["models"] is False and r["r"]["experimental"] is False, r
                caps = r["r"].get("capabilities") or {}
                assert r["r"].get("apiVersion") == 1 and caps.get("models") is False and caps.get("mcp") is False and caps.get("experimental") is False, r
            check("the engine says: no models, not experimental", t_system)

            def t_routes():
                bad = []
                for m, path in [("GET", "/api/mind/chats"), ("POST", "/api/mind/chat"), ("GET", "/api/mind/models"), ("POST", "/api/mind/ollama/start"),
                                ("GET", "/api/mind/apple/next"), ("POST", "/api/mind/pull"), ("POST", "/api/mind/garden"), ("GET", "/api/mind/packs"), ("GET", "/api/mcp/scope")]:
                    r = api(m, path, {})
                    if r["ok"] or r.get("status") != 404:
                        bad.append((m, path, r.get("status")))
                assert not bad, bad
            check("every model and agent route answers 404", t_routes)

            def t_no_chat():
                page.wait_for_timeout(1500)
                assert page.locator('.mind-node[data-mind-key="chat"]').count() == 0, "Chat in the sidebar"
                assert page.evaluate("!(window.StromChat && StromChat.available && StromChat.available())"), "chat says it is available"
                assert page.locator("#ask-mode:not([hidden])").count() == 0, "Ask offers Answer"
            check("no Chat in the sidebar, Ask offers no Answer", t_no_chat)

            def t_meaning():   # E1 / ⌘P (DESIGN §19.19): model-free search by meaning
                for _ in range(60):
                    r = api("POST", "/api/mind/search", {"q": "harbour bridge"})
                    if r["ok"] and any(x["name"] == "Memo 7.txt" for x in r["r"]["results"]):
                        break
                    page.wait_for_timeout(500)
                page.click("#search-input")
                page.wait_for_selector('#search-scope .scope-opt[data-scope="meaning"]', state="visible", timeout=8000)
                assert page.locator('#search-scope .scope-opt[data-scope="ask"]:not([hidden])').count() == 0, "Ask shown without models"
                page.click('#search-scope .scope-opt[data-scope="meaning"]')
                page.keyboard.type("harbour bridge")
                page.wait_for_selector('.row[data-path$="/Memo 7.txt"] .row-why', timeout=8000)
                why = page.locator('.row[data-path$="/Memo 7.txt"] .row-why').inner_text()
                assert "harbour" in why, why
                page.keyboard.press("Escape")
                page.locator("#file-list").click(position={"x": 400, "y": 600})
                page.keyboard.press("Control+p")
                page.wait_for_selector("#mind-jump-input", timeout=4000)
                page.keyboard.type("harbour")
                page.wait_for_selector('.mj-item[data-path$="/Memo 7.txt"]', timeout=6000)
                page.keyboard.press("Escape")
                page.evaluate("window.strom.searchScope('names')")
            check("search by meaning (Meaning scope, ⌘P) without a model", t_meaning)

            def t_settings():
                page.evaluate("window.StromMind && StromMind.command('settings')")
                page.wait_for_selector(".mind-subtab", timeout=8000)
                try:
                    tabs = page.locator(".mind-subtab").all_inner_texts()
                    # Connections (local mail, calendars, contacts) needs no model
                    assert [t.strip() for t in tabs] == ["Privacy & Load", "Index", "Connections"], tabs
                    assert page.locator("#mind-use-models").count() == 0, "the Use AI models switch is shown"
                finally:
                    page.keyboard.press("Escape")
                    if page.evaluate("!!(window.StromTools && StromTools.isOpen && StromTools.isOpen())"):
                        page.evaluate("StromTools.close()")
            check("Settings › Intelligence: only Privacy & Load, Index and Connections", t_settings)

            def t_no_experimental_controls():
                exp = ("Make Context Pack…", "Run Gardener Now", "Chat with Your Files", "Open Chat")
                labels = page.evaluate("window.strom.commands().map(c => c.label)")
                assert not [l for l in labels if l in exp], [l for l in labels if l in exp]
                page.click(".row >> nth=0", button="right")
                page.wait_for_selector("#context-menu .menu-item", timeout=5000)
                assert page.locator('#context-menu [data-action="mind-pack"]').count() == 0, "Make Context Pack… in the context menu"
                page.keyboard.press("Escape")
                page.evaluate("StromMind.openInbox()")
                page.wait_for_selector(".mind-inbox-body", timeout=5000)
                assert page.locator("#mind-garden-run").count() == 0, "Run Gardener Now in the Proposals window"
                page.keyboard.press("Escape")
                page.wait_for_timeout(300)
                page.evaluate("StromMind.openPack({})")
                page.wait_for_timeout(300)
                assert page.locator("#mind-pack-name").count() == 0, "the context pack dialog opened"
            check("no context packs, gardener or Chat in menus, the palette or the Proposals window", t_no_experimental_controls)


            def t_tree():
                page.click("#tree-btn")
                fr = None
                for _ in range(60):
                    page.wait_for_timeout(250)
                    fr = page.frame(url=re.compile(r".*/tree/index\.html"))
                    if fr and fr.evaluate("!!(window.__tree && window.StromSelfTest)"):
                        break
                assert fr and fr.evaluate("!!window.__tree"), "the tree did not grow"
                n = fr.evaluate("__tree.leaves.length")
                assert n >= 8, n
                pilot = page.locator("#strom-tree button", has_text="Pilot")
                assert pilot.count() == 0 or not pilot.first.is_visible(), "Start Pilot is offered"
                look = fr.evaluate("getComputedStyle(document.body).backgroundColor")
                assert look == "rgb(255, 255, 255)", "the tree is not white: " + look
                # the tree tests itself: Tree, Net, search, the map that must not move, Related, Sessions, corrections
                r = fr.evaluate("window.StromSelfTest.run()")
                bad = [c["name"] + " [" + c["detail"] + "]" for c in r["checks"] if not c["ok"]]
                assert r["failed"] == 0 and r["passed"] >= 25, bad[:4]
                fr.evaluate("document.getElementById('tree').focus()")
                page.keyboard.press("Escape")
                page.wait_for_timeout(300)
                assert page.evaluate("!stromTree.isOpen()"), "Esc did not close the tree"
                assert page.evaluate("stromPilot.toggle(true) === false && !stromPilot.isOn()"), "the Pilot started"
            check("the tree (Tree and Net) opens white with the files, passes its self-test, has no Pilot, Esc closes it", t_tree)

            def t_one_engine():
                # AD-2: instance.json carries v and headless; a second engine on the same data folder never runs beside it
                inst = json.loads((base / "config" / "instance.json").read_text())
                assert inst.get("v") == 1 and inst.get("headless") is False and inst.get("pid") == proc.pid, inst
                for extra in (["--no-browser"], ["--headless"]):
                    r = subprocess.run([binary, "--test", "--idle", "0", "--port", "0"] + extra, env=env, input="",
                                       capture_output=True, text=True, timeout=30)
                    assert r.returncode == 1 and "another Strom engine" in r.stderr, (extra, r.returncode, r.stderr[-300:])
                assert json.loads((base / "config" / "instance.json").read_text()).get("pid") == proc.pid, "instance.json clobbered"
            check("one engine per data folder: a second one is refused, instance.json has v and headless", t_one_engine)

            def t_store_banner():
                # AD-3: a damaged pins.json is moved aside, the previous copy (.bak) is used and a banner says so
                docs, desk = str(home / "Documents"), str(home / "Desktop")
                assert api("POST", "/api/pins", {"pins": [{"name": "Documents", "path": docs}]})["ok"]
                assert api("POST", "/api/pins", {"pins": [{"name": "Desktop", "path": desk}]})["ok"]
                cfg = base / "config"
                assert json.loads((cfg / "pins.json").read_text()).get("version") == 1
                (cfg / "pins.json").write_text('{"pins": [')
                page.goto(url)   # a browser keeps the token in memory only: reload = the launch link
                page.wait_for_selector(".row", timeout=15000)
                page.wait_for_selector('.store-banner[data-kind="recovered"][data-file$="pins.json"]', timeout=8000)
                r = api("GET", "/api/pins")
                assert r["ok"] and [p["path"] for p in r["r"]["pins"]] == [docs], r
                assert list(cfg.glob("pins.json.corrupt-*")), "the damaged file was not kept"
                page.click('.store-banner[data-kind="recovered"] .btn.primary')
                page.wait_for_timeout(200)
                assert page.locator(".store-banner").count() == 0, "the banner stayed after OK"
                page.goto(url)
                page.wait_for_selector(".row", timeout=15000)
                page.wait_for_timeout(800)
                assert page.locator(".store-banner").count() == 0, "a dismissed banner came back"
            check("a damaged data file: moved aside, previous copy used, a banner says so, OK dismisses it", t_store_banner)

            def t_mind_undo():
                # proposals need no model: a link proposal made through the API, accepted in the inbox, undone from the
                # toast; a second one undone from the inbox's Undo row; a second undo is refused
                docs = home / "Documents"
                page.evaluate("window.stromTree && stromTree.close()")   # the Pilot check above may have opened it again

                def why(step, e):  # one line: the step, the toast and the last lines of Playwright's call log
                    toast = page.evaluate("[...document.querySelectorAll('#toast, #mind-stale')].map(e => e.textContent).join(' / ')")
                    return AssertionError(step + " [" + toast.strip()[:160] + "]: " + " | ".join(l.strip() for l in str(e).splitlines()[-3:]))

                def click(loc, step):
                    try:
                        loc.click(timeout=8000)
                    except Exception as e:
                        raise why(step, e)

                def wait(loc, step, **kw):
                    try:
                        loc.wait_for(timeout=8000, **kw)
                    except Exception as e:
                        raise why(step, e)

                def propose(path, name):
                    r = None
                    for _ in range(60):
                        r = api("POST", "/api/mind/proposals", {"proposals": [{"kind": "link", "targets": [str(path)], "entity": {"name": name, "type": "customer"}}]})
                        if r["ok"] and r["r"]["added"]:
                            return r["r"]["added"][0]["id"]
                        page.wait_for_timeout(500)   # the file is not indexed yet
                    raise AssertionError("no proposal: " + str(r))

                def entity_gone(name):
                    r = api("GET", "/api/mind/entities?q=" + name)
                    return r["ok"] and not [e for e in r["r"]["entities"] if e["name"] == name]

                def accept(pid):
                    page.evaluate("StromMind._reload()")
                    page.evaluate("StromMind.openInbox()")
                    card = page.locator(f'.mind-prop[data-id="{pid}"]')
                    wait(card, "the proposal card")
                    click(card.locator(".mind-accept"), "Accept")
                    wait(page.locator(f'.mind-undo-row[data-id="{pid}"]'), "the Undo row after Accept")

                a = propose(docs / "Payroll" / "Plan.docx", "Examplecorp")
                accept(a)
                act = page.locator("#toast .t-action")
                wait(act, "Undo in the toast")
                assert act.inner_text().strip() == "Undo", act.inner_text()
                assert not entity_gone("Examplecorp"), "the accept did not create the entity"
                click(act, "Undo in the toast")
                wait(page.locator(f'.mind-undo-row[data-id="{a}"]'), "the Undo row gone after Undo in the toast", state="detached")
                for _ in range(20):
                    if entity_gone("Examplecorp"):
                        break
                    page.wait_for_timeout(250)
                assert entity_gone("Examplecorp"), "Undo from the toast left the entity"
                page.keyboard.press("Escape")
                page.wait_for_timeout(300)
                b = propose(docs / "Legal" / "Notes.txt", "Testco")
                accept(b)
                click(page.locator(f'.mind-undo-row[data-id="{b}"] .mind-undo'), "Undo in the inbox")
                wait(page.locator(f'.mind-undo-row[data-id="{b}"]'), "the Undo row gone after Undo in the inbox", state="detached")
                assert entity_gone("Testco"), "Undo from the inbox left the entity"
                r = api("POST", f"/api/mind/proposals/{b}/undo", {})
                assert not r["ok"] and r.get("status") == 400, r
                page.keyboard.press("Escape")
            check("Strom Mind: an accepted link is undone from the toast and from the inbox, once", t_mind_undo)

            def t_mind_data():
                # WP O: "Forget this folder" and "Delete Strom Mind data" are in a normal build and touch no file
                docs = str(home / "Documents")
                legal = docs + "/Legal"
                rules = legal + "/Rules.pdf"
                desktop = str(home / "Desktop")
                before = sorted(str(x) for x in home.rglob("*") if x.is_file())
                step = ["start"]

                def at(name):
                    step[0] = name

                def poll(fn, what, tries=60):
                    for _ in range(tries):
                        v = fn()
                        if v:
                            return v
                        page.wait_for_timeout(250)
                    raise AssertionError(what)

                def node(path):
                    return api("GET", "/api/mind/node?path=" + urllib.parse.quote(path, safe=""))

                def roots():
                    r = api("GET", "/api/mind/roots")
                    # while Delete Strom Mind Data runs, Strom Mind answers 503 for a moment
                    return r["r"]["settings"] if r["ok"] else {"roots": [], "ignores": [], "chosen": True}

                def confirm(title_part):
                    page.wait_for_selector("#confirm:not([hidden])", timeout=5000)
                    title = page.locator("#confirm-title").inner_text()
                    text = page.locator("#confirm-text").inner_text()
                    assert title_part in title, title
                    assert page.evaluate("document.getElementById('confirm').classList.contains('danger')"), "not shown as a destructive action"
                    page.click("#confirm-ok", timeout=5000)
                    return text

                try:
                    at("Strom Mind reads the files")
                    poll(lambda: node(rules)["ok"], "Strom Mind never read " + rules)
                    at("context menu of a folder")
                    page.evaluate("strom.navigate(%s)" % json.dumps(docs))
                    page.wait_for_selector('.row[data-path="%s"]' % legal, timeout=8000)
                    page.click('.row[data-path="%s"]' % legal, button="right", timeout=8000)
                    page.wait_for_selector('#context-menu [data-action="mind-forget"]', timeout=5000)
                    page.click('#context-menu [data-action="mind-forget"]', timeout=5000)
                    at("confirm Forget")
                    text = confirm("Forget")
                    assert "not touched" in text, text
                    poll(lambda: not node(rules)["ok"], "the file is still known after Forget")
                    assert legal + "/**" in roots()["ignores"], roots()["ignores"]
                    at("Settings › Intelligence › Index")
                    page.evaluate("StromMind.settingsSub('index'); StromMind.command('settings')")
                    page.wait_for_selector("#mind-forget-roots .mind-forget-btn", timeout=8000)
                    assert page.locator("#mind-forgotten .mind-list-row[data-path='%s']" % legal).count() == 1, "Legal is not listed as forgotten"
                    n = page.locator("#mind-forget-roots .mind-forget-btn").count()
                    assert n == 3, n
                    at("Forget… in the Index pane")
                    page.click("#mind-forget-roots .mind-forget-btn[data-path='%s']" % desktop, timeout=5000)
                    confirm("Forget")
                    poll(lambda: desktop not in roots()["roots"], "Desktop is still watched after Forget")
                    at("Delete Strom Mind Data")
                    page.wait_for_selector("#mind-delete-all", timeout=8000)
                    page.click("#mind-delete-all", timeout=5000)
                    text = confirm("Delete all Strom Mind data")
                    assert "not touched" in text and "privacy levels" in text, text
                    poll(lambda: (lambda s: legal + "/**" not in s["ignores"] and desktop in s["roots"] and not s.get("chosen"))(roots()),
                         "the folder choice was not reset by Delete Strom Mind Data")
                    at("the files")
                    after = sorted(str(x) for x in home.rglob("*") if x.is_file())
                    assert before == after, set(before) ^ set(after)
                except Exception as e:
                    raise AssertionError("%s: %s" % (step[0], (str(e).splitlines() or [repr(e)])[0]))
                finally:
                    page.keyboard.press("Escape")
                    if page.evaluate("!!(window.StromTools && StromTools.isOpen && StromTools.isOpen())"):
                        page.evaluate("StromTools.close()")
            check("Strom Mind data controls: Forget a folder (context menu, Settings › Index), Delete Strom Mind Data, no file touched", t_mind_data)

            def t_menu_highlight():   # a menu has one highlighted item per level, for mouse and keyboard alike (menuhl.js)
                lit = lambda: page.evaluate("""() => { const o = {}; for (const m of document.querySelectorAll('.menu')) { if (m.hidden) continue;
                    const l = [...m.querySelectorAll('.menu-item')].filter((x) => { const bg = getComputedStyle(x).backgroundColor;
                        return bg !== 'rgba(0, 0, 0, 0)' && bg !== 'transparent' && !(x.classList.contains('checked') && !x.classList.contains('active')); })
                      .map((x) => x.querySelector('.mi-label').textContent);
                    if (l.length) o[m.id] = l; } return o; }""")
                def want(step, exp):
                    got = lit()
                    assert got == exp, "%s: highlighted %s, expected %s" % (step, got, exp)
                def mid(sel):
                    b = page.locator(sel).first.bounding_box()
                    return round(b["x"] + b["width"] / 2), round(b["y"] + b["height"] / 2), b
                item = lambda menu, label: '#%s .menu-item:has(.mi-label:text-is("%s"))' % (menu, label)
                # what WebKit does under a resting pointer after a scroll or a change of the page: the last mousemove again
                again = lambda x, y: page.evaluate("([x, y]) => { const t = document.elementFromPoint(x, y); t && t.dispatchEvent(new MouseEvent('mousemove', {bubbles: true, cancelable: true, clientX: x, clientY: y, view: window})); }", [x, y])
                page.keyboard.press("Escape")
                page.evaluate("window.strom.navigate && window.strom.navigate(%s)" % json.dumps(str(home / "Documents" / "Legal")))
                page.wait_for_selector('.row[data-path$="/Notes.txt"]', timeout=8000)
                try:
                    rx, ry, _ = mid('.row[data-path$="/Notes.txt"] .name')
                    page.mouse.click(rx, ry, button="right")
                    page.wait_for_selector("#context-menu:not([hidden])", timeout=4000)
                    want("a menu that has just opened", {})
                    again(rx, ry)
                    want("the pointer rests where the menu opened", {})
                    tx, ty, tb = mid(item("context-menu", "Tags"))
                    zx, zy, _ = mid(item("context-menu", "Compress to ZIP"))
                    page.mouse.move(tx, ty); page.mouse.move(zx, zy)          # across a submenu item on to its neighbour
                    page.wait_for_timeout(450)
                    want("swept across Tags on to Compress to ZIP", {"context-menu": ["Compress to ZIP"]})
                    assert page.locator("#sub-menu:not([hidden])").count() == 0, "the submenu of an item the pointer only crossed opened"
                    page.mouse.move(tx, ty); page.mouse.move(tb["x"] - 80, ty)   # out of the menu before the submenu delay ran out
                    page.wait_for_timeout(350)
                    want("left the menu from Tags", {})
                    page.mouse.move(tx, ty, steps=2)
                    page.wait_for_selector("#sub-menu:not([hidden]) .menu-item", timeout=4000)
                    first = page.locator("#sub-menu .menu-item:not(.disabled) .mi-label").first.inner_text()
                    sx, sy, _ = mid(item("sub-menu", first))
                    page.mouse.move(sx, ty, steps=3); page.mouse.move(sx, sy, steps=2)
                    want("in the submenu", {"context-menu": ["Tags"], "sub-menu": [first]})
                    page.mouse.move(zx, zy, steps=4)
                    want("back on another item, the submenu still closing", {"context-menu": ["Compress to ZIP"]})
                    page.keyboard.press("ArrowUp")
                    want("the keyboard takes over from the resting mouse", {"context-menu": ["Move to Trash"]})
                    again(zx, zy)
                    want("the resting pointer does not take it back", {"context-menu": ["Move to Trash"]})
                    page.mouse.move(zx, zy - 1)
                    want("the moving mouse does", {"context-menu": ["Compress to ZIP"]})
                    page.keyboard.press("Escape")
                    # the More menu has real buttons: the same single highlight, nothing left over when it opens again
                    page.click("#cmd-more")
                    page.wait_for_selector("#more-menu:not([hidden])", timeout=4000)
                    page.keyboard.press("ArrowDown"); page.keyboard.press("ArrowDown")
                    qx, qy, _ = mid("#cmd-info")
                    page.mouse.move(qx, qy, steps=2)
                    want("More: the mouse after the keyboard", {"more-menu": ["Get Info"]})
                    page.keyboard.press("ArrowDown")
                    assert len(lit().get("more-menu", [])) == 1, "More: keyboard after mouse: %s" % lit()
                    page.keyboard.press("Escape")
                    page.click("#cmd-more")
                    page.wait_for_selector("#more-menu:not([hidden])", timeout=4000)
                    want("More opened again", {})
                finally:
                    page.keyboard.press("Escape"); page.keyboard.press("Escape")
                    page.mouse.move(700, 500)
            check("menus: one highlighted item per level, mouse and keyboard share it, a resting pointer takes nothing", t_menu_highlight)

            def t_system_appearance():
                # DESIGN 11.3: the engine reports System Settings › Appearance, the page turns it into tokens, in both looks
                snap = page.evaluate("() => window.strom.api('GET', '/api/finder')")
                ap = snap["prefs"]["appearance"]
                assert ap["accent"] == "multicolor" and ap["scrollBars"] == "automatic", ap
                tok = "() => { const cs = getComputedStyle(document.documentElement), o = {}; for (const k of ['--accent', '--accent-fill', '--accent-vivid', '--highlight']) o[k] = cs.getPropertyValue(k).trim().toUpperCase(); o.attr = document.documentElement.dataset.accent; o.look = document.documentElement.dataset.look; return o; }"
                blue = page.evaluate(tok)
                assert blue["--accent-vivid"] in ("#007AFF", "#0A84FF") and blue["attr"] == "multicolor", blue
                try:
                    page.evaluate("() => StromSystem.set({accent: 'purple', highlight: '#C0F6AD', reduceTransparency: true})")
                    mac = page.evaluate(tok)
                    assert mac["--accent-vivid"] in ("#953D96", "#A550A7") and mac["attr"] == "purple" and mac["look"] == "mac", mac
                    assert mac["--accent-fill"] != blue["--accent-fill"] and mac["--highlight"] != blue["--highlight"], mac
                    assert page.evaluate("() => document.documentElement.hasAttribute('data-reduce-transparency') && getComputedStyle(document.documentElement).getPropertyValue('--glass-blur').trim() === 'none'")
                    page.evaluate("() => window.strom.setSettings({look: 'classic'})")
                    page.wait_for_timeout(600)
                    assert page.evaluate("() => document.documentElement.dataset.look") == "classic"
                    classic = page.evaluate(tok)
                    assert all(classic[k] == mac[k] for k in ("--accent", "--accent-fill", "--accent-vivid", "--highlight")), (mac, classic)
                    # every style sheet: no accent token left unresolved in Classic
                    assert page.evaluate("() => { const b = document.createElement('button'); b.className = 'btn primary'; document.body.appendChild(b); const c = getComputedStyle(b).backgroundColor; b.remove(); return c; }") not in ("", "rgba(0, 0, 0, 0)")
                finally:
                    page.evaluate("() => { StromSystem.set({accent: 'multicolor', highlight: '', reduceTransparency: false}); return window.strom.setSettings({look: 'mac'}); }")
                    page.wait_for_timeout(600)
            check("system appearance: the engine reports it, accent and highlight tokens follow in both looks", t_system_appearance)

            def t_errors():
                assert not errors, errors[:3]
            check("no script errors", t_errors)
            browser.close()
    finally:
        proc.terminate()
        try:
            proc.wait(5)
        except Exception:  # noqa
            proc.kill()
        shutil.rmtree(base, ignore_errors=True)
    passed = sum(1 for _, ok in results if ok)
    print(f"{passed} of {len(results)} passed")
    sys.exit(0 if passed == len(results) else 1)


if __name__ == "__main__":
    main()

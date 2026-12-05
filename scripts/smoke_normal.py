#!/usr/bin/env python3
"""Smoke test of a NORMAL build of Strom (without STROM_EXPERIMENTAL=1) in a browser.

A normal build works with folders and has the tree, but no language models, no chat, no agents and no Pilot.
This checks exactly that, through the real page, on a private temporary home and config:

    python3 scripts/smoke_normal.py --binary dist/.../strom-server [--browser webkit]

Without --binary it builds the engine from source (go build). Exit status 0 = all passed.
"""
import argparse, json, os, re, shutil, subprocess, sys, tempfile, time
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

            def t_settings():
                page.evaluate("window.StromMind && StromMind.command('settings')")
                page.wait_for_selector(".mind-subtab", timeout=8000)
                tabs = page.locator(".mind-subtab").all_inner_texts()
                assert [t.strip() for t in tabs] == ["Privacy & Load", "Index"], tabs
                assert page.locator("#mind-use-models").count() == 0, "the Use AI models switch is shown"
                page.keyboard.press("Escape")
                if page.evaluate("!!(window.StromTools && StromTools.isOpen && StromTools.isOpen())"):
                    page.evaluate("StromTools.close()")
            check("Settings › Intelligence: only Privacy & Load and Index", t_settings)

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

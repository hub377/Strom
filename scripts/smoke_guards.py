#!/usr/bin/env python3
"""Browser checks that a destructive action in the page needs a deliberate act of the user.

    python3 scripts/smoke_guards.py [--binary PATH] [--browser chromium|webkit]

On a private temporary home and config, through the real page:
  * a held Delete key trashes one item, not one after another (auto-repeat)
  * a held Return that pressed the button asking a question doesn't answer it; a new press does
  * a drop whose drag data names files (application/x-strom-paths) but didn't start in Strom's list moves nothing
    and attaches nothing to Chat; a real drag of a row still moves it
  * a reveal from the CLI or an agent while the user works keeps their tab, folder and selection
  * turning on a folder rule that applies to all items asks first and says how many items match

Without --binary it builds the experimental engine (Chat is part of it). Exit status 0 = all passed.
"""
import argparse, json, os, re, shutil, subprocess, sys, tempfile, threading, time, urllib.request
from pathlib import Path

try:
    from playwright.sync_api import sync_playwright
except ImportError:
    print("playwright is not installed (pip3 install playwright; python3 -m playwright install chromium)"); sys.exit(3)

ROOT = Path(__file__).resolve().parent.parent
results = []
CLEANUP = []   # run before every check, so one failing check doesn't leave a dialog or window open for the next


def check(name, fn):
    for c in CLEANUP:
        try:
            c()
        except Exception:  # noqa
            pass
    try:
        fn(); results.append((name, True)); print(f"  PASS  {name}")
    except Exception as e:  # noqa
        results.append((name, False)); print(f"  FAIL  {name}: {(str(e).splitlines() or [repr(e)])[0][:300]}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--binary", default="")
    ap.add_argument("--browser", default="chromium", choices=["chromium", "webkit"])
    a = ap.parse_args()
    base = Path(tempfile.mkdtemp(prefix="strom-guards-"))
    home = base / "home"
    docs, other, old = home / "Documents", home / "Elsewhere", home / "Old downloads"
    for d in (docs / "Target", other, old):
        d.mkdir(parents=True, exist_ok=True)
    for i in range(1, 7):
        (docs / f"note-{i}.txt").write_text(f"note {i}")
    (docs / "drag-me.txt").write_text("x")
    (other / "contract.txt").write_text("x")
    (other / "plan.txt").write_text("x")
    for i in range(3):
        (old / f"old-{i}.txt").write_text("x")
    wide, empty = home / "Wide", home / "Empty"
    for d in (wide, empty):
        d.mkdir()
    for i in range(4):
        (wide / f"old-{i}.txt").write_text("x")

    binary = a.binary
    if not binary:
        binary = str(base / "strom")
        b = subprocess.run(["go", "build", "-ldflags", "-X strom/internal/fsapi.ExperimentalBuild=1", "-o", binary, "."], cwd=ROOT, capture_output=True, text=True)
        if b.returncode:
            print(b.stderr); sys.exit(2)
    config = base / "config"
    env = dict(os.environ, HOME=str(home), STROM_CONFIG=str(config), STROM_TRASH=str(base / "trash"),
               STROM_SETTINGS_FILE="1", STROM_AI_FILE_KEYS="1", STROM_OLLAMA_LAUNCH="off")
    proc = subprocess.Popen([binary, "--no-browser", "--test", "--idle", "0", "--port", "0", "--start", str(docs)],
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
    threading.Thread(target=lambda: [None for _ in proc.stdout], daemon=True).start()   # drain the log
    origin = re.match(r"(https?://[^/]+)", url).group(1)

    def remote(cmd, path):
        """What `strom --reveal` and an agent's strom_open send: POST /api/remote with the client token."""
        token = json.loads((config / "instance.json").read_text())["token"]
        req = urllib.request.Request(origin + "/api/remote", data=json.dumps({"cmd": cmd, "path": path}).encode(), method="POST",
                                     headers={"Content-Type": "application/json", "X-Strom-Token": token})
        return json.loads(urllib.request.urlopen(req, timeout=10).read())

    errors = []
    try:
        with sync_playwright() as p:
            chrome = "/usr/bin/google-chrome" if os.path.exists("/usr/bin/google-chrome") else None   # as scripts/smoke.py
            browser = p.webkit.launch() if a.browser == "webkit" else (p.chromium.launch(executable_path=chrome, args=["--no-sandbox"]) if chrome else p.chromium.launch())
            page = browser.new_page(viewport={"width": 1280, "height": 800})
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.goto(url)
            page.wait_for_selector(f'.row[data-path="{docs}/note-1.txt"]', timeout=15000)
            row = lambda pth: page.locator(f'.row[data-path="{pth}"]')
            api = lambda m, path, body=None: page.evaluate("([m, p, b]) => window.strom.api(m, p, b === null ? undefined : b)", [m, path, body])
            dialog_open = lambda: page.evaluate("!document.getElementById('confirm').hidden")
            status = lambda: page.evaluate("(document.querySelector('.modal[data-modal=\"rules\"] .tl-status') || {}).textContent || ''")

            def wait_for(expr, timeout=5000):
                end = time.time() + timeout / 1000
                while time.time() < end:
                    if page.evaluate(expr):
                        return
                    time.sleep(0.05)
                raise AssertionError("timed out waiting for: " + expr)

            def close_tools():   # and wait until the closing window is gone: the next one has the same element ids
                page.evaluate("StromTools.close()")
                wait_for("!document.querySelector('.modal[data-modal]')")

            def reset():
                if dialog_open():
                    page.click("#confirm-cancel")
                page.evaluate("window.StromChat && StromChat.isOpen && StromChat.isOpen() && StromChat.toggle(false)")
                if page.evaluate("!!(window.StromTools && StromTools.isOpen && StromTools.isOpen())"):
                    close_tools()
            CLEANUP.append(reset)

            def t_held_delete():
                row(f"{docs}/note-1.txt").click()
                page.keyboard.down("Delete")            # the press: note-1 goes, note-2 is selected
                wait_for(f"!document.querySelector('.row[data-path=\"{docs}/note-1.txt\"]') && window.strom.selection().length === 1")
                for _ in range(3):                      # the key is still held: auto-repeat
                    page.keyboard.down("Delete")
                    page.wait_for_timeout(400)
                page.keyboard.up("Delete")
                gone = [i for i in range(1, 7) if not (docs / f"note-{i}.txt").exists()]
                assert gone == [1], f"a held Delete trashed note-{gone}"
                page.keyboard.press("Delete")           # a new press trashes the selected item
                wait_for(f"!document.querySelector('.row[data-path=\"{docs}/note-2.txt\"]')")
                assert not (docs / "note-2.txt").exists() and (docs / "note-3.txt").exists()
            check("a held Delete key trashes one item; a new press trashes the next", t_held_delete)

            def t_held_return():
                api("POST", "/api/rules", {"rules": [{"name": "Rule A", "enabled": False, "folder": str(other), "recursive": False, "match": "all", "applyTo": "new",
                                                      "conditions": [{"field": "name", "op": "contains", "value": "zzz"}], "actions": [{"type": "trash"}]}]})
                page.evaluate("StromTools.open('rules')")
                page.wait_for_selector("#rule-delete:not([disabled])", timeout=5000)
                page.wait_for_timeout(300)
                page.locator("#rule-delete").focus()
                page.keyboard.down("Enter")             # presses Delete: "Delete “Rule A”?"
                wait_for("!document.getElementById('confirm').hidden")
                for _ in range(3):                      # Return still held: auto-repeat
                    page.keyboard.down("Enter")
                    page.wait_for_timeout(150)
                page.keyboard.up("Enter")
                page.wait_for_timeout(200)
                assert dialog_open(), "the auto-repeat of Return answered the question"
                assert len(api("GET", "/api/rules")["rules"]) == 1, "the rule was deleted"
                page.keyboard.press("Enter")            # a new press answers it
                wait_for("document.getElementById('confirm').hidden")
                page.wait_for_timeout(300)
                assert api("GET", "/api/rules")["rules"] == [], "a new Return didn't confirm"
                # a Return whose keyup never came (released while ⌘ was down, macOS) doesn't swallow the first
                # deliberate press of the next question
                api("POST", "/api/rules", {"rules": [{"name": "Rule A", "enabled": False, "folder": str(other), "recursive": False, "match": "all",
                                                      "applyTo": "new", "conditions": [{"field": "name", "op": "contains", "value": "zzz"}],
                                                      "actions": [{"type": "trash"}]}]})
                close_tools()
                page.evaluate("StromTools.open('rules')")
                page.wait_for_selector("#rule-delete:not([disabled])", timeout=5000)
                page.wait_for_timeout(300)
                page.evaluate("window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }))")   # down, no keyup
                page.click("#rule-delete")
                wait_for("!document.getElementById('confirm').hidden")
                page.keyboard.press("Enter")
                wait_for("document.getElementById('confirm').hidden")
                page.wait_for_timeout(300)
                assert api("GET", "/api/rules")["rules"] == [], "the first press after a lost keyup didn't confirm"
                close_tools()
            check("a held Return doesn't answer the question its press opened; a new press does", t_held_return)

            # a drag another page could start: Strom's own type, any paths, dropped on `sel`
            forged = """([src, sel]) => {
              const dt = new DataTransfer();
              dt.setData('application/x-strom-paths', JSON.stringify([src]));
              dt.setData('text/plain', src);
              const t = document.querySelector(sel);
              const r = t.getBoundingClientRect();
              const o = { bubbles: true, cancelable: true, dataTransfer: dt, clientX: r.left + 20, clientY: r.top + 5 };
              for (const type of ['dragenter', 'dragover', 'drop']) t.dispatchEvent(new DragEvent(type, o));
            }"""

            def t_forged_drop():
                page.evaluate(forged, [str(other / "contract.txt"), f'.row[data-path="{docs}/Target"]'])
                page.wait_for_timeout(1200)
                assert (other / "contract.txt").exists() and not (docs / "Target" / "contract.txt").exists(), "a forged drop moved the file"
                row(f"{docs}/drag-me.txt").drag_to(row(f"{docs}/Target"))   # a real drag of a row still moves it
                end = time.time() + 5
                while time.time() < end and not (docs / "Target" / "drag-me.txt").exists():
                    time.sleep(0.1)
                assert (docs / "Target" / "drag-me.txt").exists(), "a real drag of a row didn't move it"
            check("a drop that didn't start in Strom's list moves nothing; a dragged row still moves", t_forged_drop)

            def t_forged_chat_drop():
                # Chat shown as if a model were set up: the drop is checked here, not the model
                page.evaluate("StromChat._state.avail = true; StromChat.toggle(true, { focus: false, quiet: true })")
                page.wait_for_selector("#chat-log", timeout=5000)
                page.evaluate(forged, [str(other / "contract.txt"), "#chat"])
                page.wait_for_timeout(300)
                att = page.evaluate("StromChat._state.attachments.map((x) => x.path)")
                assert att == [], f"a forged drop attached {att} to Chat"
                row(f"{docs}/Target").drag_to(page.locator("#chat-log"))   # Strom's own row still attaches
                wait_for("StromChat._state.attachments.length === 1")
                page.evaluate("StromChat.clearAttachments(true)")
            check("a drop that didn't start in Strom's list attaches nothing to Chat; a dragged row does", t_forged_chat_drop)

            def t_remote_reveal():
                page.evaluate(f"window.strom.navigate({json.dumps(str(docs))})")
                wait_for(f"window.strom.current() === {json.dumps(str(docs))}")
                mine = f"{docs}/note-6.txt"
                row(mine).click()
                tabs = page.evaluate("window.strom.tabs().length")
                r = remote("reveal", str(other / "plan.txt"))
                assert r.get("clients") == 1, r
                wait_for(f"window.strom.tabs().length === {tabs + 1}")
                page.wait_for_timeout(500)
                assert page.evaluate("window.strom.current()") == str(docs), "the reveal changed the user's folder"
                assert page.evaluate("window.strom.selection().map((e) => e.path)") == [mine], "the reveal replaced the user's selection"
                assert page.evaluate("window.strom.tabs()")[-1] == str(other)
                # the user switched to another app (the window lost focus): a second reveal still keeps their tab,
                # and reuses the reveal tab they haven't looked at instead of adding one more
                page.evaluate("document.hasFocus = () => false")
                remote("reveal", str(other / "contract.txt"))
                page.wait_for_timeout(800)
                page.evaluate("delete document.hasFocus")
                assert page.evaluate("window.strom.tabs().length") == tabs + 1, "a second reveal added another tab"
                assert page.evaluate("window.strom.current()") == str(docs), "an unfocused reveal changed the user's folder"
                assert page.evaluate("window.strom.selection().map((e) => e.path)") == [mine], "an unfocused reveal replaced the selection"
                page.locator("#toast .t-action").click()   # "Show" goes to the item
                wait_for(f"window.strom.selection().map((e) => e.path).join() === {json.dumps(str(other / 'contract.txt'))}")
            check("a reveal from the CLI or an agent keeps the user's tab and selection", t_remote_reveal)

            def t_rule_all_items():
                rule = {"name": "Clean up", "enabled": False, "folder": str(old), "recursive": False, "match": "all", "applyTo": "all",
                        "conditions": [{"field": "name", "op": "startsWith", "value": "old-"}], "actions": [{"type": "trash"}]}
                api("POST", "/api/rules", {"rules": [rule]})
                page.evaluate("StromTools.open('rules')")
                page.wait_for_selector(".rule-toggle", timeout=5000)
                page.wait_for_timeout(300)
                page.locator(".rule-toggle").first.click()
                wait_for("!document.getElementById('confirm').hidden")
                text = page.inner_text("#confirm-text")
                assert "3 items" in text and "already in the folder" in text, text
                page.click("#confirm-cancel")
                page.wait_for_timeout(300)
                assert api("GET", "/api/rules")["rules"][0]["enabled"] is False, "Cancel turned the rule on"
                assert not page.locator(".rule-toggle").first.is_checked()
                page.wait_for_timeout(3000)            # a turned-on rule would have run by now (2 s debounce)
                assert len(list(old.iterdir())) == 3, "the files were handled"
                page.locator(".rule-toggle").first.click()
                wait_for("!document.getElementById('confirm').hidden")
                page.click("#confirm-ok")
                wait_for("window.strom.api('GET', '/api/rules').then((r) => r.rules[0].enabled)")
                assert "existing ones" in status(), status()
                close_tools()
                # an enabled rule switched from New items to All items asks before it is saved
                api("POST", "/api/rules", {"rules": [dict(rule, name="Tidy", folder=str(other), applyTo="new", enabled=True,
                                                          conditions=[{"field": "name", "op": "is", "value": "plan.txt"}])]})
                page.evaluate("StromTools.open('rules')")
                page.wait_for_selector("#rule-applyto", timeout=5000)
                page.select_option("#rule-applyto", "all")
                page.click("#rule-save")
                wait_for("!document.getElementById('confirm').hidden")
                assert "1 item" in page.inner_text("#confirm-text")
                page.click("#confirm-cancel")
                page.wait_for_timeout(300)
                assert api("GET", "/api/rules")["rules"][0]["applyTo"] == "new", "saved without asking"
                close_tools()
                # an enabled All-items rule whose folder changes asks before it is saved: the engine handles every
                # existing match of the changed rule again
                api("POST", "/api/rules", {"rules": [dict(rule, name="Wide", folder=str(empty), enabled=True)]})
                page.evaluate("StromTools.open('rules')")
                page.wait_for_selector("#rule-folder", timeout=5000)
                page.fill("#rule-folder", str(wide))
                page.click("#rule-save")
                wait_for("!document.getElementById('confirm').hidden")
                assert "4 items" in page.inner_text("#confirm-text"), page.inner_text("#confirm-text")
                page.click("#confirm-cancel")
                page.wait_for_timeout(3000)            # a saved rule would have run by now (2 s debounce)
                assert api("GET", "/api/rules")["rules"][0]["folder"] == str(empty), "saved without asking"
                assert len(list(wide.iterdir())) == 4, "the files were handled"
                assert "Not saved" in status(), status()
                # a rename alone asks too: the engine forgets what the rule already handled on any change
                close_tools()
                page.evaluate("StromTools.open('rules')")
                page.wait_for_selector("#rule-name", timeout=5000)
                page.fill("#rule-name", "Wide 2")
                page.click("#rule-save")
                wait_for("!document.getElementById('confirm').hidden")
                page.click("#confirm-cancel")
                page.wait_for_timeout(300)
                assert api("GET", "/api/rules")["rules"][0]["name"] == "Wide", "saved without asking"
                api("POST", "/api/rules", {"rules": []})
                close_tools()
            check("turning on a rule for all items asks first and says how many items match", t_rule_all_items)

            def t_no_errors():
                assert not errors, "; ".join(errors[:3])
            check("no errors in the page", t_no_errors)
            browser.close()
    finally:
        proc.terminate()
        try:
            proc.wait(5)
        except Exception:  # noqa
            proc.kill()
        shutil.rmtree(base, ignore_errors=True)
    failed = [n for n, ok in results if not ok]
    print(f"{len(results) - len(failed)} passed, {len(failed)} failed")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()

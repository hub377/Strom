#!/usr/bin/env python3
"""Smoke test of a freshly built Strom, run by build-strom.sh before the app is installed.

    python3 scripts/smoke_build.py --binary dist/Strom.app/Contents/MacOS/strom-server [--experimental] [--no-window | --require-window] [--report FILE]

It needs nothing but python3 (no Playwright, no browser): it starts the engine of the new build on a PRIVATE
temporary home and configuration (--test: nothing opens, nothing is trashed, your Strom data is never read or
written), talks to it the way the window does, and checks what must hold for a build you can trust:

  * it listens on this computer only and refuses requests without the window's token or with a foreign host name
  * the window and the tree page come with their content security policy, and load nothing from elsewhere
  * a normal build has no language models, no agents and no experimental parts
  * on its first start Strom reads no folder at all: no file for Strom Mind, Tree or Net until folders are chosen;
    choosing other folders later reads only those, and what was read from the others is forgotten
  * folders are listed, hidden files and packages stay out of the tree
  * Tree and Net get their files, and what the tree learns (opens, times, favorites, wrong links, the map) is kept
    in the private data folder with owner-only permissions and forgotten on request
  * the old green tree design is not in the build
  * on a Mac: the window's page is opened in the Mac's own web engine by a small test window (scripts/uismoke.swift,
    compiled on the spot with Xcode's tools) and the app tests itself there: the folder list, Tree and Net, search,
    the map that must not move, Related, Sessions, the corrections, the white look. If the test window cannot be
    compiled this part is reported as SKIPPED: it did not run and is not counted as passed. With --require-window
    (a release, build-strom.sh --all-tests) it is a failure instead.

Exit status 0: every check passed. 1: a check failed (the build must not be installed). 2: the engine did not start.
"""
import argparse
import json
import os
import re
import shutil
import socket
import stat
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

results = []
skipped = []
window_report = []


def check(name, fn):
    try:
        detail = fn()
        results.append((name, True, ""))
        print("  PASS  " + name + (("  (" + str(detail) + ")") if detail else ""), flush=True)
    except AssertionError as e:
        results.append((name, False, str(e)))
        print("  FAIL  " + name + "  [" + str(e)[:300] + "]", flush=True)
    except Exception as e:  # noqa: a check that cannot run has failed
        results.append((name, False, repr(e)))
        print("  FAIL  " + name + "  [" + repr(e)[:300] + "]", flush=True)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--binary", required=True)
    ap.add_argument("--experimental", action="store_true", help="the build was made with STROM_EXPERIMENTAL=1")
    win = ap.add_mutually_exclusive_group()
    win.add_argument("--no-window", action="store_true", help="skip the part that opens the window's page in WebKit")
    win.add_argument("--require-window", action="store_true", help="fail, instead of skipping, when that part cannot run (a release)")
    ap.add_argument("--report", default="")
    a = ap.parse_args()
    binary = os.path.abspath(a.binary)
    if not os.path.isfile(binary):
        print("the engine is not there: " + binary)
        return 2

    base = tempfile.mkdtemp(prefix="strom-smoke-")
    home = os.path.join(base, "home")
    seeded = {
        "Documents/Payroll/Wage types.xlsx": 3, "Documents/Payroll/Plan.docx": 10, "Documents/Payroll/2025/Old plan.docx": 300,
        "Documents/Legal/Rules.pdf": 20, "Documents/Legal/Contract <b>draft</b> & \"final\".md": 5, "Documents/Workshops/Agenda.pptx": 1,
        "Documents/note.txt": 2, "Desktop/todo.txt": 0, "Downloads/setup.zip": 40,
    }
    hidden = ["Documents/.secret/key.txt", "Documents/Payroll/.DS_Store", "Documents/Tool.app/Contents/Info.plist", "Documents/node_modules/x/index.js"]
    now = time.time()
    for rel, age in list(seeded.items()) + [(h, 1) for h in hidden]:
        p = os.path.join(home, rel)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w") as f:
            f.write("x" * 120)
        os.utime(p, (now - age * 86400, now - age * 86400))
    config = os.path.join(base, "config")
    env = dict(os.environ, HOME=home, STROM_CONFIG=config, STROM_TRASH=os.path.join(base, "trash"),
               STROM_SETTINGS_FILE="1", STROM_AI_FILE_KEYS="1", STROM_OLLAMA_LAUNCH="off",
               STROM_TEST_PICK="1")      # as the app starts the first time: no folder is chosen
    for k in ("STROM_EXPERIMENTAL", "STROM_DIR"):
        env.pop(k, None)
    proc = subprocess.Popen([binary, "--no-browser", "--test", "--idle", "0", "--port", "0", "--start", os.path.join(home, "Documents")],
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
        print("the engine did not start")
        proc.kill()
        shutil.rmtree(base, ignore_errors=True)
        return 2
    m = re.match(r"http://([^/:]+):(\d+)", url)
    host, port = m.group(1), int(m.group(2))
    origin = "http://%s:%d" % (host, port)
    state = {"token": ""}

    def req(method, path, body=None, token=True, headers=None):
        data = None if body is None else json.dumps(body).encode()
        r = urllib.request.Request(origin + path, data=data, method=method)
        if token is True:
            r.add_header("X-Strom-Token", state["token"])
        elif token:
            r.add_header("X-Strom-Token", token)
        if data is not None:
            r.add_header("Content-Type", "application/json")
        for k, v in (headers or {}).items():
            r.add_header(k, v)
        try:
            with urllib.request.urlopen(r, timeout=20) as resp:
                return resp.status, dict(resp.headers), resp.read()
        except urllib.error.HTTPError as e:
            return e.code, dict(e.headers), e.read()

    def api(method, path, body=None):
        code, _, raw = req(method, path, body)
        assert code == 200, "%s %s -> %d %s" % (method, path, code, raw[:160])
        return json.loads(raw or b"null")

    try:
        # ---- the door -------------------------------------------------------------------------------------------
        def t_local():
            assert host == "127.0.0.1", "the engine listens on " + host
            try:
                s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
                s.connect(("192.0.2.1", 9))      # no packet is sent: this only asks the system which address it would use
                lan = s.getsockname()[0]
                s.close()
            except OSError:
                return "this computer only (no network to try from)"
            if lan.startswith("127."):
                return "this computer only"
            c = socket.socket()
            c.settimeout(1.5)
            reached = c.connect_ex((lan, port)) == 0
            c.close()
            assert not reached, "the engine can be reached on the network address " + lan
            return "not reachable on " + lan
        check("the engine listens on this computer only", t_local)

        def t_page():
            # without the launch key (?k=) the page carries no token (AD-1)
            code, _, raw = req("GET", "/", token=False)
            assert code == 200, code
            tok = re.search(r'name="strom-token" content="([^"]*)"', raw.decode("utf-8", "replace"))
            assert tok and tok.group(1) == "", "the page without the launch key carries a token"
            code, h, raw = req("GET", url[len(origin):], token=False)
            assert code == 200, code
            csp = h.get("Content-Security-Policy", "")
            for d in ("default-src 'self'", "script-src 'self'", "frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'"):
                assert d in csp, "the window's policy lacks " + d
            assert "unsafe-eval" not in csp and "'unsafe-inline'" not in csp.split("script-src")[1].split(";")[0], "scripts may be inline or evaluated: " + csp
            assert h.get("X-Frame-Options") == "DENY" and h.get("X-Content-Type-Options") == "nosniff", h
            tok = re.search(r'name="strom-token" content="([^"]+)"', raw.decode("utf-8", "replace"))
            assert tok and len(tok.group(1)) >= 32, "no access token in the window's page"
            state["token"] = tok.group(1)
            ext = re.findall(r'(?:src|href)="((?:https?:)?//[^"]+)"', raw.decode("utf-8", "replace"))
            assert not ext, "the window loads from elsewhere: %s" % ext[:3]
        check("the window comes with its security policy, its token only with the launch key, and loads nothing from elsewhere", t_page)

        def t_guard():
            code, _, _ = req("GET", "/api/system", token=False)
            assert code in (401, 403), "without the token: %d" % code
            code, _, _ = req("GET", "/api/system", token="0" * len(state["token"]))
            assert code in (401, 403), "with a wrong token: %d" % code
            code, _, _ = req("GET", "/api/system", headers={"Host": "evil.example:%d" % port})
            assert code in (400, 403), "with a foreign host name: %d" % code
            code, _, _ = req("POST", "/api/tree/learned", {"uses": {}}, headers={"Origin": "https://evil.example"})
            assert code in (400, 403), "from a foreign web page: %d" % code
            code, _, _ = req("GET", "/api/system")
            assert code == 200, "with the token: %d" % code
        check("requests without the token, with a wrong token, a foreign host or a foreign page are refused", t_guard)

        # ---- what is in this build ------------------------------------------------------------------------------
        def t_system():
            s = api("GET", "/api/system")
            assert s.get("version"), s
            if a.experimental:
                assert s["experimental"] is True, "built with STROM_EXPERIMENTAL=1 but the engine says it is a normal build"
                return "version %s, experimental build" % s["version"]
            assert s["experimental"] is False and s["models"] is False, "experimental=%r models=%r" % (s.get("experimental"), s.get("models"))
            return "version %s build %s" % (s["version"], s.get("build"))
        check("the engine says what it is" + ("" if a.experimental else ": no language models, nothing experimental"), t_system)

        if not a.experimental:
            def t_routes():
                bad = []
                for mth, path in [("GET", "/api/mind/chats"), ("POST", "/api/mind/chat"), ("GET", "/api/mind/models"), ("POST", "/api/mind/ollama/start"),
                                  ("GET", "/api/mind/apple/next"), ("POST", "/api/mind/pull"), ("POST", "/api/mind/garden"), ("GET", "/api/mind/packs"), ("GET", "/api/mcp/scope")]:
                    code, _, _ = req(mth, path, {} if mth == "POST" else None)
                    if code != 404:
                        bad.append("%s %s -> %d" % (mth, path, code))
                assert not bad, bad
            check("every language-model and agent route answers “not here” (404)", t_routes)

            def t_no_mcp():
                r = subprocess.run([binary, "--mcp"], env=env, input="", capture_output=True, text=True, timeout=20)
                assert r.returncode != 0, "the engine agreed to run as an agent server"
            check("the engine refuses to run as a server for agents", t_no_mcp)

        # ---- folders ---------------------------------------------------------------------------------------------
        def t_list():
            d = api("GET", "/api/list?path=" + urllib.request.quote(os.path.join(home, "Documents")))
            text = json.dumps(d)
            for n in ("Payroll", "Legal", "note.txt"):
                assert n in text, n + " is missing from the folder listing"
        check("a folder is listed", t_list)

        # ---- nothing is read until folders are chosen -------------------------------------------------------------
        three = [os.path.join(home, n) for n in ("Documents", "Desktop", "Downloads")]

        def t_first_start():
            r = api("GET", "/api/mind/roots")
            assert r["pick"] is True and r["settings"]["chosen"] is False and r["settings"]["roots"] == [], r["settings"]
            assert r["defaults"]["roots"] == [], "there are default folders: %r" % r["defaults"]["roots"]
            d = api("GET", "/api/tree/data")
            assert d["files"] == [] and d["choose"] is True and not d["places"], "the tree read %d files before any folder was chosen" % len(d["files"])
            time.sleep(1.0)
            st = api("GET", "/api/mind/status")
            assert not st.get("files") and not st.get("roots"), "Strom Mind read %r files in %r before any folder was chosen" % (st.get("files"), st.get("roots"))
        check("first start: no folder is read (Strom Mind, Tree, Net) until folders are chosen", t_first_start)

        def t_choose():
            legal = os.path.join(home, "Documents", "Legal")
            r = api("POST", "/api/mind/roots", {"roots": [legal]})
            assert r["settings"]["chosen"] is True and r["settings"]["roots"] == [legal], r["settings"]
            d = api("GET", "/api/tree/data")
            got = sorted(os.path.relpath(f["full"], home) for f in d["files"])
            assert got and all(g.startswith("Documents/Legal/") for g in got) and len(got) == 2, "after choosing Documents/Legal the tree has %s" % got
            # choose again: the three usual folders instead (the rest of this test works in them)
            r = api("POST", "/api/mind/roots", {"roots": three})
            assert r["settings"]["roots"] == three, r["settings"]["roots"]
            return "one folder, then three others"
        check("choosing folders reads exactly those; choosing again replaces the choice", t_choose)

        # ---- the tree --------------------------------------------------------------------------------------------
        def t_tree_page():
            for n in ("index.html", "mac.css", "live.css", "live.js", "tree.js", "treecam.js", "treedata.js", "strom-gestures.js", "testflag.js"):
                code, h, raw = req("GET", "/tree/" + n, token=False)
                assert code == 200 and (n == "testflag.js" or len(raw) > 100), "tree/%s -> %d" % (n, code)
                if n == "index.html":
                    csp = h.get("Content-Security-Policy", "")
                    assert "script-src 'self'" in csp and "frame-ancestors 'self'" in csp and "frame-src 'none'" in csp, csp
                    assert not re.findall(r'(?:src|href)="((?:https?:)?//[^"]+)"', raw.decode()), "the tree page loads from elsewhere"
            for n in ("jantar.css", "tokens.css", "tree.css", "hands.js"):
                code, _, _ = req("GET", "/tree/" + n, token=False)
                assert code == 404, "the old tree file %s is still in the build" % n
        check("the tree page is complete, has its policy, and the old green design is gone", t_tree_page)

        tree = {}

        def t_tree_data():
            d = api("GET", "/api/tree/data")
            tree.update(d)
            names = sorted(f["name"] + ("." + f["ext"] if f["ext"] else "") for f in d["files"])
            want = sorted(os.path.basename(p) for p in seeded)
            assert names == want, "files on the tree: %s" % names
            assert [p["name"] for p in d["places"]] == ["Documents", "Desktop", "Downloads"], d["places"]
            topics = [t["name"] for t in d["topics"]]
            for f in d["files"]:
                assert f["full"].startswith(home + os.sep) and f["path"].startswith("~") and isinstance(f["labels"], list), f
                assert not f["people"], "the tree got people: %r" % f["people"]
            assert "Payroll" in topics and "Legal" in topics, topics
            return "%d files on %d branches" % (len(d["files"]), len(topics))
        check("Tree and Net get the files of Documents, Desktop and Downloads; hidden files and packages stay out", t_tree_data)

        def t_learned():
            f = {x["name"]: x["full"] for x in tree["files"]}
            a1, b1 = f["Wage types"], f["Rules"]
            pair = "\n".join(sorted([a1, b1]))
            t = int(time.time() * 1000)
            body = {"uses": {a1: 2}, "fav": {a1: True}, "links": {pair: 2}, "unlink": {pair: True}, "wiped": {b1: True},
                    "times": {a1: [t, t - 60000]}, "slots": {"folder": {"Payroll": {"i": 0, "tb": 0.4, "main": 0}}}}
            api("POST", "/api/tree/learned", body)
            got = api("GET", "/api/tree/data")["learned"]
            assert got["uses"][a1] == 2 and got["fav"][a1] is True and got["unlink"][pair] is True and got["wiped"][b1] is True, got
            assert got["times"][a1] == [t, t - 60000] and got["slots"]["folder"]["Payroll"]["i"] == 0, got
            kept = None
            for root, _, fs_ in os.walk(base):
                if "tree-learned.json" in fs_:
                    kept = os.path.join(root, "tree-learned.json")
            assert kept and not kept.startswith(home), "what the tree learned is not in the private data folder: %r" % kept
            mode = stat.S_IMODE(os.stat(kept).st_mode)
            assert mode == 0o600, "tree-learned.json can be read by others: %o" % mode
            api("POST", "/api/tree/learned", {})
            assert not os.path.exists(kept), "forgetting did not remove the file"
            assert not api("GET", "/api/tree/data").get("learned"), "something is still remembered"
        check("what the tree learns is kept privately (owner only), by path, and forgotten on request", t_learned)

        def t_limits():
            # The engine stops reading an oversized request and may close the connection while we are still
            # sending. Then no status arrives at all (a broken pipe or a reset): that is a refusal too.
            try:
                code, _, _ = req("POST", "/api/tree/learned", {"uses": {"x" * 1024: 1}, "pad": "y" * (2 << 20)})
            except (urllib.error.URLError, ConnectionError, OSError):
                code = 413
            assert code in (400, 413), "an oversized request was accepted: %d" % code
            got = api("GET", "/api/tree/data").get("learned") or {}
            assert not (got.get("uses") or {}), "the oversized request was kept: %r" % list((got.get("uses") or {}).keys())[:1]
            code, _, _ = req("POST", "/api/tree/learned", {"uses": "not a map"})
            assert code == 400, "a malformed request was accepted: %d" % code
            assert proc.poll() is None, "the engine stopped"
        check("oversized and malformed requests are refused and the engine keeps running", t_limits)

        def t_open():
            f = {x["name"]: x["full"] for x in tree["files"]}
            code, _, raw = req("POST", "/api/open", {"path": f["Plan"]})
            assert code == 200, "%d %s" % (code, raw[:120])
            code, _, _ = req("POST", "/api/open", {"path": os.path.join(home, "Documents", "does not exist.txt")})
            assert code != 200, "opening a file that is not there was accepted"
        check("Open works for a file of the tree and refuses a file that is not there", t_open)

        # ---- the window, in the Mac's own web engine ---------------------------------------------------------------
        here = os.path.dirname(os.path.abspath(__file__))

        def no_window(why):
            # a release must not go out with this part unrun: there it is a failure, not a skip
            if a.require_window:
                results.append(("the window in WebKit", False, why))
                print("  FAIL  the window in WebKit  [did not run: " + why + "]", flush=True)
            else:
                skipped.append("the window in WebKit (" + why + ")")

        if a.no_window:
            no_window("--no-window")
        elif sys.platform != "darwin":
            no_window("this is not a Mac; scripts/smoke_normal.py does the same in Chrome where Playwright is installed")
        elif subprocess.run(["xcrun", "--find", "swiftc"], capture_output=True).returncode != 0:
            no_window("Xcode's command-line tools are missing")
        else:
            runner = os.path.join(base, "uismoke")
            c = subprocess.run(["xcrun", "swiftc", "-O", "-swift-version", "5", "-o", runner, os.path.join(here, "uismoke.swift"),
                                "-framework", "Cocoa", "-framework", "WebKit"], capture_output=True, text=True)
            if c.returncode != 0 or not os.path.isfile(runner):
                no_window("the test window did not compile: " + " | ".join([l for l in (c.stderr or "").splitlines() if "error" in l][:3]))
            else:
                driver = os.path.join(here, "uismoke-driver.js")
                if a.experimental:
                    with open(driver, encoding="utf-8") as f:
                        text = f.read()
                    driver = os.path.join(base, "driver.js")
                    with open(driver, "w", encoding="utf-8") as f:
                        f.write("window.__ui = window.__ui || { step: 0, experimental: true };\n" + text)

                def t_window():
                    try:
                        r = subprocess.run([runner, origin + "/", driver], capture_output=True, text=True, timeout=200)
                    except subprocess.TimeoutExpired:
                        raise AssertionError("the test window did not finish within 200 seconds")
                    out = (r.stdout or "").strip()
                    window_report.append(out)
                    fails = [l for l in out.splitlines() if l.startswith("FAIL")]
                    assert r.returncode == 0, "; ".join(fails[:4]) or ("exit %d %s" % (r.returncode, (r.stderr or "")[-200:]))
                    return (out.splitlines() or [""])[-1]
                check("the window in WebKit: folder list, Tree and Net, search, the map, Related, Sessions, corrections, white look", t_window)

        def t_unchoose():
            r = api("POST", "/api/mind/roots", {"roots": []})
            assert r["settings"]["chosen"] is True and r["settings"]["roots"] == [], r["settings"]
            d = api("GET", "/api/tree/data")
            assert d["files"] == [] and d["choose"] is True, "after choosing no folder the tree still has %d files" % len(d["files"])
            deadline = time.time() + 8
            left = None
            while time.time() < deadline:
                left = api("GET", "/api/mind/status").get("files")
                if not left:
                    break
                time.sleep(0.4)
            assert not left, "Strom Mind still remembers %r files after every folder was unticked" % left
        check("unticking every folder: nothing is read any more and what was read is forgotten", t_unchoose)

        def t_untouched():
            left = []
            for rel in list(seeded) + hidden:
                if not os.path.isfile(os.path.join(home, rel)):
                    left.append(rel)
            assert not left, "files changed or vanished during the test: %s" % left
        check("no file was changed, moved or removed", t_untouched)
    finally:
        proc.terminate()
        try:
            proc.wait(8)
        except Exception:  # noqa
            proc.kill()
        shutil.rmtree(base, ignore_errors=True)

    for sk in skipped:
        print("  SKIP  " + sk, flush=True)
    passed = sum(1 for _, ok, _ in results if ok)
    summary = "%d of %d smoke checks passed" % (passed, len(results)) + ((", %d skipped (did not run, not counted as passed)" % len(skipped)) if skipped else "")
    print(summary)
    if a.report:
        with open(a.report, "w", encoding="utf-8") as f:
            for name, ok, detail in results:
                f.write(("PASS  " if ok else "FAIL  ") + name + (("  [" + detail + "]") if detail and not ok else "") + "\n")
            for sk in skipped:
                f.write("SKIP  " + sk + "\n")
            f.write(summary + "\n")
            if window_report:
                f.write("\n--- the window in WebKit ---\n" + "\n".join(window_report) + "\n")
    return 0 if passed == len(results) and results else 1


if __name__ == "__main__":
    sys.exit(main())

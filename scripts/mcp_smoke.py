#!/usr/bin/env python3
"""Smoke check of `strom-server --mcp` (DESIGN §19.7 / §19.15).

Spawns `<binary> --mcp`, speaks newline-delimited JSON-RPC 2.0 over its
stdio and checks: initialize (protocol negotiation, serverInfo,
capabilities), tools/list (the 13 tools of 1.0 + strom_passages/strom_chat of 1.1, object input schemas),
tools/call strom_search, resources/templates/list, an unknown method
(-32601), and a clean exit when stdin closes. stdout must carry only
JSON-RPC messages.

The MCP server connects to the Strom whose instance.json is in
$STROM_CONFIG (or the user config dir); with --test and no running Strom
it starts a headless one.

Usage:
  scripts/mcp_smoke.py                 self-contained: `go build` the server into a
                                       temp dir, make a fixture home + config (one
                                       folder shared with agents, one "off"), run
                                       with --test (starts a headless Strom)
  scripts/mcp_smoke.py BINARY [--test] [--query TEXT] [--expect SUBSTR]

  --expect SUBSTR   require a strom_search result whose path contains SUBSTR
                    (needs a folder shared with agents: privacy "cloud" in
                    $STROM_CONFIG/mind/privacy.json)

From another Python harness (e.g. scripts/smoke.py):
  sys.path.insert(0, str(ROOT / "scripts")); import mcp_smoke
  results = mcp_smoke.run(binary, env=env, query="report", expect="Documents/")
  # results: list of (name, ok, detail); all(ok for _, ok, _ in results)
Exit code: 0 all passed, 1 a check failed, 2 usage error.
"""
import argparse
import json
import os
import subprocess
import sys
import threading
import queue
import time
import shutil
import tempfile

TOOLS = ["strom_search", "strom_ask", "strom_related", "strom_explain", "strom_entities", "strom_entity",
         "strom_clusters", "strom_recent_changes", "strom_context_pack", "strom_list", "strom_read_summary",
         "strom_propose", "strom_open"]
TOOLS_11 = ["strom_passages", "strom_chat"]   # 1.1 (§20.4/§20.8), listed after the 1.0 tools


class Client:
    def __init__(self, binary, env=None, extra_args=(), timeout=30):
        self.timeout = timeout
        self.proc = subprocess.Popen([binary, "--mcp", *extra_args], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                     stderr=subprocess.PIPE, env=env, text=True, bufsize=1)
        self.lines = queue.Queue()
        self.stderr = []
        threading.Thread(target=self._pump, args=(self.proc.stdout, self.lines), daemon=True).start()
        threading.Thread(target=self._drain, daemon=True).start()
        self.next_id = 0

    @staticmethod
    def _pump(stream, q):
        for line in stream:
            q.put(line)
        q.put(None)

    def _drain(self):
        for line in self.proc.stderr:
            self.stderr.append(line)

    def send(self, msg):
        self.proc.stdin.write(json.dumps(msg) + "\n")
        self.proc.stdin.flush()

    def read(self):
        line = self.lines.get(timeout=self.timeout)
        if line is None:
            raise RuntimeError("the MCP server closed stdout")
        try:
            return json.loads(line)
        except ValueError:
            raise RuntimeError("stdout carried a non-JSON line: %r" % line[:200])

    def call(self, method, params=None):
        self.next_id += 1
        msg = {"jsonrpc": "2.0", "id": self.next_id, "method": method}
        if params is not None:
            msg["params"] = params
        self.send(msg)
        resp = self.read()
        if resp.get("id") != self.next_id or resp.get("jsonrpc") != "2.0":
            raise RuntimeError("unexpected answer %r" % resp)
        return resp

    def close(self):
        try:
            self.proc.stdin.close()
        except OSError:
            pass
        try:
            return self.proc.wait(timeout=15)
        except subprocess.TimeoutExpired:
            self.proc.kill()
            return None


def run(binary, env=None, query="a", expect=None, extra_args=(), passages=None):
    """Run the checks; returns a list of (name, ok, detail)."""
    results = []

    def check(name, ok, detail=""):
        results.append((name, bool(ok), detail))
        return ok

    try:
        c = Client(binary, env=env, extra_args=extra_args)
    except OSError as e:
        return [("spawn --mcp", False, str(e))]
    try:
        r = c.call("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                  "clientInfo": {"name": "mcp_smoke", "version": "1"}})
        res = r.get("result") or {}
        check("initialize: protocol 2025-06-18", res.get("protocolVersion") == "2025-06-18", json.dumps(r)[:300])
        check("initialize: serverInfo strom", (res.get("serverInfo") or {}).get("name") == "strom", str(res.get("serverInfo")))
        caps = res.get("capabilities") or {}
        check("initialize: tools + resources capabilities", "tools" in caps and "resources" in caps, str(caps))
        c.send({"jsonrpc": "2.0", "method": "notifications/initialized"})

        r = c.call("tools/list")
        tools = (r.get("result") or {}).get("tools") or []
        names = [t.get("name") for t in tools]
        extra = names[len(TOOLS):]
        check("tools/list: the Strom tools", names[:len(TOOLS)] == TOOLS and set(extra) <= set(TOOLS_11), str(names))
        bad = [t.get("name") for t in tools if (t.get("inputSchema") or {}).get("type") != "object"]
        check("tools/list: input schemas are objects", not bad, str(bad))

        r = c.call("tools/call", {"name": "strom_search", "arguments": {"query": query, "limit": 20}})
        res = r.get("result") or {}
        content = res.get("content") or [{}]
        text = content[0].get("text", "")
        sc = res.get("structuredContent")
        if res.get("isError"):
            check("strom_search answers", False, text[:300])
        else:
            items = (sc or {}).get("results")
            check("strom_search answers", isinstance(items, list), text[:300])
            if expect:
                paths = [i.get("path", "") for i in items or []]
                check("strom_search finds %r" % expect, any(expect in p for p in paths),
                      (sc or {}).get("note") or str(paths[:5]))

        if passages:   # 1.1: strom_passages (question, expected path substring)
            pq, pexp = passages
            if "strom_passages" not in names:
                check("strom_passages listed", False, str(names))
            else:
                r = c.call("tools/call", {"name": "strom_passages", "arguments": {"question": pq, "k": 8}})
                res = r.get("result") or {}
                text = ((res.get("content") or [{}])[0]).get("text", "")
                sc = res.get("structuredContent") or {}
                ps = sc.get("passages")
                if ps is None:
                    try:
                        ps = json.loads(text).get("passages")
                    except Exception:  # noqa
                        ps = None
                ok = not res.get("isError") and isinstance(ps, list)
                check("strom_passages answers", ok, text[:300])
                if ok and pexp:
                    check("strom_passages finds %r with loc and snippet" % pexp,
                          any(pexp in (x.get("path") or "") and x.get("snippet") for x in ps), str([(x.get("path"), x.get("loc")) for x in ps[:5]]))
            if "strom_chat" in names:   # off by default: a tool error that names the setting
                r = c.call("tools/call", {"name": "strom_chat", "arguments": {"question": pq}})
                res = r.get("result") or {}
                text = ((res.get("content") or [{}])[0]).get("text", "")
                check("strom_chat refused while “Agents may use Strom's model” is off", res.get("isError") and "Agents may use" in text, text[:200])

        r = c.call("resources/templates/list")
        tmpl = [t.get("uriTemplate") for t in (r.get("result") or {}).get("resourceTemplates") or []]
        check("resources/templates/list", "strom://pack/{name}" in tmpl, str(tmpl))

        r = c.call("no/such/method")
        check("unknown method → -32601", (r.get("error") or {}).get("code") == -32601, json.dumps(r)[:200])
    except Exception as e:  # noqa: BLE001 — report any failure as a check
        check("MCP session", False, "%s: %s" % (type(e).__name__, e))
    code = c.close()
    check("exits 0 when stdin closes", code == 0, "exit code %r; stderr: %s" % (code, "".join(c.stderr[-5:]).strip()))
    return results


def self_contained():
    """Build the server and run the checks against a fixture."""
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    work = tempfile.mkdtemp(prefix="strom-mcp-smoke-")
    try:
        binary = os.path.join(work, "strom-server")
        # agents exist only in an experimental build
        b = subprocess.run(["go", "build", "-ldflags", "-X strom/internal/fsapi.ExperimentalBuild=1", "-o", binary, "."], cwd=root, capture_output=True, text=True)
        if b.returncode != 0:
            return [("go build", False, (b.stderr or b.stdout).strip()[-500:])]
        home, cfg = os.path.join(work, "home"), os.path.join(work, "config")
        for rel, body in {"Documents/Reports/quarterly report.txt": "Q3", "Documents/Off/secret report.txt": "x"}.items():
            os.makedirs(os.path.dirname(os.path.join(home, rel)), exist_ok=True)
            with open(os.path.join(home, rel), "w") as f:
                f.write(body)
        os.makedirs(os.path.join(cfg, "mind"), exist_ok=True)
        with open(os.path.join(cfg, "mind", "privacy.json"), "w") as f:
            json.dump({"folders": {os.path.join(home, "Documents"): "cloud", os.path.join(home, "Documents", "Off"): "off"}}, f)
        env = {k: v for k, v in os.environ.items() if not k.startswith("STROM_")}
        env.update(HOME=home, STROM_CONFIG=cfg, STROM_SETTINGS_FILE="1", STROM_TRASH=os.path.join(work, "trash"),
                   XDG_CONFIG_HOME=os.path.join(home, ".config"))
        res = run(binary, env=env, query="report", expect="Documents/Reports/quarterly report.txt", extra_args=["--test"])
        # the "off" folder must stay invisible
        c = Client(binary, env=env, extra_args=["--test"])
        try:
            c.call("initialize", {"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "s", "version": "1"}})
            r = c.call("tools/call", {"name": "strom_search", "arguments": {"query": "secret"}})
            text = ((r.get("result") or {}).get("content") or [{}])[0].get("text", "")
            res.append(("off folder invisible to agents", "secret report" not in text, text[:200]))
        except Exception as e:  # noqa: BLE001
            res.append(("off folder invisible to agents", False, str(e)))
        c.close()
        if os.path.exists(os.path.join(cfg, "instance.json")):

            time.sleep(2)
        res.append(("headless Strom stopped with the MCP server", not os.path.exists(os.path.join(cfg, "instance.json")), ""))
        return res
    finally:
        shutil.rmtree(work, ignore_errors=True)


def report(results):
    for name, ok, detail in results:
        print("  %s  %s%s" % ("PASS" if ok else "FAIL", name, "" if ok or not detail else " — " + detail))
    failed = [r for r in results if not r[1]]
    print("mcp_smoke: %d passed, %d failed" % (len(results) - len(failed), len(failed)))
    return 1 if failed else 0


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("binary", nargs="?")
    ap.add_argument("--test", action="store_true", help="pass --test (headless Strom in test mode if none runs)")
    ap.add_argument("--query", default="a")
    ap.add_argument("--expect", default=None)
    a = ap.parse_args()
    if a.binary is None:
        return report(self_contained())
    if not os.access(a.binary, os.X_OK):
        print("not an executable: %s" % a.binary, file=sys.stderr)
        return 2
    return report(run(a.binary, env=os.environ.copy(), query=a.query, expect=a.expect,
                      extra_args=["--test"] if a.test else []))


if __name__ == "__main__":
    sys.exit(main())

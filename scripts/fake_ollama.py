#!/usr/bin/env python3
"""Fake Ollama for Strom's smoke harness (DESIGN §19.12, §19.14 1.0.1).

Used two ways:
  * imported by scripts/smoke.py (in-process server: FakeOllama().url), and
  * as a stand-in `ollama` binary: `fake_ollama.py serve` listens on
    $OLLAMA_HOST (like `ollama serve`), writes its pid to $FAKE_OLLAMA_PIDFILE
    and appends one line per start to $FAKE_OLLAMA_CALLS (both optional);
    $FAKE_OLLAMA_MODELS = comma-separated installed models.
Standard library only.
"""
import json, os, re, sys, time, threading, hashlib, math
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# ---------------------------------------------------------------- fake Ollama (§19.12)
# A tiny Ollama look-alike for the smoke harness: /api/version, /api/tags, /api/chat (answers with JSON that is
# valid for the request's `format` schema and derived from the request — entities from the file name, gardener
# proposals from ids/paths in the graph digest), /api/embed (deterministic hashed bag-of-words vectors) and
# /api/pull (NDJSON progress stream; the model is "installed" afterwards). Every request body is recorded.

FAKE_SIZES = {"qwen3.5:4b": 3_400_000_000, "gemma4:12b": 8_100_000_000, "qwen3.8:27b": 17_000_000_000,
              "embeddinggemma": 622_000_000, "qwen3-embedding:0.6b": 639_000_000}


class FakeOllama:
    def __init__(self, installed=(), host="127.0.0.1", port=0):
        self.models = list(installed)
        self.requests = []          # (path, body) of every POST
        self.gets = []              # path of every GET/HEAD
        self.lock = threading.Lock()
        self.pull_delay = 0.12
        self.token_delay = 0.03      # between streamed answer tokens (§20.3 chat)
        self.chats = []              # grounded chat requests: {flavor, body, answer, cited, passages}
        fake = self

        class H(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *a):
                pass

            def _json(self, obj, code=200):
                b = json.dumps(obj).encode()
                self.send_response(code)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(b)))
                self.end_headers()
                self.wfile.write(b)

            def _chunk(self, data):
                self.wfile.write(b"%x\r\n" % len(data) + data + b"\r\n"); self.wfile.flush()

            def _grounded(self, body, flavor):
                """Answer a §20.3 chat request from its numbered passages (stream or not, per API flavor)."""
                text, cited = fake.grounded_answer(body)
                with fake.lock:
                    fake.chats.append({"flavor": flavor, "body": body, "answer": text, "cited": cited, "passages": fake.passages_of(body)})
                model = body.get("model", "")
                if not body.get("stream"):
                    if flavor == "openai":
                        return self._json({"id": "chatcmpl-fake", "object": "chat.completion", "model": model,
                                           "choices": [{"index": 0, "message": {"role": "assistant", "content": text}, "finish_reason": "stop"}]})
                    if flavor == "anthropic":
                        return self._json({"id": "msg_fake", "type": "message", "role": "assistant", "model": model,
                                           "content": [{"type": "text", "text": text}], "stop_reason": "end_turn"})
                    return self._json({"model": model, "created_at": "2026-11-25T10:00:00Z", "done": True,
                                       "message": {"role": "assistant", "content": text}, "prompt_eval_count": 100, "eval_count": 20})
                self.send_response(200)
                self.send_header("Content-Type", "application/x-ndjson" if flavor == "ollama" else "text/event-stream")
                self.send_header("Transfer-Encoding", "chunked")
                self.end_headers()
                toks = re.findall(r"\S+\s*|\s+", text)
                try:
                    if flavor == "anthropic":
                        ev = lambda name, o: self._chunk(("event: %s\ndata: %s\n\n" % (name, json.dumps(o))).encode())
                        ev("message_start", {"type": "message_start", "message": {"id": "msg_fake", "type": "message", "role": "assistant", "model": model, "content": [], "usage": {"input_tokens": 100, "output_tokens": 1}}})
                        ev("content_block_start", {"type": "content_block_start", "index": 0, "content_block": {"type": "text", "text": ""}})
                    for t in toks:
                        time.sleep(fake.token_delay)
                        if flavor == "ollama":
                            self._chunk((json.dumps({"model": model, "created_at": "2026-11-25T10:00:00Z", "message": {"role": "assistant", "content": t}, "done": False}) + "\n").encode())
                        elif flavor == "openai":
                            self._chunk(("data: %s\n\n" % json.dumps({"id": "chatcmpl-fake", "object": "chat.completion.chunk", "model": model, "choices": [{"index": 0, "delta": {"content": t}, "finish_reason": None}]})).encode())
                        else:
                            ev("content_block_delta", {"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": t}})
                    if flavor == "ollama":
                        self._chunk((json.dumps({"model": model, "created_at": "2026-11-25T10:00:01Z", "message": {"role": "assistant", "content": ""}, "done": True, "done_reason": "stop", "prompt_eval_count": 100, "eval_count": len(toks)}) + "\n").encode())
                    elif flavor == "openai":
                        self._chunk(("data: %s\n\n" % json.dumps({"id": "chatcmpl-fake", "object": "chat.completion.chunk", "model": model, "choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}]})).encode())
                        self._chunk(b"data: [DONE]\n\n")
                    else:
                        ev("content_block_stop", {"type": "content_block_stop", "index": 0})
                        ev("message_delta", {"type": "message_delta", "delta": {"stop_reason": "end_turn"}, "usage": {"output_tokens": len(toks)}})
                        ev("message_stop", {"type": "message_stop"})
                    self.wfile.write(b"0\r\n\r\n"); self.wfile.flush()
                except (BrokenPipeError, ConnectionResetError):
                    pass

            def do_GET(self):
                with fake.lock:
                    fake.gets.append(self.path)
                if self.path.startswith("/v1/models"):
                    return self._json({"object": "list", "data": [{"id": m, "object": "model"} for m in (fake.models or ["fake-cloud"])]})
                if self.path.startswith("/api/version"):
                    return self._json({"version": "0.12.0-fake"})
                if self.path.startswith("/api/tags"):
                    with fake.lock:
                        ms = list(fake.models)
                    return self._json({"models": [{"name": m, "model": m, "size": FAKE_SIZES.get(m, 1_000_000_000), "modified_at": "2026-11-01T10:00:00Z",
                                                   "details": {"family": m.split(":")[0]}} for m in ms]})
                if self.path == "/":
                    b = b"Ollama is running"
                    self.send_response(200); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b); return
                self._json({"error": "not found"}, 404)

            def do_HEAD(self):
                with fake.lock:
                    fake.gets.append(self.path)
                self.send_response(200); self.send_header("Content-Length", "0"); self.end_headers()

            def do_POST(self):
                n = int(self.headers.get("Content-Length") or 0)
                raw = self.rfile.read(n) if n else b"{}"
                try:
                    body = json.loads(raw or b"{}")
                except Exception:  # noqa
                    body = {}
                with fake.lock:
                    fake.requests.append((self.path, raw.decode("utf-8", "replace")))
                if self.path.startswith("/api/chat"):
                    if fake.is_grounded(body):            # §20.3 chat with numbered passages
                        return self._grounded(body, "ollama")
                    return self._json(fake.chat(body))
                if self.path.startswith("/v1/chat/completions"):   # OpenAI / OpenAI-compatible (§20.7 fake cloud)
                    if fake.is_grounded(body):
                        return self._grounded(body, "openai")
                    rf = body.get("response_format") or {}
                    schema = ((rf.get("json_schema") or {}).get("schema")) if isinstance(rf, dict) else None
                    msgs = body.get("messages") or []
                    user = "\n".join(fake.text_of(m.get("content")) for m in msgs if m.get("role") == "user")
                    val = fake.gen(schema or {"type": "object"}, fake.context(user, ""), "")
                    return self._json({"id": "chatcmpl-fake", "object": "chat.completion", "model": body.get("model", ""),
                                       "choices": [{"index": 0, "message": {"role": "assistant", "content": json.dumps(val)}, "finish_reason": "stop"}],
                                       "usage": {"prompt_tokens": len(user) // 4, "completion_tokens": 20}})
                if self.path.startswith("/v1/messages"):           # Anthropic (§20.7 fake cloud)
                    if fake.is_grounded(body):
                        return self._grounded(body, "anthropic")
                    msgs = body.get("messages") or []
                    user = "\n".join(fake.text_of(m.get("content")) for m in msgs if m.get("role") == "user")
                    val = fake.gen({"type": "object"}, fake.context(user, ""), "")
                    return self._json({"id": "msg_fake", "type": "message", "role": "assistant", "model": body.get("model", ""),
                                       "content": [{"type": "text", "text": json.dumps(val)}], "stop_reason": "end_turn",
                                       "usage": {"input_tokens": len(user) // 4, "output_tokens": 20}})
                if self.path.startswith("/api/embed"):
                    inp = body.get("input") or []
                    if isinstance(inp, str):
                        inp = [inp]
                    return self._json({"model": body.get("model", ""), "embeddings": [fake.vec(t) for t in inp], "prompt_eval_count": sum(len(t) // 4 for t in inp)})
                if self.path.startswith("/api/pull"):
                    model = body.get("model") or body.get("name") or ""
                    self.send_response(200)
                    self.send_header("Content-Type", "application/x-ndjson")
                    self.send_header("Transfer-Encoding", "chunked")
                    self.end_headers()
                    total = FAKE_SIZES.get(model, 1_000_000_000)

                    def line(o):
                        d = (json.dumps(o) + "\n").encode()
                        self.wfile.write(b"%x\r\n" % len(d) + d + b"\r\n"); self.wfile.flush()
                    try:
                        line({"status": "pulling manifest"})
                        for i in range(1, 9):
                            time.sleep(fake.pull_delay)
                            line({"status": "pulling " + hashlib.sha1(model.encode()).hexdigest()[:12], "digest": "sha256:" + hashlib.sha256(model.encode()).hexdigest(), "total": total, "completed": total * i // 8})
                        line({"status": "verifying sha256 digest"}); line({"status": "writing manifest"})
                        with fake.lock:
                            if model not in fake.models:
                                fake.models.append(model)
                        line({"status": "success"})
                        self.wfile.write(b"0\r\n\r\n"); self.wfile.flush()
                    except (BrokenPipeError, ConnectionResetError):
                        pass
                    return
                self._json({"error": "not found"}, 404)

        self.httpd = ThreadingHTTPServer((host, port), H)
        self.url = "http://127.0.0.1:%d" % self.httpd.server_address[1]
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()

    def stop(self):
        try:
            self.httpd.shutdown()
        except Exception:  # noqa
            pass

    def sent_text(self):
        with self.lock:
            return "\n".join(b for _, b in self.requests)

    # -- §20.3 grounded chat: the request carries numbered passages "[1] …"; answer from them with citations
    @staticmethod
    def text_of(c):
        if isinstance(c, str):
            return c
        if isinstance(c, list):
            return "\n".join(x.get("text", "") if isinstance(x, dict) else str(x) for x in c)
        return ""

    def all_text(self, body):
        parts = [self.text_of(body.get("system"))]
        for m in body.get("messages") or []:
            parts.append(self.text_of(m.get("content")))
        return "\n".join(parts)

    def passages_of(self, body):
        """{n: text} from lines like "[3] Contract.pdf · p. 4" followed by the passage text (until the next [n])."""
        txt = self.all_text(body)
        out = {}
        cur = None
        for line in txt.splitlines():
            m = re.match(r"^\s*\[(\d{1,2})\]\s*(.*)$", line)
            if m:
                cur = int(m.group(1))
                out[cur] = m.group(2)
                continue
            if cur is not None:
                if re.match(r"^\s*(question|conversation|instructions?|answer)\s*:", line, re.I) or not line.strip() and out[cur].endswith("\n\n"):
                    cur = None
                    continue
                out[cur] += "\n" + line
        return out

    def is_grounded(self, body):
        if isinstance(body.get("format"), dict) or body.get("response_format"):
            return False
        return len(self.passages_of(body)) > 0

    def question_of(self, body):
        msgs = [m for m in (body.get("messages") or []) if m.get("role") == "user"]
        last = self.text_of(msgs[-1].get("content")) if msgs else ""
        m = re.search(r"question\s*:\s*(.+)", last, re.I | re.S)
        q = (m.group(1) if m else last).strip().splitlines()
        return q[0] if q else ""

    STOP = {"what", "which", "when", "where", "about", "does", "with", "from", "that", "this", "have", "were", "will", "your", "files", "file", "the", "and", "did", "how", "who", "are", "for", "our"}

    def grounded_answer(self, body):
        ps = self.passages_of(body)
        q = self.question_of(body)
        words = [w for w in re.findall(r"[A-Za-zÀ-ž0-9]{3,}", q.lower()) if w not in self.STOP]
        hits = []
        for n in sorted(ps):
            low = ps[n].lower()
            score = sum(1 for w in words if w in low)
            if score:
                hits.append((-score, n))
        hits.sort()
        cited = [n for _, n in hits[:2]]
        if not cited:
            return "I couldn't find this in your files.", []
        parts = []
        for n in cited:
            body_lines = ps[n].split("\n", 1)
            text = (body_lines[1] if len(body_lines) > 1 else body_lines[0]).strip()
            sent = re.split(r"(?<=[.!?])\s+", re.sub(r"\s+", " ", text))[0][:200].rstrip(".")
            parts.append("%s [%d]." % (sent, n))
        return "According to your files: " + " ".join(parts), cited

    @staticmethod
    def vec(text, dims=64):
        v = [0.0] * dims
        for tok in re.findall(r"[a-z0-9]+", str(text).lower()):
            h = int(hashlib.md5(tok.encode()).hexdigest(), 16)
            v[h % dims] += 1.0 if (h >> 8) & 1 else -1.0
        n = math.sqrt(sum(x * x for x in v)) or 1.0
        return [x / n for x in v]

    # -- schema-driven answers
    def chat(self, body):
        msgs = body.get("messages") or []
        user = "\n".join(m.get("content", "") for m in msgs if m.get("role") == "user")
        system = "\n".join(m.get("content", "") for m in msgs if m.get("role") == "system")
        schema = body.get("format") if isinstance(body.get("format"), dict) else {"type": "object"}
        ctx = self.context(user, system)
        val = self.gen(schema, ctx, "")
        return {"model": body.get("model", ""), "created_at": "2026-11-24T10:00:00Z", "done": True,
                "message": {"role": "assistant", "content": json.dumps(val)}, "prompt_eval_count": len(user) // 4, "eval_count": 20}

    def context(self, user, system):
        ctx = {"user": user, "system": system, "names": [], "digest": None}
        m = re.search(r"File name:\s*(.+)", user)
        if m:
            stem = re.sub(r"\.[A-Za-z0-9]{1,5}$", "", m.group(1).strip())
            toks = [t for t in re.split(r"[\s_\-.()]+", stem) if t]
            ctx["names"] = [t for t in toks if len(t) >= 3 and not t.isdigit() and t[0].isupper()][:1]   # "Examplecorp Invoice …" → Examplecorp
            ctx["file"] = stem
        m = re.search(r"Graph digest:\s*(\{[\s\S]*\}|\[[\s\S]*\])", user)
        if m:
            try:
                ctx["digest"] = json.loads(m.group(1))
            except Exception:  # noqa
                ctx["digest"] = None
        q = re.findall(r"[A-Za-zÀ-ž0-9]{3,}", user.splitlines()[-1] if user.strip() else "")
        ctx["words"] = q
        return ctx

    def digest_refs(self, d):
        paths, ids = [], []
        def walk(x, key=""):
            if isinstance(x, dict):
                for k, v in x.items():
                    walk(v, k)
            elif isinstance(x, list):
                for v in x:
                    walk(v, key)
            elif isinstance(x, str):
                if x.startswith("/") and key in ("path", "paths", "file", "files", "orphans", ""):
                    paths.append(x)
                elif key in ("id", "ids", "entity", "cluster") and x:
                    ids.append(x)
        walk(d)
        return paths, ids

    def gen(self, s, ctx, name):
        t = (s or {}).get("type", "object")
        if (s or {}).get("enum"):
            return s["enum"][0]
        if t == "object":
            out = {}
            props = (s or {}).get("properties") or {}
            for k, sub in props.items():
                out[k] = self.gen(sub, ctx, k)
            if name == "" and "proposals" in props:
                out["proposals"] = self.garden(props["proposals"], ctx)
            return out
        if t == "array":
            items = (s or {}).get("items") or {"type": "string"}
            mx = (s or {}).get("maxItems") or 3
            if name == "entities" and ctx["names"]:
                res = []
                for i, nm in enumerate(ctx["names"][:mx]):
                    e = self.gen(items, ctx, "entity")
                    if isinstance(e, dict):
                        e["name"] = nm
                        if "type" in e and isinstance((items.get("properties") or {}).get("type"), dict):
                            en = items["properties"]["type"].get("enum") or []
                            e["type"] = ("customer" if i == 0 else "project") if not en or ("customer" in en and "project" in en) else en[0]
                    res.append(e)
                return res
            if items.get("type") == "string" and name in ("keywords", "words", "terms", "text"):
                return ctx["words"][:mx]
            return []
        if t == "string":
            mx = (s or {}).get("maxLength") or 0
            if name == "summary":
                v = "A document about " + (", ".join(ctx["names"]) or "a file") + "."
            elif name == "doctype":
                f = (ctx.get("file") or "").lower()
                v = "Invoice" if "invoice" in f or "faktura" in f else "Contract" if "contract" in f or "sow" in f else "Offer" if "offer" in f else "Notes"
            elif name == "lang":
                v = "en"
            elif name == "label":
                v = "Fake " + (ctx["words"][0] if ctx["words"] else "Group")
            elif name in ("text", "q", "query", "keywords"):
                v = " ".join(ctx["words"][-2:])
            else:
                v = ""
            return v[:mx] if mx else v
        if t in ("number", "integer"):
            lo = (s or {}).get("minimum")
            hi = (s or {}).get("maximum")
            v = 0.9 if t == "number" else 1
            if lo is not None:
                v = max(v, lo)
            if hi is not None:
                v = min(v, hi)
            return v
        if t == "boolean":
            return False
        return None

    def garden(self, ps, ctx):
        items = ps.get("items") or {}
        props = items.get("properties") or {}
        if not ctx.get("digest"):
            return []
        d = ctx["digest"] if isinstance(ctx["digest"], dict) else {}
        # a file without meaning (orphan, else a cluster sample) → link it to the first entity of the digest
        paths = [p for p in (d.get("orphans") or []) if isinstance(p, str)]
        for c in d.get("clusters") or []:
            paths += [p for p in (c.get("samples") or []) if isinstance(p, str)]
        ents = [e.get("id") for e in (d.get("entities") or []) if isinstance(e, dict) and e.get("id")]
        if not paths or not ents:
            return []
        out = []
        for i, path in enumerate(paths[:2]):
            p = {}
            for k, sub in props.items():
                p[k] = self.gen(sub, ctx, "_p_" + k)
            p.update({"kind": "link", "title": "Link " + path.rsplit("/", 1)[-1] + " to " + ents[i % len(ents)],
                      "detail": "Suggested by the fake gardener.", "targets": [path], "to": ents[i % len(ents)], "confidence": 0.8, "evidence": ["fake model"]})
            for k in ("dest", "newName", "label"):
                if k in p and not p[k]:
                    del p[k]
            if isinstance(p.get("entity"), dict):
                del p["entity"]
            out.append({k: v for k, v in p.items() if k in props})
        return out


def serve(argv):
    """`ollama serve` look-alike (blocks until killed)."""
    host = os.environ.get("OLLAMA_HOST", "127.0.0.1:11434")
    h, _, port = host.rpartition(":")
    calls = os.environ.get("FAKE_OLLAMA_CALLS")
    if calls:
        with open(calls, "a") as f:
            f.write("%d %s %s\n" % (os.getpid(), " ".join(argv), host))
    models = [m for m in os.environ.get("FAKE_OLLAMA_MODELS", "").split(",") if m]
    fake = FakeOllama(installed=models, host=(h or "127.0.0.1").strip("[]"), port=int(port or 11434))
    pid = os.environ.get("FAKE_OLLAMA_PIDFILE")
    if pid:
        with open(pid, "w") as f:
            f.write(str(os.getpid()))
    print("fake ollama listening on", fake.url, flush=True)
    try:
        while True:
            time.sleep(3600)
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    if len(sys.argv) >= 2 and sys.argv[1] == "serve":
        serve(sys.argv[1:])
    else:
        print("usage: fake_ollama.py serve   (listens on $OLLAMA_HOST)", file=sys.stderr)
        sys.exit(2)

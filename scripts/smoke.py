#!/usr/bin/env python3
"""Strom smoke test: builds a fixture tree, starts the server in --test mode,
drives the UI with Playwright (Chrome) and checks the core flows.

Usage: python3 scripts/smoke.py [--shots DIR] [--binary PATH]
"""
import argparse, os, re, shlex, shutil, subprocess, sys, tempfile, time, json
from pathlib import Path
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
# The full smoke test covers the experimental features (models, Chat, agents), so every engine it builds
# must be an experimental build; a normal build refuses those routes and `--mcp`.
EXPERIMENTAL_LDFLAGS = "-X strom/internal/fsapi.ExperimentalBuild=1"
results = []


def wait_fn(pg, expr, timeout=5000):
    """Poll a JS expression via page.evaluate (CSP-safe in every engine)."""
    end = time.time() + timeout / 1000
    last = None
    while time.time() < end:
        try:
            if pg.evaluate(expr):
                return
        except Exception as e:  # noqa
            last = e
        time.sleep(0.05)
    raise TimeoutError("timed out waiting for: " + expr[:140] + (f" ({last})" if last else ""))


# On macOS a Control-click is a secondary (right) click; multi-select is ⌘-click.
CLICK_MOD = "Meta" if sys.platform == "darwin" else "Control"


CLEANUP = []
CLEANUP_END = []

# Accessibility audit (§17.9): an axe-like subset evaluated in the page. Returns a list of problems.
A11Y_AUDIT = r"""
(() => {
  const issues = [];
  const vis = (e) => !!(e.offsetWidth || e.offsetHeight || e.getClientRects().length) && getComputedStyle(e).visibility !== 'hidden';
  const desc = (e) => e.tagName.toLowerCase() + (e.id ? '#' + e.id : '') + (typeof e.className === 'string' && e.className.trim() ? '.' + e.className.trim().split(/\s+/).join('.') : '');
  const txt = (e) => (e ? (e.textContent || '').replace(/\s+/g, ' ').trim() : '');
  const accName = (e) => {
    const l = e.getAttribute('aria-label'); if (l && l.trim()) return l.trim();
    const lb = e.getAttribute('aria-labelledby');
    if (lb) { const t = lb.split(/\s+/).map((id) => txt(document.getElementById(id))).join(' ').trim(); if (t) return t; }
    if (e.labels && e.labels.length) { const t = [...e.labels].map(txt).join(' ').trim(); if (t) return t; }
    if (!['INPUT', 'SELECT', 'TEXTAREA'].includes(e.tagName)) { const t = txt(e); if (t) return t; }
    if (e.title && e.title.trim()) return e.title.trim();
    return '';
  };
  const INTERACTIVE = 'button, a[href], input:not([type=hidden]), select, textarea, [role=button], [role=menuitem], [role=menuitemcheckbox], [role=menuitemradio], [role=tab], [role=treeitem], [role=option], [role=checkbox], [role=radio], [role=switch], [tabindex]:not([tabindex="-1"])';
  for (const e of document.querySelectorAll(INTERACTIVE)) {
    if (!vis(e) || e.closest('[aria-hidden="true"]')) continue;
    if (e.matches('.file-list, #nav, .modal, [role=dialog], [role=alertdialog]')) continue;
    if (!accName(e)) issues.push('no accessible name: ' + desc(e));
  }
  for (const e of document.querySelectorAll('[tabindex]')) if (+e.getAttribute('tabindex') > 0) issues.push('positive tabindex: ' + desc(e));
  for (const e of document.querySelectorAll('[role=grid], [role=tree], [role=listbox], [role=table], [role=toolbar], [role=region]')) {
    if (vis(e) && !accName(e)) issues.push('unnamed ' + e.getAttribute('role') + ': ' + desc(e));
  }
  for (const d of document.querySelectorAll('.modal, [role=dialog], [role=alertdialog]')) {
    if (!vis(d)) continue;
    const role = d.getAttribute('role');
    if (role !== 'dialog' && role !== 'alertdialog') issues.push('dialog without role: ' + desc(d));
    if (d.getAttribute('aria-modal') !== 'true') issues.push('dialog without aria-modal: ' + desc(d));
    const lb = d.getAttribute('aria-labelledby');
    if (!(lb ? txt(document.getElementById(lb)) : d.getAttribute('aria-label'))) issues.push('dialog without title: ' + desc(d));
    if (!d.contains(document.activeElement)) issues.push('focus not inside dialog: ' + desc(d));
  }
  for (const r of document.querySelectorAll('[role=row].row, [role=row].tile, [role=option], .sync-row')) {
    if (vis(r) && !r.hasAttribute('aria-selected')) issues.push('row without aria-selected: ' + desc(r));
  }
  for (const n of document.querySelectorAll('#nav [role=treeitem]')) {
    if (!n.getAttribute('aria-level')) issues.push('tree item without aria-level: ' + desc(n));
    if (n.classList.contains('tree-node') && !n.classList.contains('leaf') && !n.hasAttribute('aria-expanded')) issues.push('expandable tree item without aria-expanded: ' + desc(n));
  }
  const live = (sel) => { const e = document.querySelector(sel); return e && (e.getAttribute('aria-live') || ['status', 'alert', 'log'].includes(e.getAttribute('role'))); };
  for (const sel of ['#toast', '#sr-live', '#status']) if (!live(sel)) issues.push(sel + ' is not a live region');
  return [...new Set(issues)];
})()
"""


# ---------------------------------------------------------------- fake Ollama (§19.12): scripts/fake_ollama.py
sys.path.insert(0, str(Path(__file__).resolve().parent))
from fake_ollama import FakeOllama, FAKE_SIZES  # noqa: E402
import threading, hashlib, math, signal, socket  # noqa: E402


def check(name, fn):
    for c in CLEANUP:
        try:
            c()
        except Exception:  # noqa
            pass
    t = time.time()
    try:
        fn()
        results.append((name, True, "", time.time() - t))
        print(f"  PASS  {name}")
    except Exception as e:  # noqa
        results.append((name, False, (str(e).splitlines() or [repr(e)])[0][:200], time.time() - t))
        print(f"  FAIL  {name}: {e}")


def make_fixture(base: Path):
    home = base / "demo"
    for d in ["Desktop", "Downloads", "Documents/Faktury/2026", "Documents/Projekty/Strom/src",
              "Pictures", "Music", "Movies", ".config"]:
        (home / d).mkdir(parents=True, exist_ok=True)
    docs = home / "Documents"
    def pdf(text, pad):
        objs = [b"<< /Type /Catalog /Pages 2 0 R >>",
                b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
                b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
                None,
                b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"]
        stream = b"BT /F1 28 Tf 72 760 Td (" + text + b") Tj ET\n" + b"% " + b"x" * pad + b"\n"
        objs[3] = b"<< /Length " + str(len(stream)).encode() + b" >>\nstream\n" + stream + b"endstream"
        out = bytearray(b"%PDF-1.4\n"); offs = []
        for i, o in enumerate(objs, 1):
            offs.append(len(out)); out += b"%d 0 obj\n" % i + o + b"\nendobj\n"
        x = len(out)
        out += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objs) + 1)
        for o in offs: out += b"%010d 00000 n \n" % o
        out += b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objs) + 1, x)
        return bytes(out)
    (docs / "report.pdf").write_bytes(pdf(b"Quarterly report", 2_100_000))
    (docs / "poznamky.txt").write_text("ahoj\n" * 800)
    (docs / "rozpocet.xlsx").write_bytes(b"PK" + b"0" * 48_000)
    (docs / "foto.png").write_bytes(b"\x89PNG" + b"0" * 350_000)
    (docs / "Faktury" / "faktura-001.pdf").write_bytes(b"%PDF" + b"1" * 90_000)
    (docs / "Faktury" / "2026" / "faktura-2026-11.pdf").write_bytes(b"%PDF" + b"1" * 70_000)
    (docs / "Projekty" / "Strom" / "src" / "main.go").write_text("package main\n")
    (docs / ".skryty.txt").write_text("hidden")
    (home / "Downloads" / "installer.dmg").write_bytes(b"0" * 1000)
    import zlib, struct
    def png(w, h):
        raw = b"".join(b"\x00" + b"".join(bytes((int(255*x/w), int(255*y/h), 210)) for x in range(w)) for y in range(h))
        ch = lambda t, d: struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
        return b"\x89PNG\r\n\x1a\n" + ch(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + ch(b"IDAT", zlib.compress(raw)) + ch(b"IEND", b"")
    (home / "Pictures" / "gradient.png").write_bytes(png(320, 200))
    (docs / "readme.md").write_text("# Strom\n\nNáhled textu funguje.\n")
    (docs / '<img src=x onerror="window.__xss=1">.txt').write_text("xss")
    import zipfile, tarfile, io
    with zipfile.ZipFile(docs / "balicek.zip", "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("navod.txt", "Uvnitř ZIPu bez rozbalení\n")
        z.writestr("data/tabulka.csv", "a;b\n1;2\n")
        z.writestr("data/hluboko/x.md", "# x\n")
    with tarfile.open(docs / "zaloha.tar.gz", "w:gz") as t:
        b = b"tar obsah\n"; ti = tarfile.TarInfo("zaloha/readme.txt"); ti.size = len(b); t.addfile(ti, io.BytesIO(b))
    fotky = home / "Fotky"; fotky.mkdir()
    for n in ["IMG_0003.jpg", "IMG_0001.jpg", "IMG_0002.jpg"]:
        (fotky / n).write_bytes(n.encode() * 50)
    (fotky / "kopie-IMG_0001.jpg").write_bytes(b"IMG_0001.jpg" * 50)  # duplicate
    a = home / "Sync" / "A"; b2 = home / "Sync" / "B"; a.mkdir(parents=True); b2.mkdir(parents=True)
    (a / "same.txt").write_text("s"); (b2 / "same.txt").write_text("s")
    os.utime(a / "same.txt", (1700000000, 1700000000)); os.utime(b2 / "same.txt", (1700000000, 1700000000))
    (a / "only-left.txt").write_text("l"); (b2 / "only-right.txt").write_text("r")
    (a / "zmena.txt").write_text("novejsi verze"); (b2 / "zmena.txt").write_text("stara")
    os.utime(b2 / "zmena.txt", (1600000000, 1600000000))
    vel = home / "Velky"; vel.mkdir()
    with open(vel / "obraz-disku.bin", "wb") as f:
        f.truncate(1_500_000_000)  # sparse, for pause/cancel job test
    (home / "Konflikt").mkdir()
    (home / "Konflikt" / "poznamky.txt").write_text("stara verze")
    big = home / "Velka slozka"; big.mkdir()
    for i in range(20000):
        (big / f"soubor-{i:05d}.txt").touch()
    acts = base_config(home) / "actions"; acts.mkdir(parents=True, exist_ok=True)
    (acts / "ahoj.sh").write_text("#!/bin/sh\n# strom-name: Ahoj test\n# strom-applies: files\nfor f in \"$@\"; do echo \"zpracovano $(basename \"$f\")\"; touch \"$f.hotovo\"; done\n")
    os.chmod(acts / "ahoj.sh", 0o755)
    (acts / "vyber.sh").write_text("#!/bin/sh\n# strom-name: Vyber test\n# strom-applies: files\n# strom-ext: md\nfor f in \"$@\"; do cp \"$f\" \"${f%.md}-kopie.md\"; echo \"${f%.md}-kopie.md\"; done\n")
    os.chmod(acts / "vyber.sh", 0o755)
    inbox = home / "Inbox"; inbox.mkdir()
    (inbox / "faktura-1.pdf").write_bytes(b"%PDF-1.4\n%%EOF\n")
    (inbox / "poznamka.txt").write_text("x")
    (inbox / "readme.md").write_text("# hi")
    for n in ["a.txt", "b.txt"]:
        (inbox / n).write_text(n)
    # v0.8 (§17.10)
    hist = home / "Historie"; hist.mkdir()
    for n in ["h1.txt", "h2.txt", "h3.txt"]:
        (hist / n).write_text(n)
    zl = home / "Zrcadlo" / "L"; zr = home / "Zrcadlo" / "R"; zl.mkdir(parents=True); zr.mkdir(parents=True)
    (zl / "novy.txt").write_text("new on the left")
    (zl / "spolecny.txt").write_text("same"); (zr / "spolecny.txt").write_text("same")
    os.utime(zl / "spolecny.txt", (1700000000, 1700000000)); os.utime(zr / "spolecny.txt", (1700000000, 1700000000))
    (zr / "navic.txt").write_text("only on the right")
    obr = home / "Obrazky"; obr.mkdir()
    (obr / "zapad.png").write_bytes(png(64, 48))
    def jpeg_exif(dt):  # minimal JPEG with only an EXIF DateTimeOriginal (date taken)
        tiff = b"II*\x00" + struct.pack("<I", 8)
        tiff += struct.pack("<H", 1) + struct.pack("<HHII", 0x8769, 4, 1, 26) + struct.pack("<I", 0)
        tiff += struct.pack("<H", 1) + struct.pack("<HHII", 0x9003, 2, 20, 44) + struct.pack("<I", 0)
        tiff += dt.encode() + b"\x00"
        app1 = b"Exif\x00\x00" + tiff
        return b"\xff\xd8\xff\xe1" + struct.pack(">H", len(app1) + 2) + app1 + b"\xff\xd9"
    (obr / "fotka.jpg").write_bytes(jpeg_exif("2024:05:06 07:08:09"))
    os.utime(obr / "zapad.png", (1751371200, 1751371200))  # 2025-07-01 (local), date taken falls back to it
    mapa = home / "Mapa"; (mapa / "Velke").mkdir(parents=True)
    (mapa / "Velke" / "data.bin").write_bytes(os.urandom(400_000))
    (mapa / "smazat.bin").write_bytes(os.urandom(200_000))
    (mapa / "male.txt").write_text("x")
    return home


def make_mind_fixture(home: Path, config: Path, ollama_url: str):
    """Files with recognisable entities (§19.12) + Strom Mind config pointing at the fake Ollama."""
    desk = home / "Desktop"     # a watched root (§19.1); Documents stays as the older checks expect it
    k = desk / "Klienti"
    for d in ["Examplecorp", "Samplecorp"]:
        (k / d).mkdir(parents=True, exist_ok=True)
    files = {
        k / "Examplecorp" / "Examplecorp SOW 2026.txt": "Statement of work for Examplecorp, project PYCH-12. Payroll rebuild in Stuttgart.",
        k / "Examplecorp" / "Examplecorp Offer 2026-03.txt": "Offer for Examplecorp: PYCH-12 payroll rebuild, 40 days.",
        k / "Examplecorp" / "Examplecorp Invoice 2026-04.txt": "Invoice to Examplecorp for PYCH-12, April 2026.",
        k / "Samplecorp" / "Samplecorp Contract 2026.txt": "Contract with Samplecorp about the HR migration project.",
        k / "Samplecorp" / "Samplecorp Invoice 2026-05.txt": "Invoice to Samplecorp for May 2026.",
        home / "Downloads" / "Examplecorp Invoice 2026-05.txt": "Invoice to Examplecorp for PYCH-12, May 2026.",
    }
    for i, (p, text) in enumerate(files.items()):
        p.write_text(text + "\n")
        t = 1772000000 + i * 2_600_000   # spread over months (timeline)
        os.utime(p, (t, t))
    secret = desk / "Tajne"
    secret.mkdir(exist_ok=True)
    (secret / "Examplecorp secret diary.txt").write_text("Private notes about Examplecorp. Never send to a model.\n")
    mind = config / "mind"
    mind.mkdir(parents=True, exist_ok=True)
    (mind / "ai-settings.json").write_text(json.dumps({
        "providers": {"ollama": {"enabled": True, "baseURL": ollama_url}},
        "loadPolicy": {"mode": "always", "batteryThreshold": 0, "idleSeconds": 0}}))
    (mind / "privacy.json").write_text(json.dumps({"folders": {str(secret): "off"}}))
    return {"examplecorp": k / "Examplecorp", "samplecorp": k / "Samplecorp", "secret": secret, "download": home / "Downloads" / "Examplecorp Invoice 2026-05.txt"}


# ---------------------------------------------------------------- 1.1 Chat fixture (§20.7): real content files
def _zip(path: Path, files: dict):
    import zipfile
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data in files.items():
            z.writestr(name, data)


def make_docx(path: Path, paras):
    """Minimal valid WordprocessingML: paras = [(style or None, text)]."""
    from xml.sax.saxutils import escape
    body = "".join(
        '<w:p>' + (f'<w:pPr><w:pStyle w:val="{st}"/></w:pPr>' if st else '') + f'<w:r><w:t xml:space="preserve">{escape(t)}</w:t></w:r></w:p>'
        for st, t in paras)
    _zip(path, {
        "[Content_Types].xml": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                               '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>'
                               '<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>',
        "_rels/.rels": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                       '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>',
        "word/document.xml": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">'
                             f'<w:body>{body}<w:sectPr/></w:body></w:document>',
    })


def make_xlsx(path: Path, sheet: str, rows):
    """Minimal valid SpreadsheetML with one sheet; strings go to sharedStrings, numbers inline."""
    from xml.sax.saxutils import escape
    strings, sx = [], {}
    def si(v):
        if v not in sx:
            sx[v] = len(strings); strings.append(v)
        return sx[v]
    cols = "ABCDEFGH"
    xr = []
    for r, row in enumerate(rows, 1):
        cells = []
        for c, v in enumerate(row):
            ref = f"{cols[c]}{r}"
            cells.append(f'<c r="{ref}"><v>{v}</v></c>' if isinstance(v, (int, float)) else f'<c r="{ref}" t="s"><v>{si(str(v))}</v></c>')
        xr.append(f'<row r="{r}">{"".join(cells)}</row>')
    sst = "".join(f"<si><t>{escape(x)}</t></si>" for x in strings)
    _zip(path, {
        "[Content_Types].xml": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                               '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>'
                               '<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>'
                               '<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>'
                               '<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/></Types>',
        "_rels/.rels": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                       '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>',
        "xl/workbook.xml": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
                           'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
                           f'<sheets><sheet name="{escape(sheet)}" sheetId="1" r:id="rId1"/></sheets></workbook>',
        "xl/_rels/workbook.xml.rels": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                                      '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>'
                                      '<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/></Relationships>',
        "xl/worksheets/sheet1.xml": '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
                                    f'<sheetData>{"".join(xr)}</sheetData></worksheet>',
        "xl/sharedStrings.xml": f'<?xml version="1.0" encoding="UTF-8" standalone="yes"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="{len(strings)}" uniqueCount="{len(strings)}">{sst}</sst>',
    })


def make_text_pdf(path: Path, pages):
    """Hand-written minimal PDF: one page per entry (list of text lines), FlateDecode content streams, Helvetica."""
    import zlib
    esc = lambda t: t.replace("\\", "\\\\").replace("(", "\\(").replace(")", "\\)")
    n = len(pages)
    objs = {1: b"<< /Type /Catalog /Pages 2 0 R >>",
            2: ("<< /Type /Pages /Kids [%s] /Count %d >>" % (" ".join("%d 0 R" % (4 + 2 * i) for i in range(n)), n)).encode(),
            3: b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"}
    for i, lines in enumerate(pages):
        ops = "BT /F1 12 Tf 72 720 Td 16 TL " + " ".join("(%s) Tj T*" % esc(l) for l in lines) + " ET"
        data = zlib.compress(ops.encode("latin-1"))
        objs[4 + 2 * i] = ("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>" % (5 + 2 * i)).encode()
        objs[5 + 2 * i] = b"<< /Length %d /Filter /FlateDecode >>\nstream\n" % len(data) + data + b"\nendstream"
    out = bytearray(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
    offs = {}
    for k in sorted(objs):
        offs[k] = len(out)
        out += b"%d 0 obj\n" % k + objs[k] + b"\nendobj\n"
    x = len(out)
    out += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objs) + 1)
    for k in sorted(objs):
        out += b"%010d 00000 n \n" % offs[k]
    out += b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objs) + 1, x)
    path.write_bytes(bytes(out))


def make_chat_fixture(home: Path):
    """§20.7: docx / xlsx / pdf / txt with known contents, a broken docx, a subfolder (scope) and a local-only folder."""
    d = home / "Desktop" / "Chat"
    (d / "Archive").mkdir(parents=True, exist_ok=True)
    (d / "Private").mkdir(parents=True, exist_ok=True)
    make_docx(d / "Examplecorp Go-Live Minutes.docx", [
        ("Heading1", "Payroll go-live"),
        (None, "We agreed with Examplecorp that the payroll go-live moves to 1 March 2027."),
        (None, "A parallel payroll run with Examplecorp happens in February 2027 before the go-live."),
        ("Heading1", "Open points"),
        (None, "Examplecorp delivers the employee master data export by mid January."),
    ])
    make_xlsx(d / "Budget 2027.xlsx", "Budget", [["Item", "Amount"], ["Licenses", 12000], ["Consulting days for the payroll rebuild", 48000], ["Training budget for Stuttgart", 6500]])
    make_text_pdf(d / "Samplecorp Contract.pdf", [
        ["Service contract between Strom Consulting and Samplecorp.", "Scope: HR migration project."],
        ["Termination: the notice period of the Samplecorp contract", "is three months to the end of a quarter."],
    ])
    (d / "notes.txt").write_text("Lunch ideas for the team offsite: soup, pasta, salad.\n")
    (d / "Broken Report.docx").write_bytes(b"PK\x03\x04 this is not really a zip archive \x00\x01\x02 garbage")
    (d / "Archive" / "Old Go-Live Plan.txt").write_text("Old plan: the payroll go-live with Examplecorp was planned for 1 January 2027.\n")
    (d / "Private" / "Private Go-Live Memo.txt").write_text("Private memo: the payroll go-live budget with Examplecorp has a hidden reserve of 9000.\n")
    return {"dir": d, "docx": d / "Examplecorp Go-Live Minutes.docx", "xlsx": d / "Budget 2027.xlsx", "pdf": d / "Samplecorp Contract.pdf",
            "txt": d / "notes.txt", "broken": d / "Broken Report.docx", "archive": d / "Archive", "private": d / "Private"}


def base_config(home):
    return home.parent / "config"


# ---------------------------------------------------------------- Ollama auto-start (§19.14 1.0.1)
# Extra Strom instances whose $STROM_OLLAMA_CLI names a fake `ollama` executable in a temp bin dir (Strom never
# searches $PATH, AD-9): `ollama serve` runs scripts/fake_ollama.py on $OLLAMA_HOST, writes a pid file and logs
# every start (calls file). Children get a minimal environment, so the fake's settings are written into it.
def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def make_fake_ollama_bin(d: Path, env=None):
    d.mkdir(parents=True, exist_ok=True)
    exe = d / "ollama"
    exports = "".join("export %s=%s\n" % (k, shlex.quote(str(v))) for k, v in (env or {}).items())
    exe.write_text("#!/bin/sh\n%sexec %s -I %s \"$@\"\n" % (exports, shlex.quote(sys.executable), shlex.quote(str(ROOT / "scripts" / "fake_ollama.py"))))
    os.chmod(exe, 0o755)
    return d


def pid_alive(pid):
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    try:   # a zombie counts as gone
        with open(f"/proc/{pid}/stat") as f:
            return f.read().split(") ", 1)[1][:1] != "Z"
    except OSError:
        return True


def kill_fakes(pf: Path, calls: Path):
    """Kill every fake `ollama serve` an instance started: the pid file (latest) and every pid in the calls log."""
    pids = set()
    try:
        pids.add(int(pf.read_text().strip()))
    except (OSError, ValueError):
        pass
    try:
        pids |= {int(l.split()[0]) for l in calls.read_text().splitlines() if l.strip()}
    except (OSError, ValueError):
        pass
    for pid in pids:
        try:   # only a process that still is the fake (pids get reused)
            args = subprocess.run(["ps", "-p", str(pid), "-o", "args="], capture_output=True, text=True).stdout
        except OSError:
            args = ""
        if "fake_ollama" in args:
            kill_pid(pid)


def kill_pid(pid):
    for sig in (signal.SIGTERM, signal.SIGKILL):
        try:
            os.kill(pid, sig)
        except ProcessLookupError:
            return
        for _ in range(30):
            if not pid_alive(pid):
                return
            time.sleep(0.1)


def host_has_ollama(path):
    """Whether this machine has a real Ollama that Strom would detect (check (d) then can't run). Strom looks only in
    fixed places, never in $PATH (AD-9)."""
    if sys.platform == "darwin":
        return any(os.path.exists(x) for x in ["/Applications/Ollama.app", os.path.expanduser("~/Applications/Ollama.app"),
                                                 "/opt/homebrew/bin/ollama", "/usr/local/bin/ollama"])
    return any(os.path.exists(x) for x in ["/usr/local/bin/ollama", "/usr/bin/ollama"])


def start_strom(server_cmd, env, start_dir):
    proc = subprocess.Popen(server_cmd + ["--no-browser", "--test", "--idle", "0", "--port", "0", "--start", str(start_dir)],
                            cwd=ROOT, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    t0 = time.time()
    while time.time() - t0 < 90:
        line = proc.stdout.readline()
        if not line:
            if proc.poll() is not None:
                break
            continue
        m = re.search(r"STROM_URL=(\S+)", line)
        if m:
            threading.Thread(target=lambda: [None for _ in proc.stdout], daemon=True).start()   # drain
            return proc, m.group(1)
    proc.kill()
    raise AssertionError("extra Strom instance did not start")


def stop_strom(proc):
    proc.terminate()
    try:
        proc.wait(5)
    except Exception:  # noqa
        proc.kill()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--shots", default=str(ROOT / "dist" / "smoke"))
    ap.add_argument("--binary", default="")
    ap.add_argument("--browser", default="chrome", choices=["chrome", "webkit"])
    a = ap.parse_args()
    shots = Path(a.shots) / a.browser if a.browser != "chrome" else Path(a.shots); shots.mkdir(parents=True, exist_ok=True)

    base = Path(tempfile.mkdtemp(prefix="strom-smoke-"))
    home = make_fixture(base)
    docs = home / "Documents"
    ollama = FakeOllama()
    CLEANUP_END.append(ollama.stop)
    mindfx = make_mind_fixture(home, base / "config", ollama.url)
    env = dict(os.environ, HOME=str(home), STROM_TRASH=str(base / "trash"), STROM_CONFIG=str(base / "config"))

    # this suite covers the model features too, so it needs an experimental engine (STROM_EXPERIMENTAL=1)
    cmd = [a.binary] if a.binary else ["go", "run", "-ldflags", EXPERIMENTAL_LDFLAGS, "."]
    server_cmd = list(cmd)
    cmd += ["--no-browser", "--test", "--idle", "0", "--port", "0", "--start", str(docs)]
    proc = subprocess.Popen(cmd, cwd=ROOT, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    url = None
    t0 = time.time()
    while time.time() - t0 < 90:
        line = proc.stdout.readline()
        if not line:
            if proc.poll() is not None:
                break
            continue
        m = re.search(r"STROM_URL=(\S+)", line)
        if m:
            url = m.group(1); break
    if not url:
        print("server did not start"); proc.kill(); sys.exit(2)
    print("server:", url)

    console_errors = []
    try:
        with sync_playwright() as p:
            chrome = "/usr/bin/google-chrome" if os.path.exists("/usr/bin/google-chrome") else None
            browser = p.webkit.launch() if a.browser == "webkit" else (p.chromium.launch(executable_path=chrome, args=["--no-sandbox"]) if chrome else p.chromium.launch(channel="chrome"))
            ctx = browser.new_context(viewport={"width": 1280, "height": 780}, device_scale_factor=2, bypass_csp=True)
            page = ctx.new_page()
            page.on("console", lambda m: m.type == "error" and console_errors.append(m.text))
            page.on("pageerror", lambda e: console_errors.append(str(e)))
            page.goto(url)

            def _reset():
                if page.locator("#context-menu:visible").count():
                    page.keyboard.press("Escape")
                if page.evaluate("!!(window.StromTools && StromTools.isOpen && StromTools.isOpen())"):
                    page.evaluate("StromTools.close()")
            CLEANUP.append(_reset)
            row = lambda name: page.locator(f'.row[data-path="{name}"]')

            def t_load():
                page.wait_for_selector(f'.row[data-path="{docs}/report.pdf"]', timeout=10000)
                assert page.locator(".row").count() >= 6
            check("Načtení startovní složky (details view)", t_load)

            def t_folders_first():
                paths = page.locator(".row").evaluate_all("els => els.map(e => e.dataset.path)")
                dirs = [i for i, pth in enumerate(paths) if pth.endswith(("Faktury", "Projekty"))]
                assert dirs == [0, 1], paths[:4]
            check("Složky první, řazení podle názvu", t_folders_first)

            def t_status():
                assert re.search(r"\d+ items?", page.locator("#status").inner_text())
            check("Stavový řádek s počtem položek", t_status)

            def t_tree_sync():
                n = page.locator(f'.tree-node.current[data-path="{docs}"]')
                n.wait_for(timeout=5000)
                assert page.locator(f'.tree-node.expanded[data-path="{home}"]').count() >= 1
            check("Strom se rozbalí a zvýrazní aktuální složku", t_tree_sync)
            page.screenshot(path=str(shots / "01-start.png"))

            def t_dblclick_nav():
                row(f"{docs}/Faktury").dblclick()
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury/faktura-001.pdf"]', timeout=5000)
                assert page.evaluate("window.strom.current()") == f"{docs}/Faktury"
            check("Dvojklik na složku = navigace", t_dblclick_nav)

            def t_breadcrumb():
                assert page.locator(f'#breadcrumb .crumb[data-path="{docs}"]').count() == 1
                page.locator(f'#breadcrumb .crumb[data-path="{docs}"]').click()
                page.wait_for_selector(f'.row[data-path="{docs}/report.pdf"]', timeout=5000)
            check("Breadcrumb: klik na segment", t_breadcrumb)

            def t_crumb_sep():
                page.locator(f'#breadcrumb .crumb-sep[data-path="{docs}"]').first.click()
                item = page.locator(f'.crumb-menu-item[data-path="{docs}/Projekty"]')
                item.wait_for(timeout=3000)
                page.screenshot(path=str(shots / "02-crumb-menu.png"))
                item.click()
                wait_fn(page, f"window.strom.current() === {json.dumps(str(docs / 'Projekty'))}", timeout=5000)
            check("Breadcrumb: rozbalovací šipka › s podsložkami", t_crumb_sep)

            def t_back_fwd_up():
                page.click("#btn-back"); wait_fn(page, f"window.strom.current() === {json.dumps(str(docs))}")
                page.click("#btn-forward"); wait_fn(page, f"window.strom.current() === {json.dumps(str(docs / 'Projekty'))}")
                page.click("#btn-up"); wait_fn(page, f"window.strom.current() === {json.dumps(str(docs))}")
            check("Zpět / Vpřed / Nahoru", t_back_fwd_up)

            def t_tree_expand_click():
                node = page.locator(f'.tree-node[data-path="{docs}/Faktury"]').first
                node.locator(".tree-toggle").first.click()
                page.locator(f'.tree-node[data-path="{docs}/Faktury/2026"]').first.wait_for(timeout=4000)
                page.locator(f'.tree-node[data-path="{docs}/Faktury/2026"] .tree-label').first.click()
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury/2026/faktura-2026-11.pdf"]', timeout=5000)
            check("Strom: rozbalení šipkou + klik = navigace", t_tree_expand_click)

            def t_address():
                page.locator("#breadcrumb").click(position={"x": 5, "y": 5}) if False else None
                page.keyboard.press("Control+l")
                inp = page.locator("#address-input"); inp.wait_for(state="visible", timeout=3000)
                inp.fill(str(docs)); inp.press("Enter")
                wait_fn(page, f"window.strom.current() === {json.dumps(str(docs))}", timeout=5000)
            check("Adresní řádek: Ctrl+L, zadání cesty, Enter", t_address)

            def t_sort():
                page.locator('.col-head[data-col="size"]:visible').first.click()
                page.wait_for_timeout(200)
                page.locator('.col-head[data-col="size"]:visible').first.click()
                page.wait_for_timeout(200)
                paths = page.locator(".row:not([data-dir='1'])").evaluate_all("els => els.map(e => e.dataset.path)")
                assert paths[0].endswith("report.pdf"), paths
                page.locator('.col-head[data-col="name"]:visible').first.click()
            check("Řazení podle velikosti (sestupně)", t_sort)

            def t_select():
                row(f"{docs}/poznamky.txt").click()
                row(f"{docs}/rozpocet.xlsx").click(modifiers=[CLICK_MOD])
                assert page.locator(".row.selected").count() == 2
                assert re.search(r"2 items selected", page.locator("#status").inner_text())
            check("Výběr Ctrl+klik + stavový řádek", t_select)

            def t_new_folder_rename():
                page.locator("#file-list").click(position={"x": 400, "y": 500})
                page.click("#cmd-new-folder")
                inp = page.locator(".rename-input"); inp.wait_for(timeout=4000)
                inp.fill("Smoke test"); inp.press("Enter")
                page.wait_for_selector(f'.row[data-path="{docs}/Smoke test"]', timeout=5000)
                assert (docs / "Smoke test").is_dir()
            check("Nová složka + přejmenování inline", t_new_folder_rename)

            def t_copy_paste():
                row(f"{docs}/poznamky.txt").click()
                page.keyboard.press("Control+c")
                row(f"{docs}/Smoke test").dblclick()
                wait_fn(page, f"window.strom.current() === {json.dumps(str(docs / 'Smoke test'))}")
                page.locator("#file-list").click(position={"x": 400, "y": 400})
                page.keyboard.press("Control+v")
                page.wait_for_selector(f'.row[data-path="{docs}/Smoke test/poznamky.txt"]', timeout=5000)
                assert (docs / "Smoke test" / "poznamky.txt").exists() and (docs / "poznamky.txt").exists()
            check("Kopírovat / Vložit (Ctrl+C, Ctrl+V)", t_copy_paste)

            def t_f2_rename():
                row(f"{docs}/Smoke test/poznamky.txt").click()
                page.keyboard.press("F2")
                inp = page.locator(".rename-input"); inp.wait_for(timeout=3000)
                inp.fill("prejmenovano.txt"); inp.press("Enter")
                page.wait_for_selector(f'.row[data-path="{docs}/Smoke test/prejmenovano.txt"]', timeout=5000)
            check("F2 přejmenování", t_f2_rename)

            def t_trash():
                row(f"{docs}/Smoke test/prejmenovano.txt").click()
                page.keyboard.press("Delete")
                page.wait_for_selector(f'.row[data-path="{docs}/Smoke test/prejmenovano.txt"]', state="detached", timeout=5000)
                assert not (docs / "Smoke test" / "prejmenovano.txt").exists()
                assert any((base / "trash").iterdir())
            check("Delete = přesun do koše", t_trash)

            def t_backspace_up():
                page.locator("#file-list").click(position={"x": 400, "y": 400})
                page.keyboard.press("Backspace")
                wait_fn(page, f"window.strom.current() === {json.dumps(str(docs))}", timeout=4000)
            check("Backspace = o úroveň výš", t_backspace_up)

            def t_context_menu():
                row(f"{docs}/report.pdf").click(button="right")
                page.locator("#context-menu").wait_for(state="visible", timeout=3000)
                assert page.locator('#context-menu .menu-item[data-action]').count() >= 5
                page.screenshot(path=str(shots / "03-context-menu.png"))
                page.keyboard.press("Escape")
                page.locator("#context-menu").wait_for(state="hidden", timeout=3000)
            check("Kontextové menu", t_context_menu)

            def t_hidden():
                assert row(f"{docs}/.skryty.txt").count() == 0
                page.click("#cmd-hidden")
                page.wait_for_selector(f'.row[data-path="{docs}/.skryty.txt"]', timeout=4000)
                page.click("#cmd-hidden")
                page.wait_for_selector(f'.row[data-path="{docs}/.skryty.txt"]', state="detached", timeout=4000)
            check("Zobrazit / skrýt skryté soubory", t_hidden)

            def t_search():
                page.fill("#search-input", "faktura")
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury/2026/faktura-2026-11.pdf"]', timeout=6000)
                page.screenshot(path=str(shots / "04-search.png"))
                page.locator("#search-input").press("Escape")
                page.wait_for_selector(f'.row[data-path="{docs}/report.pdf"]', timeout=5000)
            check("Rekurzivní hledání + Esc návrat", t_search)

            def t_dnd():
                src = row(f"{docs}/foto.png"); dst = row(f"{docs}/Smoke test")
                src.drag_to(dst)
                page.wait_for_timeout(800)
                assert (docs / "Smoke test" / "foto.png").exists(), "file not moved"
            check("Drag & drop přesun do složky", t_dnd)

            def t_security():
                r = page.evaluate("fetch('/api/list?path=/').then(r => r.status)")
                assert r == 403, r
                for i, m in enumerate(console_errors):
                    if "403" in m:
                        console_errors.pop(i); break  # expected from this check
            check("API bez tokenu odmítnuto (403)", t_security)

            # ---------------- v0.2 ----------------
            def t_xss():
                page.evaluate(f"window.strom.navigate({json.dumps(str(docs))})")
                page.wait_for_selector(f'.row[data-path="{docs}/report.pdf"]')
                page.wait_for_timeout(300)
                assert page.evaluate("window.__xss") is None, "script from file name executed"
                assert page.locator('.row', has_text='<img src=x').count() == 1
            check("v0.2 Název s HTML se nevykoná (XSS)", t_xss)

            def t_preview_text():
                if not page.locator("#preview").is_visible():
                    page.click("#cmd-preview")
                page.locator("#preview").wait_for(state="visible", timeout=3000)
                row(f"{docs}/readme.md").click()
                wait_fn(page, "document.querySelector('#preview-text') && document.querySelector('#preview-text').textContent.includes('Náhled textu funguje')", timeout=5000)
                assert "readme.md" in page.locator("#preview-meta").inner_text()
            check("v0.2 Náhled: text", t_preview_text)

            def t_preview_img():
                page.evaluate(f"window.strom.navigate({json.dumps(str(home / 'Pictures'))})")
                page.wait_for_selector(f'.row[data-path="{home}/Pictures/gradient.png"]')
                row(f"{home}/Pictures/gradient.png").click()
                wait_fn(page, "(() => { const i = document.querySelector('#preview-img'); return i && i.complete && i.naturalWidth === 320; })()", timeout=5000)
                page.screenshot(path=str(shots / "05-preview.png"))
            check("v0.2 Náhled: obrázek přes /api/raw", t_preview_img)

            def t_preview_folder():
                page.evaluate(f"window.strom.navigate({json.dumps(str(docs))})")
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury"]')
                row(f"{docs}/Faktury").click()
                wait_fn(page, "document.querySelector('#preview-meta').innerText.match(/2|item/)", timeout=5000)
            check("v0.2 Náhled: složka (počet položek)", t_preview_folder)

            def t_tabs():
                n0 = len(page.evaluate("window.strom.tabs()"))
                page.locator("#file-list").click(position={"x": 300, "y": 600})
                page.keyboard.press("Control+t")
                wait_fn(page, f"window.strom.tabs().length === {n0 + 1}", timeout=3000)
                page.evaluate(f"window.strom.navigate({json.dumps(str(home / 'Downloads'))})")
                page.wait_for_selector(f'.row[data-path="{home}/Downloads/installer.dmg"]')
                assert page.locator(".tab").count() == n0 + 1
                page.locator(".tab").first.click()
                wait_fn(page, f"window.strom.current() === {json.dumps(str(docs))}", timeout=3000)
                row(f"{docs}/Projekty").click(button="middle")
                wait_fn(page, f"window.strom.tabs().length === {n0 + 2}", timeout=3000)
                assert str(docs / "Projekty") in page.evaluate("window.strom.tabs()")
                page.screenshot(path=str(shots / "06-tabs.png"))
                page.locator(".tab.active").first.click()
                page.keyboard.press("Control+w") if False else None
            check("v0.2 Záložky: Ctrl+T, přepnutí, prostřední klik", t_tabs)

            def t_tab_close():
                n = len(page.evaluate("window.strom.tabs()"))
                page.locator(".tab").last.hover()
                page.locator(".tab").last.locator(".tab-close").click()
                wait_fn(page, f"window.strom.tabs().length === {n - 1}", timeout=3000)
            check("v0.2 Záložky: zavření", t_tab_close)

            def t_pin():
                page.evaluate(f"window.strom.navigate({json.dumps(str(docs))})")
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury"]')
                row(f"{docs}/Faktury").click(button="right")
                page.locator('#context-menu .menu-item[data-action="pin"]').click()
                pin = page.locator('.nav-item[data-pinned="1"]', has_text="Faktury")
                pin.wait_for(timeout=4000)
                cfg = list((base / "config").rglob("pins.json"))
                assert cfg and "Faktury" in cfg[0].read_text(), cfg
                pin.click(button="right")
                page.locator('#context-menu .menu-item[data-action="unpin"]').click()
                pin.wait_for(state="detached", timeout=4000)
            check("v0.2 Připnutí do Rychlého přístupu (perzistentní)", t_pin)

            def t_big():
                big = home / "Velka slozka"
                t = time.time()
                page.evaluate(f"window.strom.navigate({json.dumps(str(big))})")
                page.wait_for_selector(f'.row[data-path="{big}/soubor-00000.txt"]', timeout=8000)
                dt = time.time() - t
                assert "20" in page.locator("#status").inner_text()
                assert page.locator(".row").count() < 1000, f"virtual scroll missing: {page.locator('.row').count()} rows"
                page.evaluate(f"window.strom.reveal({json.dumps(str(big / 'soubor-15000.txt'))})")
                page.wait_for_selector(f'.row.selected[data-path="{big}/soubor-15000.txt"]', timeout=3000)
                page.keyboard.press("Control+a")
                wait_fn(page, "document.querySelector('#status').innerText.match(/20[,.\u00a0\u202f ]?000 items selected/)", timeout=3000)
                print(f"        20k folder load+render: {dt:.2f}s")
                assert dt < 3, dt
            check("v0.2 20 000 souborů: virtuální scroll, ⌘A", t_big)

            # ---------------- v0.3 ----------------
            def nav(pth):
                page.evaluate(f"window.strom.navigate({json.dumps(str(pth))})")
                wait_fn(page, f"window.strom.current() === {json.dumps(str(pth))}", timeout=6000)
                page.wait_for_timeout(250)

            def cmd(cid):
                el = page.locator(f"#{cid}")
                if not el.is_visible() and page.locator("#cmd-more").count():
                    page.click("#cmd-more"); page.wait_for_timeout(150)
                page.locator(f"#{cid}").first.click()

            def focus_list():
                page.locator("#file-list").click(position={"x": 300, "y": 640})

            def t_zip_browse():
                nav(docs)
                row(f"{docs}/balicek.zip").dblclick()
                wait_fn(page, "window.strom.current().endsWith('balicek.zip!/')", timeout=6000)
                page.wait_for_selector(f'.row[data-path="{docs}/balicek.zip!/navod.txt"]', timeout=5000)
                row(f"{docs}/balicek.zip!/data").dblclick()
                page.wait_for_selector(f'.row[data-path="{docs}/balicek.zip!/data/tabulka.csv"]', timeout=5000)
                page.screenshot(path=str(shots / "07-zip.png"))
            check("v0.3 ZIP jako složka (bez rozbalení)", t_zip_browse)

            def t_zip_preview_copy_out():
                row(f"{docs}/balicek.zip!/data/tabulka.csv").click()
                page.keyboard.press("Control+c")
                nav(home / "Downloads"); focus_list()
                page.keyboard.press("Control+v")
                page.wait_for_selector(f'.row[data-path="{home}/Downloads/tabulka.csv"]', timeout=5000)
                assert (home / "Downloads" / "tabulka.csv").read_text() == "a;b\n1;2\n"
            check("v0.3 Kopírování souboru ven ze ZIPu", t_zip_preview_copy_out)

            def t_targz():
                nav(docs)
                row(f"{docs}/zaloha.tar.gz").dblclick()
                page.wait_for_selector(f'.row[data-path="{docs}/zaloha.tar.gz!/zaloha"]', timeout=5000)
            check("v0.3 tar.gz jako složka", t_targz)

            def t_extract():
                nav(docs)
                row(f"{docs}/balicek.zip").click(button="right")
                page.locator('#context-menu .menu-item[data-action="extract-folder"]').click()
                page.wait_for_selector(f'.row[data-path="{docs}/balicek"]', timeout=6000)
                assert (docs / "balicek" / "data" / "hluboko" / "x.md").exists()
            check("v0.3 Rozbalit do složky", t_extract)

            def t_compress():
                nav(docs)
                row(f"{docs}/poznamky.txt").click()
                row(f"{docs}/rozpocet.xlsx").click(modifiers=[CLICK_MOD])
                row(f"{docs}/rozpocet.xlsx").click(button="right")
                page.locator('#context-menu .menu-item[data-action="compress"]').click()
                wait_fn(page, f"document.querySelector('.rename-input') || [...document.querySelectorAll('.row')].some(r => r.dataset.path === {json.dumps(str(docs / 'Archive.zip'))})", timeout=6000)
                if page.locator(".rename-input").count():
                    page.keyboard.press("Enter")
                assert (docs / "Archive.zip").exists()
                import zipfile as zf
                assert sorted(zf.ZipFile(docs / "Archive.zip").namelist()) == ["poznamky.txt", "rozpocet.xlsx"]
            check("v0.3 Komprimovat do ZIP", t_compress)

            def t_undo():
                nav(docs)
                row(f"{docs}/readme.md").click()
                page.keyboard.press("F2")
                inp = page.locator(".rename-input"); inp.wait_for(timeout=3000)
                inp.fill("CTIMNE.md"); inp.press("Enter")
                page.wait_for_selector(f'.row[data-path="{docs}/CTIMNE.md"]', timeout=5000)
                focus_list(); page.keyboard.press("Control+z")
                page.wait_for_selector(f'.row[data-path="{docs}/readme.md"]', timeout=5000)
                assert (docs / "readme.md").exists() and not (docs / "CTIMNE.md").exists()
            check("v0.3 Zpět (Ctrl+Z) po přejmenování", t_undo)

            def t_quick_filter():
                nav(docs); focus_list()
                page.keyboard.press("Control+s")
                page.locator("#quick-filter").wait_for(state="visible", timeout=3000)
                page.keyboard.type("rozp")
                wait_fn(page, "document.querySelectorAll('.row').length === 1", timeout=3000)
                page.keyboard.press("Escape")
                wait_fn(page, "document.querySelectorAll('.row').length > 3", timeout=3000)
            check("v0.3 Rychlý filtr (Ctrl+S)", t_quick_filter)

            def t_branch():
                nav(docs / "Faktury"); focus_list()
                page.keyboard.press("Control+b")
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury/2026/faktura-2026-11.pdf"]', timeout=5000)
                page.keyboard.press("Control+b")
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury/2026/faktura-2026-11.pdf"]', state="detached", timeout=5000)
            check("v0.3 Plochý pohled (Ctrl+B)", t_branch)

            def t_multirename():
                nav(home / "Fotky")
                for i, n in enumerate(["IMG_0001.jpg", "IMG_0002.jpg", "IMG_0003.jpg"]):
                    row(f"{home}/Fotky/{n}").click(modifiers=[CLICK_MOD] if i else [])
                page.keyboard.press("Control+m")
                page.locator(':not(.closing) > .modal[data-modal="rename"]').wait_for(timeout=4000)
                page.fill("#mr-mask", "dovolena-[C]")
                page.fill("#mr-digits", "2")
                wait_fn(page, "[...document.querySelectorAll('.mr-new')].some(e => e.textContent.includes('dovolena-01.jpg'))", timeout=3000)
                page.screenshot(path=str(shots / "08-multirename.png"))
                page.click("#mr-apply")
                page.wait_for_selector(f'.row[data-path="{home}/Fotky/dovolena-03.jpg"]', timeout=6000)
                assert sorted(p.name for p in (home / "Fotky").iterdir()) == ["dovolena-01.jpg", "dovolena-02.jpg", "dovolena-03.jpg", "kopie-IMG_0001.jpg"]
            check("v0.3 Hromadné přejmenování (Ctrl+M)", t_multirename)

            def t_duplicates():
                nav(home / "Fotky")
                page.evaluate("StromTools.open('duplicates')")
                page.locator(".dup-group").first.wait_for(timeout=8000)
                paths = page.locator(".dup-row").evaluate_all("els => els.map(e => e.dataset.path)")
                assert any(p.endswith("kopie-IMG_0001.jpg") for p in paths), paths
                page.keyboard.press("Escape")
            check("v0.3 Hledání duplikátů", t_duplicates)

            def t_checksum():
                import hashlib
                nav(docs); row(f"{docs}/poznamky.txt").click()
                page.evaluate("StromTools.open('checksum')")
                page.locator(".ck-row .ck-hash").first.wait_for(timeout=5000)
                wait_fn(page, "/^[0-9a-f]{64}$/.test(document.querySelector('.ck-hash').textContent.trim())", timeout=5000)
                h = page.locator(".ck-hash").first.inner_text().strip()
                assert h == hashlib.sha256((docs / "poznamky.txt").read_bytes()).hexdigest(), h
                page.keyboard.press("Escape")
            check("v0.3 Kontrolní součet SHA-256", t_checksum)

            def t_dual_and_f5():
                nav(home / "Sync" / "A")
                cmd("cmd-dual")
                wait_fn(page, "window.strom.dual() === true", timeout=3000)
                assert page.locator(".pane").count() == 2
                page.evaluate(f"window.strom.navigate({json.dumps(str(home / 'Sync' / 'B'))}, {{pane: 1}})")
                page.wait_for_timeout(500)
                page.evaluate(f"window.strom.navigate({json.dumps(str(home / 'Sync' / 'A'))}, {{pane: 0}})")
                page.locator('.pane[data-pane="0"]').click(position={"x": 200, "y": 400})
                page.wait_for_timeout(300)
                assert page.evaluate("window.strom.otherPane()") == str(home / "Sync" / "B")
                page.locator(f'.row[data-path="{home}/Sync/A/only-left.txt"]').click()
                page.keyboard.press("F5")
                page.locator("#confirm").wait_for(state="visible", timeout=3000)
                page.click("#confirm-ok")
                page.wait_for_timeout(800)
                assert (home / "Sync" / "B" / "only-left.txt").exists()
                page.screenshot(path=str(shots / "09-dual.png"))
            check("v0.3 Dva panely + F5 kopírování do druhého panelu", t_dual_and_f5)

            def t_compare():
                page.evaluate("StromTools.open('compare')")
                page.locator(':not(.closing) > .modal[data-modal="compare"]').wait_for(timeout=4000)
                if page.locator("#cmp-run").is_visible():
                    page.click("#cmp-run")
                page.locator('.cmp-row[data-status="only-right"]').first.wait_for(timeout=6000)
                assert page.locator('.cmp-row[data-status="newer-left"]').count() == 1
                assert page.locator('.cmp-row[data-status="same"]').count() >= 1
                page.screenshot(path=str(shots / "10-compare.png"))
                page.keyboard.press("Escape")
                cmd("cmd-dual")
                wait_fn(page, "window.strom.dual() === false", timeout=3000)
            check("v0.3 Porovnání složek", t_compare)

            def t_action():
                nav(docs); row(f"{docs}/poznamky.txt").click()
                row(f"{docs}/poznamky.txt").click(button="right")
                page.locator('#context-menu .menu-item[data-action="actions"]').hover()
                page.locator('.menu-item[data-action-id]', has_text="Ahoj test").first.click(timeout=5000)
                wait_fn(page, "document.body.innerText.includes('zpracovano poznamky.txt')", timeout=8000)
                assert (docs / "poznamky.txt.hotovo").exists()
                page.screenshot(path=str(shots / "11-action.png"))
                page.keyboard.press("Escape")
            check("v0.3 Vlastní akce (skript) z kontextového menu", t_action)

            def t_palette():
                focus_list()
                page.keyboard.press("Control+Shift+p")
                page.locator("#palette-input").wait_for(timeout=3000)
                page.keyboard.type("hidden")
                page.locator(".palette-item").first.wait_for(timeout=3000)
                page.screenshot(path=str(shots / "12-palette.png"))
                before = page.locator(f'.row[data-path="{docs}/.skryty.txt"]').count()
                page.keyboard.press("Enter")
                page.wait_for_timeout(600)
                if page.locator(':not(.closing) > .modal[data-modal="palette"]').count():
                    page.keyboard.press("Escape")
                    raise AssertionError("palette stayed open after Enter (selected: %s)" % page.locator(".palette-item.active, .palette-item[aria-selected=true]").first.inner_text())
                after = page.locator(f'.row[data-path="{docs}/.skryty.txt"]').count()
                assert before != after, (before, after)
                if after: cmd("cmd-hidden")
            check("v0.3 Paleta příkazů (Ctrl+Shift+P)", t_palette)

            def t_remote_cli():
                n = len(page.evaluate("window.strom.tabs()"))
                cli = [a.binary] if a.binary else ["go", "run", "."]
                r = subprocess.run(cli + [str(home / "Music")], cwd=ROOT, env=env, timeout=60, capture_output=True, text=True)
                assert r.returncode == 0, r.stdout + r.stderr
                wait_fn(page, f"window.strom.tabs().length === {n + 1}", timeout=6000)
                assert page.evaluate("window.strom.current()") == str(home / "Music")
            check("v0.3 CLI `strom <cesta>` otevře záložku v běžícím okně", t_remote_cli)

            def t_live_refresh():
                nav(docs)
                (docs / "externi.txt").write_text("x")
                page.evaluate("window.strom.api('POST', '/api/mkdir', {path: %s, name: 'Zvenku'})" % json.dumps(str(docs)))
                page.wait_for_selector(f'.row[data-path="{docs}/Zvenku"]', timeout=5000)
            check("v0.3 Živé obnovení přes SSE", t_live_refresh)

            # ---------------- v0.4 ----------------
            def t_job_progress_cancel():
                page.evaluate("window.StromTools && StromTools.close && StromTools.close()")
                nav(home / "Downloads")
                jid = page.evaluate("window.strom.api('POST', '/api/jobs', {kind: 'copy', sources: [%s], dest: %s, conflict: 'ask'}).then(r => r.id)"
                                    % (json.dumps(str(home / "Velky" / "obraz-disku.bin")), json.dumps(str(home / "Downloads"))))
                page.evaluate("window.strom.api('POST', '/api/jobs/%s/pause', {})" % jid)
                job = page.locator(f'.job[data-id="{jid}"]')
                job.wait_for(timeout=5000)
                wait_fn(page, f"document.querySelector('.job[data-id=\"{jid}\"]').dataset.state === 'paused'", timeout=5000)
                page.screenshot(path=str(shots / "13-job.png"))
                job.locator(".job-cancel").click()
                wait_fn(page, f"(() => {{ const j = document.querySelector('.job[data-id=\"{jid}\"]'); return !j || j.dataset.state === 'cancelled'; }})()", timeout=8000)
                page.wait_for_timeout(500)
                assert not (home / "Downloads" / "obraz-disku.bin").exists(), "partial file left behind"
            check("v0.4 Úloha s průběhem: pauza a zrušení (bez zbytku)", t_job_progress_cancel)

            def t_conflict_dialog():
                nav(docs); row(f"{docs}/poznamky.txt").click()
                page.keyboard.press("Control+c")
                nav(home / "Konflikt"); focus_list()
                page.keyboard.press("Control+v")
                dlg = page.locator(':not(.closing) > .modal[data-modal="conflict"]')
                dlg.wait_for(timeout=6000)
                page.wait_for_timeout(350)
                page.screenshot(path=str(shots / "14-conflict.png"))
                page.click("#cf-replace")
                dlg.wait_for(state="detached", timeout=6000)
                page.wait_for_timeout(800)
                assert (home / "Konflikt" / "poznamky.txt").read_text() == (docs / "poznamky.txt").read_text()
                assert any("stara verze" in f.read_text(errors="ignore") for f in (base / "trash").rglob("*") if f.is_file()), "old version not in trash"
            check("v0.4 Dialog konfliktu: Nahradit (stará verze do koše)", t_conflict_dialog)

            def t_conflict_keepboth():
                nav(docs); row(f"{docs}/poznamky.txt").click()
                page.keyboard.press("Control+c")
                nav(home / "Konflikt"); focus_list()
                page.keyboard.press("Control+v")
                page.locator(':not(.closing) > .modal[data-modal="conflict"]').wait_for(timeout=6000)
                page.click("#cf-keepboth")
                page.wait_for_selector(f'.row[data-path="{home}/Konflikt/poznamky 2.txt"]', timeout=6000)
            check("v0.4 Dialog konfliktu: Ponechat obě", t_conflict_keepboth)

            def t_icons_view():
                try:
                    _icons_view()
                finally:
                    page.keyboard.press("Escape")
                    page.evaluate("window.strom.view('details')")

            def _icons_view():
                nav(home / "Pictures")
                page.evaluate("window.strom.view('icons')")
                tile = page.locator(f'.tile[data-path="{home}/Pictures/gradient.png"]')
                tile.wait_for(timeout=5000)
                wait_fn(page, f"(() => {{ const i = document.querySelector('.tile[data-path=\"{home}/Pictures/gradient.png\"] img'); return i && i.complete && i.naturalWidth > 0; }})()", timeout=8000)
                nav(docs)
                page.locator(".tile").first.wait_for(timeout=5000)
                page.screenshot(path=str(shots / "15-icons.png"))
                page.evaluate("window.strom.view('details')")
                page.wait_for_selector(f'.row[data-path="{docs}/report.pdf"]', timeout=5000)
            check("v0.4 Zobrazení ikon s náhledy obrázků", t_icons_view)

            def t_settings():
                focus_list()
                page.keyboard.press("Control+,")
                page.locator(':not(.closing) > .modal[data-modal="settings"]').wait_for(timeout=4000)
                assert page.locator(".set-tab[data-pane]").count() >= 4
                page.locator('.set-tab[data-pane]').first.click()
                el = page.locator("#set-confirm-trash")
                before = el.is_checked()
                el.click()
                wait_fn(page, "window.strom.settings().confirmTrash === %s" % ("false" if before else "true"), timeout=3000)
                page.screenshot(path=str(shots / "16-settings.png"))
                stored = json.dumps(page.evaluate("window.strom.api('GET', '/api/settings')"))
                assert '"confirmTrash": %s' % ("false" if before else "true") in stored, stored
                el.click()
                wait_fn(page, "window.strom.settings().confirmTrash === %s" % ("true" if before else "false"), timeout=3000)
                assert page.locator("#set-theme").count() == 0, "theme override must not exist (HIG: follow system)"
                page.keyboard.press("Escape")
            check("v0.4 Settings (⌘,) per HIG: panes, apply immediately, persisted", t_settings)

            def t_help():
                focus_list()
                page.keyboard.press("F1")
                page.locator(':not(.closing) > .modal[data-modal="help"]').wait_for(timeout=4000)
                n = page.locator(".help-row").count()
                page.fill("#help-input", "rename")
                page.wait_for_timeout(200)
                m = page.locator(".help-row:visible").count()
                assert n >= 20 and 0 < m < n, (n, m)
                page.keyboard.press("Escape")
            check("v0.4 Nápověda klávesových zkratek (F1)", t_help)

            def t_quicklook():
                nav(docs); row(f"{docs}/report.pdf").click()
                with page.expect_response(lambda r: "/api/quicklook" in r.url, timeout=4000) as resp:
                    page.keyboard.press("Control+y")
                assert resp.value.status == 200
            check("v0.4 Quick Look (Ctrl+Y)", t_quicklook)

            # ---------------- v0.4 security (§12.2) ----------------
            def t_quarantine():
                z = docs / "balicek.zip"
                darwin = sys.platform == "darwin"
                q = "com.apple.quarantine" if darwin else "user.com.apple.quarantine"
                def setx(path, val):
                    if darwin: subprocess.run(["xattr", "-w", q, val.decode(), str(path)], check=True)
                    else: os.setxattr(path, q, val)
                def getx(path):
                    if darwin:
                        r = subprocess.run(["xattr", "-p", q, str(path)], capture_output=True)
                        return r.stdout.strip() if r.returncode == 0 else b""
                    return os.getxattr(path, q)
                try:
                    setx(z, b"0083;5991b778;Safari;")
                except (OSError, subprocess.CalledProcessError) as e:
                    print("        (xattrs unsupported here, skipping)", e); return
                out = home / "Q"; out.mkdir(exist_ok=True)
                page.evaluate("window.strom.api('POST', '/api/extract', {archive: %s, dest: %s, mode: 'folder'})" % (json.dumps(str(z)), json.dumps(str(out))))
                page.wait_for_timeout(500)
                f = next(out.rglob("navod.txt"))
                assert getx(f).startswith(b"0083"), "quarantine not propagated to extracted file"
                assert getx(f.parent).startswith(b"0083"), "quarantine not propagated to extracted folder"
            check("v0.4 Security: quarantine propagated on extract", t_quarantine)

            def t_action_blocked():
                acts = base / "config" / "actions"
                bad = acts / "unsafe.sh"
                bad.write_text("#!/bin/sh\n# strom-name: Unsafe test\n# strom-applies: any\necho hi\n")
                os.chmod(bad, 0o777)
                res = page.evaluate("window.strom.api('GET', '/api/actions')")
                a = [x for x in res["actions"] if x["name"] == "Unsafe test"]
                assert a and a[0].get("blocked"), a
                code = page.evaluate("window.strom.api('POST', '/api/actions/run', {id: %s, paths: [], cwd: %s}).then(() => 200, e => e.status)" % (json.dumps(a[0]["id"]), json.dumps(str(docs))))
                assert code == 403, code
                bad.unlink()
                page.wait_for_timeout(200)
                for i, m in enumerate(list(console_errors)):
                    if "403" in m:
                        console_errors.remove(m); break  # expected from this check
            check("v0.4 Security: world-writable action script is blocked", t_action_blocked)

            def t_headers():
                h = page.evaluate("fetch('/').then(r => ({xfo: r.headers.get('x-frame-options'), csp: r.headers.get('content-security-policy')}))")
                assert h["xfo"] == "DENY" and "frame-ancestors 'none'" in (h["csp"] or ""), h
            check("v0.4 Security: anti-framing headers", t_headers)

            # ---------------- v0.5 native bridge (simulated WKWebView message handler) ----------------
            def t_native_bridge():
                nctx = browser.new_context(viewport={"width": 1280, "height": 780}, bypass_csp=True)
                nctx.add_init_script("window.__msgs = []; window.webkit = {messageHandlers: {strom: {postMessage: (m) => window.__msgs.push(m)}}};")
                npg = nctx.new_page()
                npg.on("pageerror", lambda e: console_errors.append("native: " + str(e)))
                npg.goto(url)
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'ready')", timeout=8000)
                assert npg.evaluate("document.documentElement.classList.contains('native-shell')")
                npg.wait_for_selector(".row", timeout=8000)
                assert npg.evaluate("stromNative.run('view-icons')") == "ok"
                wait_fn(npg, "window.strom.view() === 'icons'", timeout=3000)
                assert npg.evaluate("stromNative.run('view-details')") == "ok"
                assert npg.evaluate("stromNative.run('go-documents')") == "ok"
                wait_fn(npg, f"window.strom.current() === {json.dumps(str(docs))}", timeout=4000)
                npg.click("#search-input")
                assert npg.evaluate("stromNative.run('copy')") == "native", "edit commands in text fields must go to AppKit"
                npg.locator("#file-list").click(position={"x": 300, "y": 600})
                assert npg.evaluate("stromNative.run('copy')") in ("ok", "disabled")
                assert npg.evaluate("stromNative.run('no-such-command')") == "unknown"
                assert "new-tab" in npg.evaluate("stromNative.enabled()")
                while npg.evaluate("window.strom.tabs().length") > 1:
                    npg.evaluate("window.strom.closeTab()")
                npg.keyboard.press("Meta+w")
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'close-window')", timeout=3000)
                n = npg.evaluate("window.strom.tabs().length")
                assert npg.evaluate("stromNative.run('open-path', %s)" % json.dumps(str(home / "Music"))) == "ok"
                wait_fn(npg, f"window.strom.tabs().length === {n + 1}", timeout=4000)
                nctx.close()
            check("v0.5 Native menu bridge (native.js)", t_native_bridge)

            def t_native_bridge_v08():
                # §17.1 page queries, §17.2 Quick Look bridge, §17.4 open-workspace validation
                nctx = browser.new_context(viewport={"width": 1280, "height": 780}, bypass_csp=True)
                nctx.add_init_script("window.__msgs = []; window.webkit = {messageHandlers: {strom: {postMessage: (m) => window.__msgs.push(m)}}};")
                npg = nctx.new_page()
                npg.on("pageerror", lambda e: console_errors.append("native v0.8: " + str(e)))
                npg.goto(url)
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'ready')", timeout=8000)
                npg.evaluate("window.strom.navigate(%s)" % json.dumps(str(docs)))
                wait_fn(npg, f"window.strom.current() === {json.dumps(str(docs))}", timeout=4000)
                assert json.loads(npg.evaluate("stromNative.query('current')"))["path"] == str(docs)
                assert "error" in json.loads(npg.evaluate("stromNative.query('bogus')"))
                pdf_path = str(docs / "report.pdf")
                npg.evaluate("window.strom.select([%s])" % json.dumps(pdf_path))
                wait_fn(npg, "window.strom.selection().length === 1", timeout=3000)
                assert json.loads(npg.evaluate("stromNative.query('selection')"))["paths"] == [pdf_path]
                npg.evaluate("window.__msgs = []; window.strom.quicklook()")
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'quicklook')", timeout=3000)
                m = npg.evaluate("window.__msgs.find(m => m.cmd === 'quicklook')")
                assert m["paths"] == [pdf_path] and m["index"] == 0 and not m.get("refresh"), m
                assert npg.evaluate("stromNative.quicklook(['relative', '/a.zip!/x'], 0)") is False
                order = npg.evaluate("window.strom.entries().map(e => e.path)")
                nxt = order[order.index(pdf_path) + 1] if order.index(pdf_path) + 1 < len(order) else pdf_path
                npg.evaluate("window.__msgs = []")
                assert npg.evaluate("stromNative.qlMove(1)") is True
                wait_fn(npg, f"window.strom.selection().length === 1 && window.strom.selection()[0].path === {json.dumps(nxt)}", timeout=3000)
                m = npg.evaluate("window.__msgs.find(m => m.cmd === 'quicklook')")
                assert m and m["paths"] == [nxt] and m["refresh"] is True, m
                assert npg.evaluate("stromNative.run('open-workspace', '')") == "unknown"
                assert npg.evaluate("stromNative.run('open-workspace', 'a\\u0001b')") == "unknown"
                assert npg.evaluate("stromNative.run('open-workspace', 'x'.repeat(81))") == "unknown"
                assert npg.evaluate("stromNative.run('open-workspace', 'No Such Workspace')") == "ok"
                nctx.close()
            check("v0.8 Native bridge: query, Quick Look, qlMove, open-workspace", t_native_bridge_v08)

            def t_browser_no_native():
                assert page.evaluate("typeof window.stromNative") == "undefined"
                assert not page.evaluate("document.documentElement.classList.contains('native-shell')")
            check("v0.5 Browser mode unaffected by native bridge", t_browser_no_native)

            # ---------------- v0.6 ----------------
            def t_live_refresh_external():
                nav(docs / "Projekty")
                wait_fn(page, "true")
                page.wait_for_timeout(600)          # page posts /api/watch after navigation
                (docs / "Projekty" / "zvenku-vytvoreno.txt").write_text("external")
                page.wait_for_selector(f'.row[data-path="{docs}/Projekty/zvenku-vytvoreno.txt"]', timeout=6000)
                (docs / "Projekty" / "zvenku-vytvoreno.txt").unlink()
                page.wait_for_selector(f'.row[data-path="{docs}/Projekty/zvenku-vytvoreno.txt"]', state="detached", timeout=6000)
            check("v0.6 Live refresh after an external change", t_live_refresh_external)

            def t_watch_api():
                r = page.evaluate("window.strom.api('POST', '/api/watch', {id: 'smoke', dirs: [%s]})" % json.dumps(str(docs)))
                assert r.get("ok") and r.get("watching", 0) >= 1, r
            check("v0.6 /api/watch", t_watch_api)

            def t_search_engine_fallback():
                r = page.evaluate("window.strom.api('GET', '/api/search?path=' + encodeURIComponent(%s) + '&q=faktura')" % json.dumps(str(docs)))
                assert r.get("engine") == "walk" and len(r["entries"]) >= 2, r
                code = page.evaluate("window.strom.api('GET', '/api/search?path=' + encodeURIComponent(%s) + '&q=ahoj&content=1').then(() => 200, e => e.status)" % json.dumps(str(docs)))
                assert code == 501, code
                for i, m in enumerate(list(console_errors)):
                    if "501" in m:
                        console_errors.remove(m)
            check("v0.6 Search: walk fallback without Spotlight, content search needs Spotlight", t_search_engine_fallback)

            def t_search_scope_ui():
                assert page.locator("#search-scope").count() == 1
                assert page.locator('.scope-opt[data-scope="contents"]').count() == 1
            check("v0.6 Search scope toggle (Names / Contents)", t_search_scope_ui)

            def t_connect_validation():
                bad = page.evaluate("window.strom.api('POST', '/api/connect', {url: 'javascript:alert(1)'}).then(() => 200, e => e.status)")
                assert bad == 400, bad
                ok = page.evaluate("window.strom.api('POST', '/api/connect', {url: 'smb://nas.local/share'})")
                assert ok.get("ok"), ok
                for i, m in enumerate(list(console_errors)):
                    if "400" in m:
                        console_errors.remove(m)
            check("v0.6 Connect to Server: URL validation", t_connect_validation)


            # ---------------- v0.7 ----------------
            inbox = home / "Inbox"

            def t_rules_ui():
                import datetime
                page.evaluate("StromTools.open('rules')")
                page.locator(':not(.closing) > .modal[data-modal="rules"]').wait_for(timeout=4000)
                page.select_option("#rule-template", "blank")
                page.locator("#rule-name").wait_for(timeout=3000)
                page.fill("#rule-name", "Faktury smoke")
                page.fill("#rule-folder", str(inbox))
                page.locator(".rule-cond .rule-cond-field").first.select_option("ext")
                page.locator(".rule-cond .rule-cond-op").first.select_option("is")
                page.locator(".rule-cond .rule-cond-value").first.fill("pdf")
                page.locator(".rule-act .rule-act-to").first.fill(str(home / "Sorted" / "{YYYY}"))
                page.click("#rule-test")
                page.locator(".rule-preview-row").first.wait_for(timeout=5000)
                assert page.locator(".rule-preview-row").count() == 1
                assert (inbox / "faktura-1.pdf").exists()        # dry run changed nothing
                page.screenshot(path=str(shots / "13-rules.png"))
                page.click("#rule-save")
                page.locator('.rule-row[data-id]:not([data-id=""])').first.wait_for(timeout=4000)
                saved = page.evaluate("window.strom.api('GET', '/api/rules')")["rules"]
                assert len(saved) == 1 and saved[0]["name"] == "Faktury smoke" and not saved[0]["enabled"], saved
                page.click("#rule-run")
                page.locator("#confirm").wait_for(state="visible", timeout=3000)
                page.click("#confirm-ok")
                year = str(datetime.date.today().year)
                dest = home / "Sorted" / year / "faktura-1.pdf"
                for _ in range(50):
                    if dest.exists():
                        break
                    time.sleep(0.1)
                assert dest.exists() and not (inbox / "faktura-1.pdf").exists()
                page.click("#rules-tab-log")
                page.locator(".rule-log-row").first.wait_for(timeout=4000)
                page.keyboard.press("Escape")
            check("v0.7 Folder rules: editor, test, save, run now, log", t_rules_ui)

            def t_rules_toggle_validation():
                page.evaluate("StromTools.open('rules')")
                page.locator('.rule-row .rule-toggle').first.wait_for(timeout=4000)
                page.locator('.rule-row .rule-toggle').first.check()
                wait_fn(page, "true")
                for _ in range(30):
                    r = page.evaluate("window.strom.api('GET', '/api/rules')")["rules"]
                    if r and r[0]["enabled"]:
                        break
                    page.wait_for_timeout(100)
                assert r[0]["enabled"] and r[0].get("enabledAt"), r
                code = page.evaluate("window.strom.api('POST', '/api/rules', {rules: [{name: 'x', enabled: true, folder: '/', conditions: [{field: 'name', op: 'is', value: 'a'}], actions: [{type: 'trash'}]}]}).then(() => 200, e => e.status)")
                assert code == 400, code
                for m in list(console_errors):
                    if "400" in m:
                        console_errors.remove(m)
                # disable again so the rule doesn't act during the rest of the run
                page.locator('.rule-row .rule-toggle').first.uncheck()
                page.wait_for_timeout(400)
                page.keyboard.press("Escape")
            check("v0.7 Folder rules: enable toggle + server validation", t_rules_toggle_validation)

            def t_rename_mask_api():
                paths = [str(inbox / "a.txt"), str(inbox / "b.txt")]
                pv = page.evaluate("window.strom.api('POST', '/api/rename/mask', %s)" % json.dumps({"paths": paths, "mask": "doc-[C]", "digits": 2}))
                assert [i["newName"] for i in pv["items"]] == ["doc-01.txt", "doc-02.txt"] and pv["changed"] == 2, pv
                assert (inbox / "a.txt").exists()
                ap = page.evaluate("window.strom.api('POST', '/api/rename/mask', %s)" % json.dumps({"paths": paths, "mask": "doc-[C]", "digits": 2, "apply": True}))
                assert (inbox / "doc-01.txt").exists() and (inbox / "doc-02.txt").exists() and not (inbox / "a.txt").exists(), ap
            check("v0.7 /api/rename/mask preview + apply", t_rename_mask_api)

            def t_action_select():
                nav(inbox)
                row(f"{inbox}/readme.md").click()
                page.evaluate("StromTools.runAction('script:vyber.sh')")
                wait_fn(page, "window.strom.selection && window.strom.selection().some(e => (e.path || e).endsWith('readme-kopie.md'))", timeout=8000)
                assert (inbox / "readme-kopie.md").exists()
                if page.locator(':not(.closing) > .modal[data-modal="actions"]').count():
                    page.keyboard.press("Escape")
            check("v0.7 Action output selects the produced file", t_action_select)

            def t_action_keys_listed():
                page.evaluate("StromTools.open('actions')")
                page.locator(".act-item").first.wait_for(timeout=4000)
                keys = page.locator("kbd.act-key").all_inner_texts()
                assert keys and keys[0].endswith("1"), keys
                page.keyboard.press("Escape")
            check("v0.7 Action keys ⌃⌥1–9 shown in Actions", t_action_keys_listed)

            def t_native_v07():
                nctx = browser.new_context(viewport={"width": 1280, "height": 780}, bypass_csp=True)
                nctx.add_init_script("window.__msgs = []; window.webkit = {messageHandlers: {strom: {postMessage: (m) => window.__msgs.push(m)}}};")
                npg = nctx.new_page()
                npg.on("pageerror", lambda e: console_errors.append("native: " + str(e)))
                npg.goto(url)
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'ready')", timeout=8000)
                # page pushes the Dock items and the global shortcut setting to the app
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'dock-items' && Array.isArray(m.recent))", timeout=5000)
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'hotkey' && m.value === 'off')", timeout=5000)
                # strom://search → new tab with search results
                n = npg.evaluate("window.strom.tabs().length")
                arg = json.dumps({"path": str(docs), "q": "faktura", "contents": False})
                assert npg.evaluate("stromNative.run('search-in', %s)" % json.dumps(arg)) == "ok"
                wait_fn(npg, f"window.strom.tabs().length === {n + 1}", timeout=4000)
                wait_fn(npg, "document.querySelectorAll('.row').length >= 2 && document.getElementById('search-input').value === 'faktura'", timeout=6000)
                # strom://reveal → parent folder in a new tab with the item selected
                target = str(inbox / "poznamka.txt")
                assert npg.evaluate("stromNative.run('reveal-path', %s)" % json.dumps(target)) == "ok"
                wait_fn(npg, "window.strom.selection().some(e => e.path === %s)" % json.dumps(target), timeout=6000)
                assert npg.evaluate("stromNative.run('search-in', 'not json')") == "unknown"
                # the global shortcut setting reaches the app when changed
                npg.evaluate("window.strom.setSettings({globalHotkey: 'ctrl-opt-cmd-s'})")
                wait_fn(npg, "window.__msgs.some(m => m.cmd === 'hotkey' && m.value === 'ctrl-opt-cmd-s')", timeout=5000)
                npg.evaluate("window.strom.setSettings({globalHotkey: 'off'})")
                npg.wait_for_timeout(300)
                nctx.close()
            check("v0.7 Native bridge: strom:// search/reveal, Dock items, global shortcut", t_native_v07)

            def t_rules_in_palette():
                assert any(c.get("id") == "tool-rules" for c in page.evaluate("window.strom.commands()"))
            check("v0.7 Folder rules in the command list", t_rules_in_palette)

            # ---------------- v0.8 (§17.10) ----------------
            import datetime

            def close_extra_tabs():
                page.evaluate("(() => { while (window.strom.tabs().length > 1) window.strom.closeTab(); })()")
                page.wait_for_timeout(150)

            def t_a11y_main():
                nav(docs); focus_list()
                issues = page.evaluate(A11Y_AUDIT)
                assert not issues, issues[:5]
                assert page.evaluate("document.querySelectorAll('#nav .tree-node[aria-level]').length") > 3
                assert page.evaluate("document.querySelectorAll('.row[aria-selected]').length") == page.locator(".row").count()
            check("v0.8 Accessibility audit: main window", t_a11y_main)

            def t_a11y_dialogs():
                bad = {}
                for name in ["help", "settings", "rules", "actions", "palette", "connect", "rename", "history", "workspace", "smart", "about"]:
                    nav(docs); focus_list()
                    page.evaluate("StromTools.open(%s)" % json.dumps(name))
                    page.locator(f':not(.closing) > .modal[data-modal="{name}"]').wait_for(timeout=4000)
                    page.wait_for_timeout(250)
                    issues = page.evaluate(A11Y_AUDIT)
                    if issues:
                        bad[name] = issues[:3]
                    page.keyboard.press("Escape")
                    wait_fn(page, "!StromTools.isOpen()", timeout=2000)
                    f = page.evaluate("document.activeElement ? (document.activeElement.id || document.activeElement.className) : ''")
                    if f != "file-list":
                        bad[name + " (focus after close)"] = f
                assert not bad, bad
            check("v0.8 Accessibility audit: dialogs (role, title, focus in and back)", t_a11y_dialogs)

            def t_a11y_keyboard():
                nav(docs / "Faktury")
                wait_fn(page, "document.getElementById('sr-live').textContent.startsWith('Faktury, ')", timeout=3000)
                focus_list()
                if page.locator("#preview").is_visible():   # list → preview → address bar → sidebar → list
                    page.keyboard.press("F6")
                    wait_fn(page, "document.activeElement && document.activeElement.id === 'preview'", timeout=2000)
                page.keyboard.press("F6")
                try:
                    wait_fn(page, "document.activeElement && document.activeElement.id === 'address-input'", timeout=2000)
                except TimeoutError:
                    raise AssertionError("F6 from the list focused " + page.evaluate("(() => { const a = document.activeElement; return a ? a.tagName + '#' + a.id + '.' + a.className : 'none'; })()") + ", dual=" + str(page.evaluate("window.strom.dual()")))
                page.keyboard.press("F6")
                wait_fn(page, "document.activeElement && document.activeElement.id === 'nav'", timeout=2000)
                assert page.evaluate("!!document.querySelector('#nav').getAttribute('aria-activedescendant')")
                page.keyboard.press("F6")
                wait_fn(page, "document.activeElement && document.activeElement.id === 'file-list'", timeout=2000)
                page.keyboard.press("Shift+F6")
                wait_fn(page, "document.activeElement && document.activeElement.id === 'nav'", timeout=2000)
                focus_list()
            check("v0.8 Keyboard: F6 cycles areas, folder changes announced", t_a11y_keyboard)

            def t_undo_history():
                hist = home / "Historie"
                nav(hist)
                for i, n in enumerate(["h1.txt", "h2.txt", "h3.txt"]):
                    page.evaluate("window.strom.api('POST', '/api/rename', %s)" % json.dumps({"path": str(hist / n), "newName": f"x{i + 1}.txt"}))
                focus_list()
                page.keyboard.press("Control+Alt+z")
                page.locator(':not(.closing) > .modal[data-modal="history"]').wait_for(timeout=4000)
                wait_fn(page, "document.querySelectorAll('.history-row').length >= 3 && document.querySelector('.history-row .history-label').textContent.includes('h3.txt')", timeout=4000)
                labels = page.locator(".history-row .history-label").all_inner_texts()
                assert "h2.txt" in labels[1] and "h1.txt" in labels[2], labels[:3]
                page.locator(".history-row").nth(1).click()
                assert page.locator(".history-row.will-undo").count() == 2
                assert "2" in page.locator("#history-undo").inner_text()
                page.screenshot(path=str(shots / "17-history.png"))
                page.click("#history-undo")
                page.locator("#confirm").wait_for(state="visible", timeout=3000)
                page.click("#confirm-ok")
                for _ in range(60):
                    if (hist / "h2.txt").exists() and (hist / "h3.txt").exists():
                        break
                    time.sleep(0.1)
                assert sorted(p.name for p in hist.iterdir()) == ["h2.txt", "h3.txt", "x1.txt"], sorted(p.name for p in hist.iterdir())
                top = page.evaluate("window.strom.api('GET', '/api/undo')")["items"][0]
                assert "h1.txt" in top["label"] and top.get("source") == "user", top
                page.keyboard.press("Escape")
            check("v0.8 Undo History: undo the newest steps up to a chosen one", t_undo_history)

            def t_workspaces():
                close_extra_tabs()
                nav(docs)
                page.evaluate("window.strom.newTab(%s)" % json.dumps(str(home / "Music")))
                wait_fn(page, "window.strom.tabs().length === 2 && window.strom.current() === %s" % json.dumps(str(home / "Music")), timeout=4000)
                focus_list()
                page.keyboard.press("Control+Alt+s")
                page.locator(':not(.closing) > .modal[data-modal="workspace"]').wait_for(timeout=4000)
                page.fill("#ws-name", "Smoke workspace")
                page.wait_for_timeout(250)
                page.screenshot(path=str(shots / "18-workspace.png"))
                page.click("#ws-save")
                item = page.locator(".ws-item", has_text="Smoke workspace")
                item.wait_for(timeout=4000)
                ws = [w for w in page.evaluate("window.strom.api('GET', '/api/workspaces')")["workspaces"] if w["name"] == "Smoke workspace"]
                assert ws and [t["path"] for t in ws[0]["panes"][0]["tabs"]] == [str(docs), str(home / "Music")] and ws[0]["panes"][0]["active"] == 1, ws
                close_extra_tabs()
                nav(home / "Downloads")
                item.click()
                wait_fn(page, "JSON.stringify(window.strom.tabs()) === %s" % json.dumps(json.dumps([str(docs), str(home / "Music")], separators=(",", ":"))), timeout=5000)
                wait_fn(page, "window.strom.current() === %s" % json.dumps(str(home / "Music")), timeout=4000)
                item.click(button="right")
                page.locator('#context-menu .menu-item[data-action="ws-add"]').click()
                wait_fn(page, "window.strom.tabs().length === 4", timeout=5000)
                close_extra_tabs()
                nav(docs)
            check("v0.8 Workspaces: save tabs, open (replace), open in addition", t_workspaces)

            def t_smart_folder():
                nav(docs)
                page.fill("#search-input", "faktura")
                page.locator("#search-save").wait_for(timeout=6000)
                page.click("#search-save")
                page.locator(':not(.closing) > .modal[data-modal="smart"]').wait_for(timeout=4000)
                assert page.input_value("#smart-query") == "faktura"
                page.fill("#smart-name", "Faktury smart")
                page.locator('.smart-kind[data-kind="pdf"]').click()
                page.wait_for_timeout(250)
                page.screenshot(path=str(shots / "19-smart.png"))
                page.click("#smart-save")
                page.locator(".smart-item", has_text="Faktury smart").wait_for(timeout=4000)
                # the live search results also hold this row: wait for the saved Smart Folder's own view
                wait_fn(page, "document.querySelector('#breadcrumb').innerText.includes('Faktury smart') && document.querySelectorAll('#file-list .row').length === 2", timeout=6000)
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury/2026/faktura-2026-11.pdf"]', timeout=6000)
                paths = page.locator("#file-list .row").evaluate_all("els => els.map(e => e.dataset.path)")
                assert len(paths) == 2 and all(p.endswith(".pdf") for p in paths), paths
                sf = [x for x in page.evaluate("window.strom.api('GET', '/api/smart')")["smart"] if x["name"] == "Faktury smart"]
                assert sf and sf[0]["kinds"] == ["pdf"] and sf[0]["query"] == "faktura", sf
                r = page.evaluate("window.strom.api('GET', '/api/smart/run?id=' + encodeURIComponent(%s))" % json.dumps(sf[0]["id"]))
                assert len(r["entries"]) == 2 and r["engine"] in ("walk", "spotlight"), r
                nav(home / "Music")
                page.locator(".smart-item", has_text="Faktury smart").click()
                page.wait_for_selector(f'.row[data-path="{docs}/Faktury/faktura-001.pdf"]', timeout=6000)
                assert "Faktury smart" in page.locator("#breadcrumb").inner_text()
                nav(docs)
            check("v0.8 Smart Folders: save a search, show results, reopen from the sidebar", t_smart_folder)

            def t_sync_mirror():
                L = home / "Zrcadlo" / "L"; R = home / "Zrcadlo" / "R"
                page.evaluate("StromTools.open('compare', {left: %s, right: %s})" % (json.dumps(str(L)), json.dumps(str(R))))
                page.locator(':not(.closing) > .modal[data-modal="compare"]').wait_for(timeout=4000)
                page.locator(".cmp-row").first.wait_for(timeout=6000)
                page.click("#cmp-sync")
                page.select_option("#sync-mode", "mirror")
                if not page.is_checked("#sync-delete"):
                    page.check("#sync-delete")
                wait_fn(page, "!!document.querySelector('.sync-row[data-op=\"delete-right\"]')", timeout=6000)
                ops = dict(page.locator(".sync-row").evaluate_all("els => els.map(e => [e.dataset.rel, e.dataset.op])"))
                assert ops == {"novy.txt": "copy-right", "navic.txt": "delete-right"}, ops
                page.wait_for_timeout(200)
                page.screenshot(path=str(shots / "20-sync.png"))
                page.click("#sync-run")
                page.locator("#confirm").wait_for(state="visible", timeout=3000)
                page.click("#confirm-ok")
                for _ in range(60):
                    if (R / "novy.txt").exists() and not (R / "navic.txt").exists():
                        break
                    time.sleep(0.1)
                assert (R / "novy.txt").read_text() == "new on the left" and not (R / "navic.txt").exists()
                assert any(f.is_file() and "only on the right" in f.read_text(errors="ignore") for f in (base / "trash").rglob("*")), "deleted item not in the trash"
                wait_fn(page, "document.querySelector('.sync-pane .tl-empty') && document.querySelector('.sync-pane .tl-empty').textContent.includes('already in sync')", timeout=6000)
                page.keyboard.press("Escape")
            check("v0.8 Folder sync: mirror plan with deletion, run, deleted item in Trash", t_sync_mirror)

            def t_usage_map():
                mapa = home / "Mapa"
                nav(mapa)
                page.evaluate("window.strom.commands().find(c => c.id === 'tool-usage').run()")
                page.locator(':not(.closing) > .modal[data-modal="usage"]').wait_for(timeout=4000)
                cell = page.locator(f'.usage-cell[data-path="{mapa}/Velke"]')
                cell.wait_for(timeout=10000)
                rows = page.locator(".usage-row").evaluate_all("els => els.map(e => e.dataset.path)")
                assert rows[:2] == [str(mapa / "Velke"), str(mapa / "smazat.bin")], rows
                page.wait_for_timeout(200)
                page.screenshot(path=str(shots / "21-usage.png"))
                cell.click(position={"x": 6, "y": 6})
                wait_fn(page, "document.querySelector('#usage-crumbs .usage-crumb.current').textContent === 'Velke'", timeout=5000)
                assert page.locator(f'.usage-row[data-path="{mapa}/Velke/data.bin"]').count() == 1
                page.locator(".usage-list").focus()
                page.keyboard.press("Backspace")
                wait_fn(page, "document.querySelector('#usage-crumbs .usage-crumb.current').textContent === '~/Mapa'", timeout=3000)
                page.locator(f'.usage-row[data-path="{mapa}/smazat.bin"]').click()
                page.click("#usage-trash")
                page.locator("#confirm").wait_for(state="visible", timeout=3000)
                page.click("#confirm-ok")
                wait_fn(page, "!document.querySelector('.usage-row[data-path=%s]') && !!document.querySelector('.usage-row')" % json.dumps(str(mapa / "smazat.bin")), timeout=8000)
                assert not (mapa / "smazat.bin").exists()
                page.keyboard.press("Escape")
            check("v0.8 Disk usage map: treemap, zoom in/out, move to Trash", t_usage_map)

            def t_rule_taken():
                obr = home / "Obrazky"
                page.evaluate("StromTools.open('rules')")
                page.locator(':not(.closing) > .modal[data-modal="rules"]').wait_for(timeout=4000)
                page.select_option("#rule-template", "photos")
                page.locator("#rule-name").wait_for(timeout=3000)
                page.fill("#rule-folder", str(obr))
                page.locator(".rule-cond .rule-cond-field").first.select_option("taken")
                page.locator(".rule-cond .rule-cond-op").first.select_option("lt")
                page.locator(".rule-cond .rule-cond-value").first.fill("2030-01-01")
                page.locator(".rule-act .rule-act-to").first.fill(str(home / "Serazeno" / "{TY}" / "{TY}-{TM}"))
                page.click("#rule-test")
                page.locator(".rule-preview-row").first.wait_for(timeout=5000)
                names = page.locator(".rule-preview-name").all_inner_texts()
                steps = page.locator(".rule-preview-steps").first.inner_text()
                assert names == ["fotka.jpg"] and "Serazeno/2024/2024-05" in steps, (names, steps)
                assert (obr / "fotka.jpg").exists()
                page.keyboard.press("Escape")
            check("v0.8 Folder rule with “date taken” condition and {TY}-{TM} target (test run)", t_rule_taken)

            def t_meta_rename():
                obr = home / "Obrazky"
                nav(obr)
                row(f"{obr}/zapad.png").click()
                page.keyboard.press("Control+m")
                page.locator(':not(.closing) > .modal[data-modal="rename"]').wait_for(timeout=4000)
                page.fill("#mr-mask", "foto-[W]x[H]-[T]")
                want = "foto-64x48-%s.png" % datetime.datetime.fromtimestamp(1751371200).strftime("%Y-%m-%d")
                wait_fn(page, "[...document.querySelectorAll('.mr-new')].some(e => e.textContent === %s)" % json.dumps(want), timeout=6000)
                page.click("#mr-apply")
                page.wait_for_selector(f'.row[data-path="{obr}/{want}"]', timeout=6000)
                m = page.evaluate("window.strom.api('POST', '/api/meta', {paths: [%s]})" % json.dumps(str(obr / want)))["items"][0]
                assert m.get("width") == 64 and m.get("height") == 48, m
            check("v0.8 Multi-Rename metadata tokens [W]x[H] and [T]", t_meta_rename)

            def t_v08_commands():
                ids = {c.get("id") for c in page.evaluate("window.strom.commands()")}
                need = {"undo-history", "workspace-save", "tool-smart", "tool-sync", "tool-usage", "open-workspace"}
                assert need <= ids, need - ids
                assert any(i and i.startswith("workspace-open:") for i in ids) and any(i and i.startswith("smart-open:") for i in ids)
            check("v0.8 New features have command ids (native menus, palette)", t_v08_commands)

            # ---------------- v1.0 Strom Mind (§19.12) ----------------
            desk = home / "Desktop"
            examplecorp = mindfx["examplecorp"]
            dl_invoice = mindfx["download"]
            mind_ok = page.evaluate("window.strom.api('GET', '/api/mind/status').then(() => true, () => false)")

            def mind_status():
                return page.evaluate("window.strom.api('GET', '/api/mind/status')")

            def wait_indexed(timeout=30):
                end = time.time() + timeout
                st = {}
                while time.time() < end:
                    st = mind_status()
                    q = st.get("queue") or {}
                    if st.get("files", 0) >= 10 and not st.get("scanning") and q.get("new", 1) == 0 and q.get("backlog", 1) == 0:
                        return st
                    time.sleep(0.3)
                raise AssertionError("indexing did not finish: " + json.dumps(st)[:300])

            def mcmd(cid):
                page.evaluate("(() => { const c = window.strom.commands().find((x) => x.id === %s); c.run(); })()" % json.dumps(cid))

            def a11y(where):
                issues = page.evaluate(A11Y_AUDIT)
                assert not issues, (where, issues[:4])

            def mind_reload():
                page.evaluate("StromMind._reload()")
                page.wait_for_timeout(300)

            def t_mind_onboarding():
                assert mind_ok, "/api/mind/status not available"
                nav(docs)
                page.wait_for_selector('#mind-ollama-state[data-state="running"]', timeout=15000)
                names = page.locator(".mind-card .mind-model-name").all_inner_texts()
                assert len(names) >= 2 and all(n in FAKE_SIZES for n in names), names
                sizes = page.locator(".mind-card .mind-model-size").all_inner_texts()
                assert all(re.search(r"\d.*(GB|MB)", x) for x in sizes), sizes
                assert page.locator(".mind-card .mind-pull").count() == len(names), "models already installed?"   # nothing installed in the fake yet
                assert page.locator("#search-scope .scope-opt[data-scope=ask]").get_attribute("hidden") is None, "Ask scope hidden"
                page.screenshot(path=str(shots / "19-mind-onboarding.png"))
                a11y("onboarding card")
            check("v1.0 Mind onboarding: detects the (fake) Ollama, recommended models with sizes", t_mind_onboarding)

            def t_mind_pull():
                page.evaluate("window.__pp = []; document.addEventListener('strom:mind-pull', (e) => { const p = StromMind._state.pulls.get(e.detail.model); if (p && !p.done) window.__pp.push(p.pct); })")
                want = page.locator(".mind-card .mind-model-name").all_inner_texts()
                page.click("#mind-pull-all")
                wait_fn(page, "document.querySelectorAll('.mind-card .mind-model').length > 0 && [...document.querySelectorAll('.mind-card .mind-model')].every((m) => m.querySelector('.mind-model-ok'))", timeout=25000)
                pp = page.evaluate("window.__pp")
                assert any(0 < x < 100 for x in pp), pp[:20]
                assert set(want) <= set(ollama.models), (want, ollama.models)
                pulls = page.evaluate("window.strom.api('GET', '/api/mind/pull')").get("pulls") or []
                assert any(p.get("state") == "done" for p in pulls), pulls[:2]
                page.screenshot(path=str(shots / "19-mind-pulled.png"))
                page.click("#mind-onboard-done")
                wait_fn(page, "!document.querySelector('.mind-card')", timeout=4000)
            check("v1.0 Mind onboarding: Download shows pull progress, models installed", t_mind_pull)

            def t_mind_indexing():
                st = wait_indexed()
                sent = [p for p, _ in ollama.requests]
                assert "/api/embed" in sent and "/api/chat" in sent, sorted(set(sent))
                assert st.get("entities", 0) >= 2, st
                mind_reload()
                wait_fn(page, "/files/.test((document.getElementById('mind-status') || {}).textContent || '')", timeout=5000)
            check("v1.0 Mind: indexing of the fixture completes (fake Ollama embed + extract)", t_mind_indexing)

            def t_mind_tree():
                nav(docs)
                mind_reload()
                grp = page.locator('.mind-node[data-mind-id="group:customer"]')
                grp.wait_for(timeout=5000)
                if grp.get_attribute("aria-expanded") != "true":
                    grp.click()
                ent = page.locator('.mind-node[data-mind-id="e:customer:examplecorp"]').first
                ent.wait_for(state="visible", timeout=5000)
                assert grp.get_attribute("aria-expanded") == "true"
                assert ent.get_attribute("aria-level") == "2"
                assert "Examplecorp" in ent.inner_text()
                st = mind_status()
                if st.get("clusters", 0) > 0:
                    page.locator('.mind-node[data-mind-id="group:clusters"]').wait_for(timeout=3000)
                page.screenshot(path=str(shots / "19-mind-tree.png"))
                a11y("meaning tree")
            check("v1.0 Meaning tree: entity groups and entities (virtual nodes, keyboard tree)", t_mind_tree)

            def t_mind_entity_folder():
                page.locator('.mind-node[data-mind-id="e:customer:examplecorp"]').first.click()
                page.wait_for_selector(f'.row[data-path="{examplecorp}/Examplecorp SOW 2026.txt"]', timeout=6000)
                page.wait_for_selector(f'.row[data-path="{dl_invoice}"]', timeout=3000)   # files from several folders
                assert "Examplecorp" in page.locator("#breadcrumb").inner_text()
                bar = page.locator(".mind-bar")
                bar.wait_for(timeout=3000)
                months = page.locator(".mind-bar .mind-month")
                assert months.count() >= 2, months.count()
                n_all = page.locator(".row").count()
                months.first.click()
                wait_fn(page, f"document.querySelectorAll('.row').length < {n_all}", timeout=3000)
                page.locator(".mind-bar .mind-month").first.click()
                wait_fn(page, f"document.querySelectorAll('.row').length === {n_all}", timeout=3000)
                # normal file operations act on the real files
                row(f"{examplecorp}/Examplecorp SOW 2026.txt").click()
                sel = page.evaluate("window.strom.selection().map((e) => e.path)")
                assert sel == [str(examplecorp / "Examplecorp SOW 2026.txt")], sel
                assert page.evaluate("document.querySelector('.tab.active').textContent.includes('Examplecorp')")
                page.screenshot(path=str(shots / "19-mind-entity.png"))
                a11y("entity page")
            check("v1.0 Entity page: virtual folder of real files, timeline by month", t_mind_entity_folder)

            def t_mind_related():
                if page.locator("#related").is_hidden():
                    page.keyboard.press("Control+Alt+r")
                page.locator("#related").wait_for(state="visible", timeout=3000)
                page.locator('.rel-group[data-group="contexts"] .rel-item').first.wait_for(timeout=5000)
                assert "Examplecorp" in page.locator('.rel-group[data-group="contexts"]').inner_text()
                why = page.locator("#related-why").inner_text().strip()
                assert why, "no ‘Why is this here?’ text"
                b = page.locator(".rel-why-btn").first
                b.click()
                assert b.get_attribute("aria-expanded") == "true"
                assert page.locator(".rel-why:visible").first.inner_text().strip()
                page.screenshot(path=str(shots / "19-mind-related.png"))
                a11y("related panel")
                row(f"{examplecorp}/Examplecorp SOW 2026.txt").click()   # the list is shorter here (entity bar): click the row
                mcmd("mind-why")
                page.locator(':not(.closing) > .modal[data-modal="mind-why"]').wait_for(timeout=3000)
                wait_fn(page, "(document.getElementById('mind-why-text') || {}).textContent", timeout=4000)
                page.wait_for_timeout(200)
                a11y("why dialog")
                page.keyboard.press("Escape")
                page.keyboard.press("Control+Alt+r")
                page.locator("#related").wait_for(state="hidden", timeout=3000)
            check("v1.0 Related panel (⌥⌘R) with Why texts, Why dialog", t_mind_related)

            def open_inbox():
                page.click("#mind-inbox-btn")
                page.locator(':not(.closing) > .modal[data-modal="mind-inbox"]').wait_for(timeout=3000)

            def t_mind_inbox():
                nav(docs)
                r = page.evaluate("window.strom.api('POST', '/api/mind/proposals', %s)" % json.dumps({"createdBy": "user", "proposals": [
                    {"kind": "link", "targets": [str(docs / "poznamky.txt")], "to": "e:customer:samplecorp", "title": "Link poznamky.txt to Samplecorp"},
                    {"kind": "link", "targets": [str(docs / "readme.md")], "to": "e:customer:samplecorp", "title": "Link readme.md to Samplecorp"}]}))
                ids = [p["id"] for p in r["added"]]
                assert len(ids) == 2, r
                open_inbox()
                page.locator(f'.mind-prop[data-id="{ids[0]}"]').wait_for(timeout=4000)
                page.wait_for_timeout(200)
                page.screenshot(path=str(shots / "19-mind-inbox.png"))
                a11y("inbox")
                page.locator(f'.mind-prop[data-id="{ids[0]}"] .mind-accept').click()
                page.locator(f'.mind-prop[data-id="{ids[0]}"]').wait_for(state="detached", timeout=4000)
                node = page.evaluate("window.strom.api('GET', '/api/mind/node?path=' + encodeURIComponent(%s))" % json.dumps(str(docs / "poznamky.txt")))
                assert any(e.get("kind") == "about" and (e.get("other") or {}).get("id") == "e:customer:samplecorp" for e in node["edges"]), node["edges"]
                page.locator(f'.mind-prop[data-id="{ids[1]}"] .mind-reject').click()
                page.locator(f'.mind-prop[data-id="{ids[1]}"]').wait_for(state="detached", timeout=4000)
                p2 = page.evaluate("window.strom.api('GET', '/api/mind/proposals/%s')" % ids[1])
                assert p2["status"] == "rejected", p2
                page.keyboard.press("Escape")
            check("v1.0 Proposals inbox: accept changes the graph, reject records it", t_mind_inbox)

            def t_mind_place():
                ps = page.evaluate("window.strom.api('GET', '/api/mind/proposals')")["proposals"]
                pl = [p for p in ps if p["kind"] == "place" and p["status"] == "open" and str(dl_invoice) in (p.get("paths") or [])]
                if not pl:
                    r = page.evaluate("window.strom.api('POST', '/api/mind/proposals', %s)" % json.dumps({"createdBy": "user", "proposals": [
                        {"kind": "place", "targets": [str(dl_invoice)], "dest": str(examplecorp), "title": "Move the invoice to Examplecorp"}]}))
                    pl = r["added"]
                pid = pl[0]["id"]
                nav(home / "Downloads")
                open_inbox()
                page.locator(f'.mind-prop[data-id="{pid}"] .mind-accept').click()
                moved = examplecorp / dl_invoice.name
                for _ in range(60):
                    if moved.exists() and not dl_invoice.exists():
                        break
                    time.sleep(0.1)
                assert moved.exists() and not dl_invoice.exists(), "place proposal did not move the file"
                page.keyboard.press("Escape")
                wait_fn(page, "!StromTools.isOpen()", timeout=2000)
                focus_list()
                page.keyboard.press("Control+z")
                for _ in range(60):
                    if dl_invoice.exists():
                        break
                    time.sleep(0.1)
                assert dl_invoice.exists() and not moved.exists(), "undo did not put the file back"
            check("v1.0 Place proposal: accept moves the file, ⌘Z undoes it", t_mind_place)

            def t_mind_ask():
                nav(docs)
                focus_list()
                page.keyboard.press("Control+Shift+Space")
                wait_fn(page, "document.activeElement && document.activeElement.id === 'search-input' && document.querySelector('.scope-opt[data-scope=ask]').getAttribute('aria-checked') === 'true'", timeout=3000)
                page.keyboard.type("Examplecorp invoice")
                page.keyboard.press("Enter")
                page.wait_for_selector(f'.row[data-path="{examplecorp}/Examplecorp Invoice 2026-04.txt"]', timeout=8000)
                assert "Answers for" in page.locator("#breadcrumb").inner_text()
                assert page.locator(".mind-bar .mind-chip").count() >= 1
                page.screenshot(path=str(shots / "19-mind-ask.png"))
            check("v1.0 Ask (⌘⇧Space): natural-language question → virtual folder of results", t_mind_ask)

            def t_mind_pack():
                page.click("#mind-bar-pack")
                page.locator(':not(.closing) > .modal[data-modal="mind-pack"]').wait_for(timeout=3000)
                page.wait_for_timeout(200)
                a11y("context pack dialog")
                page.fill("#mind-pack-name", "Smoke pack")
                page.click("#mind-pack-create")
                page.locator("#mind-pack-path").wait_for(timeout=8000)
                shown = page.locator("#mind-pack-path").inner_text().strip()
                folder = Path(shown.replace("~", str(home), 1)) if shown.startswith("~") else Path(shown)
                assert (folder / "CONTEXT.md").is_file() and (folder / "context.json").is_file(), list(folder.iterdir()) if folder.exists() else shown
                ctxj = json.loads((folder / "context.json").read_text())
                assert "Examplecorp" in (folder / "CONTEXT.md").read_text() and ctxj, "pack content"
                page.screenshot(path=str(shots / "19-mind-pack.png"))
                page.keyboard.press("Escape")
                shutil.rmtree(folder.parent, ignore_errors=True)   # keep ~/Documents as the other checks expect it
                page.evaluate("window.strom.exitSearch()")
            check("v1.0 Context pack: folder with CONTEXT.md and context.json", t_mind_pack)

            def t_mind_privacy():
                secret = mindfx["secret"]
                lv = page.evaluate("window.strom.api('GET', '/api/mind/privacy?path=' + encodeURIComponent(%s))" % json.dumps(str(secret / "x.txt")))
                assert lv["level"] == "off", lv
                sent = ollama.sent_text()
                assert sent and "secret diary" not in sent and str(secret) not in sent, "an 'off' folder reached the model"
                log = page.evaluate("window.strom.api('GET', '/api/mind/log?limit=1000')")["entries"]
                assert log, "transparency log is empty"
                bad = [e for e in log if any(str(p).startswith(str(secret)) for p in (e.get("paths") or []))]
                assert not bad, bad[:2]
            check("v1.0 Privacy: a folder set to Off never reaches a model or the AI log", t_mind_privacy)

            def t_mind_settings():
                nav(docs); focus_list()
                mcmd("mind-settings")
                page.locator(':not(.closing) > .modal[data-modal="settings"][data-pane="intelligence"]').wait_for(timeout=3000)
                page.click("#mind-sub-models")
                page.locator("#mind-models-table tr[data-model]").first.wait_for(timeout=5000)
                assert page.locator("#mind-key-anthropic").get_attribute("type") == "password"
                assert page.locator("#mind-key-anthropic").input_value() == ""
                page.screenshot(path=str(shots / "19-mind-settings-models.png"))
                a11y("settings: models")
                page.click("#mind-sub-routing")
                page.locator("#mind-route-embed").wait_for(timeout=4000)
                a11y("settings: tasks")
                page.click("#mind-sub-privacy")
                page.locator("#mind-privacy .mind-list-row").first.wait_for(timeout=4000)
                assert page.locator(f'#mind-privacy .mind-list-row[data-path="{mindfx["secret"]}"]').get_attribute("data-level") == "off"
                page.screenshot(path=str(shots / "19-mind-settings-privacy.png"))
                a11y("settings: privacy")
                page.click("#mind-sub-agents")
                page.locator("#mind-mcp-code").wait_for(timeout=4000)
                assert "claude mcp add strom" in page.locator("#mind-mcp-code").inner_text()
                assert "mcpServers" in page.locator("#mind-mcp-desktop").inner_text()
                page.locator("#mind-mcp-scope .mind-list-row").first.wait_for(timeout=3000)
                page.screenshot(path=str(shots / "19-mind-settings-agents.png"))
                a11y("settings: agents")
                # "Add to Claude Desktop": confirmation shows the diff, then writes the config (temp HOME: ~/.config/Claude on Linux)
                page.click("#mind-mcp-add")
                page.locator("#confirm .confirm-code").wait_for(state="visible", timeout=4000)
                code = page.locator("#confirm .confirm-code").inner_text()
                assert "+ " in code and "strom" in code and "--mcp" in code, code[:300]
                page.screenshot(path=str(shots / "19-mind-claude-desktop.png"))
                page.click("#confirm-ok")
                cfgs = [home / ".config" / "Claude" / "claude_desktop_config.json", home / "Library" / "Application Support" / "Claude" / "claude_desktop_config.json"]
                for _ in range(40):
                    if any(c.exists() for c in cfgs):
                        break
                    time.sleep(0.1)
                cfg = next(c for c in cfgs if c.exists())
                assert json.loads(cfg.read_text())["mcpServers"]["strom"]["args"] == ["--mcp"]
                page.click("#mind-sub-log")
                page.locator(".mind-log-row").first.wait_for(timeout=4000)
                assert page.locator(".mind-log-row").count() >= 1
                page.screenshot(path=str(shots / "19-mind-settings-log.png"))
                a11y("settings: log")
                page.keyboard.press("Escape")
            check("v1.0 Settings › Intelligence: models, tasks, privacy, agents (MCP snippet), transparency log", t_mind_settings)

            def t_mind_gardener():
                nav(docs)
                before = {p["id"] for p in page.evaluate("window.strom.api('GET', '/api/mind/proposals')")["proposals"]}
                open_inbox()
                page.click("#mind-garden-run")
                wait_fn(page, "document.querySelectorAll('.mind-prop .mind-by.gardener').length > 0", timeout=20000)
                ps = page.evaluate("window.strom.api('GET', '/api/mind/proposals')")["proposals"]
                new = [p for p in ps if p["id"] not in before and p["createdBy"] == "gardener"]
                assert new, [(p["kind"], p["createdBy"]) for p in ps]
                page.screenshot(path=str(shots / "19-mind-gardener.png"))
                page.keyboard.press("Escape")
            check("v1.0 Gardener “Run now” creates proposals (fake model)", t_mind_gardener)

            def t_mind_iphone_template():
                page.evaluate("StromTools.open('rules')")
                page.locator(':not(.closing) > .modal[data-modal="rules"]').wait_for(timeout=4000)
                page.select_option("#rule-template", "iphone")
                page.locator("#rule-name").wait_for(timeout=3000)
                name = page.input_value("#rule-name")
                assert name == "iPhone Inbox", ("rule name", name, page.locator("#confirm").is_visible() and page.inner_text("#confirm"))
                folder = page.input_value("#rule-folder")
                assert folder.endswith("com~apple~CloudDocs/Strom Inbox"), ("folder", folder)
                act = page.locator(".rule-act .rule-act-type").first.input_value()
                assert act == "propose-place", ("action", act)
                assert page.locator(".rule-act-autofile").count() == 1, "no auto-file switch"
                # §3 of the plan: short instructions in the editor, and the Inbox folder is created on Save
                help_text = page.inner_text("#rule-iphone-help")
                assert "Save to Files" in help_text and "Strom Inbox" in help_text, help_text
                inbox = home / "Library" / "Mobile Documents" / "com~apple~CloudDocs" / "Strom Inbox"
                assert not inbox.exists(), "inbox exists before the test"
                if not inbox.parent.exists():   # without iCloud Drive Save explains what is missing and creates nothing
                    page.click("#rule-save")
                    wait_fn(page, "/iCloud Drive/.test(document.querySelector('.modal[data-modal=rules] .tl-status').textContent)", timeout=4000)
                    assert not inbox.exists() and not inbox.parent.exists(), "created a folder without iCloud Drive"
                    inbox.parent.mkdir(parents=True)
                page.click("#rule-save")
                wait_fn(page, "/^Saved/.test(document.querySelector('.modal[data-modal=rules] .tl-status').textContent)", timeout=4000)
                assert inbox.is_dir(), "Strom Inbox not created"
                assert not (inbox.parent / "Strom Inbox 2").exists(), "a second inbox was created"
                rules = page.evaluate("window.strom.api('GET', '/api/rules')")["rules"]
                saved = [r for r in rules if r["folder"] == str(inbox)]
                assert len(saved) == 1 and not saved[0]["enabled"], saved
                # the saved rule still shows the instructions; then remove it again
                assert page.locator("#rule-iphone-help").count() == 1, "help gone after Save"
                page.evaluate("(id) => window.strom.api('POST', '/api/rules', {rules: %s.filter((r) => r.id !== id)})" % json.dumps(rules), saved[0]["id"])
                page.keyboard.press("Escape")
                if page.locator("#confirm").is_visible():
                    page.click("#confirm-cancel")   # discard the unsaved rule
            check("v1.0 iPhone Inbox rule template: instructions, Inbox created on Save", t_mind_iphone_template)

            def t_mind_commands():
                ids = {c.get("id") for c in page.evaluate("window.strom.commands()")}
                need = {"mind-related", "mind-inbox", "mind-ask", "mind-pack", "mind-garden", "mind-settings", "mind-why"}
                assert need <= ids, need - ids
                for name in ["mind-inbox", "mind-pack"]:
                    nav(docs); focus_list()
                    if name == "mind-pack":
                        row(f"{docs}/report.pdf").click()
                    page.evaluate("StromTools.open(%s)" % json.dumps(name))
                    page.locator(f':not(.closing) > .modal[data-modal="{name}"]').wait_for(timeout=3000)
                    page.wait_for_timeout(200)
                    a11y(name)
                    page.keyboard.press("Escape")
                    wait_fn(page, "!StromTools.isOpen()", timeout=2000)
            check("v1.0 Mind command ids (native menus) and dialog accessibility", t_mind_commands)

            def t_mcp_smoke():
                mcp = ROOT / "scripts" / "mcp_smoke.py"
                if not mcp.exists():
                    raise AssertionError("scripts/mcp_smoke.py missing")
                binary = a.binary
                if not binary:
                    binary = str(base / "sfe-mcp")
                    subprocess.run(["go", "build", "-ldflags", EXPERIMENTAL_LDFLAGS, "-o", binary, "."], cwd=ROOT, check=True)
                sys.path.insert(0, str(ROOT / "scripts"))
                import mcp_smoke
                res = mcp_smoke.run(binary, env=env, query="report")
                bad = [(n, d) for n, ok, d in res if not ok]
                assert res and not bad, bad[:3]
            check("v1.0 MCP server smoke (scripts/mcp_smoke.py)", t_mcp_smoke)

            # ---------------- 1.0.1: Ollama auto-start / stop, "Use AI models" off ----------------
            obase = base / "ollama"
            emptybin = obase / "empty"; emptybin.mkdir(parents=True, exist_ok=True)
            pidfiles = []
            CLEANUP_END.append(lambda: [kill_fakes(pf, pf.with_suffix(".calls")) for pf in pidfiles])
            if not a.binary:
                ollama_bin = str(base / "strom-ollama")
                subprocess.run(["go", "build", "-ldflags", EXPERIMENTAL_LDFLAGS, "-o", ollama_bin, "."], cwd=ROOT, check=True)
                o_cmd = [ollama_bin]
            else:
                o_cmd = server_cmd

            def instance(name, settings, path_dirs=None, models=("qwen3.5:4b", "qwen3-embedding:0.6b")):
                cfg = obase / ("config-" + name)
                (cfg / "mind").mkdir(parents=True, exist_ok=True)
                (cfg / "mind" / "ai-settings.json").write_text(json.dumps(settings))
                pf, calls = obase / (name + ".pid"), obase / (name + ".calls")
                pidfiles.append(pf)
                fenv = dict(FAKE_OLLAMA_PIDFILE=str(pf), FAKE_OLLAMA_CALLS=str(calls), FAKE_OLLAMA_MODELS=",".join(models))
                dirs = path_dirs or [make_fake_ollama_bin(obase / ("fake-" + name) / "bin", fenv)]
                path = os.pathsep.join([str(d) for d in dirs] + ["/usr/bin", "/bin"])
                ienv = dict(env, STROM_CONFIG=str(cfg), PATH=path, **fenv)
                ienv.pop("STROM_OLLAMA_LAUNCH", None)
                ienv.pop("STROM_OLLAMA_CLI", None)
                if not path_dirs:
                    ienv["STROM_OLLAMA_CLI"] = str(dirs[0] / "ollama")
                proc_i, url_i = start_strom(o_cmd, ienv, docs)
                CLEANUP_END.append(lambda: stop_strom(proc_i))
                ictx = browser.new_context(viewport={"width": 1280, "height": 780}, bypass_csp=True)
                pg = ictx.new_page()
                pg.on("pageerror", lambda e: console_errors.append(name + ": " + str(e)))
                CLEANUP_END.append(ictx.close)
                return {"proc": proc_i, "url": url_i, "page": pg, "pid": pf, "calls": calls, "cfg": cfg, "path": path}

            def iapi(inst, method, path, body=None):
                return inst["page"].evaluate("([m, p, b]) => window.strom.api(m, p, b === null ? undefined : b).catch((e) => ({__error: e.message, __status: e.status, __data: e.data || null}))", [method, path, body])

            def calls_of(inst):
                try:
                    return [l for l in inst["calls"].read_text().splitlines() if l.strip()]
                except OSError:
                    return []

            def ostate(inst):
                return (iapi(inst, "GET", "/api/mind/models?fresh=1") or {}).get("ollama") or {}

            def wait_ostate(inst, want, timeout=25):
                end = time.time() + timeout
                o = {}
                while time.time() < end:
                    o = ostate(inst)
                    if o.get("state") == want:
                        return o
                    time.sleep(0.3)
                raise AssertionError(f"ollama state {o.get('state')!r}, want {want!r}: " + json.dumps(o)[:300])

            # (a) + (c): installed, not running, auto-start off
            ob = {"p": None}
            def t_ollama_manual_start():
                p_b = free_port()
                inst = instance("b", {"providers": {"ollama": {"baseURL": f"http://127.0.0.1:{p_b}"}}, "autoStartOllama": False,
                                      "loadPolicy": {"mode": "always", "batteryThreshold": 0, "idleSeconds": 0}})
                ob["p"] = inst
                pg = inst["page"]; pg.goto(inst["url"])
                pg.wait_for_function("() => window.strom && window.strom.api", timeout=10000)
                o = ostate(inst)
                assert o.get("state") == "installed" and o.get("installed") and not o.get("running") and not o.get("autoStart"), o
                assert o.get("cli", "").endswith("/bin/ollama"), o
                iapi(inst, "POST", "/api/mind/reindex", {})      # model calls fail (refused) — must not start Ollama
                time.sleep(2)
                assert not calls_of(inst), calls_of(inst)
                r = iapi(inst, "POST", "/api/mind/ollama/start", {})
                assert "__error" not in r and (r.get("ollama") or {}).get("state") in ("starting", "running"), r
                t0 = time.time()
                o = wait_ostate(inst, "running", 20)
                assert o.get("ownedByStrom") and o.get("via") == "serve" and o.get("startedBy") == "manual", o
                ms = iapi(inst, "GET", "/api/mind/models?fresh=1")
                assert {"qwen3.5:4b", "qwen3-embedding:0.6b"} <= set(ms.get("installed") or []), ms.get("installed")
                assert len(calls_of(inst)) == 1 and inst["pid"].exists(), calls_of(inst)
                print(f"        (Ollama answered {time.time() - t0:.1f} s after Start)")
            check("1.0.1 Ollama: installed but not running → POST /api/mind/ollama/start → running, models listed", t_ollama_manual_start)

            def t_ollama_button():
                inst = ob["p"]
                assert inst, "instance b missing"
                pid = int(inst["pid"].read_text())
                r = iapi(inst, "POST", "/api/mind/ollama/stop", {})      # Strom started it: no confirmation
                assert "__error" not in r and (r.get("ollama") or {}).get("state") == "installed", r
                assert not pid_alive(pid), "fake ollama still running"
                pg = inst["page"]; pg.goto(inst["url"])   # a browser keeps the token in memory only: reload = launch link
                pg.wait_for_selector('#mind-ollama-state[data-state="installed"]', timeout=15000)
                assert pg.locator("#mind-start-ollama").is_visible()
                assert not pg.locator("#mind-ollama-auto").is_checked()
                pg.screenshot(path=str(shots / "19-ollama-installed.png"))
                n0 = len(calls_of(inst))
                pg.click("#mind-start-ollama")
                pg.wait_for_selector('#mind-ollama-state[data-state="running"]', timeout=25000)
                assert len(calls_of(inst)) == n0 + 1, calls_of(inst)
                assert pg.locator("#mind-stop-ollama").is_visible()
                issues = pg.evaluate(A11Y_AUDIT)
                assert not issues, issues[:4]
            check("1.0.1 Ollama: autoStartOllama=false starts nothing; the Start Ollama button starts it", t_ollama_button)

            # (b) auto-start on Mind init + Stop
            oc = {"p": None}
            def t_ollama_autostart():
                p_c = free_port()
                inst = instance("c", {"providers": {"ollama": {"baseURL": f"http://127.0.0.1:{p_c}"}},
                                      "loadPolicy": {"mode": "always", "batteryThreshold": 0, "idleSeconds": 0}})   # fresh: autoStartOllama default
                oc["p"] = inst
                pg = inst["page"]; pg.goto(inst["url"])      # no click: the page's Mind status = Mind starts
                end = time.time() + 25
                while time.time() < end and not calls_of(inst):
                    time.sleep(0.2)
                assert calls_of(inst), "Ollama was not started automatically"
                pg.wait_for_selector('#mind-ollama-state[data-state="running"]', timeout=25000)
                o = ostate(inst)
                assert o.get("autoStart") and o.get("startedBy") == "mind" and o.get("ownedByStrom"), o
                assert pg.locator("#mind-ollama-auto").is_checked()
                pg.screenshot(path=str(shots / "19-ollama-autostarted.png"))
            check("1.0.1 Ollama: auto-start when Mind starts (fresh config, no click)", t_ollama_autostart)

            def t_ollama_stop():
                inst = oc["p"]
                assert inst, "instance c missing"
                pg = inst["page"]
                pid = int(inst["pid"].read_text())
                n0 = len(calls_of(inst))
                pg.click("#mind-stop-ollama")
                pg.wait_for_selector('#mind-ollama-state[data-state="installed"]', timeout=15000)
                end = time.time() + 5
                while time.time() < end and pid_alive(pid):
                    time.sleep(0.1)
                assert not pid_alive(pid), "fake ollama process still alive"
                o = ostate(inst)
                assert not o.get("running") and o.get("stoppedByUser"), o
                # model-triggering actions must not bring it back
                iapi(inst, "POST", "/api/mind/reindex", {})
                iapi(inst, "POST", "/api/mind/ask", {"q": "Examplecorp invoice"})
                end = time.time() + 30
                while time.time() < end:
                    assert len(calls_of(inst)) == n0, "Ollama was restarted after a user stop: " + str(calls_of(inst))
                    time.sleep(1)
                o = ostate(inst)
                assert o.get("state") == "installed" and not o.get("running"), o
            check("1.0.1 Ollama: Stop Ollama stops the process; no auto-restart within 30 s of model work", t_ollama_stop)

            # (d) not installed
            def t_ollama_missing():
                p_d = free_port()
                inst = instance("d", {"providers": {"ollama": {"baseURL": f"http://127.0.0.1:{p_d}"}}}, path_dirs=[emptybin])
                pg = inst["page"]; pg.goto(inst["url"])
                pg.wait_for_function("() => window.strom && window.strom.api", timeout=10000)
                if host_has_ollama(inst["path"]):
                    print("        (this machine has Ollama installed: 'not installed' state not testable — skipped)")
                    return
                pg.wait_for_selector('#mind-ollama-state[data-state="missing"]', timeout=15000)
                assert "isn’t installed" in pg.locator("#mind-ollama-state").inner_text()
                assert "ollama.com" in pg.locator("#mind-get-ollama").inner_text()
                assert pg.locator("#mind-start-ollama").count() == 0
                r = iapi(inst, "POST", "/api/mind/ollama/start", {})
                assert r.get("__status") == 409 and "not installed" in (r.get("__error") or ""), r
                o = ostate(inst)
                assert o.get("state") == "missing" and not o.get("installed") and not o.get("attempts") and not o.get("lastAttempt"), o
                # "Use without models" = the master switch off
                pg.click("#mind-use-lexical")
                wait_fn(pg, "!document.querySelector('.mind-card')", timeout=5000)
                s = iapi(inst, "GET", "/api/mind/settings")
                assert s["settings"]["useModels"] is False, s["settings"].get("useModels")
            check("1.0.1 Ollama: not installed → “Not installed” + ollama.com hint, no start attempt; “Use without models” turns models off", t_ollama_missing)

            # "Use AI models" off: zero model traffic, Mind still works
            def t_models_off():
                fake_e = FakeOllama(installed=("qwen3.5:4b", "qwen3-embedding:0.6b"))
                CLEANUP_END.append(fake_e.stop)
                inst = instance("e", {"providers": {"ollama": {"baseURL": fake_e.url}}, "useModels": False,
                                      "loadPolicy": {"mode": "always", "batteryThreshold": 0, "idleSeconds": 0}})
                pg = inst["page"]; pg.goto(inst["url"])
                pg.wait_for_function("() => window.strom && window.strom.api", timeout=10000)
                end = time.time() + 40
                stt = {}
                while time.time() < end:
                    stt = iapi(inst, "GET", "/api/mind/status")
                    q = stt.get("queue") or {}
                    if stt.get("files", 0) >= 10 and not stt.get("scanning") and q.get("new", 1) == 0 and q.get("backlog", 1) == 0:
                        break
                    time.sleep(0.4)
                else:
                    raise AssertionError("indexing did not finish: " + json.dumps(stt)[:300])
                assert (stt.get("ai") or {}).get("useModels") is False and ((stt.get("ai") or {}).get("ollama") or {}).get("state") == "off", stt.get("ai", {}).get("ollama")
                assert set((stt.get("embedModels") or {}).keys()) <= {"lexical:v2"}, stt.get("embedModels")
                ask = iapi(inst, "POST", "/api/mind/ask", {"q": "Examplecorp invoice"})
                assert ask.get("converter") == "keyword" and ask.get("results"), (ask.get("converter"), len(ask.get("results") or []))
                tree = iapi(inst, "GET", "/api/mind/tree")
                assert tree.get("nodes"), tree
                examplecorp = str(mindfx["examplecorp"] / "Examplecorp Invoice 2026-04.txt")
                rel = iapi(inst, "GET", "/api/mind/related?path=" + examplecorp.replace(" ", "%20"))
                assert "__error" not in rel and (rel.get("contexts") or rel.get("versions") or rel.get("similar") or rel.get("coUsed")), rel
                iapi(inst, "POST", "/api/mind/proposals/run", {})
                assert "__error" not in iapi(inst, "GET", "/api/mind/proposals")
                pack = iapi(inst, "POST", "/api/mind/pack", {"q": "Examplecorp", "dryRun": True})
                assert pack.get("files", 0) > 0 and "Examplecorp" in pack.get("markdown", ""), pack
                garden = iapi(inst, "POST", "/api/mind/garden", {})
                time.sleep(1)
                # UI: no onboarding card, the master switch is off
                pg.goto(inst["url"]); pg.wait_for_function("() => window.StromMind && StromMind._state.avail === true", timeout=10000)
                assert pg.locator(".mind-card").count() == 0
                pg.evaluate("StromTools.open('settings', { pane: 'intelligence' })")
                pg.wait_for_selector("#mind-use-models", timeout=6000)
                assert not pg.locator("#mind-use-models").is_checked()
                pg.wait_for_selector('#mind-set-ollama-state[data-state="off"]', timeout=6000)
                pg.screenshot(path=str(shots / "19-models-off.png"))
                pg.keyboard.press("Escape")
                with fake_e.lock:
                    traffic = list(fake_e.gets) + [p for p, _ in fake_e.requests]
                assert not traffic, ("model server was contacted", traffic[:5], garden)
                assert not calls_of(inst), ("Ollama start attempted", calls_of(inst))
            check("1.0.1 “Use AI models” off: no model requests or Ollama starts; tree, Ask, related, proposals, packs work", t_models_off)

            # ---------------- 1.1 Chat with your files (§20.7) ----------------
            chatfx = make_chat_fixture(home)
            cloud_fake = FakeOllama(installed=("gpt-fake",))
            CLEANUP_END.append(cloud_fake.stop)

            def japi(method, path, body=None):
                return page.evaluate("([m, p, b]) => window.strom.api(m, p, b === null ? undefined : b).catch((e) => ({__error: e.message, __status: e.status}))", [method, path, body])

            def ai_settings():
                return japi("GET", "/api/mind/settings")["settings"]

            def ai_save(mut, keys=None):
                st_ = ai_settings()
                mut(st_)
                body = {"settings": st_}
                if keys:
                    body["keys"] = keys
                r = japi("POST", "/api/mind/settings", body)
                assert "__error" not in r, r

            def chat_ready():
                return page.evaluate("!!(window.StromChat && StromChat.available())")

            def open_chat():
                if page.locator("#chat").is_hidden():
                    focus_list()
                    page.keyboard.press("Control+Alt+j")
                page.locator("#chat").wait_for(state="visible", timeout=3000)
                page.locator("#chat-input").wait_for(state="visible", timeout=3000)

            def new_chat():
                page.click("#chat-new")
                wait_fn(page, "StromChat._state.turns.length === 0", timeout=2000)

            def ask_chat(q, timeout=20000):
                n = page.evaluate("StromChat._state.turns.length")
                page.fill("#chat-input", q)
                page.press("#chat-input", "Enter")
                wait_fn(page, f"StromChat._state.turns.length > {n}", timeout=3000)
                wait_fn(page, "(() => { const t = StromChat._state.turns[StromChat._state.turns.length - 1]; return t && !t.streaming; })()", timeout=timeout)
                t = page.evaluate("(() => { const t = StromChat._state.turns[StromChat._state.turns.length - 1]; return {answer: t.answer, sources: t.sources.map((s) => ({n: s.n, path: s.path, loc: s.loc, locLabel: s.locLabel})), done: t.done, error: t.error, extractive: t.extractive, provider: t.provider, model: t.model, skipped: t.skipped, note: t.note, citations: t.citations}; })()")
                assert t["done"], ("no answer", t.get("error"))
                return t

            def t_chat_index():
                assert chat_ready() or page.evaluate("StromChat._probe()"), "chat routes not available"
                japi("POST", "/api/mind/privacy", {"path": str(chatfx["dir"]), "level": "cloud"})
                japi("POST", "/api/mind/privacy", {"path": str(chatfx["private"]), "level": "local"})
                japi("POST", "/api/mind/index/rebuild", {"path": str(chatfx["dir"])})
                end = time.time() + 40
                stx = {}
                while time.time() < end:
                    stx = japi("GET", "/api/mind/index/status")
                    failed = [f.get("path") for f in stx.get("failed") or []]
                    if str(chatfx["broken"]) in failed and not stx.get("running") and not stx.get("pending"):
                        break
                    time.sleep(0.4)
                else:
                    raise AssertionError("index did not list the broken file: " + json.dumps(stx)[:400])
                found = {}
                for key, q in [("docx", "payroll go-live March"), ("xlsx", "consulting days payroll rebuild"), ("pdf", "notice period Samplecorp contract"), ("txt", "lunch ideas offsite")]:
                    r = japi("POST", "/api/mind/passages", {"question": q, "k": 8})
                    ps = r.get("passages") or []
                    hit = [x for x in ps if x.get("path") == str(chatfx[key])]
                    assert hit, (key, q, [x.get("path") for x in ps][:5], r.get("__error"))
                    found[key] = hit[0]
                assert found["pdf"].get("loc") == "page:2", found["pdf"].get("loc")
                assert found["xlsx"].get("loc") == "sheet:Budget", found["xlsx"].get("loc")
                assert (found["docx"].get("loc") or "").startswith("heading:"), found["docx"].get("loc")
            check("1.1 Passage index: docx, xlsx, PDF (FlateDecode) and txt extracted with locs; broken .docx listed as failed", t_chat_index)

            def t_chat_stream():
                nav(chatfx["dir"])
                open_chat()
                new_chat()
                page.wait_for_timeout(150)
                a11y("chat panel")
                # observe the answer growing while it is still busy (streaming)
                page.evaluate("""window.__grow = []; window.__chatObs = setInterval(() => {
                    const a = document.querySelector('#chat-log .chat-turn:last-child .chat-a');
                    if (a && a.getAttribute('aria-busy') === 'true') { const n = (a.querySelector('.chat-a-text') || {}).textContent || ''; if (n.length && window.__grow[window.__grow.length - 1] !== n.length) window.__grow.push(n.length); }
                }, 15);""")
                n0 = len(ollama.chats)
                t = ask_chat("When is the payroll go-live with Examplecorp?")
                page.evaluate("clearInterval(window.__chatObs)")
                grow = page.evaluate("window.__grow")
                assert len(grow) >= 2, ("answer did not stream", grow)
                assert len(ollama.chats) > n0, "the fake model got no grounded chat request"
                req = ollama.chats[-1]
                assert any("1 March 2027" in v for v in req["passages"].values()), list(req["passages"].values())[:3]
                assert not t["extractive"] and t["provider"] == "ollama", t
                assert re.search(r"\[\d+\]", t["answer"]), t["answer"]
                cite = page.locator("#chat-log .chat-turn:last-child .chat-cite").first
                cite.wait_for(timeout=3000)
                lbl = cite.get_attribute("aria-label")
                assert re.match(r"^Source \d+: Examplecorp Go-Live Minutes\.docx", lbl or ""), lbl
                assert page.locator("#chat-log .chat-turn:last-child .chat-src-open").count() >= 1
                # 1.1.1: the default scope is the folder in view, so both passages of the docx may be among the sources
                assert page.locator('#chat-log .chat-turn:last-child .chat-src-open[data-path="%s"]' % chatfx["docx"]).count() >= 1
                assert page.locator("#chat-log").get_attribute("role") == "log" and page.locator("#chat-log").get_attribute("aria-live") == "polite"
                assert "Ollama" in page.locator("#chat-model").inner_text(), page.locator("#chat-model").inner_text()
                page.screenshot(path=str(shots / "20-chat-answer.png"))
                a11y("chat answer")
            check("1.1 Chat: the answer streams (fake Ollama /api/chat stream) with citations and sources", t_chat_stream)

            def t_chat_citation():
                nav(docs)   # another folder: the citation opens a new tab
                tabs0 = page.evaluate("window.strom.tabs().length")
                page.locator("#chat-log .chat-turn:last-child .chat-cite").first.click()
                wait_fn(page, "JSON.stringify(window.strom.selection().map((e) => e.path)) === %s" % json.dumps(json.dumps([str(chatfx["docx"])])), timeout=6000)
                assert page.evaluate("window.strom.tabs().length") == tabs0 + 1, "no new tab"
                page.locator("#preview-passage").wait_for(state="visible", timeout=4000)
                txt = page.locator("#preview-passage .pv-passage-text").inner_text()
                assert "go-live" in txt.lower(), txt
                assert page.locator("#preview-passage mark").count() >= 1
                assert "§" in page.locator("#preview-passage-title").text_content(), page.locator("#preview-passage-title").text_content()
                page.screenshot(path=str(shots / "20-chat-citation.png"))
                # a PDF citation: page number from the loc
                t = ask_chat("What is the notice period of the Samplecorp contract?")
                src = [x for x in t["sources"] if x["path"] == str(chatfx["pdf"])]
                assert src and src[0]["locLabel"] == "p. 2", t["sources"]
                page.locator('#chat-log .chat-turn:last-child .chat-src-open[data-path="%s"]' % chatfx["pdf"]).first.click()
                wait_fn(page, "JSON.stringify(window.strom.selection().map((e) => e.path)) === %s" % json.dumps(json.dumps([str(chatfx["pdf"])])), timeout=6000)
                page.locator("#preview-passage").wait_for(state="visible", timeout=4000)
                assert "p. 2" in page.locator("#preview-passage-title").text_content(), page.locator("#preview-passage-title").text_content()
                assert "three months" in page.locator("#preview-passage .pv-passage-text").inner_text()
                # a browser shows the PDF from a blob: address (fetched with the token in a header), never with t= in it
                wait_fn(page, "/page=2/.test((document.querySelector('#preview-pdf') || { getAttribute: () => '' }).getAttribute('src') || '')", timeout=8000)
                pdf_src = page.locator("#preview-pdf").get_attribute("src") or ""
                assert pdf_src.startswith("blob:") and "t=" not in pdf_src.split("#")[0], pdf_src
                page.screenshot(path=str(shots / "20-chat-citation-pdf.png"))
                page.evaluate("window.strom.togglePreview(false)")
            check("1.1 Chat: a citation opens the file in a tab, selects it and highlights the passage (docx heading, PDF page)", t_chat_citation)

            def t_chat_extractive():
                ai_save(lambda x: x.update(useModels=False))
                try:
                    page.evaluate("StromMind.loadModels()")
                    open_chat(); new_chat()
                    n0 = len(ollama.chats)
                    t = ask_chat("notice period Samplecorp contract")
                    assert t["extractive"] and t["answer"].startswith("Most relevant passages (no model)"), t
                    assert any(x["path"] == str(chatfx["pdf"]) for x in t["sources"]), t["sources"]
                    assert len(ollama.chats) == n0, "a model was asked although “Use AI models” is off"
                    assert page.locator("#chat-log .chat-turn:last-child .chat-a-label").inner_text().startswith("Most relevant passages")
                    wait_fn(page, "/No model — passages only/.test(document.getElementById('chat-model').textContent)", timeout=3000)
                    assert page.locator("#chat-log .chat-turn:last-child .chat-cite").count() >= 1
                    page.screenshot(path=str(shots / "20-chat-extractive.png"))
                finally:
                    ai_save(lambda x: x.update(useModels=True))
                    page.evaluate("StromMind.loadModels()")
            check("1.1 Chat: extractive answer (passages only, no model request) when “Use AI models” is off", t_chat_extractive)

            def t_chat_scope_folder():
                nav(chatfx["archive"])
                open_chat(); new_chat()
                page.click("#chat-scope")
                page.locator('#context-menu .menu-item[data-action="scope-folder"]').wait_for(timeout=2000)
                page.locator('#context-menu .menu-item[data-action="scope-folder"]').click()
                wait_fn(page, "document.getElementById('chat-scope').dataset.kind === 'folder'", timeout=2000)
                t = ask_chat("When is the payroll go-live with Examplecorp?")
                paths = [x["path"] for x in t["sources"]]
                assert paths and all(p_.startswith(str(chatfx["archive"]) + "/") for p_ in paths), paths
                page.screenshot(path=str(shots / "20-chat-scope.png"))
                # back to All files: the docx is found again
                page.click("#chat-scope")
                page.locator('#context-menu .menu-item[data-action="scope-all"]').click()
                t = ask_chat("When is the payroll go-live with Examplecorp?")
                assert any(x["path"] == str(chatfx["docx"]) for x in t["sources"]), [x["path"] for x in t["sources"]]
            check("1.1 Chat: scope “This folder” restricts the sources", t_chat_scope_folder)

            def t_chat_cloud_skip():
                saved = ai_settings()
                def to_cloud(x):
                    x.setdefault("providers", {})["openai"] = dict((x.get("providers") or {}).get("openai") or {}, enabled=True, baseURL=cloud_fake.url)
                    x.setdefault("routing", {})["chat"] = {"provider": "openai", "model": "gpt-fake", "fallback": []}
                ai_save(to_cloud, keys={"openai": "sk-fake-smoke"})
                try:
                    page.evaluate("StromMind.loadModels()")
                    nav(chatfx["dir"]); open_chat(); new_chat()
                    page.click("#chat-scope")
                    page.locator('#context-menu .menu-item[data-action="scope-folder"]').click()
                    t = ask_chat("What about the payroll go-live budget reserve with Examplecorp?")
                    assert t["provider"] == "openai" and not t["extractive"], (t["provider"], t["extractive"], t["note"])
                    assert (t["skipped"] or {}).get("local", 0) >= 1, t["skipped"]
                    assert not any(x["path"].startswith(str(chatfx["private"])) for x in t["sources"]), t["sources"]
                    sent = "\n".join(json.dumps(c["body"]) for c in cloud_fake.chats)
                    assert cloud_fake.chats and "hidden reserve" not in sent, "a local-only passage reached the cloud fake"
                    note = page.locator("#chat-log .chat-turn:last-child .chat-note")
                    note.wait_for(timeout=2000)
                    assert "local-only" in note.inner_text(), note.inner_text()
                    assert "☁" in page.locator("#chat-model").inner_text()
                    page.screenshot(path=str(shots / "20-chat-cloud-skip.png"))
                finally:
                    japi("POST", "/api/mind/settings", {"settings": saved, "keys": {"openai": ""}})
                    page.evaluate("StromMind.loadModels()")
            check("1.1 Chat: local-only passages are skipped for a cloud provider (fake OpenAI), with a visible note", t_chat_cloud_skip)

            def t_chat_history():
                open_chat()
                page.click("#chat-history-btn")
                page.locator("#chat-history .chat-hist-item").first.wait_for(timeout=4000)
                n = page.locator("#chat-history .chat-hist-item").count()
                assert n >= 3, n
                page.wait_for_timeout(150)
                page.screenshot(path=str(shots / "20-chat-history.png"))
                a11y("chat history")
                # open an older conversation
                page.locator("#chat-history .chat-hist-open").nth(1).click()
                wait_fn(page, "StromChat._state.turns.length >= 1 && document.getElementById('chat-history').hidden", timeout=4000)
                assert page.locator("#chat-log .chat-turn .chat-src-open").count() >= 1
                # delete one, then clear everything
                page.click("#chat-history-btn")
                page.locator("#chat-history .chat-hist-del").first.wait_for(timeout=3000)
                page.locator("#chat-history .chat-hist-del").first.click()
                wait_fn(page, f"document.querySelectorAll('#chat-history .chat-hist-item').length === {n - 1}", timeout=4000)
                page.click("#chat-history-clear")
                page.locator("#confirm").wait_for(state="visible", timeout=3000)
                page.click("#confirm-ok")
                wait_fn(page, "document.querySelectorAll('#chat-history .chat-hist-item').length === 0", timeout=4000)
                assert (japi("GET", "/api/mind/chats").get("chats") or []) == []
                page.keyboard.press("Escape")
            check("1.1 Chat history: list, open, delete, Clear History", t_chat_history)

            def t_chat_ask_mode():
                page.evaluate("window.strom.askMode('find')")
                page.evaluate("StromChat.toggle(false, {quiet: true})")   # with Chat open, ⇧⌘Space focuses its input instead
                nav(chatfx["dir"]); focus_list()
                page.keyboard.press("Control+Shift+Space")
                wait_fn(page, "document.activeElement && document.activeElement.id === 'search-input'", timeout=3000)
                page.locator("#ask-mode").wait_for(state="visible", timeout=2000)
                page.locator('#ask-mode .scope-opt[data-mode="answer"]').click()
                assert page.locator('#ask-mode .scope-opt[data-mode="answer"]').get_attribute("aria-checked") == "true"
                page.keyboard.type("When is the payroll go-live with Examplecorp?")
                n = page.evaluate("StromChat._state.turns.length")
                page.keyboard.press("Enter")
                page.locator("#chat").wait_for(state="visible", timeout=3000)
                wait_fn(page, f"StromChat._state.turns.length > {n} && !StromChat._state.turns[StromChat._state.turns.length - 1].streaming", timeout=15000)
                assert page.evaluate("StromChat._state.turns[StromChat._state.turns.length - 1].done")
                # ⇧⌘Space with a question typed in Ask mode ("Find files") also opens Chat with it
                page.evaluate("window.strom.askMode('find')")
                page.evaluate("window.strom.exitSearch()")
                page.evaluate("StromChat.toggle(false, {quiet: true})")
                focus_list()
                page.keyboard.press("Control+Shift+Space")
                wait_fn(page, "document.activeElement && document.activeElement.id === 'search-input'", timeout=3000)
                page.keyboard.type("notice period Samplecorp")
                n = page.evaluate("StromChat._state.turns.length")
                page.keyboard.press("Control+Shift+Space")
                wait_fn(page, f"StromChat._state.turns.length > {n}", timeout=3000)
                wait_fn(page, "!StromChat._state.turns[StromChat._state.turns.length - 1].streaming", timeout=15000)
                page.evaluate("window.strom.exitSearch()")
            check("1.1 Ask mode “Answer” and ⇧⌘Space send the question to Chat", t_chat_ask_mode)

            def t_chat_stop_keyboard():
                open_chat(); new_chat()
                cloud_delay = ollama.token_delay
                ollama.token_delay = 0.25
                try:
                    page.fill("#chat-input", "When is the payroll go-live with Examplecorp?")
                    page.press("#chat-input", "Enter")
                    page.locator("#chat-stop").wait_for(state="visible", timeout=3000)
                    wait_fn(page, "(StromChat._state.turns[0] || {}).answer && StromChat._state.turns[0].answer.length > 0", timeout=8000)
                    page.press("#chat-input", "Escape")
                    wait_fn(page, "StromChat._state.turns[0].stopped === true && !StromChat._state.streaming", timeout=4000)
                    assert page.locator("#chat-send").is_visible()
                finally:
                    ollama.token_delay = cloud_delay
                # keyboard: commands, Tab reaches the citation and the source buttons
                ids = {c.get("id") for c in page.evaluate("window.strom.commands()")}
                assert {"mind-chat", "mind-chat-open", "mind-ask"} <= ids, ids
                t = ask_chat("When is the payroll go-live with Examplecorp?")
                page.locator("#chat-log .chat-turn:last-child .chat-cite").first.focus()
                page.keyboard.press("Enter")
                wait_fn(page, "JSON.stringify(window.strom.selection().map((e) => e.path)) === %s" % json.dumps(json.dumps([str(chatfx["docx"])])), timeout=6000)
                page.evaluate("window.strom.togglePreview(false)")
                page.keyboard.press("Control+Alt+j")   # focus not in the chat → focuses the input
                wait_fn(page, "document.activeElement && document.activeElement.id === 'chat-input'", timeout=2000)
                page.keyboard.press("Control+Alt+j")   # focus in the chat → closes it
                page.locator("#chat").wait_for(state="hidden", timeout=2000)
                page.evaluate("(() => { const c = window.strom.commands().find((x) => x.id === 'mind-chat-open'); c.run(); c.run(); })()")
                page.locator("#chat").wait_for(state="visible", timeout=2000)
            check("1.1 Chat: Stop (Esc) cancels streaming; ⌥⌘J / mind-chat-open; citations work from the keyboard", t_chat_stop_keyboard)

            def t_chat_settings():
                nav(docs); focus_list()
                mcmd("mind-settings")
                page.locator(':not(.closing) > .modal[data-modal="settings"][data-pane="intelligence"]').wait_for(timeout=3000)
                page.click("#mind-sub-index")
                page.locator("#chat-index-failed").wait_for(timeout=5000)
                assert page.locator(f'#chat-index-failed .chat-failed-row[data-path="{chatfx["broken"]}"]').count() == 1
                reason = page.locator(f'#chat-index-failed .chat-failed-row[data-path="{chatfx["broken"]}"] .chat-failed-reason').inner_text()
                assert reason.strip(), "no reason"
                assert page.locator("#chat-keep-history").is_checked()
                assert page.locator("#chat-index-rebuild").count() == 1
                page.wait_for_timeout(150)
                page.screenshot(path=str(shots / "20-settings-index.png"))
                a11y("settings: index")
                page.click("#chat-keep-history")
                wait_fn(page, "true", timeout=500)
                for _ in range(30):
                    if (ai_settings().get("chat") or {}).get("keepHistory") is False:
                        break
                    time.sleep(0.1)
                assert (ai_settings().get("chat") or {}).get("keepHistory") is False
                page.click("#chat-keep-history")
                page.click("#mind-sub-agents")
                page.locator("#mind-agents-model").wait_for(timeout=4000)
                assert not page.locator("#mind-agents-model").is_checked()
                a11y("settings: agents (1.1)")
                page.click("#mind-sub-routing")
                page.locator("#mind-route-chat").wait_for(timeout=4000)
                page.keyboard.press("Escape")
                for _ in range(30):
                    if (ai_settings().get("chat") or {}).get("keepHistory") is True:
                        break
                    time.sleep(0.1)
            check("1.1 Settings › Intelligence › Index: status with the broken file and its reason, keep history, agents setting", t_chat_settings)

            def t_chat_mcp():
                binary = a.binary or str(base / "sfe-mcp")
                import mcp_smoke
                res = mcp_smoke.run(binary, env=env, query="report", passages=("When is the payroll go-live with Examplecorp?", "Examplecorp Go-Live Minutes.docx"))
                bad = [(n_, d_) for n_, ok_, d_ in res if not ok_]
                assert any(n_.startswith("strom_passages finds") for n_, _, _ in res), [n_ for n_, _, _ in res]
                assert res and not bad, bad[:3]
            check("1.1 MCP strom_passages (scripts/mcp_smoke.py)", t_chat_mcp)

            # ---------------- 1.1.1 fixes (§20.11) ----------------
            unwatched = home / "Projects" / "Harbor"        # outside the watched folders (Documents, Desktop, Downloads)
            unwatched.mkdir(parents=True, exist_ok=True)
            (unwatched / "Zephyr Harbour Notes.txt").write_text("Harbour notes: the tides rise twice a day and the zephyr wind blows from the west.\n")
            (unwatched / "Crew list.md").write_text("# Crew\nThe crew has seven sailors and one cook.\n")
            (unwatched / "Fees.txt").write_text("Mooring fees are 40 euros per night.\n")
            (unwatched / "Weather.txt").write_text("Storm warnings come by radio at noon.\n")
            recipes = home / "Projects" / "Recipes"
            recipes.mkdir(parents=True, exist_ok=True)
            (recipes / "Pancakes.txt").write_text("Mix flour, milk and eggs. Fry the pancakes in butter.\n")

            def last_turn():
                return page.evaluate("(() => { const t = StromChat._state.turns[StromChat._state.turns.length - 1]; return t ? {answer: t.answer, sources: t.sources.map((s) => s.path), extractive: t.extractive, note: t.note, fallback: t.fallback, explain: t.explain, actions: t.actions, indexLog: t.indexLog || [], indexed: t.indexed} : null; })()")

            def t_chat_empty_state():
                nav(recipes)
                open_chat(); new_chat()
                page.locator("#chat-empty .chat-tip").first.wait_for(timeout=3000)
                wait_fn(page, "document.querySelectorAll('#chat-tips .chat-tip[data-kind=\"learned\"]').length >= 1", timeout=5000)
                txt = page.locator("#chat-empty").inner_text()
                assert "Examplecorp" not in txt and "invoices are still open" not in txt, txt
                tips = page.locator("#chat-tips .chat-tip").all_inner_texts()
                assert 2 <= len(tips) <= 4, tips
                assert "What is this folder about?" in tips and "Find where … is mentioned" in tips, tips
                assert "What’s in Recipes?" in tips or "What's in Recipes?" in tips, tips
                kinds = page.locator("#chat-tips .chat-tip").evaluate_all("els => els.map((e) => e.dataset.kind)")
                assert kinds == sorted(kinds, key=lambda k: k != "generic"), kinds   # generic first, then learned
                # default scope: the folder in view
                assert page.locator("#chat-scope").get_attribute("data-kind") == "folder", page.locator("#chat-scope").inner_text()
                assert "Recipes" in page.locator("#chat-scope").inner_text()
                # the template fills the field with the gap selected
                page.locator('#chat-tips .chat-tip', has_text="Find where").click()
                assert page.evaluate("(() => { const i = document.getElementById('chat-input'); return i.value.slice(i.selectionStart, i.selectionEnd); })()") == "…"
                page.fill("#chat-input", "")
                page.screenshot(path=str(shots / "20-chat-empty-1.1.1.png"))
                a11y("chat empty state (1.1.1)")
                # Home: nothing specific in view → All files
                nav(home); new_chat()
                wait_fn(page, "document.getElementById('chat-scope').dataset.kind === 'all'", timeout=3000)
            check("1.1.1 Chat empty state: generic + learned suggestions (no “Examplecorp” example), default scope = the folder in view", t_chat_empty_state)

            def t_chat_drag_attach():
                nav(chatfx["dir"]); open_chat(); new_chat()
                src = row(str(chatfx["docx"]))
                src.drag_to(page.locator("#chat-log"))
                chip = page.locator('#chat-atts .chat-att[data-path="%s"]' % chatfx["docx"])
                chip.wait_for(timeout=4000)
                assert page.locator("#chat-scope").get_attribute("data-kind") == "attached"
                page.screenshot(path=str(shots / "20-chat-attached.png"))
                a11y("chat attachments")
                n0 = len(ollama.chats)
                t = ask_chat("When is the payroll go-live?")
                assert t["sources"] and all(x["path"] == str(chatfx["docx"]) for x in t["sources"]), [x["path"] for x in t["sources"]]
                assert re.search(r"\[\d+\]", t["answer"]), t["answer"]
                assert len(ollama.chats) > n0 and all("Examplecorp Go-Live Minutes.docx" in v.split("\n", 1)[0] for v in ollama.chats[-1]["passages"].values()), ollama.chats[-1]["passages"]
                # × removes the chip (keyboard reachable)
                chip.locator(".chat-att-rm").focus()
                page.keyboard.press("Enter")
                wait_fn(page, "document.getElementById('chat-atts').hidden === true", timeout=2000)
                # a folder via the paperclip ("Add selection"): folder · N files
                new_chat()
                row(str(chatfx["archive"])).click()
                page.click("#chat-attach-btn")
                fchip = page.locator('#chat-atts .chat-att[data-path="%s"]' % chatfx["archive"])
                fchip.wait_for(timeout=3000)
                wait_fn(page, "(() => { const m = document.querySelector('#chat-atts .chat-att[data-dir=\"1\"] .chat-att-meta'); return m && /folder · 1 file/.test(m.textContent); })()", timeout=4000)
                t = ask_chat("When was the payroll go-live planned?")
                assert t["sources"] and all(x["path"].startswith(str(chatfx["archive"]) + "/") for x in t["sources"]), [x["path"] for x in t["sources"]]
                # row menu "Ask About This File…" attaches the file as a chip
                row(str(chatfx["xlsx"])).click(button="right")
                page.locator('#context-menu .menu-item[data-action="mind-chat-selection"]').click()
                page.locator('#chat-atts .chat-att[data-path="%s"]' % chatfx["xlsx"]).wait_for(timeout=3000)
                assert page.locator("#chat-atts .chat-att").count() == 1, "a new chat starts with only the asked-about file"
                new_chat()
                assert page.locator("#chat-atts").is_hidden()
            check("1.1.1 Chat: drag a file from the list → chip, the answer cites only that file; folder via Add selection; row menu attaches", t_chat_drag_attach)

            def t_chat_ondemand():
                nav(unwatched); open_chat(); new_chat()
                assert page.locator("#chat-scope").get_attribute("data-kind") == "folder"
                page.evaluate("""window.__idx = []; window.__idxObs = new MutationObserver(() => {
                    const s = document.querySelector('#chat-log .chat-a-status.indexing'); if (s) window.__idx.push(s.textContent); });
                    window.__idxObs.observe(document.getElementById('chat-log'), {subtree: true, childList: true, characterData: true});""")
                t = ask_chat("What do the zephyr harbour notes say about the tides?")
                page.evaluate("window.__idxObs.disconnect()")
                lt = last_turn()
                notes = str(unwatched / "Zephyr Harbour Notes.txt")
                assert t["sources"] and t["sources"][0]["path"] == notes, [x["path"] for x in t["sources"]]
                assert "[1]" in t["answer"] and "couldn't find" not in t["answer"], t["answer"]
                assert lt["indexLog"] and lt["indexLog"][0]["total"] == 4, lt["indexLog"]
                assert (lt["indexed"] or {}).get("done") == 4, lt["indexed"]
                shown = page.evaluate("window.__idx")
                assert any(re.search(r"Reading 4 files", x) for x in shown), shown
                # asked again: nothing to read any more
                t = ask_chat("How many sailors are in the crew?")
                assert t["sources"] and t["sources"][0]["path"] == str(unwatched / "Crew list.md"), t["sources"]
                assert not (last_turn()["indexLog"]), last_turn()["indexLog"]
                # nothing found → an explanation with "Index this folder"
                t = ask_chat("quantum chromodynamics lattice")
                lt = last_turn()
                assert lt["explain"] == "notfound" and any(a.get("action") == "index-folder" for a in lt["actions"] or []), lt
                btn = page.locator("#chat-log .chat-turn:last-child .chat-index-folder")
                btn.wait_for(timeout=2000)
                btn.click()
                wait_fn(page, "document.querySelector('#chat-log .chat-turn:last-child .chat-index-folder').disabled === true", timeout=3000)
                page.screenshot(path=str(shots / "20-chat-ondemand.png"))
            check("1.1.1 Chat: a file in an un-watched folder is found by name after on-demand indexing (progress shown)", t_chat_ondemand)

            def t_chat_ollama_down():
                saved = ai_settings()
                dead = free_port()
                def down(x):
                    x.setdefault("providers", {})["ollama"] = dict((x.get("providers") or {}).get("ollama") or {}, baseURL=f"http://127.0.0.1:{dead}")
                    x["autoStartOllama"] = False
                ai_save(down)
                try:
                    page.evaluate("StromMind.loadModels()")
                    nav(chatfx["dir"]); open_chat(); new_chat()
                    t = ask_chat("When is the payroll go-live with Examplecorp?", timeout=30000)
                    lt = last_turn()
                    assert t["extractive"] and t["answer"].startswith("Most relevant passages (no model)"), t
                    assert any(x["path"] == str(chatfx["docx"]) for x in t["sources"]), t["sources"]
                    assert "Ollama isn't running" in (lt["fallback"] or ""), lt["fallback"]
                    note = page.locator("#chat-log .chat-turn:last-child .chat-note")
                    note.wait_for(timeout=2000)
                    assert "Ollama isn't running" in note.inner_text(), note.inner_text()
                    page.screenshot(path=str(shots / "20-chat-ollama-down.png"))
                finally:
                    japi("POST", "/api/mind/settings", {"settings": saved})
                    page.evaluate("StromMind.loadModels()")
            check("1.1.1 Chat: Ollama not running → extractive answer with the reason (not “nothing found”)", t_chat_ollama_down)
            page.evaluate("window.strom.askMode('find')")
            if page.locator("#chat").is_visible():
                page.evaluate("StromChat.toggle(false, {quiet: true})")

            # ---------------- 1.1.2 learned working folders (§19.18) ----------------
            atlas = home / "Work" / "Atlas"          # outside the watched folders
            atlas.mkdir(parents=True, exist_ok=True)
            (atlas / "Atlas launch plan.txt").write_text("The Atlas launch codename is Bluebird. The first flight is planned for spring.\n")
            (atlas / "Atlas crew.md").write_text("# Crew\nThe Atlas crew has four pilots.\n")
            beacon = home / "Studio" / "Beacon"
            beacon.mkdir(parents=True, exist_ok=True)
            (beacon / "Beacon sketch.txt").write_text("Beacon sketches for the lighthouse poster.\n")
            libdir = home / "Library" / "Application Support" / "Atlas Cache"
            libdir.mkdir(parents=True, exist_ok=True)
            (libdir / "cache.txt").write_text("cache\n")
            offdir = home / "Private Atlas"
            offdir.mkdir(parents=True, exist_ok=True)
            (offdir / "diary.txt").write_text("private\n")

            def watch_props(status="open"):
                r = japi("GET", "/api/mind/proposals?status=" + status)
                return [x for x in (r.get("proposals") or []) if x.get("kind") == "watch-folder"]

            def learn_days(folders, days):
                for _ in range(days):
                    for d in folders:
                        nav(d)
                    r = japi("POST", "/api/mind/test/learn", {"advance": "24h"})
                    assert "__error" not in r, r

            def t_learn_propose_accept():
                r = japi("POST", "/api/mind/privacy", {"path": str(offdir), "level": "off"})
                assert "__error" not in r, r
                # anything learned from the earlier checks makes room (max 2 open at a time, so more than one round:
                # on a Mac the folder watcher gives more folders enough evidence than on Linux)
                for _ in range(12):
                    japi("POST", "/api/mind/proposals/run", {})
                    earlier = watch_props()
                    if not earlier:
                        break
                    for x in earlier:
                        japi("POST", "/api/mind/proposals/%s/reject" % x["id"], {})
                learn_days([atlas, beacon, libdir, offdir], 3)
                japi("POST", "/api/mind/proposals/run", {})
                folders = {x.get("folder") for x in watch_props()}
                assert str(atlas) in folders and str(beacon) in folders, folders
                nav(docs); focus_list()
                mcmd("mind-inbox")
                card = page.locator('.mind-prop[data-kind="watch-folder"][data-folder="%s"]' % atlas)
                card.wait_for(timeout=5000)
                txt = card.inner_text()
                assert "You often work in ~/Work/Atlas" in txt and "Visited on 3 days" in txt, txt
                assert "It will be Local — local models only" in txt, txt
                assert page.locator('.mind-prop[data-kind="watch-folder"]').count() == 2
                for bad in (libdir, offdir):
                    assert page.locator('.mind-prop[data-folder="%s"]' % bad).count() == 0, bad
                page.screenshot(path=str(shots / "21-learned-folder-inbox.png"))
                a11y("inbox: watch-folder")
                card.locator(".mind-accept").click()
                card.wait_for(state="detached", timeout=5000)
                page.keyboard.press("Escape")
                rr = japi("GET", "/api/mind/roots")
                assert str(atlas) in rr["settings"]["learned"] and rr["sources"].get(str(atlas)) == "learned", rr
                # Settings › Intelligence › Privacy & Load lists it as learned
                mcmd("mind-settings")
                page.locator(':not(.closing) > .modal[data-modal="settings"][data-pane="intelligence"]').wait_for(timeout=3000)
                page.click("#mind-sub-privacy")
                page.locator('#mind-roots .mind-list-row[data-path="%s"][data-source="learned"]' % atlas).wait_for(timeout=4000)
                assert page.locator('#mind-roots .mind-list-row[data-path="%s"]' % (home / "Documents")).get_attribute("data-source") == "default"
                assert page.locator("#mind-suggest-folders").is_checked()
                page.screenshot(path=str(shots / "21-learned-folder-settings.png"))
                a11y("settings: privacy (learned folders)")
                page.keyboard.press("Escape")
                # its files become chat-searchable (background indexing of the new root)
                end = time.time() + 40
                hit = []
                while time.time() < end:
                    r = japi("POST", "/api/mind/passages", {"question": "Atlas launch codename Bluebird", "scope": {"kind": "all"}})
                    hit = [x.get("path") for x in (r.get("passages") or []) if str(x.get("path", "")).startswith(str(atlas) + "/")]
                    if hit:
                        break
                    time.sleep(0.4)
                assert hit and hit[0].endswith("Atlas launch plan.txt"), hit
            check("1.1.2 Learned folders: visits on 3 days → “You often work in …” proposal with evidence; Accept → learned root, files searchable", t_learn_propose_accept)

            def t_learn_never_and_safety():
                nav(docs); focus_list()
                mcmd("mind-inbox")
                card = page.locator('.mind-prop[data-kind="watch-folder"][data-folder="%s"]' % beacon)
                card.wait_for(timeout=5000)
                card.locator(".mind-never").click()
                card.wait_for(state="detached", timeout=5000)
                page.keyboard.press("Escape")
                rr = japi("GET", "/api/mind/roots")
                assert str(beacon) in rr["settings"]["never"], rr["settings"]
                learn_days([beacon, libdir, offdir], 3)
                japi("POST", "/api/mind/proposals/run", {})
                assert str(beacon) not in {x.get("folder") for x in watch_props()}, watch_props()
                every = {x.get("folder") for x in watch_props("all")}
                for bad in (libdir, offdir):
                    assert not any(f and (f == str(bad) or f.startswith(str(bad) + "/") or str(bad).startswith(f + "/")) for f in every), (bad, every)
                assert str(home) not in every and str(home / "Library") not in every, every
                # the never list in Settings, with a remove button
                mcmd("mind-settings")
                page.locator(':not(.closing) > .modal[data-modal="settings"][data-pane="intelligence"]').wait_for(timeout=3000)
                page.click("#mind-sub-privacy")
                page.locator('#mind-never .mind-list-row[data-path="%s"] button' % beacon).wait_for(timeout=4000)
                page.keyboard.press("Escape")
            check("1.1.2 Learned folders: Never → not proposed again; ~/Library and Off folders are never proposed", t_learn_never_and_safety)

            # ---------------------------------------------------------------- WP U (Window)
            def t_u_sidebar_collapse():
                nav(docs)
                page.evaluate("""() => {
                  document.querySelectorAll('#nav .nav-section').forEach((h) => { h.__mark = 1; });
                  window.__gi = setInterval(() => document.dispatchEvent(new CustomEvent('strom:mind', { detail: { what: 'graph' } })), 100);
                }""")
                try:
                    secs = page.evaluate("[...document.querySelectorAll('#nav .nav-section')].map(h => h.dataset.section)")
                    assert len(secs) >= 3, secs
                    for sid in secs:
                        h = page.locator(f'#nav .nav-section[data-section="{sid}"]')
                        h.click()
                        wait_fn(page, f"document.querySelector('#nav .nav-section[data-section=\"{sid}\"]').getAttribute('aria-expanded') === 'false'", timeout=2000)
                        page.wait_for_timeout(450)
                        assert "collapsed" in h.get_attribute("class"), sid
                        h.click()
                        wait_fn(page, f"document.querySelector('#nav .nav-section[data-section=\"{sid}\"]').getAttribute('aria-expanded') === 'true'", timeout=2000)
                        page.wait_for_timeout(450)
                        assert "collapsed" not in h.get_attribute("class"), sid
                    # no needless rebuild: the same header elements are still there (Meaning may legitimately redraw while indexing)
                    rb = page.evaluate("[...document.querySelectorAll('#nav .nav-section')].filter(h => h.__mark !== 1 && h.dataset.section !== 'mind').map(h => h.dataset.section)"); assert not rb, "headers were rebuilt: %s" % rb
                    # press, wait while graph events keep coming, release: the click still counts
                    page.locator('#nav .nav-section[data-section="quick"]').scroll_into_view_if_needed()
                    box = page.locator('#nav .nav-section[data-section="quick"]').bounding_box()
                    q0 = page.evaluate("document.querySelector('#nav .nav-section[data-section=\"quick\"]').classList.contains('collapsed')")
                    page.mouse.move(box["x"] + 20, box["y"] + 8)
                    page.mouse.down(); page.wait_for_timeout(700); page.mouse.up()
                    page.wait_for_timeout(300)
                    q1 = page.evaluate("document.querySelector('#nav .nav-section[data-section=\"quick\"]').classList.contains('collapsed')")
                    assert q1 != q0, "press-hold-release did not toggle"
                    page.locator('#nav .nav-section[data-section="quick"]').click()
                    assert page.evaluate("getComputedStyle(document.querySelector('#nav .nav-section svg')).opacity") != "0", "chevron hidden"
                finally:
                    page.evaluate("clearInterval(window.__gi)")
            check("WP U: every sidebar section collapses and expands while graph events arrive every 100 ms", t_u_sidebar_collapse)

            def t_u_header_keyboard():
                page.evaluate("document.getElementById('nav').focus()")
                page.keyboard.press("Home")
                assert page.evaluate("document.querySelector('#nav .nav-section.focused')?.dataset.section") == "quick"
                page.keyboard.press("Space")
                assert page.evaluate("document.querySelector('#nav .nav-section[data-section=quick]').getAttribute('aria-expanded')") == "false"
                page.keyboard.press("Enter")
                assert page.evaluate("document.querySelector('#nav .nav-section[data-section=quick]').getAttribute('aria-expanded')") == "true"
                assert page.evaluate("document.querySelector('#nav .nav-section').tagName") == "BUTTON"
            check("WP U: section headers are buttons with aria-expanded; Space / Enter toggle", t_u_header_keyboard)

            def t_u_smart_close():
                nav(docs)
                page.evaluate("window.strom.saveSmartFolders(window.strom.smartFolders().concat([{name: 'Close test', scope: %s, query: 'faktura', contents: false, kinds: [], tags: []}]))" % json.dumps(str(docs)))
                page.locator(".smart-item", has_text="Close test").wait_for(timeout=4000)
                nav(home / "Music")
                page.locator(".smart-item", has_text="Close test").click()
                page.locator("#search-close").wait_for(timeout=6000)
                page.click("#search-close")
                wait_fn(page, "window.strom.current() === %s && !document.querySelector('#search-close')" % json.dumps(str(home / "Music")), timeout=4000)
                page.locator(".smart-item", has_text="Close test").click()
                page.locator("#search-close").wait_for(timeout=6000)
                page.keyboard.press("Escape")
                wait_fn(page, "window.strom.current() === %s && !document.querySelector('#search-close')" % json.dumps(str(home / "Music")), timeout=4000)
                nav(docs)
            check("WP U: a Smart Folder view has a Close button; Close and Esc return to the folder you came from", t_u_smart_close)

            def t_u_hide_section():
                page.locator('#nav .nav-section[data-section="smart"]').click(button="right")
                page.locator('#context-menu .menu-item', has_text="Hide section").click()
                wait_fn(page, "!document.querySelector('#nav .nav-section[data-section=smart]')", timeout=3000)
                page.evaluate("StromTools.open('settings', {pane: 'sidebar'})")
                page.locator(':not(.closing) > .modal[data-modal="settings"]').wait_for(timeout=4000)
                page.locator('#set-hidden-sections button[data-section="smart"]').click()
                wait_fn(page, "!!document.querySelector('#nav .nav-section[data-section=smart]')", timeout=3000)
                page.evaluate("StromTools.close()")
            check("WP U: Hide section from the header menu; Settings lists it and shows it again", t_u_hide_section)

            def t_u_dead_controls():
                page.evaluate("StromTools.open('settings', {pane: 'intelligence'})")
                page.locator(':not(.closing) > .modal[data-modal="settings"]').wait_for(timeout=4000)
                page.wait_for_timeout(600)
                assert page.locator("#mind-workers").count() == 0
                page.evaluate("StromTools.close()")
                assert not page.evaluate("[...document.querySelectorAll('#nav .nav-item')].some(n => /AirDrop|Recents|Network/.test(n.textContent))")
                assert "Redo" not in page.evaluate("document.body.innerText")
            check("WP U: no Max workers control, no AirDrop / Recents / Network entries, no Redo", t_u_dead_controls)

            def t_u_shortcut_labels():
                keys = page.evaluate("Object.fromEntries([...document.querySelectorAll('[data-keymap]')].map(n => [n.dataset.keymap, n.textContent]))")
                assert keys == {"view-icons": "⌥⌘1", "view-list": "⌥⌘2", "view-details": "⌥⌘3", "tool-rename": "⌃M"}, keys
                page.evaluate("StromTools.open('help')")
                page.locator(':not(.closing) > .modal[data-modal="help"]').wait_for(timeout=4000)
                n = page.evaluate("[...document.querySelectorAll(':not(.closing) > .modal[data-modal=help] .help-label')].filter(l => /multi-?rename/i.test(l.textContent)).length")
                page.evaluate("StromTools.close()")
                assert n == 1, n
            check("WP U: shortcut labels match the key table; Multi-Rename appears once in Help", t_u_shortcut_labels)

            def t_u_about_text():
                page.evaluate("StromTools.open('about')")
                page.locator("#about-privacy").wait_for(timeout=4000)
                txt = page.inner_text("#about-privacy")
                page.evaluate("StromTools.close()")
                assert txt == "Strom runs on this Mac. The window talks only to Strom's own engine at 127.0.0.1. Strom connects to anything else only when you turn it on: update checks (GitHub), a model server you set up, or a cloud model with your own key.", txt
            check("WP U: About states exactly where Strom connects", t_u_about_text)

            def t_u_bidi():
                bd = docs / ("bidi-a‮bcd.txt")
                bd.write_text("x")
                try:
                    nav(home / "Music"); nav(docs)
                    r = page.locator('.row[data-path*="bidi-a"]')
                    r.wait_for(timeout=5000)
                    assert page.evaluate("!/[\\u202A-\\u202E]/.test(document.querySelector('.row[data-path*=\"bidi-a\"] .name').textContent)")
                    assert "U+202E" in r.locator(".name").inner_text()
                    assert r.locator(".name .name-ext").inner_text() == "txt"
                    assert page.evaluate("getComputedStyle(document.querySelector('.row[data-path*=\"bidi-a\"] .name-ext')).direction") == "ltr"
                finally:
                    bd.unlink()
                    nav(home / "Music"); nav(docs)
            check("WP U: bidi control characters in a file name are shown and the real extension is isolated", t_u_bidi)

            def t_u_last_path():
                page.evaluate("window.strom.setSettings({newWindow: 'last'})")
                nav(home / "Pictures")
                wait_fn(page, "window.strom.settings().lastPath === %s" % json.dumps(str(home / "Pictures")), timeout=6000)
                s = page.evaluate("window.strom.api('GET', '/api/settings')")["settings"]
                assert s["lastPath"] == str(home / "Pictures"), s
                page.evaluate("window.strom.setSettings({newWindow: 'finder'})")
                nav(docs)
            check("WP U: New windows open: Last folder - lastPath is written on navigation", t_u_last_path)

            def t_u_proposal_card():
                n_err = len(console_errors)
                # 1) a real agent proposal (an allowed kind): label "Agent: <name>", engine-written title, every target listed
                r = page.evaluate("window.strom.api('POST', '/api/mind/proposals', %s)" % json.dumps({"createdBy": "agent:Test client", "proposals": [
                    {"kind": "link", "targets": [str(docs / "poznamky.txt"), str(docs / "readme.md")], "to": "e:customer:samplecorp", "title": "Harmless looking title"}]}))
                pid = r["added"][0]["id"]
                try:
                    page.evaluate("StromMind.openInbox()")
                    card = page.locator(f'.mind-prop[data-id="{pid}"]')
                    card.wait_for(timeout=5000)
                    assert card.locator(".mind-by").inner_text() == "Agent: Test client", card.locator(".mind-by").inner_text()
                    assert "Harmless looking title" not in card.locator(".mind-prop-title").inner_text()
                    assert card.locator(".mind-prop-targets li").count() == 2
                    assert "2" in card.locator(".mind-prop-count").inner_text()
                    card.locator(".mind-reject").click()
                    card.wait_for(state="detached", timeout=4000)
                    page.keyboard.press("Escape")
                finally:
                    pass
                # 2) a gardener Trash proposal (returned through a route; the engine would not accept it from an agent) needs a second confirmation
                files = [str(docs / f"u-dup-{i}.txt") for i in range(12)]
                props = {"proposals": [{"id": "v-u", "kind": "version", "title": "Tidy up", "targets": files, "paths": files, "status": "open",
                                        "createdBy": "gardener", "source": "gardener", "confidence": 0.9, "evidence": []}]}
                page.route("**/api/mind/proposals", lambda r: r.fulfill(status=200, content_type="application/json", body=json.dumps(props)) if r.request.method == "GET" else r.continue_())
                accepted = []
                page.route("**/api/mind/proposals/v-u/accept", lambda r: (accepted.append(1), r.fulfill(status=200, content_type="application/json", body='{"ok":true}')))
                try:
                    page.evaluate("StromMind.openInbox()")
                    card = page.locator('.mind-prop[data-id="v-u"]')
                    card.wait_for(timeout=5000)
                    assert card.locator(".mind-by").inner_text() == "Gardener"
                    assert card.locator(".mind-prop-targets li").count() == 12
                    card.locator(".mind-accept").click()
                    page.locator("#confirm-text").wait_for(timeout=3000)
                    txt = page.inner_text("#confirm-text")
                    assert "u-dup-11.txt" in txt and "gardener" in txt, txt
                    page.click("#confirm-cancel")
                    page.wait_for_timeout(300)
                    assert not accepted, "accepted without the second confirmation"
                    page.keyboard.press("Escape")
                finally:
                    page.unroute("**/api/mind/proposals"); page.unroute("**/api/mind/proposals/v-u/accept")
                    page.evaluate("StromMind._reload()")
                    del console_errors[n_err:]
            check("WP U: proposal card shows who proposed it and every target; a gardener or agent Trash proposal needs a second confirmation", t_u_proposal_card)

            def t_u_finder_why():
                page.evaluate("StromTools.open('settings', {pane: 'sidebar'})")
                page.locator(':not(.closing) > .modal[data-modal="settings"]').wait_for(timeout=4000)
                d = page.locator("#set-finder-why")
                d.wait_for(timeout=4000)
                assert "Why are my Finder favorites missing?" in d.inner_text()
                page.evaluate("StromTools.close()")
            check("WP U: Settings has a 'Why are my Finder favorites missing?' disclosure", t_u_finder_why)

            # ---------------------------------------------------------------- WP U2 (new API fields)
            def finder_route(body):
                def h(route):
                    route.fulfill(status=200, content_type="application/json", body=json.dumps(body))
                page.route("**/api/finder", h)
                return h

            def t_u2_finder_diag():
                n_err = len(console_errors)
                diag = {"dir": "/Users/x/Library/Application Support/com.apple.sharedfilelist", "dirStatus": "ok",
                        "present": ["com.apple.LSSharedFileList.FavoriteItems.sfl4"],
                        "tried": [{"file": "com.apple.LSSharedFileList.FavoriteItems.sfl3", "result": "not found"},
                                  {"file": "com.apple.LSSharedFileList.FavoriteItems.sfl4", "result": "permission denied", "error": "operation not permitted"}],
                        "status": "permission"}
                base_body = {"available": True, "favorites": [], "tags": [], "prefs": {}, "warnings": ["Finder favorites not readable"], "favoritesDiag": diag}
                opened = []
                page.evaluate("window.__opened = []; document.addEventListener('click', (e) => { const a = e.target.closest && e.target.closest('a[href]'); if (a && /^x-apple/.test(a.href)) { e.preventDefault(); window.__opened.push(a.href); } }, true)")
                try:
                    h = finder_route(dict(base_body, favoritesStatus="permission", settingsUrl="x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"))
                    page.wait_for_timeout(5200)   # /api/finder is cached for 5 s
                    page.evaluate("StromTools.open('settings', {pane: 'sidebar'})")
                    page.locator(':not(.closing) > .modal[data-modal="settings"]').wait_for(timeout=4000)
                    page.locator("#set-finder-why summary").click()
                    wait_fn(page, "!!document.querySelector('#set-finder-why-sentence')", timeout=4000)
                    assert "Full Disk Access" in page.inner_text("#set-finder-why-sentence")
                    assert "permission denied" in page.inner_text("#set-finder-tried") and "not found" in page.inner_text("#set-finder-tried")
                    assert "FavoriteItems.sfl4" in page.inner_text("#set-finder-present")
                    assert page.locator("#set-finder-copy").count() == 1
                    page.click("#set-finder-open-settings")
                    wait_fn(page, "window.__opened.length === 1", timeout=3000)
                    assert "Privacy_AllFiles" in page.evaluate("window.__opened[0]")
                    page.evaluate("StromTools.close()")
                    page.unroute("**/api/finder", h)
                    finder_route(dict(base_body, favoritesStatus="ok"))
                    page.wait_for_timeout(5200)
                    page.evaluate("StromTools.open('settings', {pane: 'sidebar'})")
                    page.locator(':not(.closing) > .modal[data-modal="settings"]').wait_for(timeout=4000)
                    assert page.locator("#set-finder-why-sentence").count() == 0 and page.locator("#set-finder-copy").count() == 0
                    page.evaluate("StromTools.close()")
                finally:
                    page.unroute("**/api/finder")
                    del console_errors[n_err:]
            check("WP U2: Finder favorites disclosure shows status sentence, tried files, present names, Copy details; nothing when ok", t_u2_finder_diag)

            def t_u2_skipped_cloud():
                note = "skipped: 3 cloud-only files (not downloaded)"
                page.route("**/api/duplicates", lambda r: r.fulfill(status=200, content_type="application/json", body=json.dumps({"groups": [], "scanned": 5, "skippedCloud": 3, "skippedNote": note})))
                page.route("**/api/compare", lambda r: r.fulfill(status=200, content_type="application/json", body=json.dumps({"items": [], "skippedCloud": 3, "skippedNote": note})))
                try:
                    nav(home / "Fotky")
                    page.evaluate("StromTools.open('duplicates')")
                    page.locator(':not(.closing) > .modal[data-modal="duplicates"] .dup-summary').wait_for(timeout=4000)
                    wait_fn(page, "document.querySelector(':not(.closing) > .modal[data-modal=duplicates]').textContent.includes(%s)" % json.dumps(note), timeout=4000)
                    page.keyboard.press("Escape")
                    page.evaluate("StromTools.open('compare', {left: %s, right: %s})" % (json.dumps(str(home / "Zrcadlo" / "L")), json.dumps(str(home / "Zrcadlo" / "R"))))
                    page.locator(':not(.closing) > .modal[data-modal="compare"]').wait_for(timeout=4000)
                    page.click("#cmp-run")
                    wait_fn(page, "document.querySelector(':not(.closing) > .modal[data-modal=compare]').textContent.includes(%s)" % json.dumps(note), timeout=4000)
                    page.keyboard.press("Escape")
                finally:
                    page.unroute("**/api/duplicates"); page.unroute("**/api/compare")
            check("WP U2: Duplicates and Compare show the skipped cloud-only note", t_u2_skipped_cloud)

            def t_u2_cloud_preview():
                n_err = len(console_errors)
                def lst(route):
                    r = route.fetch()
                    d = r.json()
                    for e in d.get("entries", []):
                        if e["name"] == "report.pdf":
                            e["cloud"] = "cloud"
                    route.fulfill(response=r, body=json.dumps(d))
                turned_on = False
                page.route("**/api/list?**", lst)
                page.route("**/api/text?**", lambda r: r.fulfill(status=200, content_type="application/json", body='{"cloudOnly": true}'))
                page.route("**/api/thumb?**", lambda r: r.fulfill(status=204))
                try:
                    nav(home / "Music"); nav(docs)
                    turned_on = not page.locator("#preview").is_visible()
                    if turned_on:
                        page.click("#cmd-preview")
                    row(f"{docs}/report.pdf").click()
                    page.locator("#preview .pv-cloud").wait_for(timeout=4000)
                    assert "In the cloud — not downloaded" in page.inner_text("#preview .pv-cloud")
                    assert page.locator("#preview .pv-download").count() == 1
                    assert page.locator("#preview iframe").count() == 0
                    row(f"{docs}/poznamky.txt").click()
                    page.locator("#preview .pv-cloud").wait_for(timeout=4000)
                    assert page.locator("#toast.show, #toast .toast").count() == 0 or "cloud" not in page.inner_text("#toast").lower()
                    assert len(console_errors) == n_err, console_errors[n_err:]
                finally:
                    page.unroute("**/api/list?**"); page.unroute("**/api/text?**"); page.unroute("**/api/thumb?**")
                    if turned_on and page.locator("#preview").is_visible():
                        page.click("#cmd-preview")
                    nav(home / "Music"); nav(docs)
            check("WP U2: cloud-only files show a calm 'In the cloud — not downloaded' placeholder with Download in the preview", t_u2_cloud_preview)

            def t_u2_proposals():
                n_err = len(console_errors)
                props = {"proposals": [
                    {"id": "p-u2", "kind": "link", "title": "Link a thing", "targets": [str(docs / "poznamky.txt")], "status": "open", "createdBy": "user", "source": "agent: Foo", "confidence": 0.5, "evidence": []},
                    {"id": "m-u2", "kind": "merge", "title": "Merge A and B", "targets": [], "status": "accepted", "createdBy": "rules", "source": "strom", "evidence": [], "undo": {"keep": "a", "merged": [], "time": 1}}]}
                undone = []
                page.route("**/api/mind/proposals", lambda r: r.fulfill(status=200, content_type="application/json", body=json.dumps(props)) if r.request.method == "GET" else r.continue_())
                page.route("**/api/mind/proposals/p-u2/accept", lambda r: r.fulfill(status=409, content_type="application/json", body=json.dumps({"stale": True, "error": "out of date", "files": [{"path": str(docs / "poznamky.txt"), "ok": False, "reason": "changed since the suggestion was made"}], "proposal": props["proposals"][0]})))
                page.route("**/api/mind/proposals/m-u2/undo", lambda r: (undone.append(1), r.fulfill(status=200, content_type="application/json", body='{"ok":true}')))
                try:
                    page.evaluate("StromMind.openInbox()")
                    card = page.locator('.mind-prop[data-id="p-u2"]')
                    card.wait_for(timeout=5000)
                    assert card.locator(".mind-by").inner_text() == "Agent: Foo", card.locator(".mind-by").inner_text()
                    card.locator(".mind-accept").click()
                    page.locator("#mind-stale").wait_for(timeout=4000)
                    txt = page.inner_text("#mind-stale")
                    assert "out of date. Nothing was changed." in txt and "changed since the suggestion was made" in txt, txt
                    page.locator(".mind-undo-merge").click()
                    page.locator(".mind-undo-merge").wait_for(state="detached", timeout=4000)
                    assert undone
                    page.keyboard.press("Escape")
                finally:
                    page.unroute("**/api/mind/proposals"); page.unroute("**/api/mind/proposals/p-u2/accept"); page.unroute("**/api/mind/proposals/m-u2/undo")
                    page.evaluate("StromMind._reload()")
                    del console_errors[n_err:]
            check("WP U2: proposals show source, a stale accept explains per file, Undo merge is offered", t_u2_proposals)

            # final hero screenshot: nice state
            page.evaluate(f"window.strom.navigate({json.dumps(str(docs))})")
            page.wait_for_selector(f'.row[data-path="{docs}/report.pdf"]')
            row(f"{docs}/report.pdf").click()
            page.mouse.move(5, 770)
            page.wait_for_timeout(4000)
            page.screenshot(path=str(shots / "hero-light.png"))
            dark = browser.new_context(viewport={"width": 1280, "height": 780}, device_scale_factor=2, color_scheme="dark", bypass_csp=True)
            dp = dark.new_page(); dp.goto(url)
            dp.wait_for_selector(f'.row[data-path="{docs}/report.pdf"]')
            dp.wait_for_timeout(400)
            dp.locator(f'.row[data-path="{docs}/Faktury"]').click()
            dp.locator(f'.row[data-path="{docs}/report.pdf"]').click(button="right")
            dp.wait_for_timeout(300)
            dp.screenshot(path=str(shots / "hero-dark.png"))

            def t_console():
                assert not console_errors, console_errors[:3]
            check("Žádné chyby v konzoli", t_console)
            browser.close()
    finally:
        for c in CLEANUP_END:
            try:
                c()
            except Exception:  # noqa
                pass
        proc.terminate()
        try: proc.wait(5)
        except Exception: proc.kill()
        shutil.rmtree(base, ignore_errors=True)

    passed = sum(1 for r in results if r[1])
    print(f"\n{passed}/{len(results)} passed")
    (shots / "results.json").write_text(json.dumps(
        [{"name": n, "ok": ok, "error": e, "sec": round(s, 2)} for n, ok, e, s in results], ensure_ascii=False, indent=1))
    sys.exit(0 if passed == len(results) else 1)


if __name__ == "__main__":
    main()

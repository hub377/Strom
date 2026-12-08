#!/usr/bin/env python3
"""Screenshots for the documentation (docs/images/*.png).

Builds a NORMAL build of Strom (what Homebrew installs), fills a private demo home folder with fictional,
English-named files, starts the engine in test mode on a private configuration and photographs the main views
through the real page in Chromium. Nothing of yours is read or changed.

    python3 scripts/docs_screenshots.py                     # writes docs/images/
    python3 scripts/docs_screenshots.py --out /tmp/shots    # somewhere else
    python3 scripts/docs_screenshots.py --home /Users/demo  # nicer breadcrumbs (the folder must not exist)

Needs Go and Playwright for Python (pip3 install playwright). Uses Google Chrome when installed, else
Playwright's Chromium. Images are 1280x800 at 2x.
"""
import argparse, json, os, re, shutil, struct, subprocess, sys, tempfile, time, zipfile, tarfile, zlib, io
from pathlib import Path

try:
    from playwright.sync_api import sync_playwright
except ImportError:
    print("playwright is not installed (pip3 install playwright)"); sys.exit(3)

ROOT = Path(__file__).resolve().parent.parent
DAY = 86400
NOW = time.time()


# ---------- demo files ----------

def png(path, w, h, c1, c2, c3=None):
    """A diagonal three-colour gradient as a real PNG (stdlib only)."""
    c3 = c3 or c2
    rows = bytearray()
    for y in range(h):
        rows.append(0)
        for x in range(w):
            t = (x / w + y / h) / 2
            a, b, u = (c1, c2, t * 2) if t < .5 else (c2, c3, (t - .5) * 2)
            rows += bytes(int(a[i] + (b[i] - a[i]) * u) for i in range(3))
    def chunk(k, d):
        return struct.pack(">I", len(d)) + k + d + struct.pack(">I", zlib.crc32(k + d) & 0xffffffff)
    data = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + \
        chunk(b"IDAT", zlib.compress(bytes(rows), 9)) + chunk(b"IEND", b"")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)


def pdf(path, title, lines, pad=0):
    """A one-page PDF with a title and a few lines of text."""
    text = ["BT /F1 22 Tf 72 740 Td (%s) Tj ET" % title]
    for i, ln in enumerate(lines):
        text.append("BT /F1 12 Tf 72 %d Td (%s) Tj ET" % (700 - 20 * i, ln))
    stream = "\n".join(text).encode()
    objs = [b"<< /Type /Catalog /Pages 2 0 R >>", b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
            b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
            b"<< /Length %d >>\nstream\n" % len(stream) + stream + b"\nendstream",
            b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"]
    out = bytearray(b"%PDF-1.4\n")
    offs = []
    for i, o in enumerate(objs, 1):
        offs.append(len(out)); out += b"%d 0 obj\n" % i + o + b"\nendobj\n"
    xref = len(out)
    out += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objs) + 1) + b"".join(b"%010d 00000 n \n" % o for o in offs)
    out += b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objs) + 1, xref)
    if pad:
        out += b"%" + b" " * pad + b"\n"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(bytes(out))


def office(path, kind, pad=0):
    """A minimal Office Open XML container (enough for the type and icon)."""
    ct = {"docx": "wordprocessingml.document.main", "xlsx": "spreadsheetml.sheet.main", "pptx": "presentationml.presentation.main"}[kind]
    part = {"docx": "word/document.xml", "xlsx": "xl/workbook.xml", "pptx": "ppt/presentation.xml"}[kind]
    path.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("[Content_Types].xml", '<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                   f'<Override PartName="/{part}" ContentType="application/vnd.openxmlformats-officedocument.{ct}+xml"/></Types>')
        z.writestr(part, "<x/>")
        if pad:
            z.writestr("docProps/thumbnail.bin", os.urandom(pad), compress_type=zipfile.ZIP_STORED)


def text(path, body):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(body)


def sized(path, size):
    """A file that really takes `size` bytes on disk (sparse files count as empty)."""
    path.parent.mkdir(parents=True, exist_ok=True)
    block = b"\0" * (1 << 20)
    with open(path, "wb") as f:
        for _ in range(size >> 20):
            f.write(block)
        f.write(b"\0" * (size & ((1 << 20) - 1)))


def make_home(home):
    d = home / "Documents"
    for sub in ["Desktop", "Downloads", "Movies", "Music", "Pictures", "Public"]:
        (home / sub).mkdir(parents=True, exist_ok=True)

    # Documents
    pdf(d / "Clients/Example Client A/Proposal 2026.pdf", "Proposal 2026", ["Example Client A - brand refresh", "Scope, timeline and budget"], 180_000)
    pdf(d / "Clients/Example Client A/Contract (signed).pdf", "Services agreement", ["Signed 14 March 2026"], 420_000)
    office(d / "Clients/Example Client A/Creative brief.docx", "docx", 60_000)
    pdf(d / "Clients/Example Client B/Statement of work.pdf", "Statement of work", ["Example Client B - online shop"], 240_000)
    text(d / "Clients/Example Client B/Kickoff notes.md", "# Kickoff\n\n- Launch before the spring season\n- Weekly check-in on Tuesdays\n")
    pdf(d / "Projects/Website Redesign/Sitemap.pdf", "Sitemap", ["Home, Work, Studio, Journal, Contact"], 90_000)
    pdf(d / "Projects/Website Redesign/Wireframes v4.pdf", "Wireframes v4", ["Desktop and mobile"], 2_400_000)
    office(d / "Projects/Website Redesign/Copy deck.docx", "docx", 45_000)
    office(d / "Projects/Website Redesign/Timeline.xlsx", "xlsx", 30_000)
    office(d / "Projects/Annual Report 2026/Draft v3.docx", "docx", 310_000)
    office(d / "Projects/Annual Report 2026/Figures.xlsx", "xlsx", 120_000)
    png(d / "Projects/Annual Report 2026/Cover.png", 480, 320, (24, 64, 122), (52, 140, 200), (240, 190, 90))
    office(d / "Finance/Budget 2026.xlsx", "xlsx", 85_000)
    pdf(d / "Finance/Invoice 2026-10.pdf", "Invoice 2026-10", ["Example Client A"], 40_000)
    pdf(d / "Finance/Invoice 2026-11.pdf", "Invoice 2026-11", ["Example Client B"], 40_000)
    pdf(d / "Finance/Invoice 2026-12.pdf", "Invoice 2026-12", ["Example Client A"], 40_000)
    text(d / "Finance/Expenses Q4.csv", "date,item,amount\n2026-10-03,Train tickets,84.20\n2026-11-12,Software,29.00\n")
    text(d / "Meeting notes.md", "# Weekly review - 4 December\n\n"
         "**Attendees:** Person A, Person B, Person C\n\n"
         "## Decisions\n\n"
         "- Website Redesign moves to the build phase on Monday.\n"
         "- The annual report draft goes to review on 12 December.\n"
         "- Invoices for November are sent.\n\n"
         "## Next steps\n\n"
         "1. Person B: final wireframes for the Journal pages\n"
         "2. Person C: figures for chapter 3\n"
         "3. Person A: book the photo shoot\n")
    office(d / "Quarterly review.pptx", "pptx", 1_800_000)
    pdf(d / "Brand guidelines.pdf", "Brand guidelines", ["Logo, colour, type"], 3_100_000)
    buf = io.BytesIO()
    with zipfile.ZipFile(d / "Press kit.zip", "w", zipfile.ZIP_DEFLATED) as z:
        for n, (a, b) in {"Logo/logo-dark.png": ((20, 20, 30), (70, 70, 90)), "Logo/logo-light.png": ((240, 240, 245), (200, 210, 230)),
                          "Photos/studio-01.png": ((180, 120, 80), (240, 200, 150)), "Photos/studio-02.png": ((60, 110, 90), (170, 210, 180))}.items():
            p = Path(tempfile.mkdtemp()) / "x.png"; png(p, 160, 120, a, b); z.write(p, n)
        z.writestr("Fact sheet.txt", "Example Client A\nFounded 2019 - 14 people - City A and City B\n")
        z.writestr("README.txt", "Press kit. Logos may be used unchanged.\n")
    with tarfile.open(d / "Research.tar.gz", "w:gz") as t:
        data = b"survey,responses\nQ1,412\n"
        ti = tarfile.TarInfo("Research/survey.csv"); ti.size = len(data); t.addfile(ti, io.BytesIO(data))

    # A messy folder for Tidy Folder (loose files with project numbers, which Strom Mind knows without a model)
    u = d / "Unsorted"
    text(u / "BRAND-7 Invoice reminder.txt", "Example Client A\nInvoice 2026-12 for the brand refresh is due on 20 December.\n")
    text(u / "BRAND-7 Agenda.md", "# Agenda\n\nExample Client A, brand refresh: logo review and next steps.\n")
    text(u / "SHOP-3 Launch notes.md", "# Shop launch\n\nExample Client B wants the online shop live before spring.\n")
    text(u / "SHOP-3 Price list questions.txt", "Questions from Example Client B about the price list of the online shop.\n")
    text(u / "WEB-12 Wireframe feedback.md", "# Website Redesign\n\nFeedback on wireframes v4: the Journal pages need a larger photo grid.\n")
    text(u / "WEB-12 Menu labels.txt", "Website Redesign - menu labels: Home, Work, Studio, Journal, Contact.\n")
    png(u / "WEB-12 Hero photo.png", 320, 200, (30, 90, 160), (120, 190, 230), (250, 220, 160))
    png(u / "REP-4 Chart chapter 3.png", 320, 200, (40, 40, 60), (90, 150, 120), (230, 200, 90))
    text(u / "REP-4 Chapter 3 notes.md", "# Annual Report 2026\n\nChapter 3: figures for the year, to review on 12 December.\n")

    # Backup copy of the website project, slightly older, for Compare
    b = home / "Backups/Website Redesign"
    pdf(b / "Sitemap.pdf", "Sitemap", ["Home, Work, Studio, Journal, Contact"], 90_000)
    pdf(b / "Wireframes v3.pdf", "Wireframes v3", ["Desktop only"], 2_100_000)
    office(b / "Copy deck.docx", "docx", 41_000)
    office(b / "Timeline.xlsx", "xlsx", 30_000)
    text(b / "Old notes.txt", "Ideas from the first workshop.\n")

    # Photos for Multi-Rename and the icons view
    palettes = [((255, 94, 58), (255, 149, 0), (255, 214, 102)), ((10, 132, 255), (90, 200, 250), (200, 240, 255)),
                ((48, 209, 88), (102, 212, 207), (225, 250, 210)), ((191, 90, 242), (255, 55, 95), (255, 190, 150)),
                ((255, 159, 10), (255, 69, 58), (120, 30, 60)), ((0, 122, 150), (60, 180, 170), (250, 230, 170)),
                ((94, 92, 230), (10, 132, 255), (100, 210, 255)), ((255, 214, 10), (255, 159, 10), (200, 80, 40)),
                ((50, 60, 90), (90, 120, 170), (230, 170, 120)), ((172, 142, 104), (220, 200, 160), (250, 245, 230)),
                ((40, 120, 80), (140, 190, 90), (240, 230, 140)), ((255, 100, 130), (255, 170, 190), (255, 230, 235))]
    pics = home / "Pictures/Trip 2026"
    for i, pal in enumerate(palettes):
        png(pics / f"IMG_{4101 + i}.png", 360, 270, *pal)
    png(home / "Pictures/Wallpaper.png", 480, 300, (20, 30, 70), (90, 60, 160), (250, 140, 120))

    # Bigger things for the disk usage map
    sized(home / "Movies/Drone flight.mov", 48_000_000)
    sized(home / "Movies/Studio tour.mp4", 21_000_000)
    sized(home / "Music/Podcast episodes/Episode 41.m4a", 6_200_000)
    sized(home / "Music/Podcast episodes/Episode 42.m4a", 6_800_000)
    sized(home / "Downloads/Installer.dmg", 32_000_000)
    pdf(home / "Downloads/Train tickets.pdf", "Train tickets", ["City A - City B"], 60_000)
    sized(home / "Downloads/Design assets.zip", 9_500_000)
    text(home / "Desktop/To do.txt", "Call the printer\nSend the Q4 report\n")

    # Plausible dates: newest first, spread over the last months
    paths = sorted(p for p in home.rglob("*") if p.is_file())
    for i, p in enumerate(paths):
        age = (zlib.crc32(p.name.encode()) % 140) * DAY + (i % 7) * 3600
        if "Finance" in p.parts or p.name == "Meeting notes.md":
            age = (i % 5) * DAY + 5400
        if "Backups" in p.parts:
            age += 60 * DAY
        os.utime(p, (NOW - age, NOW - age))
    # a folder carries the date of its newest item
    for dirpath, _, _ in sorted(os.walk(home), key=lambda w: -w[0].count(os.sep)):
        kids = [os.path.join(dirpath, k) for k in os.listdir(dirpath)]
        if kids:
            t = max(os.stat(k).st_mtime for k in kids)
            os.utime(dirpath, (t, t))


# ---------- capture ----------

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=str(ROOT / "docs" / "images"))
    ap.add_argument("--home", default="", help="demo home folder to create (default: a temporary folder)")
    ap.add_argument("--binary", default="", help="a strom-server to use instead of building one")
    ap.add_argument("--only", default="", help="comma-separated screenshot names, e.g. tree,net")
    a = ap.parse_args()
    out = Path(a.out); out.mkdir(parents=True, exist_ok=True)

    base = Path(tempfile.mkdtemp(prefix="strom-docs-"))
    home = Path(a.home) if a.home else base / "demo"
    if home.exists():
        print(f"{home} exists; choose a folder that does not exist"); sys.exit(2)
    make_home(home)
    docs = home / "Documents"

    binary = a.binary
    if not binary:
        binary = str(base / "strom-server")
        b = subprocess.run(["go", "build", "-o", binary, "."], cwd=ROOT, capture_output=True, text=True)
        if b.returncode:
            print(b.stderr); sys.exit(2)
    env = dict(os.environ, HOME=str(home), STROM_CONFIG=str(base / "config"), STROM_TRASH=str(base / "trash"),
               STROM_SETTINGS_FILE="1", STROM_OLLAMA_LAUNCH="off")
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

    shots = []
    try:
        with sync_playwright() as p:
            chrome = "/usr/bin/google-chrome" if os.path.exists("/usr/bin/google-chrome") else None
            browser = p.chromium.launch(executable_path=chrome, args=["--no-sandbox"]) if chrome else p.chromium.launch()

            def session(scheme):
                ctx = browser.new_context(viewport={"width": 1280, "height": 800}, device_scale_factor=2, color_scheme=scheme)
                pg = ctx.new_page()
                pg.goto(url)
                pg.wait_for_selector(".row", timeout=15000)
                pg.wait_for_timeout(800)
                return pg

            only = set(filter(None, a.only.split(",")))

            def run(pg, name, fn):
                if only and name not in only and not (name == "tree" and only & {"net", "clusters"}):
                    return
                try:
                    fn(pg)
                    pg.mouse.move(2, 790)
                    pg.wait_for_timeout(500)
                    pg.screenshot(path=str(out / f"{name}.png"))
                    shots.append(name); print("  ok  ", name)
                except Exception as e:  # noqa
                    print("  FAIL", name, (str(e).splitlines() or [repr(e)])[0][:200])
                finally:
                    for _ in range(3):
                        pg.keyboard.press("Escape"); pg.wait_for_timeout(120)
                    pg.evaluate("window.StromTools && StromTools.isOpen && StromTools.isOpen() && StromTools.close()")

            def nav(pg, pth, pane=None):
                arg = f", {{pane: {pane}}}" if pane is not None else ""
                pg.evaluate(f"window.strom.navigate({json.dumps(str(pth))}{arg})")
                pg.wait_for_timeout(600)

            def row(pg, pth):
                return pg.locator(f'.row[data-path="{pth}"]')

            def preview(pg, on):
                if pg.evaluate("!!document.querySelector('#preview:not([hidden])')") != on:
                    pg.click("#cmd-preview"); pg.wait_for_timeout(400)

            def main_window(pg):
                nav(pg, docs)
                preview(pg, True)
                row(pg, docs / "Meeting notes.md").click()
                pg.wait_for_timeout(900)

            def dual(pg):
                preview(pg, False)
                nav(pg, docs / "Projects/Website Redesign")
                pg.click("#cmd-dual"); pg.wait_for_timeout(600)
                nav(pg, home / "Backups/Website Redesign", 1)
                nav(pg, docs / "Projects/Website Redesign", 0)
                row(pg, docs / "Projects/Website Redesign/Wireframes v4.pdf").click()

            def compare(pg):
                pg.evaluate("StromTools.open('compare', {left: %s, right: %s})" % (
                    json.dumps(str(docs / "Projects/Website Redesign")), json.dumps(str(home / "Backups/Website Redesign"))))
                pg.locator('.modal[data-modal="compare"]').wait_for(timeout=4000)
                if pg.locator("#cmp-run").is_visible():
                    pg.click("#cmp-run")
                pg.locator(".cmp-row").first.wait_for(timeout=6000)
                pg.wait_for_timeout(400)

            def end_dual(pg):
                if pg.evaluate("window.strom.dual()"):
                    pg.click("#cmd-dual"); pg.wait_for_timeout(400)

            def rename(pg):
                end_dual(pg)
                nav(pg, home / "Pictures/Trip 2026")
                pg.evaluate("window.strom.view('details')")
                row(pg, home / "Pictures/Trip 2026/IMG_4101.png").click()
                pg.keyboard.press("ControlOrMeta+a")
                pg.keyboard.press("Control+m")
                pg.locator('.modal[data-modal="rename"]').wait_for(timeout=4000)
                pg.fill("#mr-mask", "Trip 2026 - [C]")
                pg.fill("#mr-digits", "2")
                pg.wait_for_timeout(700)

            def icons(pg):
                nav(pg, home / "Pictures/Trip 2026")
                pg.evaluate("window.strom.view('icons')")
                pg.locator(".tile img").first.wait_for(timeout=8000)
                for _ in range(50):  # the page's CSP forbids wait_for_function's eval
                    if pg.evaluate("() => [...document.querySelectorAll('.tile img')].every(i => i.complete && i.naturalWidth > 0)"):
                        break
                    pg.wait_for_timeout(200)

            def archive(pg):
                pg.evaluate("window.strom.view('details')")
                nav(pg, docs)
                row(pg, docs / "Press kit.zip").dblclick()
                pg.wait_for_selector(f'.row[data-path="{docs}/Press kit.zip!/Logo"]', timeout=6000)
                row(pg, f"{docs}/Press kit.zip!/Fact sheet.txt").click()

            def search(pg):
                preview(pg, False)
                nav(pg, docs)
                pg.fill("#search-input", "invoice")
                pg.wait_for_selector(f'.row[data-path="{docs}/Finance/Invoice 2026-11.pdf"]', timeout=8000)

            def usage(pg):
                pg.locator("#search-input").press("Escape")
                nav(pg, home)
                pg.evaluate("window.strom.commands().find(c => c.id === 'tool-usage').run()")
                pg.locator('.modal[data-modal="usage"]').wait_for(timeout=4000)
                pg.locator(".usage-cell").first.wait_for(timeout=10000)
                pg.wait_for_timeout(800)

            def palette(pg):
                nav(pg, docs)
                pg.locator("#file-list").click(position={"x": 400, "y": 700})
                pg.keyboard.press("Control+Shift+p")
                pg.locator("#palette-input").wait_for(timeout=3000)
                pg.keyboard.type("folder")
                pg.locator(".palette-item").first.wait_for(timeout=3000)

            def context_menu(pg):
                nav(pg, docs)
                row(pg, docs / "Brand guidelines.pdf").click(button="right")
                pg.locator("#context-menu").wait_for(state="visible", timeout=3000)

            def settings(pg):
                pg.evaluate("StromTools.open('settings', {pane: 'general'})")
                pg.locator('.modal[data-modal="settings"]').first.wait_for(timeout=4000)
                pg.wait_for_timeout(900)

            def seed_use(pg):
                """What the tree learns from use: opens over the last week, favorites, files opened together."""
                now = int(time.time() * 1000)
                W, C, M = "Projects/Website Redesign/Wireframes v4.pdf", "Projects/Website Redesign/Copy deck.docx", "Meeting notes.md"
                B, I, D = "Finance/Budget 2026.xlsx", "Finance/Invoice 2026-12.pdf", "Projects/Annual Report 2026/Draft v3.docx"
                F, P, G = "Projects/Annual Report 2026/Figures.xlsx", "Clients/Example Client A/Proposal 2026.pdf", "Brand guidelines.pdf"
                K = "Clients/Example Client B/Kickoff notes.md"
                sittings = [(1.5, [W, C, M]), (5, [B, I]), (20, [D, F]), (26, [P, G]), (44, [W, C]), (50, [M, W]),
                            (68, [B, I, M]), (74, [D, F, W]), (92, [P, K]), (98, [W, C]), (116, [M, B]), (122, [D, W]),
                            (140, [W, M]), (146, [B, D]), (160, [W, C, G])]
                uses, times, links = {}, {}, {}
                for hours, files in sittings:
                    for k, f in enumerate(files):
                        p_ = str(docs / f)
                        uses[p_] = uses.get(p_, 0) + 1
                        times.setdefault(p_, []).append(now - int(hours * 3600_000) + k * 240_000)
                    for x, y in zip(files, files[1:]):
                        key = "\n".join(sorted([str(docs / x), str(docs / y)]))
                        links[key] = links.get(key, 0) + 1
                for t in times.values():
                    t.sort(reverse=True)
                learned = {"uses": uses, "times": times, "links": links, "fav": {str(docs / M): True, str(docs / B): True}}
                pg.evaluate("(b) => window.strom.api('POST', '/api/tree/learned', b)", learned)

            def open_tree(pg, face):
                if not pg.evaluate("() => !!(window.stromTree && stromTree.isOpen())"):
                    nav(pg, docs)
                    pg.click("#tree-btn")
                fr = None
                for _ in range(80):
                    pg.wait_for_timeout(250)
                    fr = pg.frame(url=re.compile(r".*/tree/index\.html"))
                    if fr and fr.evaluate("!!(window.__tree && __tree.leaves && __tree.leaves.length)"):
                        break
                if fr.locator("#tip-close").is_visible():
                    fr.click("#tip-close")
                fr.click(f'#viewswitch button[data-view="{face}"]')
                pg.wait_for_timeout(3000)
                return fr

            def tree(pg):
                seed_use(pg)
                open_tree(pg, "tree")

            def net(pg):
                open_tree(pg, "net")

            def close_tree(pg):
                if pg.evaluate("() => !!(window.stromTree && stromTree.isOpen())"):
                    fr = pg.frame(url=re.compile(r".*/tree/index\.html"))
                    fr.click('#viewswitch button[data-view="folders"]')
                    pg.wait_for_timeout(600)

            def clusters(pg):
                close_tree(pg)
                preview(pg, False)
                grp = pg.locator('.mind-node[data-mind-key="node:group:clusters"]')
                grp.wait_for(timeout=8000)
                items = pg.locator('.mind-node[data-mind-key^="node:c:"]')
                if not items.first.is_visible():
                    grp.click()
                pick = items.filter(has_text="Website Redesign")
                (pick if pick.count() else items).first.click()
                pg.wait_for_timeout(1500)

            def meaning_search(pg):
                """Search by meaning (1.3.0): the Meaning scope of the search field, rows with their why."""
                close_tree(pg)
                preview(pg, False)
                nav(pg, docs)
                pg.click("#search-input")
                opt = pg.locator('#search-scope .scope-opt[data-scope="meaning"]')
                opt.wait_for(state="visible", timeout=4000)
                opt.click()
                pg.fill("#search-input", "journal photo grid")
                pg.locator(".row").first.wait_for(timeout=8000)
                pg.wait_for_timeout(1500)

            def tidy_tags(pg):
                """Tidy Folder with Finder tags (1.3.0): the preview of tags and files."""
                pg.evaluate("() => { const b = document.querySelector('#search-scope .scope-opt[data-scope=\"names\"]'); if (b) b.click(); }")
                pg.locator("#search-input").fill("")
                pg.locator("#search-input").press("Escape")
                nav(pg, docs / "Unsorted")
                pg.evaluate("(p) => StromTools.open('org-tidy', {path: p, mode: 'tags'})", str(docs / "Unsorted"))
                pg.locator('.modal[data-modal="org-tidy"]').wait_for(timeout=4000)
                pg.locator("#org-tidy-tags .org-tag, #org-tidy-tags input").first.wait_for(timeout=8000)
                pg.evaluate("() => document.activeElement && document.activeElement.blur()")
                pg.wait_for_timeout(800)

            def health(pg):
                """Settings › Health (1.3.0)."""
                pg.evaluate("StromTools.open('settings', {pane: 'health'})")
                pg.locator('.modal[data-modal="settings"]').first.wait_for(timeout=4000)
                pg.wait_for_timeout(1500)

            light = session("light")
            run(light, "main-window", main_window)
            run(light, "dual-pane", dual)
            run(light, "compare", compare)
            run(light, "multi-rename", rename)
            run(light, "icons-view", icons)
            run(light, "archive", archive)
            run(light, "search", search)
            run(light, "disk-usage", usage)
            run(light, "command-palette", palette)
            run(light, "context-menu", context_menu)
            run(light, "settings", settings)
            run(light, "tree", tree)
            run(light, "net", net)
            run(light, "clusters", clusters)
            run(light, "meaning-search", meaning_search)
            run(light, "tidy-tags", tidy_tags)
            run(light, "health", health)

            dark = session("dark")
            run(dark, "main-window-dark", main_window)
            run(dark, "dual-pane-dark", dual)
            browser.close()
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()
        if not a.home:
            shutil.rmtree(base, ignore_errors=True)
        else:
            shutil.rmtree(base, ignore_errors=True)
            shutil.rmtree(home, ignore_errors=True)
    print(f"{len(shots)} screenshots in {out}")
    sys.exit(0 if len(shots) == (len(only) if only else 19) or (only and len(shots) >= len(only)) else 1)


if __name__ == "__main__":
    main()

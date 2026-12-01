#!/usr/bin/env python3
"""Generate, sign and verify the Sparkle feed for one notarized Strom release.

Usage: generate-appcast.py <sparkle-bin> <Strom.app> <Strom-mac.zip> <download-url-prefix> <notes.md> <output-appcast.xml>

The feed lists exactly this build, so each release replaces it (GitHub's
releases/latest/download/appcast.xml). The feed's signature and the archive's
EdDSA signature are made with, and checked against, the "strom" key in the
login keychain, which must match the app's SUPublicEDKey. scripts/release-mac.sh
runs this; see README › Updates.
"""
from pathlib import Path
import html
import plistlib
import re
import shutil
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET

SPARKLE = '{http://www.andymatuschak.org/xml-namespaces/sparkle}'
ACCOUNT = 'strom'


def notes_html(markdown):
    """A small Markdown subset (headings, paragraphs, '*'/'-' lists with
    indented items, **bold**, `code`) for Sparkle's update window."""
    def inline(text):
        text = html.escape(text)
        text = re.sub(r'\*\*(.+?)\*\*', r'<b>\1</b>', text)
        return re.sub(r'`(.+?)`', r'<code>\1</code>', text)
    # Blocks first (a list item or paragraph may span lines), then inline
    # formatting over each whole block, so **bold** can wrap.
    blocks = []   # (kind, [lines]) with kind 'li', 'p' or 'h3'
    for raw in markdown.splitlines():
        line = raw.strip()
        last = blocks[-1] if blocks else None
        if line.startswith(('- ', '* ')):
            blocks.append(('li', [line[2:]]))
        elif not line:
            if last and last[0] == 'p':
                blocks.append(('end', []))
        elif line.startswith('#'):
            blocks.append(('h3', [line.lstrip('#').strip()]))
        elif last and last[0] == 'li' and raw[:1].isspace():
            last[1].append(line)       # continuation of the item
        elif last and last[0] == 'p':
            last[1].append(line)
        else:
            blocks.append(('p', [line]))
    out, in_list = [], False
    for kind, lines in blocks:
        if kind == 'end':
            continue
        if (kind == 'li') != in_list:
            out.append('<ul>' if kind == 'li' else '</ul>')
            in_list = kind == 'li'
        tag = {'li': 'li', 'p': 'p', 'h3': 'h3'}[kind]
        out.append(f'<{tag}>{inline(" ".join(lines))}</{tag}>')
    if in_list:
        out.append('</ul>')
    return '\n'.join(out) + '\n'


def main():
    if len(sys.argv) != 7:
        sys.exit(__doc__)
    bin_dir, app, archive, prefix, notes, output = sys.argv[1:7]
    bin_dir, app, archive, notes, output = map(Path, (bin_dir, app, archive, notes, output))
    info = plistlib.loads((app / 'Contents/Info.plist').read_bytes())
    public_key = subprocess.check_output([str(bin_dir / 'generate_keys'), '--account', ACCOUNT, '-p'], text=True).strip()
    if public_key != info.get('SUPublicEDKey'):
        sys.exit('The "strom" keychain key does not match the app\'s SUPublicEDKey. Never generate a replacement key.')
    with tempfile.TemporaryDirectory(prefix='strom-appcast-') as directory:
        work = Path(directory)
        shutil.copy2(archive, work / archive.name)
        (work / (archive.stem + '.html')).write_text(notes_html(notes.read_text()))
        feed = work / 'appcast.xml'
        subprocess.run([str(bin_dir / 'generate_appcast'), '--account', ACCOUNT,
                        '--download-url-prefix', prefix, '--embed-release-notes', '--maximum-deltas', '0',
                        '-o', str(feed), str(work)], check=True)
        items = ET.parse(feed).findall('./channel/item')
        if len(items) != 1:
            sys.exit('The feed must list exactly this build.')
        item = items[0]
        enclosure = item.find('enclosure')
        checks = {
            'archive URL': (enclosure.get('url') if enclosure is not None else None, prefix + archive.name),
            'build number': (item.findtext(SPARKLE + 'version'), info['CFBundleVersion']),
            'version': (item.findtext(SPARKLE + 'shortVersionString'), info['CFBundleShortVersionString']),
            'length': (enclosure.get('length') if enclosure is not None else None, str(archive.stat().st_size)),
        }
        for name, (actual, expected) in checks.items():
            if actual != expected:
                sys.exit(f'Feed {name} is {actual!r}, expected {expected!r}.')
        signature = enclosure.get(SPARKLE + 'edSignature')
        if not signature:
            sys.exit('The archive has no EdDSA signature in the feed.')
        subprocess.run([str(bin_dir / 'sign_update'), '--account', ACCOUNT, '--verify', str(feed)], check=True)
        subprocess.run([str(bin_dir / 'sign_update'), '--account', ACCOUNT, '--verify', str(archive), signature], check=True)
        shutil.copy2(feed, output)


if __name__ == '__main__':
    main()

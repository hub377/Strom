/* Strom — leave guard (DESIGN §23, PRIVACY "What can leave this Mac, and when Strom asks").
   The engine refuses a write that would put local data into a synced folder (iCloud Drive, OneDrive/SharePoint,
   Google Drive, Dropbox, Box) or onto a network share with 409 {"code":"leaves_mac","leave":{items,kind,label,dest,what}}.
   app.js's api() calls StromLeave.ask() for every such answer, so copy, move, paste, drag and drop, Collect, Tidy
   (tags and new folder names), tags set by hand, extract, compress, sync, rules, context packs and exports all ask
   the same way. Nothing is asked when
   nothing leaves this Mac: the engine decides from the real paths (a drop onto a topic that only links, a move
   inside one provider or onto another local disk never gets here).
   window.StromLeave in the page, module.exports for node --test (web/jstest/leaveguard.test.js). */
(function (root) {
  'use strict';

  const OK = 'X-Strom-Leave-OK';
  const LOCAL = 'X-Strom-Leave-Local';

  const base = (p) => { const s = String(p || '').replace(/\/+$/, ''); return s.slice(s.lastIndexOf('/') + 1) || s || '/'; };
  const items = (n) => (n === 1 ? '1 item' : `${n} items`);
  const files = (n) => (n === 1 ? '1 file' : `${n} files`);

  // "OneDrive – ExampleOrg", "the network share “Example Share”", or a plain wording when the engine has no name
  function whereName(l) {
    if (l.kind === 'network') return l.label ? `the network share “${l.label}”` : 'a network share';
    return l.label || 'a cloud service';
  }
  const consequence = (l) => {
    const one = l.items === 1;
    if (l.kind === 'network') return `Whoever can open that share can then open ${one ? 'it' : 'them'}.`;
    return one ? 'It is uploaded and reaches every device and person that folder is shared with.'
      : 'They are uploaded and reach every device and person that folder is shared with.';
  };

  // options of the confirmation dialog (strom.confirm) for one refusal
  function dialog(body) {
    const l = (body && body.leave) || {};
    const where = whereName(l);
    const folder = `“${base(l.dest)}”`;
    const synced = l.kind === 'network' ? `is on ${where}` : `is synced with ${where}`;
    const o = { icon: l.kind === 'network' ? 'i-share' : 'i-cloud', path: l.dest, focusCancel: true, cancelLabel: 'Cancel', okLabel: 'Continue',
      check: 'Don’t ask again for this folder' };
    switch (l.what) {
      case 'tags': {
        // Tidy with tags, Write Topic as Finder Tag, and tags set by hand (Tags menu, context menu, tag editor, shortcuts)
        const one = l.items === 1;
        o.title = 'Tags will leave this Mac';
        o.text = l.of > l.items
          ? `${l.items} of these ${l.of} files ${one ? 'is' : 'are'} ${l.kind === 'network' ? 'on' : 'synced with'} ${where}: the tags go with ${one ? 'it' : 'them'}. Tag names can tell topics, people and projects.`
          : `${files(l.items)} ${one ? 'is' : 'are'} in a folder that ${synced}. Tags travel with the files, and their names can tell topics, people and projects.`;
        if (l.names) o.text += ` ${l.names === 1 ? 'The new folder name goes' : `The ${l.names} new folder names go`} with them too.`;
        o.okLabel = 'Write Tags';
        break;
      }
      case 'names': {
        // names Strom proposes from what Strom Mind knows, created inside a synced folder (Tidy's folders, Collect's
        // folder named after a topic, an accepted rename proposal). Names the owner types are theirs: never asked.
        const one = l.items === 1;
        o.title = one ? 'A name will leave this Mac' : 'Folder names will leave this Mac';
        o.text = `${folder} ${synced}: ${one ? 'the new name goes' : `the ${l.items} new folder names go`} with it. `
          + `${one ? 'It comes' : 'They come'} from topics, people and projects Strom Mind knows, and everyone that folder is shared with can read ${one ? 'it' : 'them'}.`;
        break;
      }
      case 'export':
        o.title = 'Save into a synced folder?';
        o.text = `${folder} ${synced}, so this file would leave this Mac. Strom can keep it in a folder of its own that is not synced.`;
        o.okLabel = 'Save There Anyway';
        if (body.localDir) o.altLabel = 'Save on This Mac';
        break;
      case 'pack':
        o.title = 'The pack folder is synced';
        o.text = `${folder} ${synced}. A context pack holds summaries and snippets of your files (and copies, if you chose that), so they would leave this Mac — also for files from folders set to Local.`;
        o.okLabel = 'Make the Pack There';
        if (body.localDir) o.altLabel = 'Keep Packs on This Mac';
        break;
      case 'rule':
      case 'ruletags': {
        const all = Array.isArray(body.leaveAll) && body.leaveAll.length ? body.leaveAll : [l];
        const tags = l.what === 'ruletags';
        o.title = all.length > 1 ? 'Let these rules send items off this Mac?' : tags ? (l.kind === 'network' ? 'Let this rule tag files on a share?' : 'Let this rule tag synced files?') : 'Let this rule send items off this Mac?';
        o.text = all.length > 1
          ? `These rule destinations are synced or on a share: ${all.map((x) => `“${base(x.dest)}” (${whereName(x)})`).join(', ')}.`
          : tags ? `${folder} ${synced}. Tags travel with the files, and their names can tell topics, people and projects.`
            : `The destination ${folder} ${synced}.`;
        o.note = 'A rule runs by itself, so Strom can’t ask each time. Allowing lets rules use '
          + (all.length > 1 ? 'these folders' : 'this folder') + ' until you take it back in Settings › Privacy & Security.';
        o.okLabel = 'Allow';
        delete o.check;   // allowing is what the answer means
        break;
      }
      default:
        o.title = l.kind === 'network' ? `Put on ${where}?` : `Send to ${where}?`;
        o.text = `${items(l.items)} will leave this Mac: ${folder} ${synced}. ${consequence(l)}`;
    }
    return o;
  }

  // the owner's answer → what api() does next: headers to send the request again with, remember = allow the folder
  function outcome(ans) {
    if (ans && ans.alt) return { headers: { [LOCAL]: '1' }, remember: false };
    if (ans && (ans === true || ans.ok)) return { headers: { [OK]: '1' }, remember: !!ans.checked };
    return { headers: null, remember: false };
  }

  let asking = Promise.resolve();
  // one dialog at a time (two requests refused together ask one after the other)
  function ask(body, confirm) {
    const run = async () => outcome(await confirm(dialog(body)));
    const p = asking.then(run, run);
    asking = p.catch(() => {});
    return p;
  }

  function cancelText(l) {
    return `Cancelled — nothing was sent to ${whereName(l || {})}.`;
  }

  // the sentence previews show (Collect, Tidy with tags, Write Topic as Finder Tag): `allowed` = the owner allowed the folder
  function previewText(l, allowed) {
    if (!l) return '';
    const where = whereName(l);
    const tail = allowed ? ' You allowed this folder (Settings › Privacy & Security).' : ' Strom asks before it starts.';
    if (l.what === 'pack') {
      return `The pack folder is ${l.kind === 'network' ? 'on' : 'synced with'} ${where}: a pack written there leaves this Mac.${allowed ? tail : ' Strom asks first and can keep packs on this Mac instead.'}`;
    }
    if (l.what === 'tags') {
      return `${l.items === 1 ? '1 of these files is' : `${l.items} of these files are`} ${l.kind === 'network' ? 'on' : 'synced with'} ${where}: ${l.names ? 'the tags and the new folder names' : 'the tags'} go with them.${tail}`;
    }
    if (l.what === 'names') {
      return `This folder is ${l.kind === 'network' ? 'on' : 'synced with'} ${where}: the new folder ${l.items === 1 ? 'name goes' : 'names go'} with it.${tail}`;
    }
    return `${items(l.items)} will leave this Mac: the destination ${l.kind === 'network' ? 'is on' : 'is synced with'} ${where}.${tail}`;
  }

  // ---- "Do not tidy cloud folders by default" (DESIGN §22.6): Tidy Folder is not offered for a folder that is synced,
  // online or on a network share unless Settings › Privacy & Security allows it. The engine refuses the same way.
  const TIDY_OFF = 'Tidy is off for cloud folders. Turn it on in Settings › Privacy & Security.';
  // stored: the folder's storage kind ('synced' | 'online' | 'network' | 'external' | 'local' | '') or {kind}; → the reason, '' = offered
  function tidyOff(stored, settings) {
    const kind = stored && typeof stored === 'object' ? stored.kind : stored;
    if (kind !== 'synced' && kind !== 'online' && kind !== 'network') return '';
    return settings && settings.tidyInCloud === true ? '' : TIDY_OFF;
  }
  // a menu item that is not offered: disabled, the reason as tooltip and VoiceOver description (app.js showMenu: `tip`)
  const tidyItem = (item, why) => (why ? Object.assign({}, item, { disabled: true, tip: why }) : item);

  // a note element for a preview (class leave-note; the glyph repeats the storage mark)
  function previewNote(l, allowed) {
    if (!l || typeof document === 'undefined') return null;
    const el = document.createElement('p');
    el.className = 'leave-note' + (allowed ? ' allowed' : '');
    el.setAttribute('role', 'note');
    el.innerHTML = `<svg class="st-glyph" aria-hidden="true" focusable="false"><use href="#st-${l.kind === 'network' ? 'network' : 'synced'}"/></svg><span></span>`;
    el.lastChild.textContent = previewText(l, allowed);
    return el;
  }

  // ---- Settings › Privacy & Security: the folders the owner allowed, each with "Ask Again"
  function settingsRows(kit) {
    const { row, note, sep, h, api, toast } = kit;
    const list = h('div', { class: 'leave-list', id: 'set-leave-list', role: 'list', 'aria-label': 'Synced folders Strom may write into without asking' });
    const tilde = (p) => (kit.tildify ? kit.tildify(p) : p);
    async function load() {
      let allowed = [];
      try { allowed = (await api('GET', '/api/leave')).allowed || []; } catch (err) { list.textContent = 'Couldn’t read the list: ' + err.message; return; }
      list.textContent = '';
      if (!allowed.length) { list.appendChild(h('p', { class: 'leave-empty', text: 'None. Strom asks every time.' })); return; }
      for (const a of allowed) {
        const btn = h('button', { type: 'button', class: 'set-push leave-revoke', 'aria-label': `Ask again for ${base(a.path)}`, text: 'Ask Again' });
        btn.addEventListener('click', async () => {
          try { await api('POST', '/api/leave', { revoke: a.path }); toast(`Strom asks again for “${base(a.path)}”`, 'success'); }
          catch (err) { toast('Couldn’t change it: ' + err.message, 'error'); }
          load();
        });
        const glyph = h('span', { class: 'leave-glyph', 'aria-hidden': 'true' });
        glyph.innerHTML = `<svg class="st-glyph" focusable="false"><use href="#st-${a.kind === 'network' ? 'network' : 'synced'}"/></svg>`;
        list.appendChild(h('div', { class: 'leave-item', role: 'listitem' }, glyph,
          h('div', { class: 'leave-what' }, h('div', { class: 'leave-path', text: base(a.path) }),
            h('div', { class: 'leave-label', title: a.path, text: (a.kind === 'network' ? 'Network share' + (a.label ? ` “${a.label}”` : '') : 'Synced with ' + (a.label || 'a cloud service')) + ' · ' + tilde(a.path) })),
          btn));
      }
    }
    load();
    const tidy = kit.checkbox ? [
      row('Tidy Folder:', kit.checkbox('set-tidy-cloud', 'tidyInCloud', 'Allow Tidy in cloud folders')),
      row('', note('Off: Tidy Folder is not offered for folders that iCloud Drive, OneDrive, SharePoint, Google Drive, Dropbox or Box syncs, or that are on a network share, and Strom Mind proposes no renaming or filing there. Such folders are often shared, and new folder names and tags go with them. On: Strom still asks before names or tags leave this Mac.'))
    ] : [];
    return [
      sep(),
      ...tidy,
      row('Leaving this Mac:', h('div', { class: 'set-explain' },
        h('p', null, 'Strom never uploads anything itself. Files leave this Mac when they are put into a folder that iCloud Drive, OneDrive, SharePoint, Google Drive, Dropbox or Box syncs, or onto a network share. Strom asks before it copies, moves, extracts, tags or saves anything there that is not in that service already, and before a tag or a name it proposes goes onto files that are synced. Agents can’t answer for you.'))),
      row('Allowed without asking:', list),
      row('', note('Folders you ticked “Don’t ask again” for, and destinations of folder rules. Each covers the folders inside it. This list stays on this Mac and is not part of a configuration export.'))
    ];
  }

  const api = { OK, LOCAL, TIDY_OFF, dialog, outcome, ask, cancelText, previewText, previewNote, whereName, tidyOff, tidyItem, settingsRows };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  else root.StromLeave = api;
})(typeof window !== 'undefined' ? window : globalThis);

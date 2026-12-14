/* Strom — the highlighted item of a menu. Pure: no DOM, no app state.
   window.StromMenuHL in the page, module.exports for node --test (web/jstest/menuhl.test.js).

   A menu behaves like a macOS menu: each level (the menu, its submenu) has at most ONE highlighted item, and mouse
   and keyboard move that same highlight. The page paints it with one class (.menu-item.active); no :hover rule and
   no second class may paint an item, because two sources end up showing two items at once.

   create(paint) -> hl      paint(level, item, on) is called whenever an item gains or loses the highlight
     hl.reset()             a menu opens or closes: nothing is highlighted
     hl.point(level, item)  the pointer moved over an item (null: a separator, a title, an item that is not offered)
     hl.leave(level)        the pointer left that level
     hl.key(level, item)    the keyboard moved to an item
     hl.subOpen(item)       the submenu of a root item opened;  hl.subClose()  it closed
     hl.cur(level)          the highlighted item or null;       hl.parent()    the root item of the open submenu
     hl.mayOpenSub(item)    after the hover delay: is the pointer still on that item?
     hl.mayCloseSub()       after the close delay: did the pointer stay away from the submenu and its parent?
   Levels are 'root' and 'sub'. Items are whatever the caller passes (elements in the page).
   Rules: the parent of the open submenu is the root level's item while the pointer is in the submenu or has left the
   menu; another root item under the pointer takes the highlight at once.

   pointer(document) -> p   tells a real mouse movement from the engine repeating the last one
     p.moved(event)         false for a mousemove at the place of the previous one. WebKit (and so the Mac app's
                            window) sends such an event after a scroll or a change of what lies under a resting
                            pointer: a menu that opens under the pointer, or scrolls while the arrow keys walk it,
                            must not hand the highlight to the item that happens to lie there.
     p.at()                 {x, y} of the last movement, or null
   StromMenuHL.mouse is the page's one pointer(document). */
(function (root) {
  'use strict';

  function create(paint) {
    const cur = { root: null, sub: null };
    let parent = null;
    function set(level, item) {
      const it = item || null;
      if (cur[level] === it) return;
      const old = cur[level];
      cur[level] = it;
      if (old !== null && paint) paint(level, old, false);
      if (it !== null && paint) paint(level, it, true);
    }
    return {
      reset() { set('sub', null); set('root', null); parent = null; },
      point(level, item) {
        set(level, item);
        if (level === 'sub' && parent !== null) set('root', parent);
      },
      leave(level) { set(level, level === 'root' ? parent : null); },
      key(level, item) { set(level, item); },
      subOpen(item) { set('sub', null); parent = item || null; },
      subClose() { set('sub', null); parent = null; },
      cur(level) { return cur[level]; },
      parent() { return parent; },
      mayOpenSub(item) { return cur.root === item; },
      mayCloseSub() { return parent !== null && cur.root !== parent; }
    };
  }

  function pointer(doc) {
    let x = null, y = null, last = null, moved = true;
    doc.addEventListener('mousemove', (e) => {
      moved = e.clientX !== x || e.clientY !== y;
      x = e.clientX; y = e.clientY; last = e;
    }, true);
    return {
      moved(e) { return e === last ? moved : true; },
      at() { return x === null ? null : { x, y }; }
    };
  }

  const api = { create, pointer };
  if (root && root.document && root.document.addEventListener) api.mouse = pointer(root.document);
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root) root.StromMenuHL = api;
})(typeof window !== 'undefined' ? window : null);

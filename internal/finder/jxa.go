package finder

// JXA (osascript -l JavaScript) scripts, embedded as Go strings. They run
// only on darwin, are fed through stdin and have a 5 s timeout.
//
// Both scripts must be verified on a real Mac: JXA's bridging of
// CoreServices C functions and CF types is not testable on Linux.

// jxaReadFavorites decodes the favorites file with Foundation itself and
// prints JSON [{"name","url","path","hidden"}]. The bookmark is first read
// without resolution (resourceValuesForKeys:fromBookmarkData:), then
// resolved without UI or mounting as a fallback.
const jxaReadFavorites = `
ObjC.import('Foundation');
function str(o) { return (o && !o.isNil()) ? ObjC.unwrap(o) : ''; }
function run(argv) {
  var data = $.NSData.dataWithContentsOfFile(argv[0]);
  if (!data || data.isNil()) throw new Error('cannot read favorites file');
  var root = $.NSKeyedUnarchiver.unarchiveObjectWithData(data);
  if (!root || root.isNil()) throw new Error('cannot unarchive favorites file');
  var items = root.objectForKey('items');
  var out = [];
  for (var i = 0; i < items.count; i++) {
    var it = items.objectAtIndex(i);
    var e = { name: str(it.objectForKey('Name')), url: '', path: '', hidden: false };
    var props = it.objectForKey('CustomItemProperties');
    if (props && !props.isNil()) {
      var h = props.objectForKey('com.apple.LSSharedFileList.ItemIsHidden');
      if (h && !h.isNil()) e.hidden = !!ObjC.unwrap(h);
    }
    var bm = it.objectForKey('Bookmark');
    if (bm && !bm.isNil()) {
      var vals = $.NSURL.resourceValuesForKeysFromBookmarkData($([$.NSURLPathKey]), bm);
      if (vals && !vals.isNil()) e.path = str(vals.objectForKey($.NSURLPathKey));
      if (!e.path) {
        var u = $.NSURL.URLByResolvingBookmarkDataOptionsRelativeToURLBookmarkDataIsStaleError(
          bm, (1 << 8) | (1 << 9), null, null, null);
        if (u && !u.isNil()) {
          if (u.isFileURL) e.path = str(u.path); else e.url = str(u.absoluteString);
        }
      }
    }
    out.push(e);
  }
  return JSON.stringify(out);
}
`

// jxaWriteFavorites adds or removes a sidebar favorite through the
// (deprecated, still shipping) LSSharedFileList API. argv: op ("add" |
// "remove"), absolute path, and for remove optionally the URL a special
// item is stored as (iCloud Drive: x-apple-finder:icloud). Prints "ok" on
// success and "missing" when remove finds no matching item; throws
// otherwise. The Go side never calls add for a path already in the list:
// LSSharedFileListInsertItemURL would move that item to the end.
//
// The special-item match compares asURL with the URL the item resolves to.
// LSSharedFileList offers no public call for an item's stored URL, and the
// iCloud Drive bookmark holds only that URL, so resolving it is expected
// to give it back unchanged. That is unverified: should it give nothing,
// the item is skipped like any unresolvable one, remove answers "missing"
// (404 in the API) and the writer stays on.
const jxaWriteFavorites = `
ObjC.import('Foundation');
ObjC.import('CoreServices');
function run(argv) {
  var op = argv[0], target = argv[1], asURL = (argv[2] || '').toLowerCase();
  var list = $.LSSharedFileListCreate(null, $.kLSSharedFileListFavoriteItems, null);
  if (!list) throw new Error('LSSharedFileListCreate failed');
  var url = $.NSURL.fileURLWithPath(target);
  if (op === 'add') {
    var item = $.LSSharedFileListInsertItemURL(list, $.kLSSharedFileListItemLast, null, null, url, null, null);
    if (!item) throw new Error('LSSharedFileListInsertItemURL failed');
    return 'ok';
  }
  if (op === 'remove') {
    var snap = $.LSSharedFileListCopySnapshot(list, null);
    if (!snap) throw new Error('LSSharedFileListCopySnapshot failed');
    var items = ObjC.castRefToObject(snap);
    var want = url.URLByStandardizingPath.path.js;
    var removed = 0;
    for (var i = 0; i < items.count; i++) {
      var it = items.objectAtIndex(i);
      var ref = $.LSSharedFileListItemCopyResolvedURL(it, 3, null);
      if (!ref) continue;
      var u = ObjC.castRefToObject(ref);
      var abs = String(u.absoluteString.js || '').toLowerCase();
      if (u.URLByStandardizingPath.path.js === want || (asURL && abs.indexOf(asURL) === 0)) {
        var st = $.LSSharedFileListItemRemove(list, it);
        if (st !== 0) throw new Error('LSSharedFileListItemRemove failed: ' + st);
        removed++;
      }
    }
    if (removed === 0) return 'missing';
    return 'ok';
  }
  throw new Error('unknown operation');
}
`

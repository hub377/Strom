package mind

// Privacy is decided on the REAL file (B2-03): a link inside a Cloud folder
// that points into an Off folder is the Off folder's file. The privacy hook
// is asked for the link path and for the real path; the stricter answer wins.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// ReasonPrivateFolder is the skip reason of a link into an Off folder.
const ReasonPrivateFolder = "private folder"

// resolveExistingPath resolves symlinks in the longest existing prefix of p
// (the file itself and every folder on the way).
func resolveExistingPath(p string) string {
	rest := ""
	cur := p
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			if rest == "" {
				return r
			}
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		if rest == "" {
			rest = filepath.Base(cur)
		} else {
			rest = filepath.Join(filepath.Base(cur), rest)
		}
		cur = parent
	}
}

// knownPlaces lists the places Strom knows: its own folder, the home
// folder, the watched and on-demand roots. Takes the passage lock.
func (m *Mind) knownPlaces() []string {
	anchors := []string{m.dir, m.opts.Home}
	anchors = append(anchors, m.GetSettings().Roots...)
	m.ps.mu.RLock()
	for r := range m.ps.extra {
		anchors = append(anchors, r)
	}
	m.ps.mu.RUnlock()
	return anchors
}

// pathAliases lists how the system itself aliases the places Strom knows
// (knownPlaces), as {real, as-seen}: macOS /var -> /private/var, a
// symlinked temp dir.
func (m *Mind) pathAliases() [][2]string {
	anchors := m.knownPlaces()
	var out [][2]string
	seen := map[string]bool{}
	for _, x := range anchors {
		if x == "" || !filepath.IsAbs(x) {
			continue
		}
		x = filepath.Clean(x)
		if rx := resolveExistingPath(x); rx != x && !seen[rx] {
			seen[rx] = true
			out = append(out, [2]string{rx, x})
		}
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i][0]) > len(out[j][0]) })
	return out
}

// diskPath returns p as its volume spells it: links resolved (as
// resolveExistingPath does) and every existing component written the way
// its folder lists it. On a case-insensitive volume (macOS) a path typed in
// another case or Unicode form names the same folder, and the scanner
// stores the listed spelling, so this is the spelling to compare with.
// Components that do not exist are kept as given.
func diskPath(p string) string {
	r := resolveExistingPath(filepath.Clean(p))
	if !filepath.IsAbs(r) {
		return r
	}
	comps := strings.FieldsFunc(r, func(c rune) bool { return c == '/' })
	cur := "/"
	for i, c := range comps {
		fi, err := os.Lstat(filepath.Join(cur, c))
		if err != nil {
			return filepath.Join(append([]string{cur}, comps[i:]...)...)
		}
		cur = filepath.Join(cur, listedName(cur, c, fi))
	}
	return cur
}

// listedName returns the name under which dir lists the entry that name
// reaches (fi): name itself when it is listed, otherwise the listed name
// of the same file (another case first, then any other spelling).
func listedName(dir, name string, fi os.FileInfo) string {
	f, err := os.Open(dir)
	if err != nil {
		return name
	}
	names, _ := f.Readdirnames(-1)
	f.Close()
	return listedNameIn(dir, name, fi, names)
}

// listedNameIn is listedName with dir's listing given.
func listedNameIn(dir, name string, fi os.FileInfo, names []string) string {
	var other []string
	for _, n := range names {
		if n == name {
			return name
		}
		if strings.EqualFold(n, name) {
			other = append([]string{n}, other...)
		} else {
			other = append(other, n)
		}
	}
	for _, n := range other {
		if nfi, err := os.Lstat(filepath.Join(dir, n)); err == nil && os.SameFile(nfi, fi) {
			return n
		}
	}
	return name
}

// dirNames caches folder listings for listedPath within one task.
type dirNames map[string][]string

func (c dirNames) names(dir string) ([]string, bool) {
	if v, ok := c[dir]; ok {
		return v, v != nil
	}
	f, err := os.Open(dir)
	if err != nil {
		c[dir] = nil
		return nil, false
	}
	names, _ := f.Readdirnames(-1)
	f.Close()
	if names == nil {
		names = []string{}
	}
	c[dir] = names
	return names, true
}

// listedPath returns p with every existing component written the way its
// folder lists it, links left as they are (unlike diskPath): on a volume
// that ignores case and Unicode form (APFS), "~/documents/taxes" and
// "~/Documents/Taxes" name the same folder, and the scanner stores the
// listed spelling. Components from the first one that does not exist are
// kept as given. cache may be nil.
func listedPath(p string, cache dirNames) string {
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		return p
	}
	if cache == nil {
		cache = dirNames{}
	}
	comps := strings.FieldsFunc(p, func(c rune) bool { return c == '/' })
	cur := "/"
	for i, c := range comps {
		names, ok := cache.names(cur)
		if ok && containsStr(names, c) {
			cur = filepath.Join(cur, c)
			continue
		}
		fi, err := os.Lstat(filepath.Join(cur, c))
		if err != nil || !ok {
			return filepath.Join(append([]string{cur}, comps[i:]...)...)
		}
		cur = filepath.Join(cur, listedNameIn(cur, c, fi, names))
	}
	return cur
}

// foldKey is a loose key of a name under which every spelling a volume
// that ignores case and Unicode form treats as the same name is equal:
// lower case, without any non-ASCII rune, and a combining mark also takes
// the letter before it away ("e"+U+0301 and U+00E9 both give ""). Different
// names can share a key; it only decides whether a path is worth comparing
// on disk (listedPath).
func foldKey(s string) string {
	b := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x80:
			b = append(b, unicode.ToLower(r))
		case unicode.Is(unicode.Mn, r):
			if len(b) > 0 {
				b = b[:len(b)-1]
			}
		}
	}
	return string(b)
}

// mayBeWithin reports whether p could be inside dir under another spelling
// of dir's components (compared with foldKey).
func mayBeWithin(p, dir string) bool {
	pc := strings.FieldsFunc(p, func(c rune) bool { return c == '/' })
	dc := strings.FieldsFunc(dir, func(c rune) bool { return c == '/' })
	if len(pc) < len(dc) {
		return false
	}
	for i := range dc {
		if pc[i] != dc[i] && foldKey(pc[i]) != foldKey(dc[i]) {
			return false
		}
	}
	return true
}

// scopeSpelling returns the spelling under which Strom stores the paths in
// p: its listed spelling (listedPath), written under the watched folder's
// configured spelling when it lies in one. A folder opened in chat as typed
// ("~/documents/taxes") is then read and indexed under the spelling the
// scanner uses, not stored a second time under the typed one.
func (m *Mind) scopeSpelling(p string) string {
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		return p
	}
	cache := dirNames{}
	lp := listedPath(p, cache)
	for _, r := range m.GetSettings().Roots {
		if !mayBeWithin(p, r) && !mayBeWithin(lp, r) {
			continue
		}
		if lr := listedPath(r, cache); within(lp, lr) {
			return filepath.Join(r, strings.TrimPrefix(lp, lr))
		}
	}
	return lp
}

// spellingsOf lists the spellings under which Strom may have stored the
// paths inside root: root as given, its real location as the volume spells
// it (diskPath), and that location as seen through each place Strom knows
// (a watched folder reached through a link, /var for /private/var). places
// is knownPlaces, taken by the caller before any lock.
func spellingsOf(root string, places []string) []string {
	root = filepath.Clean(root)
	out := []string{root}
	add := func(p string) {
		if !containsStr(out, p) {
			out = append(out, p)
		}
	}
	real := diskPath(root)
	add(real)
	for _, x := range places {
		if x == "" || !filepath.IsAbs(x) {
			continue
		}
		x = filepath.Clean(x)
		if dx := diskPath(x); dx != x && within(real, dx) {
			add(filepath.Join(x, strings.TrimPrefix(real, dx)))
		}
	}
	return out
}

// realPathOf returns the real path of p (links resolved for the file and
// every folder on the way), written in the frame the user's folders are
// configured in: a system alias above Strom's known places is mapped back,
// so privacy folders configured through it still match. A result equal to
// the cleaned p means there is no link.
func (m *Mind) realPathOf(p string) string { return m.realPathWith(p, nil) }

// realPathWith is realPathOf with the aliases computed by the caller
// (pathAliases takes the passage lock, which some callers hold).
func (m *Mind) realPathWith(p string, aliases func() [][2]string) string {
	p = filepath.Clean(p)
	r := resolveExistingPath(p)
	if r == p {
		return p
	}
	if aliases == nil {
		aliases = m.pathAliases
	}
	for _, al := range aliases() {
		if within(r, al[0]) && !within(r, al[1]) {
			r = filepath.Join(al[1], strings.TrimPrefix(r, al[0]))
			break
		}
	}
	return r
}

// allowedReal is Models.Allowed on the link path AND on the real path; the
// stricter level wins. linked tells that the real path differs.
func (m *Mind) allowedReal(p string) (ai, cloud, linked bool) {
	return m.allowedRealWith(p, nil)
}

// allowedRealWith is allowedReal with the aliases computed by the caller,
// for callers that hold the passage lock (see realPathWith).
func (m *Mind) allowedRealWith(p string, aliases func() [][2]string) (ai, cloud, linked bool) {
	models := m.getModels()
	ai, cloud = models.Allowed(p)
	if !ai {
		return false, false, false
	}
	r := m.realPathWith(p, aliases)
	if r == filepath.Clean(p) {
		return ai, cloud, false
	}
	ai2, cloud2 := models.Allowed(r)
	return ai && ai2, cloud && cloud2, true
}

// regularNoLink: Lstat-based test that p itself is not a link (used when a
// walker meets an entry).
func isSymlink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

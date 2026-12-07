package mind

// Privacy is decided on the REAL file (B2-03): a link inside a Cloud folder
// that points into an Off folder is the Off folder's file. The privacy hook
// is asked for the link path and for the real path; the stricter answer wins.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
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

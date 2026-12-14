package finder

// Service ties the pieces together for the HTTP layer (internal/fsapi/
// finder_api.go): cached favorites, preferences, known tags and the
// experimental favorites writer. In --test mode everything comes from
// fixtures in $STROM_CONFIG/finder/ and writes are faked.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"strom/internal/execx"
	"strom/internal/platform"
	"strom/internal/store"
)

// lookPath finds a system tool (execx.Tool: fixed folders, never $PATH;
// overridable in tests).
var lookPath = execx.Tool

// CommandTimeout bounds every external command (defaults, osascript).
var CommandTimeout = platform.ExecTimeout("finder-command")

// Runner executes an external command with optional stdin and returns its
// standard output.
type Runner func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)

// ExecRunner runs commands through internal/execx with CommandTimeout.
func ExecRunner(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	s := execx.Spec{Name: name, Args: args, Timeout: CommandTimeout}
	if stdin != nil {
		s.Stdin = bytes.NewReader(stdin)
	}
	res, err := execx.Run(ctx, s)
	if err != nil {
		var te *execx.TimeoutError
		if errors.As(err, &te) || ctx.Err() != nil {
			return nil, fmt.Errorf("%s timed out", name)
		}
		msg := strings.TrimSpace(string(res.Stderr))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		if msg != "" {
			return nil, fmt.Errorf("%s: %v: %s", name, err, msg)
		}
		return nil, fmt.Errorf("%s: %v", name, err)
	}
	return res.Stdout, nil
}

// Options configures a Service.
type Options struct {
	Home string
	// TestDir enables --test mode: fixtures are read from this directory
	// (FavoriteItems.sfl3 / .sfl2, finder-prefs.json) and writes are logged
	// to TestDir/writes.json instead of touching macOS.
	TestDir string
	// Run executes external commands (default ExecRunner).
	Run Runner
	// GOOS overrides runtime.GOOS (tests).
	GOOS string
}

// Snapshot is the GET /api/finder payload.
type Snapshot struct {
	Available         bool       `json:"available"`
	Favorites         []Favorite `json:"favorites"`
	Prefs             Prefs      `json:"prefs"`
	Tags              []Tag      `json:"tags"`
	CanWriteFavorites bool       `json:"canWriteFavorites"`
	Warnings          []string   `json:"warnings"`
	// FavoritesStatus is ok | permission | missing | unreadable |
	// undecodable | n/a (not macOS); FavoritesDiag says what happened to
	// every candidate file (A-04, D-07, E-06).
	FavoritesStatus string   `json:"favoritesStatus"`
	FavoritesDiag   *FavDiag `json:"favoritesDiag,omitempty"`
}

// writeRetryAfter is how long a failed favorites writer stays off.
var writeRetryAfter = 5 * time.Minute

// WriteError is ErrWriteUnsupported plus the reason (the osascript error).
type WriteError struct{ Detail string }

func (e *WriteError) Error() string   { return ErrWriteUnsupported.Error() }
func (e *WriteError) Is(t error) bool { return t == ErrWriteUnsupported }

// writeOffReason says why CanWriteFavorites is false.
func (s *Service) writeOffReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case !s.favReadOK:
		return "Strom could not read the Finder favorites in this session, so it does not write them"
	case s.writeBroke:
		return "The last attempt failed; Strom tries again in a few minutes"
	}
	return "osascript is not available"
}

// ErrWriteUnsupported is returned when the favorites writer failed; the
// message is user-facing.
var ErrWriteUnsupported = errors.New("Writing Finder favorites isn't supported on this Mac")

// ErrFavoriteNotFound is returned when removing an item that Finder's
// sidebar does not hold (or that macOS cannot match: a moved folder, an
// unmounted volume). It is a normal answer and leaves the writer on.
var ErrFavoriteNotFound = errors.New("This item isn't in Finder's sidebar")

// Service is safe for concurrent use.
type Service struct {
	opts Options

	mu         sync.Mutex
	favStamp   string
	favCache   []Favorite
	favWarns   []string
	favErr     error
	favDiag    *FavDiag
	favReadOK  bool // favorites were read and decoded in this session
	prefsAt    time.Time
	prefsCache Prefs
	prefsWarns []string
	writeBroke bool
	brokeAt    time.Time
	// --test mode fake writer state
	fakeList []Favorite
	fakeGen  int
}

// NewService creates a Service. In test mode the fixture directory is
// populated with default fixtures if it does not exist yet, and tag access
// switches to the user.* attribute name.
func NewService(o Options) *Service {
	if o.Run == nil {
		o.Run = ExecRunner
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	s := &Service{opts: o}
	if o.TestDir != "" {
		SetTagTestMode(true)
		if _, err := os.Stat(o.TestDir); errors.Is(err, os.ErrNotExist) {
			_ = WriteTestFixtures(o.TestDir, o.Home)
		}
	}
	return s
}

// TestMode reports whether the service runs on fixtures.
func (s *Service) TestMode() bool { return s.opts.TestDir != "" }

func (s *Service) darwin() bool { return s.opts.GOOS == "darwin" }

// FavoritesPath returns the favorites file in use.
func (s *Service) FavoritesPath() string {
	if s.TestMode() {
		p3 := filepath.Join(s.opts.TestDir, "FavoriteItems.sfl3")
		if _, err := os.Stat(p3); err == nil {
			return p3
		}
		return filepath.Join(s.opts.TestDir, "FavoriteItems.sfl2")
	}
	return FavoritesFile(s.opts.Home)
}

// FavoritesStamp identifies the current favorites state (file mtime/size of
// every candidate, plus fake-writer generation in test mode). It is never
// empty on macOS: a failure to look is part of the stamp, so the poller
// notices when the situation changes (A-04).
func (s *Service) FavoritesStamp() string {
	s.mu.Lock()
	gen := s.fakeGen
	s.mu.Unlock()
	if !s.TestMode() && !s.darwin() {
		return ""
	}
	dir, prefix := s.favDir()
	var listing []string
	des, derr := os.ReadDir(dir)
	for _, de := range des {
		listing = append(listing, de.Name())
	}
	var b strings.Builder
	if derr != nil {
		res, _ := classifyErr(derr)
		b.WriteString("dir:" + res)
	}
	for _, name := range candidateNames(prefix, listing) {
		p := filepath.Join(dir, name)
		fi, err := os.Stat(p)
		if err != nil {
			res, _ := classifyErr(err)
			fmt.Fprintf(&b, "|%s:%s", name, res)
			continue
		}
		fmt.Fprintf(&b, "|%s:%d:%d", name, fi.ModTime().UnixNano(), fi.Size())
	}
	fmt.Fprintf(&b, "|%d", gen)
	return b.String()
}

// favDir returns the folder holding the favorites files and the file name
// prefix.
func (s *Service) favDir() (dir, prefix string) {
	if s.TestMode() {
		return s.opts.TestDir, "FavoriteItems."
	}
	return filepath.Join(s.opts.Home, sflDir), favPrefix
}

// Favorites returns the Finder favorites (cached by file mtime).
func (s *Service) Favorites(ctx context.Context) ([]Favorite, []string, error) {
	stamp := s.FavoritesStamp()
	s.mu.Lock()
	if s.fakeList != nil {
		out := append([]Favorite{}, s.fakeList...)
		s.mu.Unlock()
		return out, nil, nil
	}
	if stamp != "" && stamp == s.favStamp {
		out, w, e := append([]Favorite{}, s.favCache...), append([]string(nil), s.favWarns...), s.favErr
		s.mu.Unlock()
		return out, w, e
	}
	s.mu.Unlock()

	favs, warns, err, diag := s.loadFavorites(ctx)
	s.mu.Lock()
	s.favStamp, s.favCache, s.favWarns, s.favErr = stamp, favs, warns, err
	s.favDiag = diag
	s.favReadOK = err == nil && diag != nil && diag.Status == StatusOK
	s.mu.Unlock()
	return append([]Favorite{}, favs...), warns, err
}

func (s *Service) loadFavorites(ctx context.Context) ([]Favorite, []string, error, *FavDiag) {
	if !s.TestMode() && !s.darwin() {
		return []Favorite{}, nil, nil, nil
	}
	dir, prefix := s.favDir()
	decode := func(b []byte) error { _, _, err := parseRawFavorites(b); return err }
	p, data, undecodable, diag := readFavoritesFiles(dir, prefix, decode)
	if p == "" {
		// Nothing decodes with the built-in parser. On a Mac, macOS itself
		// may still decode a file that was read but has an unknown layout.
		if !s.TestMode() && s.darwin() {
			for _, up := range undecodable {
				if jx, jerr := s.jxaFavorites(ctx, up); jerr == nil {
					diag.Used, diag.Status = filepath.Base(up), StatusOK
					warns := []string{"Finder favorites were decoded by macOS because the built-in decoder doesn't know this file format"}
					return classifyAll(jx, s.opts.Home), warns, nil, &diag
				}
			}
		}
		var warns []string
		if w := diag.Warning(); w != "" {
			warns = append(warns, w)
		}
		return []Favorite{}, warns, nil, &diag
	}
	raws, warns, perr := parseRawFavorites(data)
	if !s.TestMode() && s.darwin() {
		jx, jerr := s.jxaFavorites(ctx, p)
		switch {
		case jerr != nil && perr != nil:
			return []Favorite{}, warns, fmt.Errorf("cannot decode Finder favorites: %v", perr), &diag
		case jerr == nil && (perr != nil || !sameFavorites(raws, jx)):
			warns = append(warns, "Finder favorites were decoded by macOS because the built-in decoder disagreed")
			return classifyAll(jx, s.opts.Home), warns, nil, &diag
		}
	}
	if perr != nil {
		return []Favorite{}, warns, fmt.Errorf("cannot decode Finder favorites: %v", perr), &diag
	}
	return classifyAll(raws, s.opts.Home), warns, nil, &diag
}

// FavoritesDiagnostics returns what happened when the favorites were last
// read (nil before the first read or off macOS).
func (s *Service) FavoritesDiagnostics() *FavDiag {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.favDiag == nil {
		return nil
	}
	d := *s.favDiag
	return &d
}

// favKey is what has to agree between the decoders.
func favKey(r rawFavorite) string {
	if r.URL != "" {
		return "url:" + strings.ToLower(r.URL)
	}
	return "path:" + filepath.Clean(r.Path)
}

func sameFavorites(a, b []rawFavorite) bool {
	var ka, kb []string
	for _, r := range a {
		if !r.Hidden {
			ka = append(ka, favKey(r))
		}
	}
	for _, r := range b {
		if !r.Hidden {
			kb = append(kb, favKey(r))
		}
	}
	if len(ka) != len(kb) {
		return false
	}
	for i := range ka {
		if ka[i] != kb[i] {
			return false
		}
	}
	return true
}

// jxaFavorites decodes the file with Foundation via osascript (darwin).
func (s *Service) jxaFavorites(ctx context.Context, file string) ([]rawFavorite, error) {
	out, err := s.opts.Run(ctx, []byte(jxaReadFavorites), "osascript", "-l", "JavaScript", "-", file)
	if err != nil {
		return nil, err
	}
	var items []struct {
		Name   string `json:"name"`
		URL    string `json:"url"`
		Path   string `json:"path"`
		Hidden bool   `json:"hidden"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &items); err != nil {
		return nil, fmt.Errorf("osascript: bad output: %v", err)
	}
	raws := make([]rawFavorite, 0, len(items))
	for _, it := range items {
		r := rawFavorite{Name: it.Name, Path: it.Path, Hidden: it.Hidden}
		if r.Path == "" {
			if p := fileURLPath(it.URL); p != "" {
				r.Path = p
			} else {
				r.URL = it.URL
			}
		}
		if r.Path == "" && r.URL == "" {
			continue
		}
		raws = append(raws, r)
	}
	return raws, nil
}

// ---------------------------------------------------------------- prefs

const prefsTTL = 3 * time.Second

// Prefs returns the normalized Finder preferences (cached for 3 s).
func (s *Service) Prefs(ctx context.Context) (Prefs, []string) {
	s.mu.Lock()
	if !s.prefsAt.IsZero() && time.Since(s.prefsAt) < prefsTTL {
		p, w := s.prefsCache, append([]string(nil), s.prefsWarns...)
		s.mu.Unlock()
		return p, w
	}
	s.mu.Unlock()
	p, w := s.loadPrefs(ctx)
	s.mu.Lock()
	s.prefsAt, s.prefsCache, s.prefsWarns = time.Now(), p, w
	s.mu.Unlock()
	return p, w
}

func (s *Service) invalidatePrefs() {
	s.mu.Lock()
	s.prefsAt = time.Time{}
	s.mu.Unlock()
}

func (s *Service) testPrefsPath() string { return filepath.Join(s.opts.TestDir, "finder-prefs.json") }

func (s *Service) loadPrefs(ctx context.Context) (Prefs, []string) {
	home := s.opts.Home
	if s.TestMode() {
		p := DefaultPrefs(home)
		data, err := os.ReadFile(s.testPrefsPath())
		if err != nil {
			return p, nil
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			return p, []string{"finder-prefs.json: " + err.Error()}
		}
		fd, _ := m["com.apple.finder"].(map[string]any)
		gd, _ := m["NSGlobalDomain"].(map[string]any)
		ad, _ := m["com.apple.universalaccess"].(map[string]any)
		if fd != nil || gd != nil || ad != nil {
			p = NormalizePrefsAccess(jsonToPlist(fd), jsonToPlist(gd), jsonToPlist(ad), home)
		}
		applyPrefsOverlay(&p, m)
		return p, nil
	}
	if !s.darwin() {
		p := DefaultPrefs(home)
		p.NewWindowTarget, p.NewWindowPath = "home", home
		return p, nil
	}
	var warns []string
	read := func(args ...string) map[string]any {
		out, err := s.opts.Run(ctx, nil, "defaults", args...)
		if err != nil {
			// A missing com.apple.finder domain just means "all defaults".
			if !strings.Contains(err.Error(), "does not exist") {
				warns = append(warns, "Cannot read Finder preferences: "+err.Error())
			}
			return nil
		}
		pl, err := ParsePlist(out)
		if err != nil {
			warns = append(warns, "Cannot parse Finder preferences: "+err.Error())
			return nil
		}
		m, _ := pl.(map[string]any)
		return m
	}
	fd := read("export", "com.apple.finder", "-")
	gd := read("export", "-g", "-")
	// Accessibility › Display: macOS protects this domain (it needs Full
	// Disk Access on some versions), so not being able to read it is normal
	// and not worth a warning; the window and the page know these switches
	// from AppKit and from media queries too.
	var ad map[string]any
	if out, err := s.opts.Run(ctx, nil, "defaults", "export", "com.apple.universalaccess", "-"); err == nil {
		if pl, err := ParsePlist(out); err == nil {
			ad, _ = pl.(map[string]any)
		}
	}
	p := NormalizePrefsAccess(fd, gd, ad, home)
	if data, err := os.ReadFile(systemVersionFile); err == nil {
		p.MacOSMajor = MacOSMajor(data)
	}
	return p, warns
}

// jsonToPlist converts JSON numbers (float64) that are integral to int64 so
// fixtures behave like defaults output.
func jsonToPlist(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		if f, ok := v.(float64); ok && f == float64(int64(f)) {
			v = int64(f)
		}
		out[k] = v
	}
	return out
}

// NewWindowTarget returns the folder new windows should open per Finder's
// "New Finder windows show" setting; home for Recents/Computer, when the
// folder is missing, or off macOS.
func (s *Service) NewWindowTarget(ctx context.Context) string {
	p, _ := s.Prefs(ctx)
	dir := p.StartFolder(s.opts.Home)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return s.opts.Home
	}
	return dir
}

// NewWindowTarget is the convenience form for main.go: real home, real
// Finder preferences (darwin), 5 s timeout. Off macOS it returns home.
func NewWindowTarget() string {
	ctx, cancel := context.WithTimeout(context.Background(), CommandTimeout)
	defer cancel()
	return NewService(Options{}).NewWindowTarget(ctx)
}

// ---------------------------------------------------------------- tags

// KnownTags returns the user's Finder tags (or the 7 colour tags).
func (s *Service) KnownTags() []Tag { return KnownTags(s.opts.Home) }

// ---------------------------------------------------------------- snapshot

// Snapshot assembles the GET /api/finder payload.
func (s *Service) Snapshot(ctx context.Context) Snapshot {
	snap := Snapshot{Warnings: []string{}}
	favs, fw, ferr := s.Favorites(ctx)
	snap.Favorites = favs
	snap.FavoritesStatus = StatusNotApplicable
	if d := s.FavoritesDiagnostics(); d != nil {
		snap.FavoritesDiag = d
		snap.FavoritesStatus = d.Status
		if ferr != nil && d.Status == StatusOK {
			snap.FavoritesStatus = StatusUndecodable
		}
	}
	if snap.Favorites == nil {
		snap.Favorites = []Favorite{}
	}
	snap.Warnings = append(snap.Warnings, fw...)
	if ferr != nil {
		snap.Warnings = append(snap.Warnings, ferr.Error())
	}
	p, pw := s.Prefs(ctx)
	snap.Prefs = p
	snap.Warnings = append(snap.Warnings, pw...)
	snap.Tags = s.KnownTags()
	// Available: Finder integration applies (macOS or --test). Missing
	// favorites are reported as a warning, prefs still apply.
	snap.Available = s.TestMode() || s.darwin()
	snap.CanWriteFavorites = s.CanWriteFavorites()
	return snap
}

// ---------------------------------------------------------------- writer

// CanWriteFavorites reports whether the experimental writer may be tried.
func (s *Service) CanWriteFavorites() bool {
	if s.TestMode() {
		return true
	}
	if !s.darwin() {
		return false
	}
	s.mu.Lock()
	broke, readOK := s.writeBroke, s.favReadOK
	if broke && time.Since(s.brokeAt) > writeRetryAfter {
		s.writeBroke, broke = false, false // A-10: try again after a while
	}
	s.mu.Unlock()
	// The writer stays off unless reading worked in this session: writing
	// into a list we can't even read would be blind.
	if broke || !readOK {
		return false
	}
	_, err := lookPath("osascript")
	return err == nil
}

// AddFavorite adds path to the Finder sidebar (experimental).
func (s *Service) AddFavorite(ctx context.Context, path string) error {
	return s.writeFavorite(ctx, "add", path)
}

// RemoveFavorite removes path from the Finder sidebar (experimental).
func (s *Service) RemoveFavorite(ctx context.Context, path string) error {
	return s.writeFavorite(ctx, "remove", path)
}

func (s *Service) writeFavorite(ctx context.Context, op, path string) error {
	path = filepath.Clean(path)
	if s.TestMode() {
		return s.fakeWrite(ctx, op, path)
	}
	favs, _, _ := s.Favorites(ctx) // also makes sure reading was tried in this session
	if !s.CanWriteFavorites() {
		return &WriteError{Detail: s.writeOffReason()}
	}
	// The writer is on only right after a successful read, so favs is the
	// current list.
	var fav *Favorite
	for i := range favs {
		if favs[i].Path == path {
			fav = &favs[i]
			break
		}
	}
	args := []string{"-l", "JavaScript", "-", op, path}
	switch {
	case op == "add" && fav != nil:
		// LSSharedFileListInsertItemURL moves an item that is already in
		// the list to the given position: inserting it again would move it
		// to the end of Finder's sidebar.
		return nil
	case op == "remove" && fav == nil:
		return ErrFavoriteNotFound
	case op == "remove" && fav.Kind == "special" && fav.Special == "icloud":
		args = append(args, "x-apple-finder:icloud") // stored as this URL, not as the folder
	}
	out, err := s.opts.Run(ctx, []byte(jxaWriteFavorites), "osascript", args...)
	if err == nil && strings.TrimSpace(string(out)) == "missing" {
		return ErrFavoriteNotFound
	}
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		s.mu.Lock()
		s.writeBroke, s.brokeAt = true, time.Now()
		s.mu.Unlock()
		detail := strings.TrimSpace(string(out))
		if err != nil {
			detail = err.Error()
		}
		return &WriteError{Detail: detail}
	}
	s.mu.Lock()
	s.favStamp = "" // force a re-read
	s.mu.Unlock()
	return nil
}

// fakeWrite mutates an in-memory copy of the fixture favorites and logs the
// request to writes.json (never touches the fixture .sfl file).
func (s *Service) fakeWrite(ctx context.Context, op, path string) error {
	s.mu.Lock()
	needInit := s.fakeList == nil
	s.mu.Unlock()
	if needInit {
		favs, _, _ := s.Favorites(ctx)
		s.mu.Lock()
		if s.fakeList == nil {
			s.fakeList = favs
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	switch op {
	case "add":
		exists := false
		for _, f := range s.fakeList {
			if f.Path == path {
				exists = true
			}
		}
		if !exists {
			s.fakeList = append(s.fakeList, classify(rawFavorite{Path: path}, s.opts.Home))
		}
	case "remove":
		var next []Favorite
		for _, f := range s.fakeList {
			if f.Path != path {
				next = append(next, f)
			}
		}
		if len(next) == len(s.fakeList) {
			s.mu.Unlock()
			return ErrFavoriteNotFound // like the real writer
		}
		if next == nil {
			next = []Favorite{}
		}
		s.fakeList = next
	}
	s.fakeGen++
	s.mu.Unlock()
	return s.logWrite(map[string]any{"op": op, "path": path})
}

var writeLogMu sync.Mutex

func (s *Service) logWrite(entry map[string]any) error {
	writeLogMu.Lock()
	defer writeLogMu.Unlock()
	entry["time"] = time.Now().UnixMilli()
	p := filepath.Join(s.opts.TestDir, "writes.json")
	var log []any
	if data, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(data, &log)
	}
	log = append(log, entry)
	return writeJSONFile(p, log)
}

func writeJSONFile(p string, v any) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(p, append(data, '\n'), 0o600)
}

// ---------------------------------------------------------------- fixtures

// WriteTestFixtures creates dir with a realistic FavoriteItems.sfl3
// (Recents, AirDrop, Applications, Desktop, Documents, Downloads, home,
// iCloud Drive) and finder-prefs.json for --test mode.
func WriteTestFixtures(dir, home string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	items := []FixtureItem{
		{Path: "/System/Library/CoreServices/Finder.app/Contents/Resources/MyLibraries/myDocuments.cannedSearch"},
		{URL: "nwnode://domain-AirDrop"},
		{Path: "/Applications"},
		{Path: filepath.Join(home, "Desktop")},
		{Path: filepath.Join(home, "Documents")},
		{Path: filepath.Join(home, "Downloads")},
		{Path: home},
		{URL: "x-apple-finder:icloud"},
	}
	data, err := BuildFavoritesSFL(items)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "FavoriteItems.sfl3"), data, 0o600); err != nil {
		return err
	}
	prefs := map[string]any{
		"com.apple.finder": map[string]any{
			"AppleShowAllFiles":              false,
			"NewWindowTarget":                "PfHm",
			"FXPreferredViewStyle":           "Nlsv",
			"_FXSortFoldersFirst":            true,
			"FXEnableExtensionChangeWarning": true,
			"FXRemoveOldTrashItems":          false,
			"WarnOnEmptyTrash":               true,
		},
		"NSGlobalDomain": map[string]any{"AppleShowAllExtensions": true},
	}
	return writeJSONFile(filepath.Join(dir, "finder-prefs.json"), prefs)
}

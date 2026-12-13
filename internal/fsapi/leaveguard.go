package fsapi

// Leave guard (DESIGN §23, PRIVACY "What can leave this Mac, and when Strom
// asks"): nothing Strom writes reaches a synced folder (iCloud Drive, a File
// Provider folder such as OneDrive/SharePoint, Google Drive, Dropbox, Box) or
// a network share by accident.
//
// Strom has no upload code of its own. Data leaves this Mac when Strom writes
// it into a folder another program syncs, or onto a share. Every feature that
// writes user content therefore asks the guard before it starts:
//
//	leaveGuard(r, sources, dest, what)
//
// The guard answers 409 {"code":"leaves_mac","leave":{items,kind,label,dest,
// what}} when dest is synced or on a network share and at least one source is
// not already in the same provider (same kind and label) — unless
//
//   - the owner allowed that destination folder before ("Don't ask again for
//     this destination": leave-allowed.json in the data folder, never
//     exported, listed and revocable in Settings › Privacy & Security), or
//   - the request carries the confirmation header X-Strom-Leave-OK: 1, which
//     the window sends after the owner confirmed the dialog. The header only
//     counts for the window's and the shell's credential. An agent (MCP) or
//     the client token can never confirm: for them the answer is 403 and
//     only the allow-list opens a destination.
//
// Work that runs unattended (folder rules) has nobody to ask: it runs only
// into destinations on the allow-list and is refused otherwise.
//
// Two things go with a file that is synced already, without any copy: a
// Finder tag (its name can tell a topic, a person or a project) and a name
// Strom proposes from what Strom Mind knows. Adding or recolouring a tag on
// synced files asks (by hand, by Tidy, by Write Topic as Finder Tag; a
// folder rule's tag action needs its folder allowed), removing one does
// not; names ask when Tidy, Collect or an accepted rename proposal creates
// them inside a synced folder. Names the owner types (New Folder, Rename)
// are theirs and never ask.
//
//	GET  /api/leave        → {"allowed":[{path,kind,label,at}]}
//	POST /api/leave        {"allow":path} | {"revoke":path} → same as GET
//	POST /api/leave/check  {"sources":[…],"dest":path,"what":"files"|"tags"|…}
//	                       → {"leave":LeaveInfo|null,"allowed":bool,"stored":{kind,label}}
//
// All three are closed to agents.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"strom/internal/finder"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/leave", a.leaveHandler) // GET + POST
		post("/api/leave/check", a.leaveCheckHandler)
	})
}

// LeaveLocalHeader is the owner's other answer to the dialog of an export
// or a pack: "keep it on this Mac" (Strom's own folder is used instead).
const LeaveLocalHeader = "X-Strom-Leave-Local"

func leaveWantsLocal(r *http.Request) bool {
	return leaveCanConfirm(r) && strings.TrimSpace(r.Header.Get(LeaveLocalHeader)) == "1"
}

// LeaveOKHeader is the confirmation the window sends after the owner agreed.
const LeaveOKHeader = "X-Strom-Leave-OK"

// CodeLeavesMac is the error code of a write that needs the confirmation.
const CodeLeavesMac = "leaves_mac"

// What leaves (LeaveInfo.What).
const (
	leaveFiles  = "files"  // files or folders copied, moved, extracted, compressed
	leaveTags   = "tags"   // Finder tags written onto files that are synced
	leaveExport = "export" // a report, diagnostics archive or configuration file
	leavePack   = "pack"   // a context pack (CONTEXT.md, copies)
	leaveRule   = "rule"   // a folder rule's destination (allowed once, it runs unattended)
	// leaveRuleTags: a folder rule that tags the files of a synced folder
	// (allowed once, like a destination).
	leaveRuleTags = "ruletags"
	// leaveNames: folder or file names Strom proposes from what Strom Mind
	// knows (topics, people, projects), created inside a synced folder.
	leaveNames = "names"
)

// LeaveInfo describes what would leave this Mac.
type LeaveInfo struct {
	// Items is the number of items (top level) that are not in the
	// destination's provider yet.
	Items int `json:"items"`
	// Kind is "synced" or "network"; Label names the provider or share.
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
	// Dest is the folder the owner can allow.
	Dest string `json:"dest"`
	What string `json:"what"`
	// Of is the number of items the request named, when only some of them
	// are synced (a mixed selection that gets a tag).
	Of int `json:"of,omitempty"`
	// Names is the number of new folder names that go along with the tags
	// (Tidy Folder, mode Folders and Tags).
	Names int `json:"names,omitempty"`
}

// Text is the sentence shown to people (and written to logs).
func (li LeaveInfo) Text() string {
	n := plural(li.Items, "item", "items")
	where := "is synced with " + li.Label
	if li.Label == "" {
		where = "is synced with a cloud service"
	}
	if li.Kind == storageNetwork {
		where = "is on the network share " + li.Label
		if li.Label == "" {
			where = "is on a network share"
		}
	}
	switch li.What {
	case leaveTags:
		also := ""
		if li.Names > 0 {
			also = " The new folder names go with it too."
		}
		return fmt.Sprintf("The tags of %s will leave this Mac: the folder %s, and tags travel with the files.%s", n, where, also)
	case leaveRuleTags:
		return "This rule will write tags onto synced files by itself: the folder " + where + ", and tags travel with the files."
	case leaveNames:
		what := "the new folder names go with it"
		if li.Items == 1 {
			what = "the new name goes with it"
		}
		return "Names Strom proposes will leave this Mac: the folder " + where + ", and " + what + "."
	case leaveExport:
		return "This file will leave this Mac: the folder " + where + "."
	case leaveRule:
		return "This rule will send items off this Mac by itself: its destination " + where + "."
	case leavePack:
		return "This context pack will leave this Mac: its folder " + where + "."
	}
	return n + " will leave this Mac: the destination " + where + "."
}

// leaveError is the guard's refusal.
type leaveError struct {
	info  LeaveInfo
	agent bool // the caller can't confirm (agent, client token, unattended)
}

func (e *leaveError) Error() string {
	if e.agent {
		return e.info.Text() + " Only the owner can allow this destination, in Strom (Settings › Privacy & Security)."
	}
	// shown where nobody can be asked on the spot (Shortcuts, Services): the
	// window shows its own dialog instead
	return e.info.Text() + " Do it in Strom's window, where Strom asks, or tick “Don’t ask again for this folder” there once."
}

// leaveBody is the JSON body of a refusal.
func (e *leaveError) body() map[string]any {
	return map[string]any{"error": e.Error(), "code": CodeLeavesMac, "leave": e.info}
}

func (e *leaveError) status() int {
	if e.agent {
		return http.StatusForbidden
	}
	return http.StatusConflict
}

// ---------------------------------------------------------------- classify

// leaveStored says where p lives or would live (p need not exist: the
// nearest existing folder above it decides, links resolved).
func leaveStored(c *storageClassifier, p string) (kind, label string) {
	if k, l := c.textual(p); k != "" {
		return leaveKind(k), l
	}
	q := p
	for {
		if _, err := os.Lstat(q); err == nil {
			break
		}
		d := filepath.Dir(q)
		if d == q {
			break
		}
		q = d
	}
	real, err := filepath.EvalSymlinks(q)
	if err != nil || real == q {
		return "", ""
	}
	k, l := c.textual(real + strings.TrimPrefix(p, q))
	return leaveKind(k), l
}

// leaveKind keeps the kinds that are not on this Mac alone.
func leaveKind(k string) string {
	switch k {
	case storageSynced, storageOnline:
		return storageSynced
	case storageNetwork:
		return storageNetwork
	}
	return "" // this Mac's disk, or another local disk
}

// leaveInfo reports what would leave this Mac when sources are written into
// dest, ignoring the allow-list. nil: nothing leaves (dest is on this Mac,
// or every source is in the same provider already).
func (a *API) leaveInfo(sources []string, dest, what string) *LeaveInfo {
	c := a.newStorageClassifier()
	dk, dl := leaveStored(c, dest)
	if dk == "" {
		return nil
	}
	n := 0
	for _, s := range sources {
		if arch, virtual, _ := parseArchivePath(s); virtual {
			s = arch.Archive // an item inside an archive lives where the archive lives
		}
		sk, sl := c.classify(s, false, false)
		if leaveKind(sk) == dk && sl == dl {
			continue
		}
		n++
	}
	if n == 0 {
		return nil
	}
	return &LeaveInfo{Items: n, Kind: dk, Label: dl, Dest: dest, What: what}
}

// leaveInfoContent is leaveInfo for content Strom produces itself (an
// export, a pack): n items written into dest.
func (a *API) leaveInfoContent(n int, dest, what string) *LeaveInfo {
	dk, dl := leaveStored(a.newStorageClassifier(), dest)
	if dk == "" || n <= 0 {
		return nil
	}
	return &LeaveInfo{Items: n, Kind: dk, Label: dl, Dest: dest, What: what}
}

// leaveInfoInPlace reports the items of paths that are synced or on a share
// themselves (tags written onto them travel with them). Dest is the folder
// of the first such item.
func (a *API) leaveInfoInPlace(paths []string, what string) *LeaveInfo {
	c := a.newStorageClassifier()
	var li *LeaveInfo
	for _, p := range paths {
		k, l := c.classify(p, false, false)
		if k = leaveKind(k); k == "" {
			continue
		}
		if li == nil {
			li = &LeaveInfo{Kind: k, Label: l, Dest: filepath.Dir(p), What: what}
		}
		li.Items++
	}
	return li
}

// leaveInPlacePending is leaveInfoInPlace without the items whose folder
// the owner allowed: what is left needs the confirmation. total is the
// number of items the request named (LeaveInfo.Of when only some count).
func (a *API) leaveInPlacePending(paths []string, total int, what string) *LeaveInfo {
	var ask []string
	allowed := map[string]bool{}
	for _, p := range paths {
		d := filepath.Dir(p)
		ok, seen := allowed[d]
		if !seen {
			ok = a.leaveAllowed(d)
			allowed[d] = ok
		}
		if !ok {
			ask = append(ask, p)
		}
	}
	li := a.leaveInfoInPlace(ask, what)
	if li != nil && total > li.Items {
		li.Of = total
	}
	return li
}

// leaveDecideInPlace is the guard for something written onto items where
// they are (tags): nil when none of them is synced or on a share, their
// folders are allowed, or the owner confirmed.
func (a *API) leaveDecideInPlace(r *http.Request, paths []string, total int, what string) error {
	if leaveConfirmed(r) {
		return nil
	}
	li := a.leaveInPlacePending(paths, total, what)
	if li == nil {
		return nil
	}
	return &leaveError{info: *li, agent: !leaveCanConfirm(r)}
}

// tagsAddChange reports whether adding the tags changes cur: a tag that is
// missing, or one that gets another colour. A file that carries exactly
// these tags already gets nothing new.
func tagsAddChange(cur, add []finder.Tag) bool {
	for _, t := range add {
		t = finder.NormalizeTag(t)
		if t.Name == "" {
			continue
		}
		found := false
		for _, c := range cur {
			if strings.EqualFold(c.Name, t.Name) {
				found = c.Color == t.Color
				if !found {
					return true
				}
				break
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// leaveUnattendedTags is the guard for a folder rule that tags p (in dir,
// where p lies or will lie): only an allowed folder.
func (a *API) leaveUnattendedTags(dir string) error {
	li := a.leaveInfoContent(1, dir, leaveRuleTags)
	if li == nil || a.leaveAllowed(dir) {
		return nil
	}
	return &leaveError{info: *li, agent: true}
}

// ---------------------------------------------------------------- the guard

// leaveCanConfirm reports whether r comes from the owner's window (or the
// native shell acting for it) and carries the confirmation.
func leaveCanConfirm(r *http.Request) bool {
	if r == nil || IsMCPRequest(r) {
		return false
	}
	if cred, ok := CredentialOf(r); ok && cred != CredUI && cred != CredShell {
		return false
	}
	return true
}

func leaveConfirmed(r *http.Request) bool {
	return leaveCanConfirm(r) && strings.TrimSpace(r.Header.Get(LeaveOKHeader)) == "1"
}

// leaveDecide applies the allow-list and the confirmation to li (nil = fine).
func (a *API) leaveDecide(r *http.Request, li *LeaveInfo) error {
	if li == nil || a.leaveAllowed(li.Dest) || leaveConfirmed(r) {
		return nil
	}
	return &leaveError{info: *li, agent: !leaveCanConfirm(r)}
}

// leaveGuard is the check every write feature runs before it starts: nil
// when nothing leaves this Mac, the destination is allowed, or the owner
// confirmed; otherwise the refusal (fail writes it).
func (a *API) leaveGuard(r *http.Request, sources []string, dest, what string) error {
	return a.leaveDecide(r, a.leaveInfo(sources, dest, what))
}

// cleanPaths cleans the paths that can be cleaned (the others fail later,
// per item, where the feature reports them).
func (a *API) cleanPaths(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if p, err := a.cleanPath(s); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// jobLeaveGuard is the guard for a validated job request.
func (a *API) jobLeaveGuard(r *http.Request, req jobReq) error {
	switch req.Kind {
	case "copy", "move", "compress":
		return a.leaveGuard(r, a.cleanPaths(req.Sources), req.Dest, leaveFiles)
	case "extract":
		return a.leaveGuard(r, []string{req.Archive}, req.Dest, leaveFiles)
	}
	return nil // trash: nothing is written
}

// leaveGuardContent is leaveGuard for content Strom produces itself.
func (a *API) leaveGuardContent(r *http.Request, n int, dest, what string) error {
	return a.leaveDecide(r, a.leaveInfoContent(n, dest, what))
}

// leaveUnattended is the guard for work nobody watches (folder rules): only
// the allow-list opens a destination.
func (a *API) leaveUnattended(sources []string, dest, what string) error {
	li := a.leaveInfo(sources, dest, what)
	if li == nil || a.leaveAllowed(li.Dest) {
		return nil
	}
	return &leaveError{info: *li, agent: true}
}

// ruleLeaveDest is the fixed part of a rule destination: the folder above
// the first token ("~/OneDrive/Scans/{YYYY}" → ~/OneDrive/Scans).
func (a *API) ruleLeaveDest(to string) string {
	if i := strings.IndexByte(to, '{'); i >= 0 {
		to = to[:i]
		if !strings.HasSuffix(to, "/") {
			to = filepath.Dir(to)
		}
	}
	p, err := a.cleanPath(to)
	if err != nil {
		return ""
	}
	return p
}

// rulesLeavePending lists the destinations of enabled rules (move, copy, extract to, compress to)
// that would take items off this Mac and are not allowed yet.
func (a *API) rulesLeavePending(rules []Rule) []LeaveInfo {
	var out []LeaveInfo
	seen := map[string]bool{}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		folder, err := a.cleanPath(r.Folder)
		if err != nil {
			continue
		}
		at := folder // where the item is when an action runs
		for _, ac := range r.Actions {
			switch ac.Type {
			case "tag":
				// tags written onto synced files travel with them: the
				// folder they lie in needs the permission (untag sends
				// nothing new)
				if at == "" || seen[at] || a.leaveAllowed(at) {
					continue
				}
				if li := a.leaveInfoContent(1, at, leaveRuleTags); li != nil {
					seen[at] = true
					out = append(out, *li)
				}
				continue
			case "move":
				at = a.ruleLeaveDest(ac.To)
			case "copy":
			case "extract", "compress":
				if ac.To == "" {
					continue // next to the item
				}
			default:
				continue
			}
			dest := a.ruleLeaveDest(ac.To)
			if dest == "" || seen[dest] {
				continue
			}
			if li := a.leaveInfo([]string{folder}, dest, leaveRule); li != nil && !a.leaveAllowed(dest) {
				seen[dest] = true
				out = append(out, *li)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- allow-list

// LeaveAllowed is one destination the owner allowed.
type LeaveAllowed struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
	At    string `json:"at"` // RFC 3339
}

type leaveStore struct {
	mu     sync.Mutex
	loaded bool
	list   []LeaveAllowed
}

func (a *API) leaveStore() *leaveStore {
	return a.State("leave", func() any { return &leaveStore{} }).(*leaveStore)
}

// leaveFile holds the allow-list. It is not part of a configuration export:
// a permission to write into a synced folder is given on one Mac, for the
// folders of that Mac.
func (a *API) leaveFile() string { return filepath.Join(a.opts.ConfigDir, "leave-allowed.json") }

func (a *API) leaveList() []LeaveAllowed {
	st := a.leaveStore()
	st.mu.Lock()
	defer st.mu.Unlock()
	a.leaveLoadLocked(st)
	return append([]LeaveAllowed(nil), st.list...)
}

func (a *API) leaveLoadLocked(st *leaveStore) {
	if st.loaded {
		return
	}
	st.loaded = true
	b, err := os.ReadFile(a.leaveFile())
	if err != nil {
		return
	}
	var f struct {
		Allowed []LeaveAllowed `json:"allowed"`
	}
	if json.Unmarshal(b, &f) != nil {
		return // unreadable: nothing is allowed (fail closed)
	}
	for _, e := range f.Allowed {
		if filepath.IsAbs(e.Path) {
			e.Path = filepath.Clean(e.Path)
			st.list = append(st.list, e)
		}
	}
}

func (a *API) leaveSaveLocked(st *leaveStore) error {
	if a.opts.ConfigDir == "" {
		return nil
	}
	b, err := json.MarshalIndent(map[string]any{"allowed": st.list}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.opts.ConfigDir, 0o700); err != nil {
		return err
	}
	tmp := a.leaveFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.leaveFile())
}

func leaveReal(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func leaveWithin(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// leaveAllowed reports whether the owner allowed dest: an allowed folder
// covers itself and everything inside it.
func (a *API) leaveAllowed(dest string) bool {
	dest = filepath.Clean(dest)
	list := a.leaveList()
	if len(list) == 0 {
		return false
	}
	real := leaveReal(dest)
	for _, e := range list {
		if leaveWithin(dest, e.Path) || leaveWithin(real, e.Path) || leaveWithin(real, leaveReal(e.Path)) {
			return true
		}
	}
	return false
}

// leaveAllow adds dest to the allow-list. Only a destination that is synced
// or on a share can be allowed (anything else needs no permission).
func (a *API) leaveAllow(dest string) error {
	dest = filepath.Clean(dest)
	k, l := leaveStored(a.newStorageClassifier(), dest)
	if k == "" {
		return badRequest("This folder is on this Mac: nothing to allow")
	}
	st := a.leaveStore()
	st.mu.Lock()
	defer st.mu.Unlock()
	a.leaveLoadLocked(st)
	for _, e := range st.list {
		if e.Path == dest {
			return nil
		}
	}
	st.list = append(st.list, LeaveAllowed{Path: dest, Kind: k, Label: l, At: time.Now().UTC().Format(time.RFC3339)})
	sort.SliceStable(st.list, func(i, j int) bool { return lessName(st.list[i].Path, st.list[j].Path) })
	return a.leaveSaveLocked(st)
}

func (a *API) leaveRevoke(dest string) error {
	dest = filepath.Clean(dest)
	st := a.leaveStore()
	st.mu.Lock()
	defer st.mu.Unlock()
	a.leaveLoadLocked(st)
	keep := st.list[:0]
	for _, e := range st.list {
		if e.Path != dest {
			keep = append(keep, e)
		}
	}
	st.list = keep
	return a.leaveSaveLocked(st)
}

// ---------------------------------------------------------------- HTTP

func (a *API) leaveHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var req struct {
			Allow  string `json:"allow"`
			Revoke string `json:"revoke"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		if !leaveCanConfirm(r) {
			writeErrCode(w, http.StatusForbidden, CodeScope, "Only the owner can change this, in Strom's window.")
			return
		}
		var err error
		switch {
		case req.Allow != "":
			var p string
			if p, err = a.cleanPath(req.Allow); err == nil {
				err = a.leaveAllow(p)
			}
		case req.Revoke != "":
			var p string
			if p, err = a.cleanPath(req.Revoke); err == nil {
				err = a.leaveRevoke(p)
			}
		default:
			err = badRequest("Nothing to do (allow or revoke)")
		}
		if err != nil {
			fail(w, err)
			return
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	list := a.leaveList()
	if list == nil {
		list = []LeaveAllowed{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"allowed": list})
}

func (a *API) leaveCheckHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sources []string `json:"sources"`
		Dest    string   `json:"dest"`
		What    string   `json:"what"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	dest, err := a.cleanPath(req.Dest)
	if err != nil {
		fail(w, err)
		return
	}
	var li *LeaveInfo
	switch req.What {
	case "", leaveFiles:
		srcs := make([]string, 0, len(req.Sources))
		for _, s := range req.Sources {
			if p, err := a.cleanPath(s); err == nil {
				srcs = append(srcs, p)
			}
		}
		li = a.leaveInfo(srcs, dest, leaveFiles)
	case leaveExport, leavePack:
		li = a.leaveInfoContent(1, dest, req.What)
	default:
		fail(w, badRequest("Invalid what: %s", req.What))
		return
	}
	k, l := leaveStored(a.newStorageClassifier(), dest)
	st := storedDesc{Kind: "local"}
	if k != "" {
		st = storedDesc{Kind: k, Label: l}
	}
	out := map[string]any{"leave": li, "allowed": a.leaveAllowed(dest), "stored": st}
	if li != nil {
		out["text"] = li.Text()
	}
	writeJSON(w, http.StatusOK, out)
}

// LocalPacksDir is the pack folder Strom offers when the configured one is
// synced: inside its own data folder, which no provider syncs.
func (a *API) LocalPacksDir() string { return filepath.Join(a.opts.ConfigDir, "packs") }

// packLeaveGuard guards every pack that is written (CONTEXT.md and
// context.json hold summaries and snippets of the files, mode "copies" the
// files themselves): a pack folder that is synced (iCloud Desktop &
// Documents, a OneDrive folder backup) or on a share needs the owner's
// confirmation, whatever the privacy level of the files.
func (a *API) packLeaveGuard(r *http.Request, m interface{ PackDirNow() string }) error {
	return a.leaveGuardContent(r, 1, m.PackDirNow(), leavePack)
}

// packLeaveFail writes the refusal with the local folder Strom offers.
func (a *API) packLeaveFail(w http.ResponseWriter, err error) {
	var le *leaveError
	if !errors.As(err, &le) {
		fail(w, err)
		return
	}
	body := le.body()
	if !le.agent {
		body["localDir"] = a.LocalPacksDir()
	}
	writeJSON(w, le.status(), body)
}

// exportLeaveGuard decides where an export (diagnostics, Health report,
// configuration) is saved: dir (~/Downloads) unless it is synced or on a
// share; then the owner is asked (409 with "localDir") and either confirms
// or has it saved into local, a folder of Strom's own. ok=false: the
// response was written.
func (a *API) exportLeaveGuard(w http.ResponseWriter, r *http.Request, dir, local string) (string, bool) {
	li := a.leaveInfoContent(1, dir, leaveExport)
	if li == nil || dir == local {
		return dir, true
	}
	if leaveWantsLocal(r) {
		if err := os.MkdirAll(local, 0o700); err != nil {
			fail(w, err)
			return "", false
		}
		return local, true
	}
	if err := a.leaveDecide(r, li); err != nil {
		var le *leaveError
		errors.As(err, &le)
		body := le.body()
		if !le.agent {
			body["localDir"] = local
		}
		writeJSON(w, le.status(), body)
		return "", false
	}
	return dir, true
}

// leaveFail writes the guard's refusal (other errors go through fail).
func leaveFail(w http.ResponseWriter, e *leaveError) {
	writeJSON(w, e.status(), e.body())
}

package mind

// Proposals, learning and suppression (§19.4).

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"strom/internal/safego"
)

// Proposal kinds.
const (
	PropLink    = "link"
	PropEntity  = "entity"
	PropMerge   = "merge"
	PropName    = "name"
	PropPlace   = "place"
	PropCluster = "cluster"
	PropVersion = "version"
	// PropWatchFolder (1.1.2, §19.18): "You often work in ~/x — include it in
	// Strom Mind?" Created only by the folder learner (createdBy "learning");
	// never by agents, the gardener or the HTTP API.
	PropWatchFolder = "watch-folder"
)

// Proposal statuses.
const (
	StatusOpen     = "open"
	StatusAccepted = "accepted"
	StatusRejected = "rejected"
	StatusFailed   = "failed"
	StatusStale    = "stale"
)

// Inbox sizing.
var (
	InboxTarget     = 10 // rules proposals kept open
	InboxMax        = 30 // incl. gardener/agent proposals
	AgentInboxMax   = 10 // open proposals of all agents together, within InboxMax
	MaxAddPerCall   = 20
	keepClosedProps = 300
)

// inboxCap says how addLocked limits the inbox.
type inboxCap int

const (
	// capInbox: at most InboxMax open proposals in all (gardener, agents,
	// the HTTP API, the folder learner).
	capInbox inboxCap = iota
	// capRules: the rules generator, with the adaptive threshold and its own
	// share of InboxTarget (the lowest is replaced).
	capRules
	// capNone: asked for by one of the user's folder rules (propose-place).
	capNone
)

// EntityRef names an entity (existing or to be created).
type EntityRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Proposal is one suggestion in the inbox.
//
// Kind-specific fields:
//
//	link:    targets = files; to = entity/cluster id (or entity = {name,type})
//	entity:  entity = {name,type}; targets = files to link (optional)
//	merge:   targets = [entity to keep, entities merged into it…]
//	name:    targets = [file]; newName
//	place:   targets = files; dest = folder path
//	cluster: targets = files; label; to = existing cluster id (optional)
//	version: targets = [kept file, byte-identical copies…]; accepting moves the copies to the Trash
//	         (only for proven duplicates: same size and SHA-256, verified again on accept)
type Proposal struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	Detail     string     `json:"detail,omitempty"`
	Targets    []string   `json:"targets"`
	Paths      []string   `json:"paths,omitempty"`
	To         string     `json:"to,omitempty"`
	Entity     *EntityRef `json:"entity,omitempty"`
	Dest       string     `json:"dest,omitempty"`
	NewName    string     `json:"newName,omitempty"`
	Label      string     `json:"label,omitempty"`
	Confidence float64    `json:"confidence"`
	Evidence   []string   `json:"evidence"`
	CreatedBy  string     `json:"createdBy"`
	Created    int64      `json:"created"`
	Status     string     `json:"status"`
	Decided    int64      `json:"decided,omitempty"`
	Result     string     `json:"result,omitempty"`
	Features   []string   `json:"features,omitempty"`
	Sig        string     `json:"sig,omitempty"`
	// Source says who made the proposal, for the UI: "strom", "gardener",
	// "model: <name>" or "agent: <client>" (G1-08).
	Source string `json:"source,omitempty"`
	// Verify holds what was known about each target file when the proposal
	// was made; Accept checks it again. Version proposals carry the SHA-256.
	Verify []FileStamp `json:"verify,omitempty"`
	// Undo is set on an accepted link, entity, merge, cluster or watch-folder
	// proposal: what is needed to revert that accept (UndoAccept, m_undo.go).
	Undo *AcceptUndo `json:"undo,omitempty"`
	// confCap (not saved) bounds the confidence when the evidence is weak.
	confCap float64
	// watch-folder only (§19.18)
	Folder       string `json:"folder,omitempty"`       // the folder to watch
	Privacy      string `json:"privacy,omitempty"`      // inherited level: local|cloud
	PrivacyLabel string `json:"privacyLabel,omitempty"` // "Local — local models only"
	External     bool   `json:"external,omitempty"`     // external drive / network mount: accept needs confirm
	Promote      bool   `json:"promote,omitempty"`      // already an on-demand ("Extra") root
}

// Stat counts decisions for learning.
type Stat struct {
	Acc int `json:"acc"`
	Rej int `json:"rej"`
}

func validKind(k string) bool {
	switch k {
	case PropLink, PropEntity, PropMerge, PropName, PropPlace, PropCluster, PropVersion:
		return true
	}
	return false
}

func logit(p float64) float64 {
	p = math.Min(0.999, math.Max(0.001, p))
	return math.Log(p / (1 - p))
}

func sigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// adjustLocked applies the learnt accept/reject statistics of the kind and
// its features (logistic adjustment).
func (m *Mind) adjustLocked(kind string, features []string, base float64) float64 {
	x := logit(base)
	if s := m.stats[kind]; s != nil {
		x += 0.5 * math.Log(float64(s.Acc+1)/float64(s.Rej+1))
	}
	for _, f := range features {
		if s := m.stats[kind+"|"+f]; s != nil {
			x += 0.8 * math.Log(float64(s.Acc+1)/float64(s.Rej+1))
		}
	}
	return math.Round(sigmoid(x)*1000) / 1000
}

// thresholdLocked is the adaptive minimum confidence of a kind.
func (m *Mind) thresholdLocked(kind string) float64 {
	t := 0.5
	if s := m.stats[kind]; s != nil {
		t += 0.06 * float64(s.Rej-s.Acc)
	}
	return math.Min(0.9, math.Max(0.35, t))
}

// suppressedLocked reports whether p matches a rejection: same signature,
// a feature rejected ≥ 2× and never accepted, or "never for this folder".
func (m *Mind) suppressedLocked(p *Proposal) bool {
	if p.Kind == PropWatchFolder {
		return m.watchBlockedLocked(p.Folder) != ""
	}
	if _, ok := m.rejected[p.Sig]; ok {
		return true
	}
	for _, f := range p.Features {
		if s := m.stats[p.Kind+"|"+f]; s != nil && s.Rej >= 2 && s.Acc == 0 {
			return true
		}
		if strings.HasPrefix(f, "folder:") {
			dir := strings.TrimPrefix(f, "folder:")
			if m.never[p.Kind+"|"+dir] || m.never["*|"+dir] {
				return true
			}
		}
	}
	return false
}

// addLocked inserts p unless duplicate/suppressed, below the threshold or
// without room in the inbox (limit); returns the stored proposal.
func (m *Mind) addLocked(p *Proposal, limit inboxCap) *Proposal {
	st, _ := m.addWhyLocked(p, limit)
	return st
}

// addWhyLocked is addLocked that also says when p was refused for want of
// room in the inbox (inboxFull); the reason is "" otherwise.
func (m *Mind) addWhyLocked(p *Proposal, limit inboxCap) (*Proposal, string) {
	p.Sig = m.sigLocked(p)
	if p.Source == "" {
		p.Source = SourceLabel(p.CreatedBy)
	}
	if IsAgentSource(p.CreatedBy) && p.Confidence > AgentConfidenceCap {
		p.Confidence = AgentConfidenceCap
	}
	if p.confCap > 0 && p.Confidence > p.confCap {
		p.Confidence = p.confCap
	}
	if p.Kind != PropWatchFolder && p.Verify == nil {
		p.Verify = m.stampsLocked(p)
	}
	if m.suppressedLocked(p) {
		return nil, ""
	}
	for _, q := range m.props {
		if q.Sig == p.Sig && (q.Status == StatusOpen || (q.Status == StatusAccepted && p.Kind != PropWatchFolder)) {
			if q.Status == StatusOpen {
				if p.Confidence > q.Confidence {
					q.Confidence = p.Confidence
					q.Evidence = p.Evidence
				}
				// the same change after a save of one file: use the fresh stamps
				if p.Verify != nil {
					q.Verify = p.Verify
					if p.Kind == PropVersion {
						q.Targets, q.Detail = p.Targets, p.Detail
						m.fillPathsLocked(q)
					}
				}
				m.dirty = true
			}
			return nil, ""
		}
	}
	if limit == capRules && p.Confidence < m.thresholdLocked(p.Kind) {
		return nil, ""
	}
	open := m.openLocked()
	switch limit {
	case capRules:
		var rules []*Proposal
		for _, q := range open {
			if q.CreatedBy == "rules" {
				rules = append(rules, q)
			}
		}
		if len(rules) >= InboxTarget {
			low := rules[len(rules)-1]
			if low.Confidence >= p.Confidence {
				return nil, ""
			}
			low.Status = StatusStale
			low.Decided = m.nowMs()
		}
	case capInbox:
		if why := inboxFull(p, open); why != "" {
			return nil, why
		}
	}
	m.nextProp++
	p.ID = "p" + strconv.Itoa(m.nextProp)
	p.Status = StatusOpen
	p.Created = m.nowMs()
	if p.Evidence == nil {
		p.Evidence = []string{}
	}
	m.fillPathsLocked(p)
	m.props = append(m.props, p)
	m.dirty = true
	return p, ""
}

// inboxFull says why an inbox with these open proposals has no room for p:
// it is full (InboxMax), or p comes from an agent and all agents together
// already hold AgentInboxMax, so that an agent can never crowd out Strom's
// own suggestions. "" when there is room.
func inboxFull(p *Proposal, open []*Proposal) string {
	if len(open) >= InboxMax {
		return "the inbox is full; wait until the user has decided on some proposals"
	}
	if !IsAgentSource(p.CreatedBy) {
		return ""
	}
	agents := 0
	for _, q := range open {
		if IsAgentSource(q.CreatedBy) {
			agents++
		}
	}
	if agents >= AgentInboxMax {
		// no count: an agent must not learn how many proposals it cannot see
		return "the inbox holds as many open proposals from agents as it takes; wait until the user has decided on some"
	}
	return ""
}

func (m *Mind) fillPathsLocked(p *Proposal) {
	p.Paths = nil
	if p.Kind == PropWatchFolder {
		p.Paths = []string{p.Folder}
		return
	}
	for _, t := range p.Targets {
		if n := m.g.Nodes[t]; n != nil && n.Path != "" {
			p.Paths = append(p.Paths, n.Path)
		}
	}
}

// openLocked returns open proposals by confidence (desc).
func (m *Mind) openLocked() []*Proposal {
	var out []*Proposal
	for _, p := range m.props {
		if p.Status == StatusOpen {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Confidence != out[j].Confidence {
			return out[i].Confidence > out[j].Confidence
		}
		return out[i].Created < out[j].Created
	})
	return out
}

// Proposals returns proposals with the given status ("" or "open" → open,
// "all" → every kept proposal, newest first).
func (m *Mind) Proposals(status string, limit int) []Proposal {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var list []*Proposal
	if status == "" || status == StatusOpen {
		list = m.openLocked()
	} else {
		for i := len(m.props) - 1; i >= 0; i-- {
			if status == "all" || m.props[i].Status == status {
				list = append(list, m.props[i])
			}
		}
	}
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	out := make([]Proposal, len(list))
	for i, p := range list {
		out[i] = outProposal(p)
	}
	return out
}

// GetProposal returns one proposal.
func (m *Mind) GetProposal(id string) (Proposal, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.props {
		if p.ID == id {
			return outProposal(p), nil
		}
	}
	return Proposal{}, ErrNotFound
}

func (m *Mind) trimClosedLocked() {
	closed := 0
	for _, p := range m.props {
		if p.Status != StatusOpen {
			closed++
		}
	}
	if closed <= keepClosedProps {
		return
	}
	drop := closed - keepClosedProps
	kept := m.props[:0]
	for _, p := range m.props {
		if p.Status != StatusOpen && drop > 0 {
			drop--
			continue
		}
		kept = append(kept, p)
	}
	m.props = kept
}

// ------------------------------------------------------------- external

// AddProposals validates and adds proposals from the gardener, a model or an
// MCP agent (createdBy e.g. "gardener", "model:qwen3.5:4b", "agent:claude").
// Targets may be node ids or absolute paths; at most MaxAddPerCall are
// accepted per call. Returns the stored proposals (suppressed/duplicate
// ones are skipped) and an error only when nothing valid was given.
func (m *Mind) AddProposals(ps []Proposal, createdBy string) ([]Proposal, error) {
	if createdBy == "" {
		createdBy = "agent"
	}
	if len(ps) > MaxAddPerCall {
		ps = ps[:MaxAddPerCall]
	}
	agent := IsAgentSource(createdBy)
	// content proof for "trash" proposals needs file reads: outside the lock
	type proof struct {
		stamps []FileStamp
		err    error
	}
	proofs := map[int]proof{}
	for i := range ps {
		if ps[i].Kind == PropVersion && !agent {
			st, err := m.proveTargets(ps[i].Targets)
			proofs[i] = proof{st, err}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resigLocked()
	var out []Proposal
	var errs []string
	for i := range ps {
		p := ps[i]
		if agent && (p.Kind == PropVersion || p.Kind == PropMerge) {
			errs = append(errs, sprintf("proposal %d: agents may not propose to trash files or merge entities", i+1))
			continue
		}
		if agent && len(p.Targets) > maxAgentTargets {
			errs = append(errs, sprintf("proposal %d: at most %d targets", i+1, maxAgentTargets))
			continue
		}
		if err := m.validateExternalLocked(&p); err != nil {
			errs = append(errs, sprintf("proposal %d: %v", i+1, err))
			continue
		}
		if createdBy == "gardener" && m.hasLocality() && !m.cloudStructureOn() && m.cloudStructureLocked(&p) {
			errs = append(errs, sprintf("proposal %d: no renaming or filing is proposed for cloud folders", i+1))
			continue
		}
		p.Verify = nil
		if p.Kind == PropVersion {
			pr := proofs[i]
			if pr.err != nil {
				errs = append(errs, sprintf("proposal %d: %v", i+1, pr.err))
				continue
			}
			p.Verify = pr.stamps
			if !m.stampsMatchTargetsLocked(p.Targets, pr.stamps) {
				errs = append(errs, sprintf("proposal %d: the files changed while they were compared", i+1))
				continue
			}
		}
		p.CreatedBy = createdBy
		p.Source = SourceLabel(createdBy)
		p.ID, p.Status, p.Decided, p.Result = "", "", 0, ""
		p.Undo = nil
		if p.Confidence <= 0 || p.Confidence > 1 {
			p.Confidence = 0.6
		}
		if agent && p.Confidence > AgentConfidenceCap {
			p.Confidence = AgentConfidenceCap
		}
		p.Features = m.featuresLocked(&p)
		// text from outside never names what a moving or trashing proposal
		// does, and an agent never words the title of any proposal (G1-08):
		// the engine writes it from what the proposal would actually do
		switch {
		case agent, p.Kind == PropVersion, p.Kind == PropMerge, p.Kind == PropPlace, p.Kind == PropName:
			p.Title = m.defaultTitleLocked(&p)
		}
		if p.Title == "" {
			p.Title = m.defaultTitleLocked(&p)
		}
		if len(p.Title) > 200 {
			p.Title = p.Title[:200]
		}
		if len(p.Detail) > 2000 {
			p.Detail = p.Detail[:2000]
		}
		if len(p.Evidence) > 10 {
			p.Evidence = p.Evidence[:10]
		}
		st, full := m.addWhyLocked(&p, capInbox)
		if st != nil {
			out = append(out, outProposal(st))
		} else if full != "" && agent {
			// an agent learns that the inbox has no room, not that its
			// proposal was a duplicate (the gardener retries on its own)
			errs = append(errs, sprintf("proposal %d: %s", i+1, full))
		}
	}
	if len(out) > 0 {
		open := len(m.openLocked())
		safego.Detached("mind.emit", func() { m.emit("proposals", map[string]any{"open": open}) })
	}
	if len(out) == 0 && len(errs) > 0 {
		return nil, errBad("%s", strings.Join(errs, "; "))
	}
	return out, nil
}

// stampsMatchTargetsLocked: the stamps are those of exactly these targets.
func (m *Mind) stampsMatchTargetsLocked(targets []string, stamps []FileStamp) bool {
	if len(targets) != len(stamps) {
		return false
	}
	for i, t := range targets {
		if n := m.g.Nodes[t]; n == nil || n.Path != stamps[i].Path {
			return false
		}
	}
	return true
}

func (m *Mind) resolveTargetLocked(t string) *Node {
	if n := m.g.Nodes[t]; n != nil {
		return n
	}
	if filepath.IsAbs(t) {
		return m.g.byPathNode(filepath.Clean(t))
	}
	return m.g.lookupEntity(t)
}

func (m *Mind) validateExternalLocked(p *Proposal) error {
	if !validKind(p.Kind) {
		return errors.New("unknown kind " + strconv.Quote(p.Kind))
	}
	if len(p.Targets) > 500 {
		return errors.New("too many targets")
	}
	var ids []string
	for _, t := range p.Targets {
		n := m.resolveTargetLocked(t)
		if n == nil || n.Gone != 0 {
			return errors.New("unknown target " + strconv.Quote(t))
		}
		ids = append(ids, n.ID)
	}
	p.Targets = ids
	needFiles := func(min int) error {
		if len(ids) < min {
			return sprintfErr("needs at least %d targets", min)
		}
		for _, id := range ids {
			if m.g.Nodes[id].Kind != KindFile {
				return errors.New("targets must be files")
			}
		}
		return nil
	}
	switch p.Kind {
	case PropLink:
		if err := needFiles(1); err != nil {
			return err
		}
		if p.To != "" {
			n := m.resolveTargetLocked(p.To)
			if n == nil || (n.Kind != KindEntity && n.Kind != KindCluster) {
				return errors.New("unknown entity/cluster " + strconv.Quote(p.To))
			}
			p.To = n.ID
		} else if p.Entity == nil || !m.validEntityRef(p.Entity) {
			return errors.New("link needs to or entity {name,type}")
		}
	case PropEntity:
		if p.Entity == nil || !m.validEntityRef(p.Entity) {
			return errors.New("entity needs {name,type}")
		}
		if isBareYear(p.Entity.Name) {
			return errors.New("a year is not a new entity: years are linked automatically")
		}
		for _, id := range ids {
			if m.g.Nodes[id].Kind != KindFile {
				return errors.New("targets must be files")
			}
		}
	case PropMerge:
		if len(ids) < 2 {
			return errors.New("merge needs at least 2 entities")
		}
		for _, id := range ids {
			if m.g.Nodes[id].Kind != KindEntity {
				return errors.New("merge targets must be entities")
			}
		}
	case PropName:
		if err := needFiles(1); err != nil {
			return err
		}
		if len(ids) != 1 {
			return errors.New("name needs exactly one target")
		}
		if err := validName(p.NewName); err != nil {
			return err
		}
	case PropPlace:
		if err := needFiles(1); err != nil {
			return err
		}
		d, err := m.expand(p.Dest)
		if err != nil {
			return err
		}
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() || !m.InScope(d) {
			return errors.New("dest must be an existing folder inside the watched roots")
		}
		p.Dest = d
	case PropCluster:
		if err := needFiles(2); err != nil {
			return err
		}
		if p.To != "" {
			n := m.g.Nodes[p.To]
			if n == nil || n.Kind != KindCluster {
				return errors.New("unknown cluster")
			}
		}
		if strings.TrimSpace(p.Label) == "" && p.To == "" {
			return errors.New("cluster needs a label")
		}
	case PropVersion:
		if err := needFiles(2); err != nil {
			return err
		}
	}
	return nil
}

func sprintfErr(format string, args ...any) error { return errors.New(sprintf(format, args...)) }

func (m *Mind) validEntityRef(e *EntityRef) bool {
	e.Name = strings.TrimSpace(e.Name)
	if e.ID != "" {
		if n := m.g.Nodes[e.ID]; n != nil && n.Kind == KindEntity {
			e.Name, e.Type = n.Name, n.Type
			return true
		}
		return false
	}
	if isBareYear(e.Name) {
		e.Type = TypeYear // a bare year is the year entity (g_years.go)
	}
	return e.Name != "" && len(e.Name) <= 80 && validEntityType(e.Type)
}

func validName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("newName must not be empty")
	case strings.ContainsAny(name, "/\x00"):
		return errors.New("newName must not contain “/”")
	case len(name) > 255:
		return errors.New("newName is too long")
	case name == "." || name == "..":
		return errors.New("invalid newName")
	}
	return nil
}

func (m *Mind) featuresLocked(p *Proposal) []string {
	set := map[string]bool{}
	for _, t := range p.Targets {
		n := m.g.Nodes[t]
		if n == nil {
			continue
		}
		if n.Kind == KindFile {
			if par := m.g.Nodes[m.parentOf(t)]; par != nil {
				set["folder:"+par.Path] = true
			}
		}
		if n.Kind == KindEntity {
			set["entity:"+n.ID] = true
		}
	}
	if p.To != "" {
		set["to:"+p.To] = true
	}
	if p.Entity != nil {
		set["entity:"+p.Entity.Type+":"+aliasKey(p.Entity.Name)] = true
	}
	if p.Dest != "" {
		set["dest:"+p.Dest] = true
	}
	if p.Kind == PropName && p.NewName != "" {
		set["pattern:"+namePatternOf(p.NewName)] = true
	}
	return sortedKeys(set)
}

func (m *Mind) defaultTitleLocked(p *Proposal) string {
	return m.titleLocked(p, (*Node).DisplayName)
}

// titleLocked words what p would do, naming nodes with name: the user's
// names here, an agent's labels in AgentProposal.
func (m *Mind) titleLocked(p *Proposal, name func(*Node) string) string {
	first := ""
	if len(p.Targets) > 0 {
		if n := m.g.Nodes[p.Targets[0]]; n != nil {
			first = name(n)
		}
	}
	more := ""
	if len(p.Targets) > 1 {
		more = sprintf(" and %d more", len(p.Targets)-1)
	}
	switch p.Kind {
	case PropLink:
		to := ""
		if n := m.g.Nodes[p.To]; n != nil {
			to = name(n)
		} else if p.Entity != nil {
			to = p.Entity.Name
		}
		return sprintf("Link “%s”%s to %s", first, more, to)
	case PropEntity:
		return sprintf("New %s “%s”", p.Entity.Type, p.Entity.Name)
	case PropMerge:
		return sprintf("Merge %d entities into “%s”", len(p.Targets)-1, first)
	case PropName:
		return sprintf("Rename “%s” to “%s”", first, p.NewName)
	case PropPlace:
		return sprintf("Move “%s”%s to %s", first, more, filepath.Base(p.Dest))
	case PropCluster:
		return sprintf("These %d files form “%s”", len(p.Targets), p.Label)
	case PropVersion:
		return sprintf("Keep “%s”, move %d identical copies to the Trash", first, len(p.Targets)-1)
	}
	return p.Kind
}

// ------------------------------------------------------------- decisions

// AcceptResult is the outcome of accepting a proposal.
type AcceptResult struct {
	Proposal Proposal `json:"proposal"`
	Result   string   `json:"result"`
	Paths    []string `json:"paths,omitempty"` // new paths after file ops
	// Files is the outcome per file (what was checked, moved or trashed).
	Files []FileResult `json:"files,omitempty"`
	// undo (not sent) is what a watch-folder accept recorded for UndoAccept.
	undo *AcceptUndo
}

// AcceptOptions refine an acceptance.
type AcceptOptions struct {
	// Confirm is required for watch-folder proposals of external drives and
	// network mounts (else ErrNeedsConfirm).
	Confirm bool `json:"confirm"`
}

// ErrNeedsConfirm: the proposal must be accepted with Confirm (HTTP 409).
var ErrNeedsConfirm = errors.New("this folder is on an external drive or a network mount: confirm to include it")

// Accept applies a proposal: graph changes directly, file changes through
// FileOps (undoable). The decision is learnt.
func (m *Mind) Accept(id string) (AcceptResult, error) { return m.AcceptWith(id, AcceptOptions{}) }

// AcceptWith is Accept with options.
func (m *Mind) AcceptWith(id string, opt AcceptOptions) (AcceptResult, error) {
	m.mu.Lock()
	p := m.findLocked(id)
	if p == nil {
		m.mu.Unlock()
		return AcceptResult{}, ErrNotFound
	}
	if p.Status != StatusOpen {
		m.mu.Unlock()
		return AcceptResult{}, errBad("Proposal is already %s", p.Status)
	}
	m.fillPathsLocked(p)
	// re-check everything the proposal relies on, now (file reads: no lock)
	chk := cloneProposal(p)
	m.mu.Unlock()
	if se := m.checkAccept(&chk); se != nil {
		m.mu.Lock()
		if q := m.findLocked(id); q != nil && q.Status == StatusOpen {
			q.Status, q.Decided, q.Result = StatusStale, m.nowMs(), se.Error()
			m.dirty = true
			res := AcceptResult{Proposal: outProposal(q), Files: se.Files, Result: se.Error()}
			open := len(m.openLocked())
			m.mu.Unlock()
			m.emit("proposals", map[string]any{"open": open})
			return res, se
		}
		m.mu.Unlock()
		return AcceptResult{}, se
	}
	m.mu.Lock()
	p = m.findLocked(id)
	if p == nil {
		m.mu.Unlock()
		return AcceptResult{}, ErrNotFound
	}
	if p.Status != StatusOpen {
		m.mu.Unlock()
		return AcceptResult{}, errBad("Proposal is already %s", p.Status)
	}
	m.fillPathsLocked(p)
	kind := p.Kind
	paths := append([]string(nil), p.Paths...)
	var res AcceptResult
	var err error
	switch kind {
	case PropName, PropPlace, PropVersion, PropWatchFolder:
		// file ops / scope changes: run without the lock (fsapi notifies us back)
		cp := cloneProposal(p)
		m.mu.Unlock()
		if kind == PropWatchFolder {
			res, err = m.applyWatchFolder(&cp, opt)
			if errors.Is(err, ErrNeedsConfirm) {
				return AcceptResult{Proposal: cp}, err // stays open
			}
		} else {
			res, err = m.applyFileOp(&cp, paths)
		}
		m.mu.Lock()
		p = m.findLocked(id)
		if p == nil {
			m.mu.Unlock()
			return res, err
		}
	default:
		res.Result, err = m.applyGraphLocked(p)
	}
	now := m.nowMs()
	if err != nil {
		p.Status, p.Decided, p.Result = StatusFailed, now, err.Error()
		m.dirty = true
		m.mu.Unlock()
		return AcceptResult{Proposal: outProposal(p), Files: res.Files, Result: err.Error()}, err
	}
	p.Status, p.Decided, p.Result = StatusAccepted, now, res.Result
	if res.undo != nil {
		p.Undo = res.undo
	}
	m.learnLocked(p, true)
	m.trimClosedLocked()
	m.pruneUndoLocked()
	m.dirty = true
	res.Proposal = outProposal(p)
	open := len(m.openLocked())
	m.mu.Unlock()
	m.emit("proposals", map[string]any{"open": open})
	m.emit("graph", nil)
	return res, nil
}

// RejectOptions refine a rejection.
type RejectOptions struct {
	// Never: "folder" = never propose this kind for the targets' folder(s);
	// "folder-all" = no proposals of any kind there.
	Never string `json:"never"`
}

// Reject records a negative example and suppresses similar proposals.
func (m *Mind) Reject(id string, opt RejectOptions) (Proposal, error) {
	m.mu.Lock()
	p := m.findLocked(id)
	if p == nil {
		m.mu.Unlock()
		return Proposal{}, ErrNotFound
	}
	if p.Status != StatusOpen {
		m.mu.Unlock()
		return Proposal{}, errBad("Proposal is already %s", p.Status)
	}
	m.resigLocked()
	now := m.nowMs()
	p.Status, p.Decided = StatusRejected, now
	m.rejected[p.Sig] = now
	m.learnLocked(p, false)
	neverWatch := ""
	if p.Kind == PropWatchFolder {
		// suppressed for LearnRejectFor on the learner's clock; "never" goes to roots.json
		m.rejected[p.Sig] = m.learnNow().UnixMilli()
		if opt.Never != "" {
			neverWatch = p.Folder
		}
	} else if opt.Never == "folder" || opt.Never == "folder-all" {
		k := p.Kind
		if opt.Never == "folder-all" {
			k = "*"
		}
		for _, f := range p.Features {
			if strings.HasPrefix(f, "folder:") {
				m.never[k+"|"+strings.TrimPrefix(f, "folder:")] = true
			}
		}
	}
	// drop open proposals that are now suppressed
	for _, q := range m.props {
		if q.Status == StatusOpen && m.suppressedLocked(q) {
			q.Status, q.Decided = StatusStale, now
		}
	}
	m.trimClosedLocked()
	m.dirty = true
	out := outProposal(p)
	open := len(m.openLocked())
	m.mu.Unlock()
	if neverWatch != "" {
		s := m.GetSettings()
		if !containsStr(s.Never, neverWatch) {
			if _, err := m.UpdateSettings(SettingsPatch{Never: append(s.Never, neverWatch)}); err != nil {
				logf("mind: never-suggest: %v", err)
			}
		}
	}
	m.emit("proposals", map[string]any{"open": open})
	return out, nil
}

func (m *Mind) findLocked(id string) *Proposal {
	for _, p := range m.props {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (m *Mind) learnLocked(p *Proposal, acc bool) {
	keys := []string{p.Kind}
	for _, f := range p.Features {
		keys = append(keys, p.Kind+"|"+f)
	}
	for _, k := range keys {
		s := m.stats[k]
		if s == nil {
			s = &Stat{}
			m.stats[k] = s
		}
		if acc {
			s.Acc++
		} else {
			s.Rej++
		}
	}
}

// applyGraphLocked applies link/entity/merge/cluster proposals and records
// in p.Undo what is needed to revert exactly this accept.
func (m *Mind) applyGraphLocked(p *Proposal) (string, error) {
	g := m.g
	now := m.nowMs()
	date := m.now().Format("2 Jan")
	ev := Evidence{Kind: EvAccepted, Text: "you accepted a suggestion on " + date, Time: now}
	files := func() []string {
		var out []string
		for _, t := range p.Targets {
			if n := g.Nodes[t]; n != nil && n.Kind == KindFile && n.Gone == 0 {
				out = append(out, t)
			}
		}
		return out
	}
	u := &AcceptUndo{Time: now}
	// ensure returns the entity (t, name), created when needed, noting which
	ensure := func(t, name string) *Node {
		before := len(g.Nodes)
		e := g.ensureEntity(t, name, entityOrigin(p.CreatedBy), now)
		if e != nil {
			u.Node, u.Created = e.ID, len(g.Nodes) > before
			if !u.Created {
				u.Before = nodeState(e)
			}
		}
		return e
	}
	switch p.Kind {
	case PropLink:
		to := g.Nodes[p.To]
		if to != nil {
			u.Node, u.Before = to.ID, nodeState(to)
		} else if p.Entity != nil {
			to = ensure(p.Entity.Type, p.Entity.Name)
		}
		if to == nil {
			return "", errBad("The entity or cluster no longer exists")
		}
		kind := EdgeAbout
		if to.Kind == KindCluster {
			kind = EdgeBelongs
		} else {
			to.Confirmed = true
		}
		fs := files()
		for _, f := range fs {
			m.setEdgeRecLocked(u, kind, f, to.ID, now, ev, true)
		}
		u.After = nodeState(to)
		p.Undo = u
		return sprintf("Linked %d file(s) to %s", len(fs), to.DisplayName()), nil
	case PropEntity:
		e := ensure(p.Entity.Type, p.Entity.Name)
		if e == nil {
			return "", errBad("The entity has no name")
		}
		e.Confirmed = true
		g.indexNode(e)
		fs := files()
		for _, f := range fs {
			m.setEdgeRecLocked(u, EdgeAbout, f, e.ID, now, ev, false)
		}
		u.After = nodeState(e)
		p.Undo = u
		// rules pick the new entity up for other files on the next scan
		return sprintf("Created %s “%s”", e.Type, e.Name), nil
	case PropMerge:
		keep := g.Nodes[p.Targets[0]]
		if keep == nil || keep.Kind != KindEntity {
			return "", errBad("The entity no longer exists")
		}
		n := 0
		u.Keep, u.KeepAliases, u.KeepConfirmed = keep.ID, append([]string(nil), keep.Aliases...), keep.Confirmed
		for _, id := range p.Targets[1:] {
			if err := m.mergeEntityRecordLocked(keep, id, u); err == nil {
				n++
			}
		}
		p.Undo = u
		keep.Confirmed = true
		return sprintf("Merged %d entities into “%s”", n, keep.Name), nil
	case PropCluster:
		var c *Node
		if p.To != "" {
			c = g.Nodes[p.To]
		}
		if c == nil {
			m.nextClus++
			c = &Node{ID: "c:" + strconv.Itoa(m.nextClus), Kind: KindCluster, Created: now}
			g.put(c)
			u.Node, u.Created = c.ID, true
		} else {
			u.Node, u.Before = c.ID, nodeState(c)
		}
		if l := strings.TrimSpace(p.Label); l != "" {
			c.Label, c.Name, c.UserLabel = l, l, true
		}
		c.Confirmed = true
		fs := files()
		for _, f := range fs {
			m.setEdgeRecLocked(u, EdgeBelongs, f, c.ID, now, ev, false)
		}
		if u.Created { // a group the owner confirmed is where most of its files are (locality.go)
			c.Loc = m.majorityLocLocked(fs)
		}
		u.After = nodeState(c)
		p.Undo = u
		return sprintf("Confirmed “%s”", c.Label), nil
	}
	return "", errBad("Unsupported proposal kind")
}

// applyFileOp performs name/place/version through FileOps. The outcome is
// reported per file; accept has already re-checked every target.
func (m *Mind) applyFileOp(p *Proposal, paths []string) (AcceptResult, error) {
	ops := m.opts.Ops
	if ops == nil {
		return AcceptResult{}, errors.New("file operations are not available")
	}
	for _, x := range paths {
		if _, err := os.Lstat(x); err != nil {
			return AcceptResult{}, errBad("“%s” no longer exists", filepath.Base(x))
		}
	}
	// settled reports, after a failed operation, which files did change
	settled := func(src []string, moved []string, err error) []FileResult {
		out := make([]FileResult, len(src))
		for i, x := range src {
			out[i] = FileResult{Path: x}
			switch {
			case i < len(moved):
				out[i].OK, out[i].NewPath = true, moved[i]
			default:
				if _, serr := os.Lstat(x); serr != nil && moved == nil && p.Kind == PropVersion {
					out[i].OK = true // gone from its place: it is in the Trash
				} else {
					out[i].Reason = "was not changed: " + err.Error()
				}
			}
		}
		return out
	}
	switch p.Kind {
	case PropName:
		if len(paths) != 1 {
			return AcceptResult{}, errBad("The file no longer exists")
		}
		np, err := ops.Rename(paths[0], p.NewName)
		if err != nil {
			return AcceptResult{Files: settled(paths, nil, err)}, err
		}
		m.ObserveDirs([]string{filepath.Dir(np)})
		return AcceptResult{Result: "Renamed to “" + filepath.Base(np) + "”", Paths: []string{np},
			Files: []FileResult{{Path: paths[0], OK: true, NewPath: np}}}, nil
	case PropPlace:
		nps, err := ops.Move(paths, p.Dest)
		if err != nil {
			dirs := []string{p.Dest}
			for _, x := range paths {
				dirs = append(dirs, filepath.Dir(x))
			}
			m.ObserveDirs(dirs)
			return AcceptResult{Files: settled(paths, nps, err), Paths: nps}, err
		}
		dirs := []string{p.Dest}
		for _, x := range paths {
			dirs = append(dirs, filepath.Dir(x))
		}
		m.ObserveDirs(dirs)
		files := make([]FileResult, len(paths))
		for i, x := range paths {
			files[i] = FileResult{Path: x, OK: true}
			if i < len(nps) {
				files[i].NewPath = nps[i]
			}
		}
		return AcceptResult{Result: sprintf("Moved %d item(s) to %s", len(nps), filepath.Base(p.Dest)), Paths: nps, Files: files}, nil
	case PropVersion:
		if len(paths) < 2 {
			return AcceptResult{}, errBad("Nothing to collapse")
		}
		old := paths[1:]
		if err := ops.Trash(old); err != nil {
			m.ObserveDirs([]string{filepath.Dir(old[0])})
			return AcceptResult{Files: settled(old, nil, err)}, err
		}
		m.ObserveDirs([]string{filepath.Dir(old[0])})
		files := []FileResult{{Path: paths[0], OK: true}}
		for _, x := range old {
			files = append(files, FileResult{Path: x, OK: true})
		}
		return AcceptResult{Result: sprintf("Moved %d identical copy(ies) to the Trash", len(old)), Paths: paths[:1], Files: files}, nil
	}
	return AcceptResult{}, errBad("Unsupported proposal kind")
}

// ------------------------------------------------------------- generation

// GenerateProposals runs the rule-based proposal generators.
func (m *Mind) GenerateProposals() int {
	watch := m.learnCandidates() // outside m.mu (walks, settings, passage store)
	dups := m.duplicateSets()    // outside m.mu (reads and hashes files)
	m.mu.Lock()
	m.resigLocked()
	var cands []*Proposal
	cands = append(cands, m.genVersionsLocked(dups)...)
	cands = append(cands, m.genLinksLocked()...)
	cands = append(cands, m.genEntitiesLocked()...)
	cands = append(cands, m.genMergesLocked()...)
	cands = append(cands, m.genNamesLocked()...)
	cands = append(cands, m.genPlacesLocked()...)
	cands = append(cands, m.genClustersLocked()...)
	cands = m.dropCloudStructureLocked(cands) // no rename or filing for cloud folders by default
	for _, c := range cands {
		c.CreatedBy = "rules"
		c.Source = "strom"
		c.Features = m.featuresLocked(c)
		c.Confidence = m.adjustLocked(c.Kind, c.Features, c.Confidence)
		if c.confCap > 0 && c.Confidence > c.confCap {
			c.Confidence = c.confCap
		}
		if c.Title == "" {
			c.Title = m.defaultTitleLocked(c)
		}
	}
	// deterministic order (generators walk maps): confidence, then kind, then first path
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.Confidence != b.Confidence {
			return a.Confidence > b.Confidence
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		pa, pb := "", ""
		if len(a.Paths) > 0 {
			pa = a.Paths[0]
		}
		if len(b.Paths) > 0 {
			pb = b.Paths[0]
		}
		return pa < pb
	})
	added := 0
	for _, c := range cands {
		if m.addLocked(c, capRules) != nil {
			added++
		}
	}
	added += m.addWatchProposalsLocked(watch)
	// stale: targets vanished
	for _, p := range m.props {
		if p.Status != StatusOpen {
			continue
		}
		for _, t := range p.Targets {
			if n := m.g.Nodes[t]; n == nil || n.Gone != 0 {
				p.Status, p.Decided = StatusStale, m.nowMs()
				break
			}
		}
	}
	m.lastPropose = m.nowMs()
	m.trimClosedLocked()
	m.dirty = true
	open := len(m.openLocked())
	m.mu.Unlock()
	if added > 0 {
		m.emit("proposals", map[string]any{"open": open})
	}
	return added
}

func (m *Mind) liveFilesLocked() []*Node {
	var out []*Node
	for _, n := range m.g.Nodes {
		if n.Kind == KindFile && n.Gone == 0 {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// genVersionsLocked makes two kinds of proposals. A byte-identical copy of a
// file in the same folder (proven by size and SHA-256 when dups was made) may
// be offered for the Trash. Files that only share a name with a version
// marker (v2, final, copy, “(1)”) are offered as a group, never for the Trash.
func (m *Mind) genVersionsLocked(dups [][]dupMember) []*Proposal {
	var out []*Proposal
	inDup := map[string]bool{}
	for _, set := range dups {
		ok := true
		for _, d := range set {
			if n := m.g.Nodes[d.ID]; n == nil || n.Gone != 0 || n.Path != d.Path {
				ok = false
			}
		}
		if !ok || len(set) < 2 {
			continue
		}
		targets := make([]string, len(set))
		stamps := make([]FileStamp, len(set))
		var ev []string
		for i, d := range set {
			targets[i] = d.ID
			stamps[i] = FileStamp{Path: d.Path, Size: d.Size, Mtime: d.Mtime, SHA256: d.Hash}
			inDup[d.ID] = true
			if i > 0 {
				ev = append(ev, sprintf("“%s” is identical to “%s” (same size, same checksum)", d.Name, set[0].Name))
			}
		}
		out = append(out, &Proposal{Kind: PropVersion, Targets: targets, Verify: stamps,
			Confidence: 0.85 + 0.01*math.Min(5, float64(len(set)-2)),
			Detail:     sprintf("Kept: “%s”. The others have exactly the same content.", set[0].Name), Evidence: ev})
	}
	done := map[string]bool{}
	for _, n := range m.liveFilesLocked() {
		if done[n.ID] {
			continue
		}
		grp := m.versionGroupLocked(n)
		if len(grp) < 2 {
			continue
		}
		par := m.parentOf(grp[0].ID)
		same, covered := true, true
		for _, x := range grp {
			done[x.ID] = true
			if m.parentOf(x.ID) != par {
				same = false
			}
			if !inDup[x.ID] {
				covered = false
			}
		}
		if !same || covered {
			continue
		}
		newest := grp[len(grp)-1]
		var targets, ev []string
		for i := len(grp) - 1; i >= 0; i-- {
			targets = append(targets, grp[i].ID)
			if i < len(grp)-1 {
				ev = append(ev, sprintf("“%s” is older (%s)", grp[i].Name, time.UnixMilli(grp[i].Mtime).Format("2 Jan 2006")))
			}
		}
		label := versionStem(newest.Name)
		if label != "" {
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		out = append(out, &Proposal{Kind: PropCluster, Targets: targets, Label: "Versions of " + label,
			Title:      sprintf("Group %d files as versions of “%s”", len(grp), label),
			Confidence: 0.5 + 0.03*math.Min(4, float64(len(grp)-1)),
			Detail:     sprintf("Nothing is moved or deleted. Newest: “%s” (%s)", newest.Name, time.UnixMilli(newest.Mtime).Format("2 Jan 2006")), Evidence: ev})
	}
	return out
}

// genLinksLocked: a file whose similar/co-used/version neighbours share an
// entity (or cluster) it lacks.
func (m *Mind) genLinksLocked() []*Proposal {
	var out []*Proposal
	for _, n := range m.liveFilesLocked() {
		nbrs := m.g.edgesOf(n.ID, EdgeSimilar, EdgeCoUsed, EdgeVersionOf, EdgeLinked)
		if len(nbrs) < 2 {
			continue
		}
		have := map[string]bool{}
		for _, e := range m.g.edgesOf(n.ID, EdgeAbout, EdgeBelongs) {
			if e.From == n.ID {
				have[e.To] = true
			}
		}
		cnt := map[string]int{}
		names := map[string][]string{}
		for _, e := range nbrs {
			o := e.Other(n.ID)
			on := m.g.Nodes[o]
			if on == nil || on.Gone != 0 {
				continue
			}
			for _, a := range m.g.edgesOf(o, EdgeAbout) {
				if a.From != o || a.Weight < 0.5 || have[a.To] {
					continue
				}
				if en := m.g.Nodes[a.To]; en == nil || en.Type == TypeYear || en.Type == TypeDoctype {
					continue
				}
				if m.never["block|"+n.ID+"|"+a.To] {
					continue
				}
				cnt[a.To]++
				names[a.To] = append(names[a.To], on.Name)
			}
		}
		for _, eid := range sortedKeys(cnt) {
			c := cnt[eid]
			if c < 2 {
				continue
			}
			share := float64(c) / float64(len(nbrs))
			e := m.g.Nodes[eid]
			ev := []string{}
			for i, nm := range names[eid] {
				if i >= 3 {
					break
				}
				ev = append(ev, sprintf("related file “%s” is about %s", nm, e.Name))
			}
			out = append(out, &Proposal{Kind: PropLink, Targets: []string{n.ID}, To: eid,
				Confidence: math.Min(0.9, 0.4+0.4*share+0.05*float64(c)), Evidence: ev})
		}
	}
	return out
}

// genEntitiesLocked: tokens repeated in ≥ 5 file names across ≥ 2 folders
// that are not yet entities → new topic.
func (m *Mind) genEntitiesLocked() []*Proposal {
	type occ struct {
		files   []string
		folders map[string]bool
		display string
	}
	tok := map[string]*occ{}
	for _, n := range m.liveFilesLocked() {
		stem := strings.TrimSuffix(n.Name, filepath.Ext(n.Name))
		seen := map[string]bool{}
		for _, w := range wordsOf(stem) {
			t := Fold(w)
			if seen[t] || len(t) < 4 || strings.ContainsAny(t, "0123456789") || stopWords[t] || entityStop[t] ||
				doctypeWords[t] != "" || versionTokRe.MatchString(t) {
				continue
			}
			seen[t] = true
			o := tok[t]
			if o == nil {
				o = &occ{folders: map[string]bool{}, display: w}
				tok[t] = o
			}
			o.files = append(o.files, n.ID)
			o.folders[m.parentOf(n.ID)] = true
		}
	}
	var out []*Proposal
	for _, t := range sortedKeys(tok) {
		o := tok[t]
		if len(o.files) < 5 || len(o.folders) < 2 {
			continue
		}
		if _, known := m.g.alias[t]; known {
			continue
		}
		name := o.display
		if strings.ToLower(name) == name {
			name = strings.ToUpper(name[:1]) + name[1:]
		}
		targets := o.files
		if len(targets) > 200 {
			targets = targets[:200]
		}
		prop := &Proposal{Kind: PropEntity, Entity: &EntityRef{Name: name, Type: TypeTopic}, Targets: targets,
			Confidence: math.Min(0.85, 0.45+0.03*float64(len(o.files))+0.05*float64(len(o.folders)))}
		ev, nameOnly := m.topicEvidenceLocked(name, t, o.files, (*Node).DisplayName, nil)
		if nameOnly {
			// the same word in several names is not evidence of a topic
			prop.confCap = NameOnlyConfidenceCap
		}
		prop.Evidence = ev
		out = append(out, prop)
	}
	return out
}

// topicEvidenceLocked is the evidence for a new topic, the word (folded: t)
// in the names of files: how many files in how many folders, and a second
// signal (the word in their summaries, or a group most of them already
// belong to, named with name). nameOnly is true when the names are all there
// is. AgentProposal computes it again from the files an agent can see.
func (m *Mind) topicEvidenceLocked(word, t string, files []string, name func(*Node) string, vis Visible) (ev []string, nameOnly bool) {
	folders := map[string]bool{}
	content := 0
	for _, id := range files {
		folders[m.parentOf(id)] = true
		if n := m.g.Nodes[id]; n != nil && n.Summary != "" && strings.Contains(Fold(n.Summary), t) {
			content++
		}
	}
	ev = []string{sprintf("“%s” appears in %d file names in %d folders", word, len(files), len(folders))}
	if content >= 3 {
		return append(ev, sprintf("also in the summary of %d of these files", content)), false
	}
	if k, g := m.sharedGroupLocked(files, vis); g != nil && k*10 >= len(files)*6 {
		return append(ev, sprintf("%d of these files are also about %s", k, name(g))), false
	}
	return ev, true
}

// sharedGroupLocked returns the largest number of the files that already
// belong to one entity (not a year or document type) or one cluster, and
// that entity or cluster (nil when there is none). For a scoped client (vis
// set) only the links it may see count (agentLinkShownLocked).
func (m *Mind) sharedGroupLocked(files []string, vis Visible) (int, *Node) {
	cnt := map[string]int{}
	for _, f := range files {
		seen := map[string]bool{}
		fn := m.g.Nodes[f]
		for _, e := range m.g.edgesOf(f, EdgeAbout, EdgeBelongs) {
			if e.From != f || seen[e.To] {
				continue
			}
			if t := m.g.Nodes[e.To]; t != nil && t.Type != TypeYear && t.Type != TypeDoctype && m.agentLinkShownLocked(e, fn, t, vis) {
				seen[e.To] = true
				cnt[e.To]++
			}
		}
	}
	best, bn := "", 0
	for _, id := range sortedKeys(cnt) {
		if cnt[id] > bn {
			best, bn = id, cnt[id]
		}
	}
	if best == "" {
		return 0, nil
	}
	return bn, m.g.Nodes[best]
}

func wordsOf(s string) []string {
	var out []string
	cur := []rune{}
	for _, r := range s {
		if isWordRune(r) {
			cur = append(cur, r)
			continue
		}
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

func isWordRune(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r >= 0xC0
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if abs(len(ra)-len(rb)) > 2 {
		return 3
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ------------------------------------------------------------- naming patterns

var (
	patYMDsp  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} `)
	patYMDus  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_`)
	patYMDc   = regexp.MustCompile(`^\d{8}_`)
	patYMsp   = regexp.MustCompile(`^\d{4}-\d{2} `)
	patYMDany = regexp.MustCompile(`^\d{4}-?\d{2}(-?\d{2})?[ _-]`)
)

// namePatternOf returns the naming pattern of a name: "YYYY-MM-DD ",
// "YYYY-MM-DD_", "YYYYMMDD_", "YYYY-MM " or "" (none).
func namePatternOf(name string) string {
	switch {
	case patYMDsp.MatchString(name):
		return "YYYY-MM-DD "
	case patYMDus.MatchString(name):
		return "YYYY-MM-DD_"
	case patYMDc.MatchString(name):
		return "YYYYMMDD_"
	case patYMsp.MatchString(name):
		return "YYYY-MM "
	}
	return ""
}

func applyPattern(pat string, t time.Time, name string) string {
	var prefix string
	switch pat {
	case "YYYY-MM-DD ":
		prefix = t.Format("2006-01-02 ")
	case "YYYY-MM-DD_":
		prefix = t.Format("2006-01-02_")
	case "YYYYMMDD_":
		prefix = t.Format("20060102_")
	case "YYYY-MM ":
		prefix = t.Format("2006-01 ")
	default:
		return ""
	}
	return prefix + name
}

// NamingPattern describes a folder's learnt naming pattern.
type NamingPattern struct {
	Folder  string  `json:"folder"`
	Pattern string  `json:"pattern"`
	Share   float64 `json:"share"`
	Files   int     `json:"files"`
}

// namingPatternsLocked learns per-folder patterns (≥ 4 siblings, ≥ 70 %).
func (m *Mind) namingPatternsLocked() []NamingPattern {
	kids := map[string][]*Node{}
	for _, n := range m.liveFilesLocked() {
		if p := m.parentOf(n.ID); p != "" {
			kids[p] = append(kids[p], n)
		}
	}
	var out []NamingPattern
	for _, fid := range sortedKeys(kids) {
		ks := kids[fid]
		if len(ks) < 4 {
			continue
		}
		cnt := map[string]int{}
		for _, k := range ks {
			cnt[namePatternOf(k.Name)]++
		}
		for _, pat := range sortedKeys(cnt) {
			if pat == "" {
				continue
			}
			share := float64(cnt[pat]) / float64(len(ks))
			if cnt[pat] >= 3 && share >= 0.7 && share < 1 {
				if f := m.g.Nodes[fid]; f != nil {
					out = append(out, NamingPattern{Folder: f.Path, Pattern: pat, Share: math.Round(share*100) / 100, Files: len(ks)})
				}
			}
		}
	}
	return out
}

func (m *Mind) genNamesLocked() []*Proposal {
	var out []*Proposal
	for _, np := range m.namingPatternsLocked() {
		f := m.g.byPathNode(np.Folder)
		if f == nil {
			continue
		}
		for _, e := range m.g.edgesOf(f.ID, EdgeIn) {
			if e.To != f.ID {
				continue
			}
			n := m.g.Nodes[e.From]
			if n == nil || n.Kind != KindFile || n.Gone != 0 || patYMDany.MatchString(n.Name) {
				continue
			}
			nn := applyPattern(np.Pattern, time.UnixMilli(n.Mtime), n.Name)
			if nn == "" || nn == n.Name {
				continue
			}
			if _, err := os.Lstat(filepath.Join(np.Folder, nn)); err == nil {
				continue
			}
			out = append(out, &Proposal{Kind: PropName, Targets: []string{n.ID}, NewName: nn,
				Confidence: 0.3 + 0.5*np.Share,
				Evidence:   []string{sprintf("%d %% of the files in %s are named “%s…”", int(np.Share*100), filepath.Base(np.Folder), np.Pattern)}})
		}
	}
	return out
}

// isInboxFolder: files lying directly in a watched root (Downloads, Desktop,
// Documents) or in a folder named Inbox are candidates for "place".
func (m *Mind) isInboxFolder(s Settings, path string) bool {
	for _, r := range s.Roots {
		if path == r {
			return true
		}
	}
	b := Fold(filepath.Base(path))
	return b == "inbox" || b == "strom inbox"
}

func (m *Mind) genPlacesLocked() []*Proposal {
	s := m.GetSettings()
	var out []*Proposal
	for _, n := range m.liveFilesLocked() {
		par := m.g.Nodes[m.parentOf(n.ID)]
		if par == nil || !m.isInboxFolder(s, par.Path) {
			continue
		}
		if p := m.placeCandidateLocked(n, s, 0.6, nil); p != nil {
			out = append(out, p)
		}
	}
	return out
}

// placeCandidateLocked computes where n should live: folders of its
// similar/version/co-used/derived files and folders where most files about
// its entities are vote. minVote is the minimum winning vote.
// With vis set only the files vis shows vote (AgentProposal).
func (m *Mind) placeCandidateLocked(n *Node, s Settings, minVote float64, vis Visible) *Proposal {
	curDir := filepath.Dir(n.Path)
	skip := func(dir string) bool { return dir == curDir || m.isInboxFolder(s, dir) }
	votes := map[string]float64{}
	why := map[string][]string{}
	signals := map[string]map[string]bool{} // folder → evidence beyond similar names
	signal := func(dir, kind string) {
		if signals[dir] == nil {
			signals[dir] = map[string]bool{}
		}
		signals[dir][kind] = true
	}
	total := 0.0
	for _, e := range m.g.edgesOf(n.ID, EdgeSimilar, EdgeVersionOf, EdgeCoUsed, EdgeDerived) {
		o := m.g.Nodes[e.Other(n.ID)]
		if o == nil || o.Gone != 0 || vis != nil && !vis(o.Path) {
			continue
		}
		op := m.g.Nodes[m.parentOf(o.ID)]
		if op == nil || skip(op.Path) {
			continue
		}
		votes[op.ID] += e.Weight
		total += e.Weight
		why[op.ID] = append(why[op.ID], "“"+o.Name+"” lives there")
		switch e.Kind {
		case EdgeCoUsed:
			signal(op.ID, "co-use")
		case EdgeDerived:
			signal(op.ID, "derived")
		case EdgeSimilar:
			if n.Summary != "" && o.Summary != "" {
				signal(op.ID, "content")
			}
		}
	}
	for _, a := range m.g.edgesOf(n.ID, EdgeAbout) {
		if a.From != n.ID || a.Weight < 0.5 {
			continue
		}
		en := m.g.Nodes[a.To]
		if en == nil || en.Type == TypeYear || en.Type == TypeDoctype || !m.agentLinkShownLocked(a, n, en, vis) {
			continue
		}
		fs := m.filesV(en.ID, 0.5, vis) // a scoped client's: the files it sees the entity through
		if len(fs) > 300 {
			continue
		}
		folderCnt := map[string]int{}
		for _, f := range fs {
			if f == n.ID {
				continue
			}
			if p := m.parentOf(f); p != "" {
				if pn := m.g.Nodes[p]; pn != nil && !skip(pn.Path) {
					folderCnt[p]++
				}
			}
		}
		for p, c := range folderCnt {
			if c >= 2 {
				w := 0.6 * math.Min(1, float64(c)/4)
				votes[p] += w
				total += w
				why[p] = append(why[p], sprintf("%d files about %s are there", c, m.agentEntityNameLocked(en, vis)))
				signal(p, "entity")
			}
		}
	}
	best, bw := "", 0.0
	for _, p := range sortedKeys(votes) {
		if votes[p] > bw {
			best, bw = p, votes[p]
		}
	}
	if best == "" || total == 0 || bw < minVote {
		return nil
	}
	share := bw / total
	if share < 0.6 {
		return nil
	}
	dest := m.g.Nodes[best]
	ev := uniqueStrings(why[best])
	if len(ev) > 4 {
		ev = ev[:4]
	}
	pp := &Proposal{Kind: PropPlace, Targets: []string{n.ID}, Dest: dest.Path,
		Confidence: math.Min(0.92, 0.35+0.35*share+0.1*math.Min(2, bw)), Evidence: ev}
	// confidence follows the amount of evidence: names alone never reach the
	// inbox threshold, one kind of evidence stays below automatic filing
	switch len(signals[best]) {
	case 0:
		pp.confCap = NameOnlyConfidenceCap
		pp.Evidence = append(pp.Evidence, "only the names look alike")
	case 1:
		pp.confCap = 0.85
	}
	return pp
}

// PlaceCandidate indexes the file at path now (also outside the watched
// roots, e.g. an iPhone inbox folder) and returns the best "place"
// proposal for it without adding it to the inbox. ok=false: no suggestion,
// always so for a file of a folder set to Off (nothing is indexed then).
func (m *Mind) PlaceCandidate(path string) (Proposal, bool, error) {
	p, err := m.placeFor(path)
	if err != nil || p == nil {
		return Proposal{}, false, err
	}
	return *p, true, nil
}

// ProposePlace is PlaceCandidate + adding the proposal to the inbox
// (createdBy "rule", threshold and inbox cap not applied; an equal open
// proposal is returned instead of a duplicate). Rejected proposals stay
// suppressed (ok=false).
func (m *Mind) ProposePlace(path string) (Proposal, bool, error) {
	p, err := m.placeFor(path)
	if err != nil || p == nil {
		return Proposal{}, false, err
	}
	m.mu.Lock()
	p.CreatedBy = "rule"
	// the user's own folder rule asked for it: no inbox cap (§19.11)
	st := m.addLocked(p, capNone)
	if st == nil {
		for _, q := range m.props {
			if q.Sig == p.Sig && q.Status == StatusOpen {
				st = q
			}
		}
	}
	var out Proposal
	ok := st != nil
	if ok {
		out = outProposal(st)
	}
	open := len(m.openLocked())
	m.mu.Unlock()
	if ok {
		m.emit("proposals", map[string]any{"open": open})
	}
	return out, ok, nil
}

func (m *Mind) placeFor(path string) (*Proposal, error) {
	path = filepath.Clean(path)
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, errBad("Only files can be placed")
	}
	// A file of a folder set to Off gets no suggestion and no node: Strom
	// Mind keeps not even the names there, inside the roots or outside
	// (the scan skips such folders the same way). The link path and the
	// real path both count, like everywhere a level decides.
	if ai, _, _ := m.allowedReal(path); !ai {
		return nil, nil
	}
	s := m.GetSettings()
	// Inside a root the node gets folder nodes up to the root, and the scan
	// never walks into an Off folder: a file of an allowed folder below an
	// Off one gets no suggestion either, so no node names the Off folder.
	if root := m.rootOf(s, path); root != "" {
		for d := filepath.Dir(path); within(d, root); d = filepath.Dir(d) {
			if ai, _, _ := m.allowedReal(d); !ai {
				return nil, nil
			}
			if d == root || d == filepath.Dir(d) {
				break
			}
		}
	}
	m.mu.Lock()
	n := m.upsertLocked(path, fi, &scanCtx{s: s, seen: map[string]bool{}})
	id := n.ID
	m.mu.Unlock()
	m.processFile(bg(), id)
	m.mu.Lock()
	defer m.mu.Unlock()
	n = m.g.Nodes[id]
	if n == nil {
		return nil, nil
	}
	p := m.placeCandidateLocked(n, s, 0.5, nil)
	if p == nil {
		return nil, nil
	}
	p.Features = m.featuresLocked(p)
	p.Features = append(p.Features, "folder:"+filepath.Dir(path))
	p.Confidence = m.adjustLocked(p.Kind, p.Features, p.Confidence)
	p.Title = m.defaultTitleLocked(p)
	m.resigLocked()
	p.Sig = m.sigLocked(p)
	if p.confCap > 0 && p.Confidence > p.confCap {
		p.Confidence = p.confCap
	}
	if m.suppressedLocked(p) {
		return nil, nil
	}
	m.fillPathsLocked(p)
	return p, nil
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// genClustersLocked: new unconfirmed clusters of ≥ 5 files.
func (m *Mind) genClustersLocked() []*Proposal {
	var out []*Proposal
	for _, c := range m.g.Nodes {
		if c.Kind != KindCluster || c.Confirmed || c.Hidden {
			continue
		}
		fs := m.g.filesOf(c.ID, 0)
		if len(fs) < 5 {
			continue
		}
		ev, folders := m.clusterEvidenceLocked(fs)
		conf := 0.45 + 0.04*math.Min(8, float64(len(fs))/5) + 0.05*math.Min(3, float64(folders-1))
		out = append(out, &Proposal{Kind: PropCluster, Targets: fs, To: c.ID, Label: c.Label,
			Title: sprintf("These %d files form “%s”", len(fs), c.Label), Confidence: math.Min(0.9, conf), Evidence: ev})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].To < out[j].To })
	return out
}

// clusterEvidenceLocked is the evidence of a cluster proposal for files fs
// (the entities most of them are about, by their current names, and the
// folders they are in) and the number of those folders.
func (m *Mind) clusterEvidenceLocked(fs []string) ([]string, int) { return m.clusterEvidenceV(fs, nil) }

// clusterEvidenceV is clusterEvidenceLocked for a client: for a scoped
// client only from the links it may see, entities by the names it knows.
func (m *Mind) clusterEvidenceV(fs []string, vis Visible) ([]string, int) {
	folders := map[string]bool{}
	for _, f := range fs {
		folders[m.parentOf(f)] = true
	}
	ev := []string{}
	for _, t := range m.topEntitiesV(fs, 3, vis) {
		if e := m.g.Nodes[t.id]; e != nil {
			ev = append(ev, sprintf("%d files are about %s", t.n, m.agentEntityNameLocked(e, vis)))
		}
	}
	ev = append(ev, sprintf("spread over %d folder(s)", len(folders)))
	return ev, len(folders)
}

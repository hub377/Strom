package mind

// Learned facts (WP G): what a model read in a file stays until the file is
// read again. Edges learned from content no longer decay (graph.decaying),
// so a new extraction replaces the model's earlier "about" links of the file
// instead of letting them fade.

// dropStaleModelEdgesLocked removes the file's "about" edges that came from
// the model alone and were not confirmed by the extraction just applied at
// now (m.mu held). Rule, user and merged evidence keep their edges.
func (m *Mind) dropStaleModelEdgesLocked(id string, now int64) {
	for _, e := range m.g.edgesOf(id, EdgeAbout) {
		if e.From != id || e.Source != SrcLLM || e.Updated == now {
			continue
		}
		onlyModel := true
		for _, ev := range e.Evidence {
			if ev.Kind != EvLLM {
				onlyModel = false
				break
			}
		}
		if onlyModel {
			m.g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
			m.dirty = true
		}
	}
}

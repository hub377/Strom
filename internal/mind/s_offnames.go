package mind

import "context"

// offDir reports whether dir is set to Off. An Off folder is not walked and
// gets no nodes: Strom Mind keeps neither what is in its files nor their names
// (owner decision, 2026-11-28). The file manager itself lists such folders
// like any others.
func (m *Mind) offDir(dir string) bool {
	models := m.getModels()
	if models == nil {
		return false
	}
	ai, _ := models.Allowed(dir)
	return !ai
}

// IsOff reports whether dir is in a folder set to Off (its names stay unknown).
func (m *Mind) IsOff(dir string) bool { return m.offDir(dir) }

// FileUse asks the system (Spotlight on macOS) when the given files were last
// used. Files it knows nothing about are missing from the result.
func (m *Mind) FileUse(ctx context.Context, paths []string) map[string]FileMeta {
	if m.opts.Metadata == nil || len(paths) == 0 {
		return nil
	}
	return m.opts.Metadata.Attrs(ctx, paths)
}

package fsapi

// Shared helpers of the v0.3 tool endpoints (batch rename, checksum,
// duplicates, compare). Identifiers are prefixed "tools" to stay clear of
// other feature modules in this package.

import (
	"context"
	"io"
	"os"
	"strings"
)

const (
	toolsMsgArchiveRO     = ReadOnlyMsg
	toolsMsgArchiveUnsupp = "Not supported inside archives"
	toolsArchiveSeparator = "!/"
)

// toolsInArchive reports whether p is an archive virtual path
// (`<archive file>!/<inner>`): some "!/" occurrence is preceded by an
// existing regular file. The archive root may arrive cleaned ("x.zip!").
func toolsInArchive(p string) bool {
	s := p
	if strings.HasSuffix(s, "!") {
		s += "/"
	}
	for i := 0; ; {
		j := strings.Index(s[i:], toolsArchiveSeparator)
		if j < 0 {
			return false
		}
		prefix := s[:i+j]
		if fi, err := os.Stat(prefix); err == nil && fi.Mode().IsRegular() {
			return true
		}
		i += j + len(toolsArchiveSeparator)
	}
}

// toolsCtxReader aborts reads once ctx is done (client disconnected).
type toolsCtxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c toolsCtxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

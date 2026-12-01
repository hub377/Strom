package mind

// Metadata sources (§19.2): Spotlight attributes (darwin mdls/mdfind) and
// text extraction. Behind an interface so tests use fakes.

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxText is the maximum number of text bytes read per file.
const MaxText = 20 << 10

// FileMeta are Spotlight attributes of one file.
type FileMeta struct {
	LastUsed   time.Time
	UseCount   int
	WhereFroms []string
}

// Metadata provides OS metadata and text.
type Metadata interface {
	// Attrs returns attributes for paths (missing entries = unknown).
	Attrs(ctx context.Context, paths []string) map[string]FileMeta
	// RecentlyUsed returns files under roots used since t (cross-app co-use).
	RecentlyUsed(ctx context.Context, roots []string, since time.Time) []string
	// Text returns up to max bytes of plain text of path ("" if not extractable).
	Text(ctx context.Context, path string, max int) (string, error)
}

// runner executes a command (tests replace it).
type runner func(ctx context.Context, name string, args ...string) ([]byte, error)

func execRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &limitWriter{w: &out, n: 4 << 20}
	err := cmd.Run()
	return out.Bytes(), err
}

type limitWriter struct {
	w io.Writer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.n <= 0 {
		return len(p), nil
	}
	q := p
	if len(q) > l.n {
		q = q[:l.n]
	}
	l.n -= len(q)
	l.w.Write(q)
	return len(p), nil
}

// plainTextExts can be read directly.
var plainTextExts = map[string]bool{"txt": true, "text": true, "md": true, "markdown": true, "csv": true, "tsv": true,
	"json": true, "xml": true, "html": true, "htm": true, "log": true, "yaml": true, "yml": true, "ini": true, "toml": true}

// richTextExts need a converter (darwin: textutil / mdls / pdftotext).
var richTextExts = map[string]bool{"rtf": true, "doc": true, "docx": true, "odt": true, "pdf": true, "pages": false}

// Extractable reports whether text can be extracted from a file with ext
// on this platform (rich formats only with converters).
func Extractable(ext string, rich bool) bool {
	return plainTextExts[ext] || (rich && richTextExts[ext])
}

var tagRe = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]*>`)

// readPlain reads up to max bytes of a text file; binary content yields "".
func readPlain(path string, max int) (string, error) {
	if _, err := checkReadable(path); err != nil {
		return "", err
	}
	f, err := openRegular(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, max)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", err
	}
	return cleanText(buf[:n], extOf(path), max), nil
}

func cleanText(b []byte, ext string, max int) string {
	if bytes.IndexByte(b, 0) >= 0 {
		return ""
	}
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1] // cut a split rune at the end
		if len(b) < 4 && !utf8.Valid(b) {
			return ""
		}
	}
	s := string(b)
	if ext == "html" || ext == "htm" || ext == "xml" {
		s = tagRe.ReplaceAllString(s, " ")
	}
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = s[:max]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return s
}

// plainMeta is the portable implementation: no Spotlight, plain text only.
type plainMeta struct{}

func (plainMeta) Attrs(context.Context, []string) map[string]FileMeta { return nil }
func (plainMeta) RecentlyUsed(context.Context, []string, time.Time) []string {
	return nil
}
func (plainMeta) Text(_ context.Context, path string, max int) (string, error) {
	if !plainTextExts[extOf(path)] {
		return "", nil
	}
	if _, err := checkReadable(path); err != nil {
		return "", err
	}
	return readPlain(path, max)
}

// mdlsMeta uses mdls/mdfind/textutil/pdftotext (darwin).
type mdlsMeta struct {
	run runner
}

var mdlsAttrs = []string{"kMDItemLastUsedDate", "kMDItemUseCount", "kMDItemWhereFroms"}

func (x mdlsMeta) Attrs(ctx context.Context, paths []string) map[string]FileMeta {
	out := map[string]FileMeta{}
	for i := 0; i < len(paths); i += 50 {
		batch := paths[i:min(i+50, len(paths))]
		args := []string{}
		for _, a := range mdlsAttrs {
			args = append(args, "-name", a)
		}
		args = append(args, batch...)
		b, err := x.run(ctx, "mdls", args...)
		if err != nil && len(b) == 0 {
			continue
		}
		for j, fm := range parseMdls(string(b)) {
			if j < len(batch) {
				out[batch[j]] = fm
			}
		}
	}
	return out
}

// parseMdls parses `mdls -name … file…` output: one block of attributes per
// file, in argument order; a block ends when an attribute name repeats.
func parseMdls(s string) []FileMeta {
	var out []FileMeta
	var cur FileMeta
	seen := map[string]bool{}
	started := false
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		k, v, ok := strings.Cut(line, "=")
		if !ok || !strings.HasPrefix(line, "kMDItem") {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if seen[k] {
			out = append(out, cur)
			cur, seen = FileMeta{}, map[string]bool{}
		}
		seen[k], started = true, true
		var list []string
		if v == "(" {
			for i+1 < len(lines) {
				i++
				l := strings.TrimSpace(lines[i])
				if l == ")" {
					break
				}
				l = strings.TrimSuffix(l, ",")
				if uq, err := strconv.Unquote(l); err == nil {
					l = uq
				} else {
					l = strings.Trim(l, `"`)
				}
				if l != "" {
					list = append(list, l)
				}
			}
		}
		if v == "(null)" {
			continue
		}
		switch k {
		case "kMDItemLastUsedDate":
			if t, err := time.Parse("2006-01-02 15:04:05 -0700", v); err == nil {
				cur.LastUsed = t
			}
		case "kMDItemUseCount":
			cur.UseCount, _ = strconv.Atoi(v)
		case "kMDItemWhereFroms":
			cur.WhereFroms = list
		}
	}
	if started {
		out = append(out, cur)
	}
	return out
}

func (x mdlsMeta) RecentlyUsed(ctx context.Context, roots []string, since time.Time) []string {
	secs := int(time.Since(since).Seconds())
	if secs < 60 {
		secs = 60
	}
	var out []string
	for _, r := range roots {
		b, _ := x.run(ctx, "mdfind", "-onlyin", r, "kMDItemLastUsedDate >= $time.now(-"+strconv.Itoa(secs)+")")
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); filepath.IsAbs(l) {
				out = append(out, l)
			}
			if len(out) >= 2000 {
				return out
			}
		}
	}
	return out
}

func (x mdlsMeta) Text(ctx context.Context, path string, max int) (string, error) {
	// textutil, mdls and pdftotext open the file (and would download a
	// cloud-only placeholder): gate before any of them
	if _, err := checkReadable(path); err != nil {
		return "", err
	}
	ext := extOf(path)
	switch {
	case plainTextExts[ext]:
		return readPlain(path, max)
	case ext == "rtf" || ext == "doc" || ext == "docx" || ext == "odt":
		b, err := x.run(ctx, "textutil", "-convert", "txt", "-stdout", "--", path)
		if err != nil && len(b) == 0 {
			return "", err
		}
		return cleanText(b[:min(len(b), max)], "txt", max), nil
	case ext == "pdf":
		b, _ := x.run(ctx, "mdls", "-raw", "-name", "kMDItemTextContent", path)
		s := strings.TrimSpace(string(b))
		if s != "" && s != "(null)" {
			return cleanText([]byte(s[:min(len(s), max)]), "txt", max), nil
		}
		if p, err := exec.LookPath("pdftotext"); err == nil {
			b, err := x.run(ctx, p, "-l", "5", "-q", path, "-")
			if err != nil && len(b) == 0 {
				return "", err
			}
			return cleanText(b[:min(len(b), max)], "txt", max), nil
		}
	}
	return "", nil
}

// extOf returns the lowercase extension without the dot.
func extOf(name string) string {
	ext := filepath.Ext(name)
	if ext == name || len(ext) < 2 || strings.HasPrefix(filepath.Base(name), ".") && strings.Count(filepath.Base(name), ".") == 1 {
		return ""
	}
	return strings.ToLower(ext[1:])
}

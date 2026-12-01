package fsapi

// File metadata for Multi-Rename tokens and folder rules (DESIGN §17.8).
//
//   POST /api/meta {"paths":[…]}  (≤ 2000)
//   → {"items":[{"path","taken"?:"2026-07-01T12:34:56","width"?,"height"?,
//                "duration"?:seconds,"camera"?,"artist"?,"title"?,"album"?,"pages"?}]}
//
// Items come back in request order; fields without a value are omitted
// (missing or unreadable items return just their path). "taken" is local
// wall time without a zone.
//
// Sources: on macOS `mdls -plist - -name kMDItem… <files>` (batched, 100
// files per run; when the output can't be matched to the files, each file
// is asked separately). Everywhere, and for fields Spotlight left empty:
// EXIF DateTimeOriginal / Model / Artist from JPEG and TIFF (meta_exif.go),
// image.DecodeConfig for the dimensions of png/jpeg/gif (TIFF: IFD0
// ImageWidth/ImageLength). Duration, album, title and pages need Spotlight.
//
// mdls binary: $STROM_MDLS (test hook, any OS), else on macOS outside
// --test /usr/bin/mdls; nothing otherwise.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif" // DecodeConfig formats
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"strom/internal/finder"
	"strom/internal/platform"
)

const (
	metaMaxPaths  = 2000
	metaBatch     = 100
	metaTimeFmt   = "2006-01-02T15:04:05"
	metaMaxPixels = 1 << 31
)

// mdlsTimeout bounds one mdls run (tests shorten it).
var mdlsTimeout = platform.ExecTimeout("mdls")

var mdlsNames = []string{
	"kMDItemContentCreationDate", "kMDItemPixelWidth", "kMDItemPixelHeight",
	"kMDItemDurationSeconds", "kMDItemAcquisitionModel", "kMDItemAuthors",
	"kMDItemTitle", "kMDItemAlbum", "kMDItemNumberOfPages",
}

// metaData is the metadata of one file.
type metaData struct {
	taken                 time.Time
	width, height, pages  int
	duration              float64
	camera, artist, title string
	album                 string
}

// MetaItem is one item of the /api/meta response.
type MetaItem struct {
	Path     string   `json:"path"`
	Taken    string   `json:"taken,omitempty"`
	Width    int      `json:"width,omitempty"`
	Height   int      `json:"height,omitempty"`
	Duration *float64 `json:"duration,omitempty"`
	Camera   string   `json:"camera,omitempty"`
	Artist   string   `json:"artist,omitempty"`
	Title    string   `json:"title,omitempty"`
	Album    string   `json:"album,omitempty"`
	Pages    int      `json:"pages,omitempty"`
}

func (m metaData) item(p string) MetaItem {
	it := MetaItem{Path: p, Width: m.width, Height: m.height, Camera: m.camera, Artist: m.artist,
		Title: m.title, Album: m.album, Pages: m.pages}
	if !m.taken.IsZero() {
		it.Taken = m.taken.Local().Format(metaTimeFmt)
	}
	if m.duration > 0 {
		d := math.Round(m.duration*1000) / 1000
		it.Duration = &d
	}
	return it
}

// fill copies fields that are empty in m from o.
func (m *metaData) fill(o metaData) {
	if m.taken.IsZero() {
		m.taken = o.taken
	}
	if m.width == 0 || m.height == 0 {
		m.width, m.height = o.width, o.height
	}
	if m.duration == 0 {
		m.duration = o.duration
	}
	if m.pages == 0 {
		m.pages = o.pages
	}
	for _, f := range [][2]*string{{&m.camera, &o.camera}, {&m.artist, &o.artist}, {&m.title, &o.title}, {&m.album, &o.album}} {
		if *f[0] == "" {
			*f[0] = *f[1]
		}
	}
}

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/meta", a.metaHandler)
	})
}

func (a *API) metaHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if len(req.Paths) > metaMaxPaths {
		fail(w, badRequest("Too many items (max. %d)", metaMaxPaths))
		return
	}
	paths := make([]string, len(req.Paths))
	for i, raw := range req.Paths {
		p, err := a.cleanPath(raw)
		if err != nil {
			fail(w, err)
			return
		}
		paths[i] = p
	}
	metas := a.metaFor(r.Context(), paths)
	items := make([]MetaItem, len(paths))
	for i, p := range paths {
		items[i] = metas[p].item(p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// mdlsPath returns the mdls binary to use, or "".
func (a *API) mdlsPath() string {
	if p := os.Getenv("STROM_MDLS"); p != "" {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
		return ""
	}
	if a.actTestMode() || sysGOOS != "darwin" {
		return ""
	}
	if fi, err := os.Stat("/usr/bin/mdls"); err == nil && !fi.IsDir() {
		return "/usr/bin/mdls"
	}
	return ""
}

// metaFor returns the metadata of every path (missing keys = nothing
// known). Archive paths and unreadable items yield nothing.
func (a *API) metaFor(ctx context.Context, paths []string) map[string]metaData {
	out := make(map[string]metaData, len(paths))
	var real []string
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		if isVirtualPath(p) {
			continue
		}
		fi, err := os.Stat(p)
		if err != nil || fi.IsDir() && !isPackageName(filepath.Base(p)) {
			continue
		}
		real = append(real, p)
	}
	if bin := a.mdlsPath(); bin != "" {
		for i := 0; i < len(real); i += metaBatch {
			if ctx.Err() != nil {
				break
			}
			batch := real[i:min(i+metaBatch, len(real))]
			for p, m := range mdlsBatch(ctx, bin, batch) {
				out[p] = m
			}
		}
	}
	for _, p := range real {
		if ctx.Err() != nil {
			break
		}
		m := out[p]
		m.fill(readLocalMeta(p)) // only reads image files
		out[p] = m
	}
	return out
}

// metaOne is metaFor for a single path (rules).
func (a *API) metaOne(p string) metaData {
	ctx, cancel := context.WithTimeout(context.Background(), mdlsTimeout)
	defer cancel()
	return a.metaFor(ctx, []string{p})[p]
}

// ---------------------------------------------------------------- mdls

func runMdls(ctx context.Context, bin string, files []string) ([]byte, error) {
	args := []string{"-plist", "-"}
	for _, n := range mdlsNames {
		args = append(args, "-name", n)
	}
	args = append(args, files...)
	ctx, cancel := context.WithTimeout(ctx, mdlsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out := &capBuffer{max: 16 << 20}
	cmd.Stdout = out
	cmd.Stderr = &capBuffer{max: 4096}
	err := cmd.Run()
	if out.full {
		return nil, errors.New("mdls output too large")
	}
	if err != nil && out.Len() == 0 {
		return nil, err
	}
	return out.Bytes(), nil
}

// splitPlists splits concatenated XML plists.
func splitPlists(data []byte) [][]byte {
	var out [][]byte
	const end = "</plist>"
	for {
		i := bytes.Index(data, []byte(end))
		if i < 0 {
			break
		}
		doc := bytes.TrimSpace(data[:i+len(end)])
		if len(doc) > 0 {
			out = append(out, doc)
		}
		data = data[i+len(end):]
	}
	return out
}

// mdlsBatch asks mdls about files; output that can't be matched one plist
// per file falls back to one run per file.
func mdlsBatch(ctx context.Context, bin string, files []string) map[string]metaData {
	out := map[string]metaData{}
	data, err := runMdls(ctx, bin, files)
	if err == nil {
		docs := splitPlists(data)
		if len(docs) == len(files) {
			for i, d := range docs {
				if m, ok := parseMdlsPlist(d); ok {
					out[files[i]] = m
				}
			}
			return out
		}
	}
	if len(files) == 1 {
		return out
	}
	for _, f := range files {
		if ctx.Err() != nil {
			break
		}
		if data, err := runMdls(ctx, bin, []string{f}); err == nil {
			if docs := splitPlists(data); len(docs) == 1 {
				if m, ok := parseMdlsPlist(docs[0]); ok {
					out[f] = m
				}
			}
		}
	}
	return out
}

func plistNum(v any) float64 {
	switch x := v.(type) {
	case int64:
		return float64(x)
	case float64:
		return x
	case uint64:
		return float64(x)
	}
	return 0
}

func plistStr(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		var parts []string
		for _, e := range x {
			if s, ok := e.(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			}
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

func parseMdlsPlist(doc []byte) (metaData, bool) {
	var m metaData
	v, err := finder.ParseXMLPlist(doc)
	if err != nil {
		return m, false
	}
	d, ok := v.(map[string]any)
	if !ok {
		return m, false
	}
	if t, ok := d["kMDItemContentCreationDate"].(time.Time); ok && t.Year() > 1900 {
		m.taken = t
	}
	clampInt := func(f float64) int {
		if f <= 0 || f > metaMaxPixels {
			return 0
		}
		return int(f)
	}
	m.width = clampInt(plistNum(d["kMDItemPixelWidth"]))
	m.height = clampInt(plistNum(d["kMDItemPixelHeight"]))
	m.pages = clampInt(plistNum(d["kMDItemNumberOfPages"]))
	if f := plistNum(d["kMDItemDurationSeconds"]); f > 0 && !math.IsInf(f, 0) {
		m.duration = f
	}
	m.camera = plistStr(d["kMDItemAcquisitionModel"])
	m.artist = plistStr(d["kMDItemAuthors"])
	m.title = plistStr(d["kMDItemTitle"])
	m.album = plistStr(d["kMDItemAlbum"])
	return m, true
}

// ---------------------------------------------------------------- stdlib fallback

// readLocalMeta reads EXIF and image dimensions with the standard library.
func readLocalMeta(p string) metaData {
	if _, ok := pathContentReadable(p); !ok { // A-01: never open a cloud-only file
		return metaData{}
	}
	return readLocalMetaGated(p)
}

func readLocalMetaGated(p string) metaData {
	var m metaData
	ext := extOf(filepath.Base(p))
	switch ext {
	case "jpg", "jpeg", "jpe", "png", "gif", "tif", "tiff":
	default:
		return m
	}
	f, err := os.Open(p)
	if err != nil {
		return m
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return m
	}
	switch ext {
	case "jpg", "jpeg", "jpe":
		if ex, err := readJPEGExif(bufio.NewReader(f)); err == nil {
			m.taken, m.camera, m.artist = ex.taken, ex.model, ex.artist
		}
	case "tif", "tiff":
		if ex, err := parseTIFFExif(f, fi.Size()); err == nil {
			m.taken, m.camera, m.artist = ex.taken, ex.model, ex.artist
			m.width, m.height = ex.width, ex.height
		}
		return m
	}
	if _, err := f.Seek(0, 0); err == nil {
		if cfg, _, err := image.DecodeConfig(bufio.NewReader(f)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
			m.width, m.height = cfg.Width, cfg.Height
		}
	}
	return m
}

// ---------------------------------------------------------------- formatting helpers

// formatDuration renders seconds as mm-ss, or h-mm-ss from one hour.
func formatDuration(sec float64) string {
	if sec <= 0 {
		return ""
	}
	s := int(math.Round(sec))
	h, mnt, ss := s/3600, (s%3600)/60, s%60
	if h > 0 {
		return strconv.Itoa(h) + "-" + pad2(mnt) + "-" + pad2(ss)
	}
	return pad2(mnt) + "-" + pad2(ss)
}

// parseDurationValue parses seconds ("90", "90.5") or "mm:ss" / "h:mm:ss".
func parseDurationValue(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty")
	}
	if !strings.Contains(s, ":") {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
			return 0, errors.New("invalid duration")
		}
		return f, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, errors.New("invalid duration")
	}
	total := 0.0
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || (i > 0 && n > 59) {
			return 0, errors.New("invalid duration")
		}
		total = total*60 + float64(n)
	}
	return total, nil
}

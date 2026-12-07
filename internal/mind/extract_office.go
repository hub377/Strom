package mind

// Office formats (§20.1): OOXML (docx/xlsx/pptx) and ODF (odt/ods/odp)
// are zip archives of XML parts; parsed with archive/zip + encoding/xml
// token streams. One textBudget (g_bounds.go) covers all parts of a file:
// reading stops once it is spent, and what was gathered is kept.

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const maxXMLPart = 64 << 20 // uncompressed bytes read per XML part

func extractOffice(ctx context.Context, p, kind string) ([]Segment, error) {
	if _, err := checkReadable(p); err != nil {
		return nil, err
	}
	// opened like every other content read (no FIFO swapped in after the
	// check can block), and bounded before anything is decompressed (WP G)
	f, err := openRegular(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		return nil, fmt.Errorf("not a valid %s file (zip): %v", kind, err)
	}
	if err := zipWithinCaps(zr); err != nil {
		return nil, err
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	return extractOfficeZip(ctx, files, kind)
}

func extractOfficeZip(ctx context.Context, files map[string]*zip.File, kind string) ([]Segment, error) {
	tb := newTextBudget()
	switch kind {
	case "docx":
		return extractDocx(ctx, files, tb)
	case "xlsx":
		return extractXlsx(ctx, files, tb)
	case "pptx":
		return extractPptx(ctx, files, tb)
	case "odt", "ods", "odp":
		f := files["content.xml"]
		if f == nil {
			return nil, errors.New("content.xml missing")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return extractODF(ctx, io.LimitReader(rc, maxXMLPart), kind, tb)
	}
	return nil, ErrNotSupported
}

func openPart(files map[string]*zip.File, name string) (io.ReadCloser, error) {
	f := files[name]
	if f == nil {
		return nil, errors.New(name + " missing")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(rc, maxXMLPart), rc}, nil
}

func newDecoder(r io.Reader) *xml.Decoder {
	d := xml.NewDecoder(r)
	d.Strict = false
	d.CharsetReader = charsetReader
	return d
}

// partsMatching returns zip entries matching re, sorted by their number.
func partsMatching(files map[string]*zip.File, re *regexp.Regexp) []string {
	var out []string
	for n := range files {
		if re.MatchString(n) {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := partNum(out[i]), partNum(out[j])
		if a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out
}

var digitsRe = regexp.MustCompile(`(\d+)\.xml$`)

func partNum(n string) int {
	m := digitsRe.FindStringSubmatch(n)
	if m == nil {
		return 0
	}
	v, _ := strconv.Atoi(m[1])
	return v
}

// ------------------------------------------------------------- docx

var headingStyleRe = regexp.MustCompile(`(?i)^(heading|berschrift|uberschrift|überschrift|nadpis|titre|titolo|ttulo|title|titel|kop)\s*-?\s*\d*$`)

func extractDocx(ctx context.Context, files map[string]*zip.File, tb *textBudget) ([]Segment, error) {
	rc, err := openPart(files, "word/document.xml")
	if err != nil {
		return nil, err
	}
	segs, err := docxXML(ctx, rc, true, tb)
	rc.Close()
	if err != nil {
		return nil, err
	}
	extra := partsMatching(files, regexp.MustCompile(`^word/(header|footer)\d*\.xml$`))
	for _, n := range []string{"word/footnotes.xml", "word/endnotes.xml", "word/comments.xml"} {
		if files[n] != nil {
			extra = append(extra, n)
		}
	}
	seen := map[string]bool{}
	for _, n := range extra {
		if tb.full() {
			break
		}
		rc, err := openPart(files, n)
		if err != nil {
			continue
		}
		s, _ := docxXML(ctx, rc, false, tb)
		rc.Close()
		for _, x := range s {
			t := strings.TrimSpace(x.Text)
			if t == "" || seen[t] { // the same header on every section
				continue
			}
			seen[t] = true
			segs = append(segs, Segment{Text: t})
		}
	}
	return segs, nil
}

// docxXML reads WordprocessingML paragraphs; with headings, a paragraph
// styled as a heading (or with an outline level) starts a new segment.
func docxXML(ctx context.Context, r io.Reader, headings bool, tb *textBudget) ([]Segment, error) {
	d := newDecoder(r)
	var segs []Segment
	loc := ""
	var cur, para strings.Builder
	isHeading := false
	inText := false
	flushPara := func() {
		t := para.String()
		para.Reset()
		if headings && isHeading && strings.TrimSpace(t) != "" {
			if strings.TrimSpace(cur.String()) != "" {
				segs = append(segs, Segment{Loc: loc, Text: cur.String()})
			}
			cur.Reset()
			loc = headingLoc(t)
		}
		cur.WriteString(t)
		cur.WriteString("\n")
		isHeading = false
	}
	n := 0
	for !tb.full() {
		if n++; n%4096 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if cur.Len()+para.Len() > 0 {
				break // keep what was read
			}
			return nil, fmt.Errorf("invalid XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t", "delText":
				inText = t.Name.Local == "t"
			case "tab":
				para.WriteByte('\t')
			case "br", "cr":
				para.WriteByte('\n')
			case "pStyle":
				if headingStyleRe.MatchString(attr(t, "val")) {
					isHeading = true
				}
			case "outlineLvl":
				if v, err := strconv.Atoi(attr(t, "val")); err == nil && v < 9 {
					isHeading = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t", "delText":
				inText = false
			case "p":
				flushPara()
			case "tc":
				para.WriteByte('\t')
			}
		case xml.CharData:
			if inText {
				para.Write(t[:tb.fit(len(t))])
			}
		}
	}
	if para.Len() > 0 {
		flushPara()
	}
	if strings.TrimSpace(cur.String()) != "" {
		segs = append(segs, Segment{Loc: loc, Text: cur.String()})
	}
	return segs, nil
}

func attr(t xml.StartElement, local string) string {
	for _, a := range t.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// ------------------------------------------------------------- xlsx

func extractXlsx(ctx context.Context, files map[string]*zip.File, tb *textBudget) ([]Segment, error) {
	var shared []string
	if rc, err := openPart(files, "xl/sharedStrings.xml"); err == nil {
		shared = xlsxShared(ctx, rc)
		rc.Close()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	type sheet struct{ name, part string }
	var sheets []sheet
	rels := relsTargets(files, "xl/_rels/workbook.xml.rels", "xl")
	if rc, err := openPart(files, "xl/workbook.xml"); err == nil {
		d := newDecoder(rc)
		listed := map[string]bool{} // a sheet part listed again is read once
		for n := 1; ; n++ {
			if n%4096 == 0 && ctx.Err() != nil {
				rc.Close()
				return nil, ctx.Err()
			}
			tok, err := d.Token()
			if err != nil {
				break
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sheet" {
				rid := ""
				for _, a := range se.Attr {
					if a.Name.Local == "id" {
						rid = a.Value
					}
				}
				if part := rels[rid]; part != "" && !listed[part] {
					listed[part] = true
					sheets = append(sheets, sheet{attr(se, "name"), part})
				}
			}
		}
		rc.Close()
	}
	if len(sheets) == 0 { // no workbook.xml: sheets in file order
		for i, n := range partsMatching(files, regexp.MustCompile(`^xl/worksheets/sheet\d+\.xml$`)) {
			sheets = append(sheets, sheet{"Sheet" + strconv.Itoa(i+1), n})
		}
	}
	if len(sheets) == 0 {
		return nil, errors.New("no worksheets")
	}
	var segs []Segment
	for _, sh := range sheets {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if tb.full() {
			break
		}
		rc, err := openPart(files, sh.part)
		if err != nil {
			continue
		}
		t, err := xlsxSheet(ctx, rc, shared, tb)
		rc.Close()
		if err != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		name := sh.name
		if name == "" {
			name = path.Base(sh.part)
		}
		segs = append(segs, Segment{Loc: "sheet:" + name, Text: t})
	}
	return segs, nil
}

// relsTargets maps relationship ids to part names (relative to dir).
func relsTargets(files map[string]*zip.File, relsPath, dir string) map[string]string {
	out := map[string]string{}
	rc, err := openPart(files, relsPath)
	if err != nil {
		return out
	}
	defer rc.Close()
	d := newDecoder(rc)
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" {
			tgt := attr(se, "Target")
			if tgt == "" {
				continue
			}
			if strings.HasPrefix(tgt, "/") {
				tgt = strings.TrimPrefix(tgt, "/")
			} else {
				tgt = path.Clean(path.Join(dir, tgt))
			}
			out[attr(se, "Id")] = tgt
		}
	}
	return out
}

// xlsxShared reads the shared strings. At most maxSharedStrings are kept,
// each cut to what one extraction may gather (no cell can use more).
func xlsxShared(ctx context.Context, r io.Reader) []string {
	d := newDecoder(r)
	var out []string
	var cur strings.Builder
	in, inT, inRPh := false, false, false
	most := extractTextFactor * MaxExtractText
	for n := 1; len(out) < maxSharedStrings; n++ {
		if n%4096 == 0 && ctx.Err() != nil {
			break
		}
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				in = true
				cur.Reset()
			case "t":
				inT = true
			case "rPh": // phonetic run: not text
				inRPh = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				out = append(out, cur.String())
				in = false
			case "t":
				inT = false
			case "rPh":
				inRPh = false
			}
		case xml.CharData:
			if in && inT && !inRPh {
				cur.Write(t[:max(min(len(t), most-cur.Len()), 0)])
			}
		}
	}
	return out
}

// xlsxSheet reads one worksheet. A cell that refers to a shared string
// copies it, so a short sheet can stand for far more text than the file
// holds; the text budget ends the sheet when it is spent.
func xlsxSheet(ctx context.Context, r io.Reader, shared []string, tb *textBudget) (string, error) {
	d := newDecoder(r)
	var out, row strings.Builder
	var cellType string
	var val strings.Builder
	inV, inIs, inT := false, false, false
	cells := 0
	n := 0
	for {
		if n++; n%4096 == 0 && ctx.Err() != nil {
			return out.String(), ctx.Err()
		}
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				row.Reset()
				cells = 0
			case "c":
				cellType = attr(t, "t")
				val.Reset()
			case "v":
				inV = true
			case "is":
				inIs = true
			case "t":
				inT = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "is":
				inIs = false
			case "t":
				inT = false
			case "c":
				v := val.String()
				if cellType == "s" {
					if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && i >= 0 && i < len(shared) {
						v = shared[i]
					} else {
						v = ""
					}
				} else if cellType == "b" {
					if v == "1" {
						v = "TRUE"
					} else {
						v = "FALSE"
					}
				}
				if strings.TrimSpace(v) != "" {
					if cells > 0 {
						row.WriteByte('\t')
					}
					row.WriteString(v[:tb.fit(len(v))])
					cells++
					if tb.full() { // keep the row so far
						out.WriteString(row.String())
						return out.String(), nil
					}
				}
			case "row":
				if cells > 0 {
					out.WriteString(row.String())
					out.WriteByte('\n')
				}
			}
		case xml.CharData:
			if inV || (inIs && inT) {
				val.Write(t)
			}
		}
	}
	return out.String(), nil
}

// ------------------------------------------------------------- pptx

func extractPptx(ctx context.Context, files map[string]*zip.File, tb *textBudget) ([]Segment, error) {
	slides := pptxSlideOrder(files)
	if len(slides) == 0 {
		return nil, errors.New("no slides")
	}
	var segs []Segment
	for i, sp := range slides {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if tb.full() {
			break
		}
		rc, err := openPart(files, sp)
		if err != nil {
			continue
		}
		text := drawingText(rc, tb)
		rc.Close()
		// notes via the slide's relationships
		rels := relsTargets(files, path.Join(path.Dir(sp), "_rels", path.Base(sp)+".rels"), path.Dir(sp))
		var notes []string
		read := map[string]bool{} // a notes part listed again is read once
		for _, id := range sortedKeys(rels) {
			if tgt := rels[id]; strings.Contains(tgt, "notesSlide") && !read[tgt] {
				read[tgt] = true
				if rc, err := openPart(files, tgt); err == nil {
					if nt := strings.TrimSpace(drawingText(rc, tb)); nt != "" {
						notes = append(notes, nt)
					}
					rc.Close()
				}
			}
		}
		if len(notes) > 0 {
			text += "\n\nNotes: " + strings.Join(notes, "\n")
		}
		segs = append(segs, Segment{Loc: "slide:" + strconv.Itoa(i+1), Text: text})
	}
	return segs, nil
}

// pptxSlideOrder returns slide parts in presentation order
// (presentation.xml sldIdLst → rels), else by file number.
func pptxSlideOrder(files map[string]*zip.File) []string {
	rels := relsTargets(files, "ppt/_rels/presentation.xml.rels", "ppt")
	var out []string
	listed := map[string]bool{}
	if rc, err := openPart(files, "ppt/presentation.xml"); err == nil {
		d := newDecoder(rc)
		for {
			tok, err := d.Token()
			if err != nil {
				break
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
				for _, a := range se.Attr {
					if a.Name.Local == "id" && a.Name.Space != "" {
						// a slide listed again is read once
						if p := rels[a.Value]; p != "" && files[p] != nil && !listed[p] {
							listed[p] = true
							out = append(out, p)
						}
					}
				}
			}
		}
		rc.Close()
	}
	if len(out) == 0 {
		out = partsMatching(files, regexp.MustCompile(`^ppt/slides/slide\d+\.xml$`))
	}
	return out
}

// drawingText collects DrawingML text (a:t), one line per a:p.
func drawingText(r io.Reader, tb *textBudget) string {
	d := newDecoder(r)
	var out strings.Builder
	inT := false
	for !tb.full() {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inT = true
			case "br":
				out.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				out.WriteByte('\n')
			}
		case xml.CharData:
			if inT {
				out.Write(t[:tb.fit(len(t))])
			}
		}
	}
	return out.String()
}

// ------------------------------------------------------------- ODF

// extractODF reads content.xml of odt (headings → loc), ods (tables →
// sheet loc) and odp (draw:page → slide loc).
func extractODF(ctx context.Context, r io.Reader, kind string, tb *textBudget) ([]Segment, error) {
	d := newDecoder(r)
	var segs []Segment
	loc := ""
	var cur, para strings.Builder
	depthP := 0 // inside text:p / text:h
	inHeading := false
	inNote := 0 // text:note-citation etc.
	slide := 0
	var row []string
	cellRepeat := 1
	inCell := false
	var cell strings.Builder
	flushSeg := func() {
		if strings.TrimSpace(cur.String()) != "" {
			segs = append(segs, Segment{Loc: loc, Text: cur.String()})
		}
		cur.Reset()
	}
	n := 0
	for !tb.full() {
		if n++; n%4096 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(segs) > 0 || cur.Len() > 0 {
				break
			}
			return nil, fmt.Errorf("invalid XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p", "h":
				depthP++
				if t.Name.Local == "h" && kind == "odt" {
					inHeading = true
				}
			case "s":
				c, _ := strconv.Atoi(attr(t, "c"))
				if c < 1 {
					c = 1
				}
				para.WriteString(strings.Repeat(" ", min(c, 8)))
			case "tab":
				para.WriteByte('\t')
			case "line-break":
				para.WriteByte('\n')
			case "note-citation":
				inNote++
			case "table":
				if kind == "ods" {
					flushSeg()
					loc = "sheet:" + attr(t, "name")
				}
			case "table-row":
				row = row[:0]
			case "table-cell", "covered-table-cell":
				inCell = true
				cell.Reset()
				cellRepeat = 1
				if v, err := strconv.Atoi(attr(t, "number-columns-repeated")); err == nil && v > 1 {
					cellRepeat = min(v, 50)
				}
			case "page":
				if kind == "odp" {
					flushSeg()
					slide++
					loc = "slide:" + strconv.Itoa(slide)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p", "h":
				if depthP > 0 {
					depthP--
				}
				if depthP == 0 {
					txt := para.String()
					para.Reset()
					if inCell {
						if cell.Len() > 0 {
							cell.WriteByte(' ')
						}
						cell.WriteString(txt)
					} else if inHeading && strings.TrimSpace(txt) != "" {
						flushSeg()
						loc = headingLoc(txt)
						cur.WriteString(txt + "\n")
					} else {
						cur.WriteString(txt + "\n")
					}
					inHeading = false
				}
			case "note-citation":
				inNote--
			case "table-cell", "covered-table-cell":
				inCell = false
				if v := strings.TrimSpace(cell.String()); v != "" {
					row = append(row, v)
					// each repeated copy counts: a cell repeated 50 times
					// stands for 50 times its text
					for i := 1; i < cellRepeat && tb.fit(len(v)) == len(v); i++ {
						row = append(row, v)
					}
				}
			case "table-row":
				if len(row) > 0 {
					cur.WriteString(strings.Join(row, "\t") + "\n")
				}
				row = row[:0]
			case "table":
				if kind == "ods" {
					flushSeg()
				}
			}
		case xml.CharData:
			if depthP > 0 && inNote == 0 {
				para.Write(t[:tb.fit(len(t))])
			}
		}
	}
	// a document that ends early (or a spent budget) keeps the row and the
	// paragraph it was in
	if v := strings.TrimSpace(cell.String()); inCell && v != "" {
		row = append(row, v)
	}
	if len(row) > 0 {
		cur.WriteString(strings.Join(row, "\t") + "\n")
	}
	if para.Len() > 0 {
		cur.WriteString(para.String())
	}
	flushSeg()
	return segs, nil
}

package fsapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// maskVector is one entry of web/jstest/mask-vectors.json, the parity vectors
// shared with the JS engine (web/jstest/mask.test.js).
type maskVector struct {
	Name     string          `json:"name"`
	IsDir    bool            `json:"isDir"`
	Dir      string          `json:"dir"`
	Index    int             `json:"index"`
	Mtime    string          `json:"mtime"`
	Meta     *maskVectorMeta `json:"meta"`
	Options  json.RawMessage `json:"options"`
	Expected string          `json:"expected"`
	Conflict *string         `json:"conflict"`
	ReError  bool            `json:"reError"`
}

type maskVectorMeta struct {
	Taken    string  `json:"taken"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Duration float64 `json:"duration"`
	Camera   string  `json:"camera"`
	Artist   string  `json:"artist"`
	Title    string  `json:"title"`
	Album    string  `json:"album"`
}

func TestJSNumberString(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", 7: "7", -7: "-7", 1.5: "1.5", 123e18: "123000000000000000000", 1e21: "1e+21", 1.5e21: "1.5e+21",
		0.000001: "0.000001", 1e-7: "1e-7", -1.25e-7: "-1.25e-7", 1e300: "1e+300",
	} {
		if got := jsNumberString(v); got != want {
			t.Errorf("jsNumberString(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestMaskParityVectors(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "jstest", "mask-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []maskVector `json:"vectors"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) < 50 {
		t.Fatalf("only %d vectors", len(file.Vectors))
	}
	old := maskFoldCase
	maskFoldCase = true // conflicts fold case like tools.js
	defer func() { maskFoldCase = old }()
	for i, v := range file.Vectors {
		t.Run(fmt.Sprintf("%d", i), func(t *testing.T) {
			var o MaskOptions
			if err := json.Unmarshal(v.Options, &o); err != nil {
				t.Fatal(err)
			}
			dir := v.Dir
			if dir == "" {
				dir = "/Users/demo/Documents"
			}
			var list []maskEntry
			for k := 0; k < v.Index; k++ {
				n := fmt.Sprintf("pad-%d.bin", k)
				list = append(list, maskEntry{Path: filepath.Join(dir, n), Name: n})
			}
			e := maskEntry{Path: filepath.Join(dir, v.Name), Name: v.Name, IsDir: v.IsDir}
			if v.Mtime != "" {
				if e.Mtime, err = time.Parse(time.RFC3339, v.Mtime); err != nil {
					t.Fatal(err)
				}
			}
			if m := v.Meta; m != nil {
				md := &metaData{width: m.Width, height: m.Height, duration: m.Duration, camera: m.Camera, artist: m.Artist, title: m.Title, album: m.Album}
				if m.Taken != "" {
					if md.taken, err = time.ParseInLocation("2006-01-02T15:04:05", m.Taken, time.Local); err != nil {
						t.Fatal(err)
					}
				}
				e.Meta = md
			}
			list = append(list, e)
			res := computeMask(list, &o, nil)
			row := res.Rows[len(res.Rows)-1]
			if row.NewName != v.Expected {
				t.Errorf("%s on %q: got %q, want %q (JS gives the expected name)", v.Options, v.Name, row.NewName, v.Expected)
			}
			if v.Conflict != nil && row.Conflict != *v.Conflict {
				t.Errorf("%s on %q: conflict %q, want %q", v.Options, v.Name, row.Conflict, *v.Conflict)
			}
			if (res.ReError != "") != v.ReError {
				t.Errorf("%s on %q: reError %q, want %v", v.Options, v.Name, res.ReError, v.ReError)
			}
		})
	}
}

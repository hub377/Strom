package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"strom/internal/platform"
)

// Entry is a file-system item as described in the API contract.
type Entry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsDir     bool   `json:"isDir"`
	IsSymlink bool   `json:"isSymlink"`
	IsPackage bool   `json:"isPackage"`
	Hidden    bool   `json:"hidden"`
	Size      int64  `json:"size"`
	Mtime     int64  `json:"mtime"`
	Ext       string `json:"ext"`
	Kind      string `json:"kind"`
	// Archive marks a browsable archive file (open as path + "!/").
	Archive bool `json:"archive,omitempty"`
	// Cloud is "cloud" (iCloud/File Provider item not downloaded,
	// SF_DATALESS) or "local" (inside iCloud Drive and downloaded); omitted
	// elsewhere (DESIGN §15.3). "local" is filled in by API.markCloud.
	Cloud string `json:"cloud,omitempty"`
	// Storage says where the item's data lives: "synced", "online",
	// "network" or "external"; omitted on this Mac's own disk (storage.go,
	// DESIGN §15.4). Filled in by API.markStorage (via markCloud).
	Storage string `json:"storage,omitempty"`
}

// packageExts are directory extensions treated as opaque files.
var packageExts = map[string]bool{
	"app": true, "bundle": true, "framework": true, "pkg": true, "mpkg": true,
	"photoslibrary": true, "plugin": true, "kext": true, "appex": true,
	"rtfd": true, "xcodeproj": true, "xcworkspace": true, "playground": true,
	"musiclibrary": true, "photolibrary": true, "fcpbundle": true, "logicx": true,
	"pages": true, "numbers": true, "key": true, "band": true, "prefpane": true,
	"qlgenerator": true, "saver": true, "xpc": true, "dSYM": true,
}

// kindFolder is the kind label of directories.
const kindFolder = "Folder"

// kinds maps lowercase extensions to English type labels (Finder style).
var kinds = map[string]string{
	"pdf": "PDF document",
	"txt": "Plain text", "text": "Plain text",
	"md": "Markdown document", "markdown": "Markdown document",
	"rtf": "RTF document", "rtfd": "RTF document",
	"doc": "Word document", "docx": "Word document", "odt": "OpenDocument text",
	"xls": "Excel spreadsheet", "xlsx": "Excel spreadsheet", "ods": "OpenDocument spreadsheet",
	"csv": "CSV document", "tsv": "TSV document",
	"ppt": "PowerPoint presentation", "pptx": "PowerPoint presentation", "odp": "OpenDocument presentation",
	"key": "Keynote presentation", "pages": "Pages document", "numbers": "Numbers spreadsheet",
	"epub": "EPUB book",
	"png":  "PNG image", "jpg": "JPEG image", "jpeg": "JPEG image",
	"gif": "GIF image", "heic": "HEIC image", "heif": "HEIF image",
	"svg": "SVG image", "webp": "WebP image", "bmp": "BMP image",
	"tif": "TIFF image", "tiff": "TIFF image", "ico": "Icon", "icns": "Apple icon image",
	"psd": "Photoshop image", "raw": "RAW image", "dng": "DNG image",
	"mp3": "MP3 audio", "wav": "WAV audio", "m4a": "M4A audio", "aac": "AAC audio",
	"flac": "FLAC audio", "ogg": "Ogg audio", "aiff": "AIFF audio", "aif": "AIFF audio",
	"mp4": "MPEG-4 movie", "m4v": "MPEG-4 movie", "mov": "QuickTime movie", "mkv": "MKV movie",
	"avi": "AVI movie", "webm": "WebM movie", "wmv": "WMV movie",
	"zip": "ZIP archive", "gz": "GZIP archive", "tgz": "GZIP archive", "tar": "TAR archive",
	"7z": "7-Zip archive", "rar": "RAR archive", "bz2": "BZIP2 archive", "xz": "XZ archive",
	"zst": "Zstandard archive",
	"dmg": "Disk image", "iso": "ISO disk image", "pkg": "Installer package", "mpkg": "Installer package",
	"html": "HTML document", "htm": "HTML document", "css": "CSS style sheet",
	"js": "JavaScript script", "mjs": "JavaScript script", "ts": "TypeScript script",
	"jsx": "JSX source", "tsx": "TSX source",
	"json": "JSON document", "xml": "XML document", "plist": "Property list",
	"yaml": "YAML document", "yml": "YAML document", "toml": "TOML document", "ini": "Configuration file",
	"go": "Go source", "py": "Python script", "rb": "Ruby script", "php": "PHP script",
	"sh": "Shell script", "zsh": "Shell script", "bash": "Shell script", "command": "Shell script",
	"swift": "Swift source", "java": "Java source", "kt": "Kotlin source",
	"c": "C source", "cpp": "C++ source", "cc": "C++ source", "cxx": "C++ source",
	"h": "C header", "hpp": "C++ header", "m": "Objective-C source",
	"rs": "Rust source", "cs": "C# source", "sql": "SQL script",
	"log": "Log file", "ttf": "TrueType font", "otf": "OpenType font", "woff": "WOFF font", "woff2": "WOFF2 font",
	"vcf": "vCard", "ics": "Calendar event", "eml": "Email message",
	"exe": "Windows application", "msi": "Windows installer package",
}

// extOf returns the lowercase extension without the dot ("" for dot-files).
func extOf(name string) string {
	ext := filepath.Ext(name)
	if ext == name || len(ext) < 2 {
		return ""
	}
	return strings.ToLower(ext[1:])
}

// isPackageName reports whether a directory with this name is a package.
func isPackageName(name string) bool {
	ext := filepath.Ext(name)
	if ext == name || len(ext) < 2 {
		return false
	}
	return packageExts[ext[1:]] || packageExts[strings.ToLower(ext[1:])]
}

// kindFor returns the English type label.
func kindFor(ext string, isDir, isPackage bool) string {
	switch {
	case isDir:
		return kindFolder
	case isPackage && ext == "app":
		return "Application"
	}
	if k, ok := kinds[ext]; ok {
		return k
	}
	if isPackage {
		return "Package"
	}
	if ext == "" {
		return "Document"
	}
	return strings.ToUpper(ext) + " file"
}

// makeEntry builds an Entry for dir/name. It never fails: unreadable items
// are returned with zero size/mtime.
func makeEntry(dir, name string) Entry {
	p := filepath.Join(dir, name)
	e := Entry{Name: name, Path: p, Hidden: strings.HasPrefix(name, "."), Ext: extOf(name)}
	li, err := os.Lstat(p)
	if err != nil {
		e.Kind = kindFor(e.Ext, false, false)
		return e
	}
	info := li
	if li.Mode()&os.ModeSymlink != 0 {
		e.IsSymlink = true
		if ti, err := os.Stat(p); err == nil {
			info = ti
		}
	}
	fillFromInfo(&e, info)
	return e
}

func fillFromInfo(e *Entry, info os.FileInfo) {
	e.Mtime = info.ModTime().UnixMilli()
	if platform.IsDataless(info) {
		e.Cloud = cloudNotDownloaded
	}
	if info.IsDir() {
		if isPackageName(e.Name) {
			e.IsPackage = true
		} else {
			e.IsDir = true
			e.Ext = ""
		}
		e.Size = 0
	} else if info.Mode()&os.ModeSymlink == 0 {
		e.Size = info.Size()
		e.Archive = isArchiveEntry(e.Name, e.Ext)
	}
	e.Kind = kindFor(e.Ext, e.IsDir, e.IsPackage)
}

// isNavigableDir reports whether dir/name (given its DirEntry type) is a
// real, non-package directory, following symlinks.
func isNavigableDir(dir string, de os.DirEntry) bool {
	if isPackageName(de.Name()) {
		return false
	}
	if de.IsDir() {
		return true
	}
	if de.Type()&os.ModeSymlink != 0 {
		fi, err := os.Stat(filepath.Join(dir, de.Name()))
		return err == nil && fi.IsDir()
	}
	return false
}

// foldBase maps U+00C0–U+017F to unaccented base letters ('_' = keep).
const foldBase = "AAAAAA_CEEEEIIII" + "DNOOOOO_OUUUUY__" + "aaaaaa_ceeeeiiii" + "dnooooo_ouuuuy_y" +
	"AaAaAaCcCcCcCcDd" + "DdEeEeEeEeEeGgGg" + "GgGgHhHhIiIiIiIi" + "Ii__JjKk_LlLlLlL" +
	"lLlNnNnNn___OoOo" + "Oo__RrRrRrSsSsSs" + "SsTtTtTtUuUuUuUu" + "UuUuWwYyYZzZzZz_"

// foldName returns a case- and diacritic-insensitive key for name matching
// that is identical for NFC ("č") and NFD ("c" + U+030C) spellings: combining
// marks U+0300–U+036F are dropped and precomposed Latin letters are mapped
// to their base letter.
func foldName(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 0x300 && r <= 0x36F:
			continue
		case r >= 0xC0 && r <= 0x17F:
			if c := foldBase[r-0xC0]; c != '_' {
				r = rune(c)
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

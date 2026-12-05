package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestReadable(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "a.txt")
	os.WriteFile(f, []byte("x"), 0o600)
	fi, _ := os.Stat(f)
	if ok, r := Readable(f, fi); !ok || r != "" {
		t.Fatalf("regular: %v %q", ok, r)
	}
	di, _ := os.Stat(d)
	if ok, r := Readable(d, di); ok || r != ReasonNotRegular {
		t.Fatalf("dir: %v %q", ok, r)
	}
	if ok, r := Readable(f, nil); ok || r != ReasonNotRegular {
		t.Fatalf("nil: %v %q", ok, r)
	}
	defer SetTestDataless(func(p string) bool { return p == f })()
	if ok, r := Readable(f, fi); ok || r != "in the cloud - not downloaded" {
		t.Fatalf("dataless: %v %q", ok, r)
	}
}

func TestReadableFIFOReturnsImmediately(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	p := filepath.Join(t.TempDir(), "x.txt")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skip(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	before := runtime.NumGoroutine()
	done := make(chan struct{})
	go func() {
		ok, r := Readable(p, fi)
		if ok || r != ReasonNotRegular {
			t.Errorf("fifo: %v %q", ok, r)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Readable blocked on a FIFO")
	}
	for i := 0; i < 10000 && runtime.NumGoroutine() > before; i++ {
		runtime.Gosched()
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Fatalf("goroutines %d > %d", n, before)
	}
}

// IsDataless is the one dataless check; Readable and fsapi both use it.
func TestIsDatalessSharedHelper(t *testing.T) {
	f := filepath.Join(t.TempDir(), "cloud.txt")
	os.WriteFile(f, []byte("x"), 0o600)
	fi, _ := os.Stat(f)
	if IsDataless(nil) || IsDataless(fi) {
		t.Fatal("local file reported as dataless")
	}
	if StatFlags(fi)&SFDataless != 0 {
		t.Fatal("flags")
	}
	restore := SetTestDatalessInfo(func(fi os.FileInfo) bool { return fi.Name() == "cloud.txt" })
	if !IsDataless(fi) {
		t.Fatal("hook not used")
	}
	if ok, r := Readable(f, fi); ok || r != ReasonInCloud {
		t.Fatalf("Readable ignores IsDataless: %v %q", ok, r)
	}
	restore()
	if IsDataless(fi) {
		t.Fatal("restore")
	}
}

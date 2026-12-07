package finder

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Writers inside Strom (the API, rules, Shortcuts) must not lose each
// other's tags: ChangeTags is a read-modify-write of the whole list.
func TestChangeTagsConcurrentWritersKeepEveryTag(t *testing.T) {
	dir := xattrDir(t)
	const writers = 12
	for round := 0; round < 40; round++ {
		f := filepath.Join(dir, fmt.Sprintf("f%d", round))
		os.WriteFile(f, nil, 0o644)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < writers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				if _, err := ChangeTags(f, []Tag{{fmt.Sprintf("T%d", i), "red"}}, nil); err != nil {
					t.Error(err)
				}
			}(i)
		}
		close(start)
		wg.Wait()
		if got, _ := ReadTags(f); len(got) != writers {
			t.Fatalf("round %d: %d of %d tags survived: %v", round, len(got), writers, got)
		}
	}
}

// One item reached by several spellings of its path (a symlinked parent
// folder, a hard link; on macOS also another case) is still one item:
// writers through different spellings must not lose each other's tags.
func TestChangeTagsSerialisesEverySpellingOfAnItem(t *testing.T) {
	dir := xattrDir(t)
	real := filepath.Join(dir, "real")
	os.Mkdir(real, 0o755)
	via := filepath.Join(dir, "via")
	if err := os.Symlink(real, via); err != nil {
		t.Skip(err)
	}
	const writers = 12
	lost := 0
	for round := 0; round < 40; round++ {
		name := fmt.Sprintf("f%d", round)
		f := filepath.Join(real, name)
		os.WriteFile(f, nil, 0o644)
		hard := filepath.Join(real, name+"-link")
		if err := os.Link(f, hard); err != nil {
			t.Skip(err)
		}
		spellings := []string{f, filepath.Join(via, name), hard}
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < writers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				if _, err := ChangeTags(spellings[i%len(spellings)], []Tag{{fmt.Sprintf("T%d", i), "red"}}, nil); err != nil {
					t.Error(err)
				}
			}(i)
		}
		close(start)
		wg.Wait()
		if got, _ := ReadTags(f); len(got) != writers {
			lost++
		}
	}
	if lost > 0 {
		t.Fatalf("%d of 40 rounds lost a tag when one item was reached by several paths", lost)
	}
}

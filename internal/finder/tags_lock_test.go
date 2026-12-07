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

package finder

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Tags belong to the item itself: a symbolic link's tags are its own and
// tagging or untagging a link never reaches the file it points to, which
// may lie outside the selection or the rule's folder.
func TestTagsDoNotFollowSymlinks(t *testing.T) {
	dir := xattrDir(t)
	os.MkdirAll(filepath.Join(dir, "elsewhere"), 0o755)
	os.MkdirAll(filepath.Join(dir, "in"), 0o755)
	target := filepath.Join(dir, "elsewhere", "contract.pdf")
	os.WriteFile(target, []byte("x"), 0o644)
	if err := WriteTags(target, []Tag{{"Blue", "blue"}}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "in", "contract.pdf")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadTags(link); err != nil || len(got) != 0 {
		t.Fatalf("the link shows its target's tags: %v %v", got, err)
	}
	_ = WriteTags(link, []Tag{{"Red", "red"}}) // may be refused (Linux allows no user.* attributes on links)
	_, _ = ChangeTags(link, []Tag{{"Green", "green"}}, []string{"Blue"})
	if got, _ := ReadTags(target); !reflect.DeepEqual(got, []Tag{{"Blue", "blue"}}) {
		t.Fatalf("writing through the link changed the target: %v", got)
	}

	// A dangling link is an item too: no tags, and no error from its
	// missing target.
	dangling := filepath.Join(dir, "in", "gone.pdf")
	os.Symlink(filepath.Join(dir, "missing.pdf"), dangling)
	if got, err := ReadTags(dangling); err != nil || len(got) != 0 {
		t.Fatalf("dangling link: %v %v", got, err)
	}
}

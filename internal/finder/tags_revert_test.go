package finder

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRevertTagsKeepsLaterChanges(t *testing.T) {
	dir := xattrDir(t)
	f := filepath.Join(dir, "a.pdf")
	os.WriteFile(f, nil, 0o644)
	if err := WriteTags(f, []Tag{{"Blue", "blue"}, {"Work", "none"}, {"Old", "gray"}}); err != nil {
		t.Fatal(err)
	}
	// The change: add Red, remove Old, recolour Work and Blue.
	before, after, err := UpdateTags(f, []Tag{{"Red", "red"}, {"work", "green"}, {"Blue", "purple"}}, []string{"old"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, []Tag{{"Blue", "purple"}, {"Work", "green"}, {"Red", "red"}}) {
		t.Fatalf("after %v", after)
	}
	// Since then: Blue recoloured again by someone else, Later added.
	if _, err := ChangeTags(f, []Tag{{"Blue", "yellow"}, {"Later", "orange"}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := RevertTags(f, before, after); err != nil {
		t.Fatal(err)
	}
	want := []Tag{{"Blue", "yellow"}, {"Work", "none"}, {"Later", "orange"}, {"Old", "gray"}}
	if got, _ := ReadTags(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// Reverting again changes nothing.
	if err := RevertTags(f, before, after); err != nil {
		t.Fatal(err)
	}
	if got, _ := ReadTags(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("second revert: %v", got)
	}
}

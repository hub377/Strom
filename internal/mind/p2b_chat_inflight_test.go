package mind

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// gateModels holds the next chat answer until the test releases it, so that
// something can happen while the answer is being generated.
type gateModels struct {
	*testModels
	mu               sync.Mutex
	started, release chan struct{}
}

func (g *gateModels) ChatSteps() ([]ChatStep, string) {
	return []ChatStep{{Provider: "ollama", Model: "m"}}, ""
}

func (g *gateModels) ChatStream(_ context.Context, _ ChatStep, _ []string, _ string, _ []ChatMessage, on func(string)) error {
	g.mu.Lock()
	s, r := g.started, g.release
	g.started, g.release = nil, nil
	g.mu.Unlock()
	if s != nil {
		close(s)
		<-r
	}
	on("Answer [1].")
	return nil
}

// arm makes the next answer wait: started is closed when it begins,
// closing release lets it finish.
func (g *gateModels) arm() (started, release chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.started, g.release = make(chan struct{}), make(chan struct{})
	return g.started, g.release
}

// storedChatsWith returns the stored conversations that contain s.
func (f *fix) storedChatsWith(s string) []string {
	var out []string
	ents, _ := os.ReadDir(filepath.Join(f.dir, "chats"))
	for _, e := range ents {
		if f.chatFileHas(strings.TrimSuffix(e.Name(), ".json"), s) {
			out = append(out, e.Name())
		}
	}
	return out
}

// An answer still being generated does not bring back what was deleted
// meanwhile: a deleted or cleared conversation, a conversation that cites a
// folder forgotten or set to Off, or the chat history of a Strom Mind whose
// data was deleted (mind#6).
func TestAnswerInFlightDoesNotRestoreDeletedChat(t *testing.T) {
	for _, tc := range []string{"delete", "clear", "forget", "off", "off-existing", "delete-all", "unrelated"} {
		t.Run(tc, func(t *testing.T) {
			f := newFix(t)
			f.m.Close()
			priv := filepath.Join(f.docs, "Private")
			shared := filepath.Join(f.docs, "Shared")
			tm := &testModels{}
			gm := &gateModels{testModels: tm}
			f.open()
			f.m.SetModels(gm)
			f.m.SetOSText(nil)
			f.write("Documents/Private/diagnosis.txt", "PRIVSECRET diagnosis of person A by Example Clinic.", 0)
			f.write("Documents/Shared/news.txt", "Public harbour news: the harbour opens in May.", 0)
			f.index()
			f.m.IndexPassagesNow(context.Background())
			ctx := context.Background()
			ask := func(conv, q, folder string, during func(id string)) ChatDone {
				t.Helper()
				req := ChatRequest{Question: q, ConversationID: conv, Scope: ChatScope{Kind: "folder", Value: folder}}
				if during == nil {
					d, err := f.m.Chat(ctx, req, ChatEvents{})
					if err != nil {
						t.Fatal(err)
					}
					return d
				}
				started, release := gm.arm()
				ch := make(chan ChatDone, 1)
				go func() {
					d, err := f.m.Chat(ctx, req, ChatEvents{})
					if err != nil {
						t.Error(err)
					}
					ch <- d
				}()
				select {
				case <-started:
				case d := <-ch:
					t.Fatalf("setup: the answer did not reach the model: %+v", d)
				}
				during(conv)
				close(release)
				return <-ch
			}
			listed := func(id string) bool {
				for _, s := range f.m.ChatList() {
					if s.ID == id {
						return true
					}
				}
				return false
			}

			switch tc {
			case "delete", "clear":
				d := ask("", "What does the diagnosis say?", priv, nil)
				ask(d.ConversationID, "Who wrote the diagnosis?", priv, func(id string) {
					if tc == "delete" {
						if err := f.m.ChatDelete(id); err != nil {
							t.Fatal(err)
						}
					} else if f.m.ChatClear() != 1 {
						t.Fatal("clear: nothing removed")
					}
				})
				if _, err := f.m.ChatGet(d.ConversationID); err == nil || listed(d.ConversationID) {
					t.Errorf("the %s conversation came back", tc)
				}
				if got := f.storedChatsWith("diagnosis"); len(got) > 0 {
					t.Errorf("stored after %s: %v", tc, got)
				}
			case "forget", "off":
				d := ask("", "What does the diagnosis say?", priv, func(string) {
					if tc == "forget" {
						if _, err := f.m.ForgetFolder(priv); err != nil {
							t.Fatal(err)
						}
					} else {
						tm.off = []string{priv}
						f.m.PurgeDerived(priv)
					}
				})
				if len(d.Sources) == 0 {
					t.Fatal("setup: the answer has no sources")
				}
				if _, err := f.m.ChatGet(d.ConversationID); err == nil || listed(d.ConversationID) {
					t.Errorf("a conversation citing the folder exists after %s", tc)
				}
				if got := f.storedChatsWith("Private"); len(got) > 0 {
					t.Errorf("stored after %s: %v", tc, got)
				}
			case "off-existing":
				d := ask("", "What does the harbour news say?", shared, nil)
				ask(d.ConversationID, "What does the diagnosis say?", priv, func(string) {
					tm.off = []string{priv}
					f.m.PurgeDerived(priv)
				})
				cv, err := f.m.ChatGet(d.ConversationID)
				if err != nil || len(cv.Turns) != 2 {
					t.Fatalf("the earlier exchange: %+v %v", cv, err)
				}
				if got := f.storedChatsWith("Private"); len(got) > 0 {
					t.Errorf("stored after Off: %v", got)
				}
			case "unrelated":
				// removals that do not concern the conversation keep the answer
				other := ask("", "What does the diagnosis say?", priv, nil)
				d := ask("", "What does the harbour news say?", shared, func(string) {
					if err := f.m.ChatDelete(other.ConversationID); err != nil {
						t.Fatal(err)
					}
					if _, err := f.m.ForgetFolder(priv); err != nil {
						t.Fatal(err)
					}
				})
				if cv, err := f.m.ChatGet(d.ConversationID); err != nil || len(cv.Turns) != 2 || d.Turn != 1 {
					t.Errorf("the answer about the other folder was not recorded: %+v %v", cv, err)
				}
				if got := f.storedChatsWith("harbour"); len(got) != 1 {
					t.Errorf("stored: %v", got)
				}
			case "delete-all":
				ask("", "What does the diagnosis say?", priv, func(string) {
					f.m.Close()
					if err := ResetStore(f.dir, false); err != nil {
						t.Fatal(err)
					}
				})
				if ents, _ := os.ReadDir(filepath.Join(f.dir, "chats")); len(ents) > 0 {
					t.Errorf("chat history written after Strom Mind data was deleted: %d files", len(ents))
				}
			}
		})
	}
}

// A request still in flight when Delete Strom Mind Data runs (Close, then
// the folder is removed) cannot write the graph or the passage index again:
// an on-demand chat answer saves the passages it read (mind#6).
func TestNoStoreWriteAfterClose(t *testing.T) {
	f := newFix(t)
	f.write("Documents/a.txt", "The xenoquartzite report.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	m := f.m
	m.Close()
	if err := os.RemoveAll(f.dir); err != nil {
		t.Fatal(err)
	}
	m.ps.mu.Lock()
	m.ps.dirty = true
	m.ps.mu.Unlock()
	m.mu.Lock()
	m.dirty = true
	m.mu.Unlock()
	m.ps.save(true) // what chat_ondemand does at the end of a request
	m.Save()
	if _, err := os.Stat(f.dir); err == nil {
		ents, _ := os.ReadDir(f.dir)
		var names []string
		for _, e := range ents {
			names = append(names, e.Name())
		}
		t.Errorf("the deleted store was written again after Close: %v", names)
	}
}

package mind

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// asBefore13 makes the graph look like 1.2 left it: every lexical vector
// of format v1 and no file read as a connection; upgrade.json absent.
// Returns the v2 vectors 1.3.0 made by reading the files, by id.
func asBefore13(f *fix) map[string][]float32 {
	f.t.Helper()
	want := map[string][]float32{}
	f.m.mu.Lock()
	for id, v := range f.m.vecs {
		if v.Model == LexicalModelID {
			want[id] = v.V
			f.m.vecs[id] = Vec{Model: "lexical:v1", V: make([]float32, LexicalDims)}
		}
	}
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindFile && n.Conn != nil {
			f.m.connClearLocked(n)
		}
	}
	f.m.mu.Unlock()
	os.Remove(filepath.Join(f.dir, upgradeFile))
	return want
}

func (f *fix) texts() int {
	f.meta.mu.Lock()
	defer f.meta.mu.Unlock()
	return f.meta.texts
}

// The v2 vectors are recomputed from the graph and the stored passages:
// no file is read, and the vectors are the ones reading the files gives
// (exactly for files whose text is not read for vectors, nearly for text).
func TestUpgradeRecomputesWithoutReading(t *testing.T) {
	f := newFix(t)
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	long := strings.Repeat("The invoices of Example Ltd for the spring were paid on Monday, and the contracts with Alice were renewed. ", 120)
	txt := f.write("Documents/Alpha/invoices.txt", long, 0)
	md := f.write("Documents/Alpha/notes.md", "# Kickoff\n\nNotes of the *kickoff* with Project Alpha.\n\n- budget\n- plans", 0)
	jpg := f.write("Documents/Alpha/photo.jpg", "\xff\xd8\xff\xe0 not really a picture", 0)
	empty := f.write("Documents/Alpha/empty.txt", "", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	want := asBefore13(f)
	if len(want) < 4 {
		t.Fatalf("setup: %d lexical vectors", len(want))
	}
	before := f.texts()
	st := f.m.RunUpgradeNow()
	if got := f.texts() - before; got != 0 {
		t.Errorf("the upgrade read %d files", got)
	}
	if st.Recomputed != len(want) || st.ToRead != 0 || st.Finished == 0 {
		t.Errorf("status %+v, want %d recomputed and nothing read", st, len(want))
	}
	for _, p := range []string{txt, md, jpg, empty} {
		n := f.node(p)
		f.m.mu.RLock()
		v := f.m.vecs[n.ID]
		f.m.mu.RUnlock()
		if v.Model != LexicalModelID {
			t.Errorf("%s: model %q", filepath.Base(p), v.Model)
			continue
		}
		c := Cosine(v.V, want[n.ID])
		limit := 0.97
		if p == jpg || p == empty {
			limit = 0.999999 // name and folder only: the same vector
		}
		if c < limit {
			t.Errorf("%s: cosine with the vector of a real read %.4f", filepath.Base(p), c)
		}
		t.Logf("%s: cosine with the vector of a real read %.4f", filepath.Base(p), c)
	}
	if lex, conns := f.m.upgradePlan(f.m.upgradeRecord()); len(lex)+len(conns) != 0 {
		t.Errorf("work left after the upgrade: %d vectors, %d connection files", len(lex), len(conns))
	}
}

// A file whose text is needed but not stored is read again (and only it).
func TestUpgradeRereadsWithoutPassages(t *testing.T) {
	f := newFix(t)
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	a := f.write("Documents/a.txt", "hello world of Project Alpha", 0)
	b := f.write("Documents/b.png", "\x89PNG not really", 0)
	f.index() // no passages stored
	asBefore13(f)
	before := f.texts()
	st := f.m.RunUpgradeNow()
	if st.Recomputed != 1 || st.ToRead != 1 || st.Read != 1 {
		t.Errorf("status %+v", st)
	}
	if got := f.texts() - before; got != 1 {
		t.Errorf("read %d files, want 1", got)
	}
	if f.vecModel(a) != LexicalModelID || f.vecModel(b) != LexicalModelID {
		t.Errorf("models %q %q", f.vecModel(a), f.vecModel(b))
	}
}

// Connection files left by 1.2 are read once as connections, in both
// builds (also when the vectors come from a model), and not again.
func TestUpgradeReadsConnectionsOnce(t *testing.T) {
	for _, vectors := range []bool{false, true} {
		t.Run(fmt.Sprintf("vectors=%v", vectors), func(t *testing.T) {
			f := newFix(t)
			f.m.SetModels(&testModels{vectors: vectors})
			f.m.SetOSText(nil)
			eml := f.write("Documents/Mail/budget.eml", sampleEML, 0)
			ics := f.write("Documents/Mail/kickoff.ics", sampleICS, 0)
			f.write("Documents/Mail/readme.txt", "nothing to see", 0)
			f.index()
			if f.node(eml).Conn == nil || f.node(ics).Conn == nil {
				t.Fatal("setup: not read as connections")
			}
			asBefore13(f)
			if f.node(eml).Conn != nil {
				t.Fatal("setup: connection kept")
			}
			st := f.m.RunUpgradeNow()
			if st.Connections != 2 || st.Read != st.ToRead || st.ToRead < 2 {
				t.Errorf("status %+v", st)
			}
			if f.node(eml).Conn == nil || f.node(ics).Conn == nil {
				t.Error("connection files not read as connections")
			}
			if rec := f.m.upgradeRecord(); !rec.Connections {
				t.Error("upgrade.json does not record the connections")
			}
			id := f.node(eml).ID
			f.m.mu.Lock()
			f.m.connClearLocked(f.m.g.Nodes[id])
			f.m.mu.Unlock()
			if _, conns := f.m.upgradePlan(f.m.upgradeRecord()); len(conns) != 0 {
				t.Errorf("connection files queued again: %d", len(conns))
			}
		})
	}
}

// In the background the reads wait for the load policy at the lowest
// priority and for an empty inference queue, and are paced.
func TestUpgradeRespectsLoadPolicy(t *testing.T) {
	f := newFix(t)
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	for i := 0; i < 3; i++ {
		f.write(fmt.Sprintf("Documents/n%d.txt", i), fmt.Sprintf("note %d of Project Alpha", i), 0)
	}
	f.index()
	asBefore13(f)
	defer func(a, b, c, d time.Duration) {
		policyRetry, upgradeReadGap, upgradeIdlePoll, upgradeDelay = a, b, c, d
	}(policyRetry, upgradeReadGap, upgradeIdlePoll, upgradeDelay)
	policyRetry, upgradeReadGap, upgradeIdlePoll = 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond
	var allowMaint atomic.Bool
	f.m.SetLoadPolicy(LoadPolicyFunc(func(p int) bool { return p > PriorityMaintenance || allowMaint.Load() }))
	done := make(chan struct{})
	go func() { f.m.runUpgrade(true); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for f.m.UpgradeStatus().ToRead != 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if st := f.m.UpgradeStatus(); st.Read != 0 || st.ToRead != 3 || !st.Running {
		t.Fatalf("read while the policy holds the lowest priority back: %+v", st)
	}
	allowMaint.Store(true)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("upgrade did not finish once allowed")
	}
	if st := f.m.UpgradeStatus(); st.Read != 3 || st.Running {
		t.Errorf("status %+v", st)
	}
}

// TestUpgradeFirstStartCost measures the first start after the upgrade on
// a large synthetic index (STROM_UPGRADE_BENCH=<files>, e.g. 50000): the
// 1.3.0 snapshot's full re-read against the recompute.
func TestUpgradeFirstStartCost(t *testing.T) {
	n := 0
	fmt.Sscan(os.Getenv("STROM_UPGRADE_BENCH"), &n)
	if n <= 0 {
		t.Skip("set STROM_UPGRADE_BENCH=<files> to measure")
	}
	f := newFix(t)
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	docs := synthDocs(n / 4)
	start := time.Now()
	for i := 0; i < n; i++ {
		dir := fmt.Sprintf("Documents/Project%03d", i%400)
		switch i % 4 {
		case 0: // a document with text (a quarter, as in a typical home)
			f.write(fmt.Sprintf("%s/report%05d.txt", dir, i), strings.Join(docs[i/4], "\n\n"), 0)
		case 1:
			f.write(fmt.Sprintf("%s/photo%05d.jpg", dir, i), "\xff\xd8\xff not a picture", 0)
		case 2:
			f.write(fmt.Sprintf("%s/archive%05d.zip", dir, i), "PK\x03\x04", 0)
		default:
			f.write(fmt.Sprintf("%s/data%05d.bin", dir, i), "\x00\x01", 0)
		}
	}
	f.index()
	f.m.IndexPassagesNow(context.Background())
	t.Logf("setup: %d files indexed in %s", n, time.Since(start).Round(time.Second))

	asBefore13(f)
	t0r := f.texts()
	start = time.Now()
	f.m.mu.RLock() // before: every file with a v1 vector queued and read again
	var ids []string
	for id, v := range f.m.vecs {
		if lexicalOldIDs[v.Model] {
			ids = append(ids, id)
		}
	}
	f.m.mu.RUnlock()
	for _, id := range ids {
		f.m.q.push(id, PriorityBacklog)
	}
	f.m.ProcessAll()
	beforeDur, beforeReads := time.Since(start), f.texts()-t0r

	asBefore13(f)
	t0r = f.texts()
	stop := make(chan struct{})
	waits := make(chan time.Duration, 1)
	go func() { // the longest wait for the graph lock while the upgrade runs
		var mx time.Duration
		for {
			select {
			case <-stop:
				waits <- mx
				return
			default:
			}
			w0 := time.Now()
			f.m.mu.RLock()
			mx = max(mx, time.Since(w0))
			f.m.mu.RUnlock()
			time.Sleep(2 * time.Millisecond)
		}
	}()
	start = time.Now()
	st := f.m.RunUpgradeNow()
	afterDur, afterReads := time.Since(start), f.texts()-t0r
	close(stop)
	t.Logf("longest wait for the graph lock during the recompute: %s", (<-waits).Round(time.Millisecond))
	t.Logf("first start, %d files: before (read every file again): %s, %d text reads; after (recompute): %s, %d text reads, %d recomputed, %d read",
		n, beforeDur.Round(time.Millisecond), beforeReads, afterDur.Round(time.Millisecond), afterReads, st.Recomputed, st.Read)
	if afterReads != 0 {
		t.Errorf("the recompute read %d files", afterReads)
	}
}

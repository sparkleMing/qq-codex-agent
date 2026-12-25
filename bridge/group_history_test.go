package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeltaAttachmentsAndRestart(t *testing.T) {
	f := startFake(t, "")
	f.send("a", "1", "ordinary-first", false, "first")
	f.send("a", "2", "question-first", true, "attached")
	first := f.expect(t, "2", true)
	if strings.Count(first.text, "ordinary-first") != 1 || strings.Count(first.text, "question-first") != 1 || strings.Count(first.text, "同名.xlsx") != 2 {
		t.Fatal("missing current or pending attachment")
	}
	// Follow-up after a service restart. The member still has the full local history.
	g := startFake(t, f.root)
	g.send("a", "3", "ordinary-new", false, "second")
	g.send("a", "4", "question-new", true, "")
	p := g.expect(t, "4", true)
	if strings.Contains(p.text, "-first") || !strings.Contains(p.text, "ordinary-new") || !strings.Contains(p.text, "question-new") || strings.Count(p.text, "同名.xlsx") != 1 {
		t.Fatal("replayed previously processed messages")
	}
	g.send("a", "5", "next-only", true, "")
	last := g.expect(t, "5", true)
	if strings.Contains(last.text, "ordinary-") || strings.Contains(last.text, "question-") || strings.Contains(last.text, "同名.xlsx") {
		t.Fatal("unnecessary history")
	}
	b, err := os.ReadFile(historyPath(last.s))
	if err != nil || strings.Count(string(b), "\n") != 5 || !strings.Contains(string(b), "question-first") {
		t.Fatal("lost permanent rows")
	}
	state, err := readThread(last.s)
	if err != nil || state.HistoryEnd != int64(len(b)) || state.Thread != "test-thread" {
		t.Fatal("invalid saved cursor")
	}
}
func TestQueuedHistoryBoundaries(t *testing.T) {
	for _, fails := range []bool{false, true} {
		f := startFake(t, "")
		m := &member{r: f.router, base: filepath.Join(f.root, "person"), turns: make(chan turn, 4)}
		add := func(s string, at bool) {
			if err := m.record(event{id: s, text: s, received: time.Now(), mentioned: at}); err != nil {
				t.Fatal(err)
			}
		}
		add("before-one", false)
		add("trigger-one", true)
		add("between", false)
		add("trigger-two", true)
		add("after-two", false)
		run := f.run
		if fails {
			f.run = func(c context.Context, root string, s scope, p string, state *threadState) (string, error) {
				_, _ = run(c, root, s, p, state)
				return "", errors.New("model failure")
			}
		}
		m.execute(<-m.turns)
		first := f.expect(t, "trigger-one", true)
		if strings.Contains(first.text, "between") || strings.Contains(first.text, "trigger-two") || strings.Contains(first.text, "after-two") {
			t.Fatal("future message leaked to current prompt")
		}
		f.run = run
		m.execute(<-m.turns)
		second := f.expect(t, "trigger-two", true)
		if strings.Contains(second.text, "before-one") != fails || strings.Contains(second.text, "trigger-one") || strings.Contains(second.text, "after-two") || !strings.Contains(second.text, "between") {
			t.Fatal("queue did not respect last success")
		}
		add("trigger-three", true)
		m.execute(<-m.turns)
		third := f.expect(t, "trigger-three", true)
		if !strings.Contains(third.text, "after-two") || strings.Contains(third.text, "between") {
			t.Fatal("wrong subsequent boundary")
		}
	}
}
func TestLargePendingHistory(t *testing.T) {
	o, root := testBox(t)
	s := scope{Work: root}
	path := historyPath(s)
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	lines := ""
	for _, rec := range []record{{Text: "first-line", Files: []string{"oldest.xlsx"}}, {Text: "old-mention", At: true}, {Text: strings.Repeat("字", 13000)}, {Text: "last-line"}} {
		b, _ := json.Marshal(rec)
		lines += string(b) + "\n"
	}
	if err := os.WriteFile(path, []byte(lines), 0600); err != nil {
		t.Fatal(err)
	}
	var input turnData
	cleanup, err := input.pendingHistory(context.Background(), s, 0, int64(len(lines)))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "pending-*.jsonl"))
	if len(files) != 1 || filepath.Join(root, input.PendingFile) != files[0] || len(input.Pending) != 0 {
		t.Fatal("too large prompt")
	}
	data, err := os.ReadFile(files[0])
	if err != nil || strings.Contains(string(data), "old-mention") || !strings.Contains(string(data), "oldest.xlsx") || !strings.Contains(string(data), "last-line") {
		t.Fatal("wrong pending file")
	}
	if names, _ := o.list(); len(names) > 0 {
		t.Fatal("spill in outgoing files")
	}
	cleanup()
	if _, err := os.Stat(files[0]); !os.IsNotExist(err) {
		t.Fatal("pending file not cleaned")
	}
}

func TestAttachmentOnly(t *testing.T) {
	f := startFake(t, "")
	m := &member{r: f.router, base: filepath.Join(f.root, "person"), turns: make(chan turn, 2)}
	if err := m.record(event{id: "pic", text: "image", received: time.Now(), mentioned: true}); err != nil {
		t.Fatal(err)
	}
	job := <-m.turns
	box, err := newOutbox(job.s.Work)
	if err != nil {
		t.Fatal(err)
	}
	defer box.dir.Close()
	f.run = func(_ context.Context, _ string, _ scope, _ string, state *threadState) (string, error) {
		state.Thread = "synthetic"
		return "", nil
	}
	if _, err := job.process(context.Background(), f.router, box); err == nil {
		t.Fatal("accepted empty turn")
	}
	saveTestFile(t, filepath.Join(job.s.Work, box.rel), "result.png", []byte("\x89PNG\r\n\x1a\n"))
	if _, err := job.process(context.Background(), f.router, box); err != nil {
		t.Fatal(err)
	}
}

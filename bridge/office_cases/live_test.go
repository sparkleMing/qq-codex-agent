package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// Test the real app-server turn and the QQ attachment gate. No gateway or delivery.
func TestOfficeLive(t *testing.T) {
	base, id := os.Getenv("QQ_OFFICE_LAB"), os.Getenv("QQ_OFFICE_ID")
	if !filepath.IsAbs(base) || !regexp.MustCompile("^[XW](0[1-9]|1[0-6])$").MatchString(id) {
		t.Skip()
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	host, err := os.UserHomeDir()
	must(err)
	root := filepath.Join(base, "host/.qq-codex-agent")
	dir := filepath.Join(base, "live", id)
	must(os.Mkdir(dir, 0700))
	s := sessionScope(dir)
	for _, d := range []string{s.Home, "work/.tmp", "work/output", "work/.cc-connect", "accepted"} {
		if !filepath.IsAbs(d) {
			d = filepath.Join(dir, d)
		}
		must(os.MkdirAll(d, 0700))
	}
	must(installHostProfile(root, s, host))
	var c struct{ File, Request string }
	must(readJSON(filepath.Join(base, "cases", id+".json"), &c))
	if !regexp.MustCompile("^(rich|plain|deep)(8|46)\\.(docx|xlsx)$").MatchString(c.File) {
		t.Fatal("fixture")
	}
	data, err := os.ReadFile(filepath.Join(base, "lab/work/samples", c.File))
	must(err)
	rel := ".cc-connect/" + c.File
	must(os.WriteFile(filepath.Join(s.Work, rel), data, 0600))
	row, err := json.Marshal(record{Text: c.Request, At: true, Files: []string{rel}, Time: time.Now().Format(time.RFC3339)})
	must(err)
	must(os.WriteFile(historyPath(s), append(row, '\n'), 0600))
	auth := filepath.Join(s.Home, "auth.json")
	must(os.Symlink(filepath.Join(host, ".qq-codex-agent/codex-home/auth.json"), auth))
	defer os.Remove(auth)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	r := newRouter(ctx, root, "fixture", "test")
	r.run = runCodex
	box, err := newOutbox(s.Work)
	must(err)
	defer box.close(s.Work)
	ans, err := (turn{ctx: ctx, s: s, current: string(row)}).process(ctx, r, box)
	must(err)
	must(os.WriteFile(filepath.Join(dir, "answer.txt"), []byte(ans), 0600))
	names, rejected := box.list()
	if rejected != 0 {
		t.Error("invalid outbox entries")
	}
	for _, name := range names {
		f, _, _, err := box.open(name)
		must(err)
		dst, err := os.OpenFile(filepath.Join(dir, "accepted", name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		must(err)
		_, err = io.Copy(dst, f)
		must(err)
		must(f.Close())
		must(dst.Close())
	}
}

// Create a fresh permissions profile without relying on an existing QQ conversation.
func TestPrepareOfficeLab(t *testing.T) {
	base := os.Getenv("QQ_OFFICE_LAB")
	if !filepath.IsAbs(base) {
		t.Skip()
	}
	root := filepath.Join(base, "host/.qq-codex-agent")
	s := sessionScope(filepath.Join(base, "lab"))
	for _, d := range []string{s.Home, filepath.Join(s.Work, ".tmp"), filepath.Join(s.Work, "samples"), filepath.Join(s.Work, "renders")} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	host, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := installHostProfile(root, s, host); err != nil {
		t.Fatal(err)
	}
}

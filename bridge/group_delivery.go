package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/chenhg5/cc-connect/core"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

type outbox struct {
	dir *os.Root
	rel string
}

func newOutbox(work string) (*outbox, error) {
	root, err := os.OpenRoot(work)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	st, err := root.Lstat("output")
	if err != nil || !st.IsDir() {
		return nil, errors.New("unsafe output")
	}
	rel := fmt.Sprintf("output/qq-%x", randBytes())
	if err := root.Mkdir(rel, 0700); err != nil {
		return nil, err
	}
	d, err := root.OpenRoot(rel)
	if err != nil {
		return nil, err
	}
	return &outbox{d, rel}, nil
}

// Do not accumulate an empty directory for every text-only exchange.
func (o *outbox) close(work string) {
	defer o.dir.Close()
	a, err := o.dir.Stat(".")
	if err != nil {
		return
	}
	root, err := os.OpenRoot(work)
	if err != nil {
		return
	}
	defer root.Close()
	if b, err := root.Lstat(o.rel); err == nil && b.IsDir() && os.SameFile(a, b) {
		_ = root.Remove(o.rel) // rmdir only succeeds when empty
	}
}

var supported = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true,
	".xlsx": true, ".xls": true, ".csv": true, ".tsv": true, ".ods": true,
	".docx": true, ".doc": true, ".odt": true, ".pdf": true, ".rtf": true,
	".pptx": true, ".ppt": true, ".odp": true, ".txt": true, ".md": true,
}

func (o *outbox) list() ([]string, int) {
	d, err := o.dir.Open(".")
	if err != nil {
		return nil, 1
	}
	defer d.Close()
	entries, err := d.ReadDir(-1)
	if err != nil {
		return nil, 1
	}
	var names []string
	rejected := 0
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "~$") {
			continue
		}
		if !supported[strings.ToLower(filepath.Ext(n))] || !e.Type().IsRegular() || strings.ContainsAny(n, "\\\r\n") {
			rejected++
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	return names, rejected
}
func (o *outbox) open(n string) (*os.File, int, int64, error) {
	invalid := errors.New("invalid deliverable")
	if filepath.Base(n) != n || strings.HasPrefix(n, ".") || !supported[strings.ToLower(filepath.Ext(n))] {
		return nil, 0, 0, invalid
	}
	st, err := o.dir.Lstat(n)
	if err != nil || !st.Mode().IsRegular() {
		return nil, 0, 0, invalid
	}
	f, err := o.dir.OpenFile(n, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, 0, 0, err
	}
	got, err := f.Stat()
	if err != nil || !got.Mode().IsRegular() || !os.SameFile(st, got) || got.Size() <= 0 || got.Size() > sendLimit || got.Sys().(*syscall.Stat_t).Nlink != 1 {
		f.Close()
		return nil, 0, 0, invalid
	}
	kind := 4
	var b [512]byte
	count, _ := f.ReadAt(b[:], 0)
	mime := http.DetectContentType(b[:count])
	ext := strings.ToLower(filepath.Ext(n))
	if got.Size() <= 20<<20 && ((mime == "image/png" && ext == ".png") || (mime == "image/jpeg" && (ext == ".jpg" || ext == ".jpeg"))) {
		kind = 1
	}
	return f, kind, got.Size(), nil
}

type delivery struct {
	ctx  context.Context
	r    *router
	e    event
	left int
}

func (d *delivery) active() bool {
	return d.e.mentioned && d.e.id != "" && d.left > 0 && d.ctx.Err() == nil && time.Since(d.e.received) < 59*time.Minute
}
func (d *delivery) text(text, stage string) bool {
	if !d.active() {
		return false
	}
	d.left--
	// A delivery owns a copy of the event. Consume the mention once,
	// even when QQ times out after accepting the first message.
	sender := d.e.sender
	d.e.sender = ""
	if err := d.r.reply(d.ctx, d.e.id, sender, text); err != nil {
		slog.Warn("group reply failed", "stage", stage)
		return false
	}
	slog.Info("group reply sent", "stage", stage)
	return true
}
func (d *delivery) file(o *outbox, name string) error {
	f, kind, size, err := o.open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	if !d.active() {
		return errors.New("inactive")
	}
	info, err := d.r.upload.upload(d.ctx, name, kind, f, size)
	if err != nil {
		return err
	}
	if !d.active() {
		return errors.New("inactive")
	}
	d.left--
	return d.r.upload.post(d.ctx, "messages", map[string]any{
		"msg_id": d.e.id, "msg_type": 7, "media": map[string]string{"file_info": info},
	}, nil)
}

var separator = regexp.MustCompile(`(?m)^[ \t]*\[\[QQ_NEXT\]\][ \t]*\r?$`)
var localLink = regexp.MustCompile(`\[([^\]\n]*)\]\((?:sandbox:|file:|/Users/|\.?/?output/)[^\n)]*\)`)

func splitAnswer(answer, sender string) []string {
	limit := 2000
	if sender != "" {
		limit -= min(len(sender), 160) + len(`<qqbot-at-user id="" /> `)
	}
	var out []string
	for _, section := range separator.Split(answer, -1) {
		for _, s := range core.SplitMessageCodeFenceAware(strings.TrimSpace(section), limit) {
			if strings.TrimSpace(s) != "" {
				out = append(out, s)
				limit = 2000
			}
		}
	}
	return out
}
func (o *outbox) textFile(text string) (string, error) {
	name := "完整回复.txt"
	f, err := o.dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		name = fmt.Sprintf("完整回复-%x.txt", randBytes())
		f, err = o.dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	cerr := f.Close()
	if err != nil {
		return "", err
	}
	return name, cerr
}
func (d *delivery) finish(o *outbox, answer string) {
	if !d.active() {
		return
	}
	names, bad := o.list()
	answer = localLink.ReplaceAllString(answer, "$1")
	answer = strings.ReplaceAll(answer, o.rel+"/", "")
	answer = strings.ReplaceAll(answer, o.rel, "成果目录")
	chunks := splitAnswer(answer, d.e.sender)
	if len(chunks) == 0 {
		chunks = []string{"处理完成。"}
	}
	// Reserve a final notice if something was skipped, and keep files ahead
	// of long prose in the fallback case of a five-message group.
	if len(chunks) > 1 && (len(chunks)+len(names) > d.left || len(chunks) > 12) {
		if n, err := o.textFile(separator.ReplaceAllString(answer, "\n")); err == nil {
			names = append([]string{n}, names...)
			chunks = []string{"回复较长，全文见附件。"}
		}
	}
	reserve := 0
	if bad > 0 || len(chunks)+len(names) > d.left {
		reserve = 1
	}
	maxText := max(1, d.left-reserve-len(names))
	failedText := 0
	for i, c := range chunks {
		if i >= maxText {
			failedText += len(chunks) - i
			break
		}
		if !d.text(c, "answer") {
			failedText++
		}
		if d.ctx.Err() != nil {
			return
		}
	}
	sent := 0
	for i, n := range names {
		if d.ctx.Err() != nil {
			return
		}
		if d.left <= reserve {
			bad += len(names) - i
			break
		}
		if err := d.file(o, n); err != nil {
			bad++
			slog.Warn("group attachment failed")
			reserve = 1
		} else {
			sent++
			slog.Info("group attachment sent")
		}
	}
	if failedText+bad > 0 {
		var notes []string
		if failedText > 0 {
			notes = append(notes, fmt.Sprintf("%d 条文字未能确认送达", failedText))
		}
		if bad > 0 {
			notes = append(notes, fmt.Sprintf("已回传 %d 个附件，另有 %d 个未能确认送达", sent, bad))
		}
		d.text(strings.Join(notes, "。")+"。可再 @ 我指定要重发的内容或文件。", "notice")
	}
}

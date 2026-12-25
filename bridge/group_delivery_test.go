package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
)

func testBox(t *testing.T) (*outbox, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "output"), 0700); err != nil {
		t.Fatal(err)
	}
	o, err := newOutbox(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { o.dir.Close() })
	return o, root
}
func saveTestFile(t *testing.T, dir, name string, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
		t.Fatal(err)
	}
}
func fill(v any, text string) error { return json.Unmarshal([]byte(text), v) }
func TestLongTaskOnlySendsFinalMessagesAndFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := startFake(t, "")
		f.replyLimit.Store(50)

		var sent []string

		f.reply = func(ctx context.Context, id, sender, text string) error {
			if id != "test" {
				t.Fatal("wrong trigger")
			}
			sent = append(sent, text)

			return nil
		}
		f.upload.post = func(ctx context.Context, route string, body map[string]any, out any) error {
			switch route {
			case "files":
				if body["srv_send_msg"] != false || body["file_name"] == nil {
					t.Fatal("active send")
				}
				if _, err := base64.StdEncoding.DecodeString(body["file_data"].(string)); err != nil {
					t.Fatal(err)
				}
				return fill(out, fmt.Sprintf(`{"file_info":"%d-%s"}`, body["file_type"], body["file_name"]))
			case "messages":
				if body["msg_id"] != "test" || body["msg_type"] != 7 {
					t.Fatal("media missing trigger")
				}
				sent = append(sent, body["media"].(map[string]string)["file_info"])
				return nil
			}
			t.Fatal("unknown API")
			return nil
		}
		f.run = func(ctx context.Context, _ string, s scope, p string, state *threadState) (string, error) {
			state.Thread = "test-thread"
			// Cross all former reminder thresholds using the virtual clock.
			time.Sleep(6 * time.Minute)
			synctest.Wait()
			if len(sent) != 0 {
				t.Fatal("unexpected intermediate reply", sent)
			}
			dirs, _ := filepath.Glob(filepath.Join(s.Work, "output/qq-*"))
			if len(dirs) != 1 || !strings.Contains(p, filepath.Base(dirs[0])) {
				t.Fatal("outbox missing")
			}
			dir := dirs[0]
			saveTestFile(t, dir, "01.png", []byte("\x89PNG\r\n\x1a\n"))
			saveTestFile(t, dir, "02.jpg", []byte("\xff\xd8\xff"))
			for _, name := range []string{"03.xlsx", "04.docx", "05.pdf", "06.pptx", "07.csv", ".hidden.txt", "~$draft.docx"} {
				saveTestFile(t, dir, name, []byte("test"))
			}
			saveTestFile(t, filepath.Join(s.Work, "output"), "old.pdf", []byte("private"))
			return "结论\n[[QQ_NEXT]]\n说明", nil
		}
		m := &member{r: f.router, base: filepath.Join(f.root, "member")}
		if err := m.open(false); err != nil {
			t.Fatal(err)
		}
		m.execute(turn{ctx: m.ctx, s: m.scope, e: event{id: "test", received: time.Now(), mentioned: true}, current: `{"text":"question","mentioned":true}`})
		if len(sent) != 9 || strings.Join(sent, ",") != "结论,说明,1-01.png,1-02.jpg,4-03.xlsx,4-04.docx,4-05.pdf,4-06.pptx,4-07.csv" {
			t.Fatal(sent)
		}
	})
}
func TestDeliveryBoundaries(t *testing.T) {
	o, root := testBox(t)
	dir := filepath.Join(root, o.rel)
	saveTestFile(t, root, "private.pdf", []byte("secret"))
	for _, name := range []string{"out.pdf", "evil.txt"} {
		if err := os.Symlink(filepath.Join(root, "private.pdf"), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(root, "private.pdf"), filepath.Join(dir, "hard.docx")); err != nil {
		t.Fatal(err)
	}
	saveTestFile(t, dir, "cmd.sh", []byte("ignored"))
	saveTestFile(t, dir, "large.pdf", nil)
	if err := os.Truncate(filepath.Join(dir, "large.pdf"), sendLimit+1); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"out.pdf", "hard.docx", "../private.pdf", "cmd.sh", "large.pdf"} {
		if _, _, _, err := o.open(name); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	f := startFake(t, "")
	f.upload.post = func(context.Context, string, map[string]any, any) error { t.Fatal("unexpected upload"); return nil }
	d := delivery{f.ctx, f.router, event{id: "1", received: time.Now(), mentioned: true}, 50}
	d.finish(o, "ok")
	if len(f.replies) != 2 {
		t.Fatal("expected result and notice")
	}
	d.e.mentioned = false
	d.finish(o, "silent")
	d.e.mentioned = true
	d.e.received = time.Now().Add(-time.Hour)
	d.finish(o, "expired")
	if len(f.replies) != 2 {
		t.Fatal("unexpected reply")
	}
}
func TestMultiAndBudget(t *testing.T) {
	text := strings.Repeat("我🔎", 3600)
	chunks := splitAnswer(text, "")
	if strings.Join(chunks, "") != text || len(chunks) < 4 {
		t.Fatal("lost text")
	}
	for _, c := range chunks {
		if utf8.RuneCountInString(c) > 2000 {
			t.Fatal("oversize")
		}
	}
	o, root := testBox(t)
	f := startFake(t, "")
	var files []string
	f.upload.post = func(ctx context.Context, path string, b map[string]any, res any) error {
		if path == "messages" {
			return nil
		}
		files = append(files, b["file_name"].(string))
		return fill(res, `{"file_info":"accepted"}`)
	}
	d := delivery{f.ctx, f.router, event{id: "trigger", received: time.Now(), mentioned: true}, 3}
	d.finish(o, text)
	b, err := os.ReadFile(filepath.Join(root, o.rel, "完整回复.txt"))
	if err != nil || string(b) != text || len(files) != 1 || d.left != 1 {
		t.Fatal("missing long reply")
	}
}
func TestFailedAndCancelled(t *testing.T) {
	o, root := testBox(t)
	for _, n := range []string{"a.pdf", "b.pdf", "c.pdf"} {
		saveTestFile(t, filepath.Join(root, o.rel), n, []byte("test"))
	}
	for _, cancelFirst := range []bool{true, false} {
		f := startFake(t, "")
		ctx, cancel := context.WithCancel(f.ctx)
		posted := 0
		f.upload.post = func(ctx context.Context, route string, b map[string]any, res any) error {
			if route == "messages" {
				posted++
				return nil
			}
			if cancelFirst {
				cancel()
			} else if b["file_name"] == "b.pdf" {
				return errors.New("failed")
			}
			return fill(res, `{"file_info":"test"}`)
		}
		d := delivery{ctx, f.router, event{id: "one", received: time.Now(), mentioned: true}, 5}
		d.finish(o, "answer")
		cancel()
		if cancelFirst && (posted != 0 || len(f.replies) != 1) {
			t.Fatal("cancelled attachment leaked")
		}
		if !cancelFirst && (posted != 2 || len(f.replies) != 2) {
			t.Fatal("failure lost remaining files")
		}
	}
}
func TestChunked(t *testing.T) {
	for _, start := range []int{0, 1} {
		o, root := testBox(t)
		data := bytes.Repeat([]byte("q"), directLimit+33)
		saveTestFile(t, filepath.Join(root, o.rel), "报告.pdf", data)
		f, k, size, err := o.open("报告.pdf")
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		count := 0
		u := uploader{
			put: func(ctx context.Context, url string, src io.Reader, n int64) error {
				m, err := io.Copy(&got, src)
				if m != n {
					t.Fatal("wrong length")
				}
				return err
			},
			post: func(ctx context.Context, path string, b map[string]any, res any) error {
				switch path {
				case "upload_prepare":
					if b["file_size"] != "4194337" || b["md5_10m"] != b["md5"] {
						t.Fatal("metadata")
					}
					bs := [2]string{`"4194304"`, "4194304"}[start]
					return fill(res, fmt.Sprintf(`{"upload_id":"u","block_size":%s,"parts":[{"index":%d,"presigned_url":"2"},{"index":%d,"presigned_url":"1"}]}`, bs, start+1, start))
				case "upload_part_finish":
					if b["part_index"] != start+count || b["block_size"] != []string{"4194304", "33"}[count] {
						t.Fatal("bad part")
					}
					count++
					return nil
				case "files":
					if count != 2 || b["upload_id"] != "u" || b["file_data"] != nil || b["srv_send_msg"] != false {
						t.Fatal("merge")
					}
					return fill(res, `{"file_info":"ready"}`)
				}
				t.Fatal(path)
				return nil
			},
		}
		info, err := u.upload(context.Background(), "报告.pdf", k, f, size)
		f.Close()
		if err != nil || info != "ready" || !bytes.Equal(got.Bytes(), data) {
			t.Fatal("upload", err)
		}
	}
}

func TestMentionOnlyOriginalSender(t *testing.T) {
	f := startFake(t, "")
	type reply struct{ id, sender, text string }
	replies := make(chan reply, 8)
	f.reply = func(_ context.Context, id, sender, text string) error { replies <- reply{id, sender, text}; return nil }
	f.run = func(_ context.Context, _ string, _ scope, p string, state *threadState) (string, error) {
		if strings.Contains(p, "member_A") || strings.Contains(p, "member_B") {
			t.Error("delivery metadata leaked into prompt")
		}
		state.Thread = "thread"
		return "第一段\n[[QQ_NEXT]]\n第二段", nil
	}
	f.send("member_A", "ordinary", "不需要回复", false, "")
	f.send("member_A", "a", "<@robot> <@third> 问题", true, "")
	f.receive("GROUP_AT_MESSAGE_CREATE", []byte(`{"id":"b","author":{"member_openid":"member_B"},"group_openid":"g","content":"<@!999> 问题"}`))
	counts := map[string]int{}
	for i := 0; i < 4; i++ {
		select {
		case got := <-replies:
			target := map[string]string{"a": "member_A", "b": "member_B"}[got.id]
			if target == "" {
				t.Fatal("unrequested reply")
			}
			if counts[got.id] == 0 {
				if got.sender != target || got.text != "第一段" {
					t.Fatal("wrong sender")
				}
			} else if got.sender != "" || got.text != "第二段" {
				t.Fatal("duplicate mention")
			}
			counts[got.id]++
		case <-time.After(4 * time.Second):
			t.Fatal("reply timeout")
		}
	}
	if counts["a"] != 2 || counts["b"] != 2 {
		t.Fatal("incomplete replies")
	}
	f.send("member_B", "reset", "/new", true, "")
	select {
	case got := <-replies:
		if got.id != "reset" || got.sender != "member_B" {
			t.Fatal("wrong reset target")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("reset timeout")
	}
	text := strings.Repeat("中", 2000)
	sender := strings.Repeat("A", 160)
	chunks := splitAnswer(text, sender)
	if strings.Join(chunks, "") != text || utf8.RuneCountInString(`<qqbot-at-user id="`+sender+`" /> `+chunks[0]) > 2000 {
		t.Fatal("mention too long")
	}
}

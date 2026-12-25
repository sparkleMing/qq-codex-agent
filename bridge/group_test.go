package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type trace struct {
	s    scope
	text string
}
type fixture struct {
	*router
	calls   chan trace
	replies chan string
}

func startFake(t *testing.T, root string) fixture {
	t.Helper()
	if root == "" {
		root = t.TempDir()
	}
	err := os.MkdirAll(filepath.Join(root, "codex-home"), 0700)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile("sandbox.toml.in")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "codex-home/profile.in"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f := fixture{newRouter(ctx, root, "1234", "g"), make(chan trace, 12), make(chan string, 12)}
	f.applyPolicy("a", policy{Group: true, History: true})
	f.run = func(ctx context.Context, _ string, s scope, p string, state *threadState) (string, error) {
		state.Thread = "test-thread"
		f.calls <- trace{s, p}
		return "ok", nil
	}
	f.fetch = func(_ context.Context, path string, a attachment) error {
		return os.WriteFile(path, []byte(a.URL), 0600)
	}
	f.reply = func(_ context.Context, id, sender, text string) error { f.replies <- id; return nil }
	return f
}
func (f fixture) send(who, id, content string, at bool, file string) {
	v := map[string]any{"group_openid": "g", "id": id, "content": content, "author": map[string]string{"member_openid": who}, "message_reference": map[string]string{"content": "FOREIGN_QUOTE"}, "msg_elements": []map[string]string{{"content": "FOREIGN_QUOTE"}}}
	if file != "" {
		v["attachments"] = []map[string]string{{"filename": "../../同名.xlsx", "url": file}}
	}
	if at {
		v["mentions"] = []map[string]any{{"is_you": true, "id": "robot"}}
	}
	b, _ := json.Marshal(v)
	f.receive("GROUP_MESSAGE_CREATE", b)
}
func (f fixture) expect(t *testing.T, id string, model bool) trace {
	t.Helper()
	select {
	case got := <-f.replies:
		if got != id {
			t.Fatalf("reply to %s instead of %s", got, id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("response timeout")
	}
	if model {
		select {
		case got := <-f.calls:
			return got
		default:
			t.Fatal("missing generation")
		}
	}
	if len(f.calls) != 0 {
		t.Fatal("unexpected generation")
	}
	return trace{}
}
func TestMemberHistoryAndNew(t *testing.T) {
	f := startFake(t, "")
	f.send("a", "1", "Alice-1", false, "a-file")
	f.send("b", "2", "Bob-2", false, "b-file")
	f.send("a", "3", "<@robot> read", true, "")
	a := f.expect(t, "3", true)
	f.send("b", "4", "<@!robot> read", true, "")
	b := f.expect(t, "4", true)
	if a.s.Work == b.s.Work || a.s.Home == b.s.Home || a.s.ThreadFile == b.s.ThreadFile {
		t.Fatal("shared session")
	}
	for _, tc := range []struct {
		job               trace
		mine, other, file string
	}{{a, "Alice-1", "Bob-2", "a-file"}, {b, "Bob-2", "Alice-1", "b-file"}} {
		if !strings.Contains(tc.job.text, tc.mine) || strings.Contains(tc.job.text, tc.other) || strings.Contains(tc.job.text, "FOREIGN_QUOTE") {
			t.Fatal("wrong history")
		}
		fs, _ := filepath.Glob(filepath.Join(tc.job.s.Work, ".cc-connect", "*.xlsx"))
		if len(fs) != 1 {
			t.Fatal("wrong files")
		}
		data, _ := os.ReadFile(fs[0])
		if string(data) != tc.file {
			t.Fatal("crossed files")
		}
	}
	f.send("a", "5", "/new", false, "")
	f.send("a", "6", "<@robot> follow up", true, "")
	if f.expect(t, "6", true).s != a.s {
		t.Fatal("reset without mention")
	}
	f.send("a", "7", "<@robot> /new", true, "")
	f.expect(t, "7", false)
	f.send("a", "8", "<@robot> next", true, "")
	next := f.expect(t, "8", true)
	if next.s.Work == a.s.Work || next.s.Home == a.s.Home || strings.Contains(next.text, "Alice-1") {
		t.Fatal("old context leaked")
	}
	f.send("b", "9", "<@robot> check", true, "")
	if f.expect(t, "9", true).s != b.s {
		t.Fatal("another member reset")
	}
	g := startFake(t, f.root)
	g.send("a", "8", "<@robot> duplicate", true, "")
	g.send("a", "10", "<@robot> continue", true, "")
	if g.expect(t, "10", true).s != next.s {
		t.Fatal("restart lost session")
	}
	g.receive("GROUP_AT_MESSAGE_CREATE", []byte(`{"id":"11","author":{"member_openid":"a"},"group_openid":"g","content":"<@!999> 开启新会话"}`))
	g.expect(t, "11", false)
}
func TestRouting(t *testing.T) {
	r := startFake(t, "")
	for _, tc := range []struct {
		kind, content, group string
		bot, accept, mention bool
	}{
		{"GROUP_AT_MESSAGE_CREATE", "hi", "g", false, true, true},
		{"GROUP_MESSAGE_CREATE", "<@!1234> hello", "g", false, true, true},
		{"GROUP_MESSAGE_CREATE", "<@!5678> /new", "g", false, true, false},
		{"GROUP_MESSAGE_CREATE", "@机器人 普通文本", "g", false, true, false},
		{"GROUP_AT_MESSAGE_CREATE", "hi", "other", false, false, false},
		{"C2C_MESSAGE_CREATE", "hi", "g", false, false, false},
		{"GROUP_MESSAGE_CREATE", "<@!1234> hello", "g", true, false, false},
	} {
		b, _ := json.Marshal(map[string]any{"author": map[string]any{"member_openid": "b", "bot": tc.bot}, "id": "mid", "group_openid": tc.group, "content": tc.content})
		_, e, ok := r.decode(tc.kind, b)
		if ok != tc.accept || e.mentioned != tc.mention {
			t.Errorf("wrong route: %+v", tc)
		}
	}
}
func TestFileOrigin(t *testing.T) {
	for _, s := range []string{"http://qq.com", "https://127.0.0.1", "https://qq.com.other.example/", "https://evil.com@qq.com", "https://qq.com:2222"} {
		u, _ := url.Parse(s)
		if allowedURL(u) {
			t.Fatal("unsafe URL")
		}
	}
}
func TestNewCancelsOnlyOwnTurn(t *testing.T) {
	f := startFake(t, "")
	started := make(chan bool)
	done := make(chan bool)
	f.applyPolicy("a", policy{Group: true, History: true})
	f.run = func(ctx context.Context, _ string, s scope, p string, state *threadState) (string, error) {
		state.Thread = "test-thread"
		if strings.Contains(p, "cancel-me") {
			close(started)
			<-ctx.Done()
			close(done)
			return "stale", nil
		}
		f.calls <- trace{s, p}
		return "ok", nil
	}
	f.send("a", "1", "cancel-me", true, "")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no turn")
	}
	f.send("a", "2", "新会话", true, "")
	f.expect(t, "2", false)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("not cancelled")
	}
	f.send("b", "3", "unaffected", true, "")
	f.expect(t, "3", true)
}

func TestGroupMemberOpenID(t *testing.T) {
	f := startFake(t, "")
	f.receive("GROUP_BOT_RECV_SCOPE_CHANGE", []byte(`{"group_openid":"g","bot_openid":"bot-id","recv_msg_setting":"all"}`))
	f.send("a", "x", "<@someone> /new", false, "")
	f.send("a", "y", "<@bot-id> 新会话", false, "")
	f.expect(t, "y", false)
	f.send("a", "z", "<@bot-id> 测试", false, "")
	z := f.expect(t, "z", true)
	if strings.Contains(z.text, "someone") {
		t.Fatal("cross-generation leak")
	}
}

func TestAllMembersUseStandardWorkspace(t *testing.T) {
	f := startFake(t, "")
	f.send("a", "1", "hello", true, "")
	a := f.expect(t, "1", true)
	f.send("b", "2", "hello", true, "")
	b := f.expect(t, "2", true)
	for id, job := range map[string]trace{"a": a, "b": b} {
		base := filepath.Join(f.root, "group-data", memberKey("1234", "g", id))
		var gen string
		if err := readJSON(filepath.Join(base, "current.json"), &gen); err != nil || !validGeneration.MatchString(gen) {
			t.Fatal("not a standard member directory")
		}
		if job.s != sessionScope(filepath.Join(base, gen)) || !sameWorkspace(filepath.Join(base, "current-work"), job.s.Work) {
			t.Fatal("wrong member scope")
		}
	}
	f.send("a", "3", "/new", true, "")
	f.expect(t, "3", false)
	f.send("a", "4", "new request", true, "")
	next := f.expect(t, "4", true)
	if next.s == a.s || !sameWorkspace(filepath.Join(f.root, "group-data", memberKey("1234", "g", "a"), "current-work"), next.s.Work) {
		t.Fatal("stale current-work")
	}
}

func TestDefaultPolicyDropsBeforeStorage(t *testing.T) {
	f := startFake(t, "")
	f.applyPolicy("owner", policy{})
	f.send("other", "1", "ignored", true, "secret")
	f.send("owner", "2", "ignored", false, "secret")
	if len(f.people) != 0 {
		t.Fatal("created member for rejected input")
	}
	f.send("owner", "3", "question", true, "")
	if turn := f.expect(t, "3", true); strings.Contains(turn.text, "ignored") {
		t.Fatal("unrequested history")
	}
}

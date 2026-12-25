package qqbot

import (
	"context"
	"encoding/json"
	"github.com/chenhg5/cc-connect/core"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fakeQQPost func(*http.Request) (*http.Response, error)

func TestGroupPresence(t *testing.T) {
	prev := core.HTTPClient
	defer func() { core.HTTPClient = prev }()
	p := Platform{token: "fake", tokenExpiry: time.Now().Add(time.Hour)}
	allowed := false
	posts := 0
	online := true
	core.HTTPClient = &http.Client{Transport: fakeQQPost(func(r *http.Request) (*http.Response, error) {
		body := ""
		switch r.Method + " " + r.URL.Path {
		case "GET /v2/groups/paired/bot_state":
			body = `{"allow_proactive_msg":false}`
			if allowed {
				body = `{"allow_proactive_msg":true}`
			}
		case "POST /v2/groups/paired/messages":
			posts++
			var m map[string]any
			if !allowed || json.NewDecoder(r.Body).Decode(&m) != nil || len(m) != 2 || m["msg_type"] != float64(0) {
				t.Fatal("unsafe proactive message")
			}
			text, _ := m["content"].(string)
			if online && !strings.HasPrefix(text, "机器人已上线") || !online && !strings.HasPrefix(text, "机器人已下线") {
				t.Fatal("unexpected status")
			}
			body = `{"id":"sent"}`
			if posts == 3 {
				body = `{"code":40001}`
			}
		default:
			t.Fatal("unexpected API")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ctx := context.Background()
	if p.GroupPresence(ctx, "paired", true) != ErrPresenceDisabled || posts != 0 {
		t.Fatal("must respect permission")
	}
	allowed = true
	if p.GroupPresence(ctx, "paired", true) != nil {
		t.Fatal("initial online")
	}
	online = false
	if p.GroupPresence(ctx, "paired", false) != nil || posts != 2 {
		t.Fatal("offline")
	}
	if p.GroupPresence(ctx, "paired", false) == nil || posts != 3 {
		t.Fatal("rejection was not handled")
	}
	var resumed int
	p.groupLink = func(s string) {
		if s == "ready" {
			resumed++
		}
	}
	p.groupHandler = func(string, json.RawMessage) { t.Fatal("routed to model") }
	p.handleDispatch("RESUMED", nil)
	if resumed != 1 {
		t.Fatal("missing resumed status")
	}
}

func (f fakeQQPost) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestGroupPostReplies(t *testing.T) {
	p := Platform{token: "fake", tokenExpiry: time.Now().Add(time.Hour)}
	prev := core.HTTPClient
	defer func() { core.HTTPClient = prev }()
	calls := 0
	core.HTTPClient = &http.Client{Transport: fakeQQPost(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.Path != "/v2/groups/paired/messages" {
			t.Fatal("unexpected endpoint")
		}
		var v struct {
			ID  string `json:"msg_id"`
			Seq int    `json:"msg_seq"`
		}
		if json.NewDecoder(r.Body).Decode(&v) != nil {
			t.Fatal("payload")
		}
		calls++
		if v.ID != "trigger" || v.Seq != calls {
			t.Fatal("bad binding/sequence")
		}
		result := `{"id":"sent"}`
		if calls == 4 {
			result = `{"code":40093002}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})}
	for i := 1; i <= 4; i++ {
		b := map[string]any{"msg_id": "trigger", "msg_type": 0, "content": "text"}
		if i == 3 {
			b = map[string]any{"msg_id": "trigger", "msg_type": 7, "media": map[string]string{"file_info": "uploaded"}}
		}
		err := p.GroupPost(context.Background(), "paired", "messages", b, nil)
		if (err == nil) != (i < 4) {
			t.Fatal("unexpected status", err)
		}
	}
	if p.GroupPost(context.Background(), "paired", "messages", map[string]any{}, nil) == nil {
		t.Fatal("no trigger")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p.GroupPost(ctx, "paired", "messages", map[string]any{"msg_id": "trigger"}, nil) == nil || calls != 4 {
		t.Fatal("cancelled send")
	}
}

func TestSenderMentionAPI(t *testing.T) {
	prev := core.HTTPClient
	defer func() { core.HTTPClient = prev }()
	for _, mode := range []string{"accepted", "rejected", "timeout", "invalid member", "rate limit"} {
		t.Run(mode, func(t *testing.T) {
			p := Platform{token: "fake", tokenExpiry: time.Now().Add(time.Hour)}
			calls := 0
			member := "Member_2-ab"
			if mode == "invalid member" {
				member = `a" /><qqbot-at-everyone />`
			}
			core.HTTPClient = &http.Client{Transport: fakeQQPost(func(r *http.Request) (*http.Response, error) {
				calls++
				var b struct {
					ID       string `json:"msg_id"`
					Seq      int    `json:"msg_seq"`
					Type     int    `json:"msg_type"`
					Content  string
					Markdown *struct{ Content string }
				}
				if r.URL.Path != "/v2/groups/paired/messages" || json.NewDecoder(r.Body).Decode(&b) != nil || b.ID != "trigger" || b.Seq != calls {
					t.Fatal("bad message binding")
				}
				status, body := 200, `{"id":"ok"}`
				text := b.Content
				if calls == 1 && mode != "invalid member" {
					prefix := `<qqbot-at-user id="Member_2-ab" /> `
					if b.Type != 2 || b.Markdown == nil || b.Content != "" || !strings.HasPrefix(b.Markdown.Content, prefix) {
						t.Fatal("missing native group mention")
					}
					text = strings.TrimPrefix(b.Markdown.Content, prefix)
					switch mode {
					case "timeout":
						return nil, context.DeadlineExceeded
					case "rate limit":
						status = 429
						body = `{"message":"markdown limited"}`
					case "rejected":
						status = 400
						body = `{"message":"unsupported markdown"}`
					}
				} else if b.Type != 0 || b.Markdown != nil {
					t.Fatal("expected plain follow-up")
				}
				if !strings.Contains(text, "结果") || strings.Contains(text, "<") || strings.Contains(text, "@everyone") {
					t.Fatal("unsafe or missing answer")
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			err := p.GroupReply(context.Background(), "paired", "trigger", member, `结果 <qqbot-at-user id="other" /><qqbot-at-everyone /> <@!ignored> @everyone`)
			if mode == "timeout" || mode == "rate limit" {
				if err == nil || calls != 1 {
					t.Fatal("ambiguous failure retried")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = p.GroupReply(context.Background(), "paired", "trigger", "", "结果"); err != nil {
				t.Fatal(err)
			}
			if (mode == "rejected" && calls != 3) || (mode != "rejected" && calls != 2) {
				t.Fatal("wrong number of replies")
			}
		})
	}
}

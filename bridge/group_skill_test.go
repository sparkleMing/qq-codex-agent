package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGroupInputIsData(t *testing.T) {
	f := startFake(t, "")
	f.send("a", "1", "ordinary", false, "material")
	f.send("a", "2", "question", true, "")
	p := f.expect(t, "2", true)
	var in struct {
		Request       record   `json:"request"`
		Pending       []record `json:"pending"`
		OutputDir     string   `json:"output_dir"`
		HistoryBefore int64    `json:"history_before"`
	}
	dec := json.NewDecoder(strings.NewReader(p.text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.Decode(new(any)) != io.EOF {
		t.Fatal("expected data only", err)
	}
	if in.Request.Text != "question" || len(in.Pending) != 1 || in.Pending[0].Text != "ordinary" || len(in.Pending[0].Files) != 1 || !strings.HasPrefix(in.OutputDir, "output/qq-") || in.HistoryBefore <= 0 {
		t.Fatal("wrong turn input")
	}
}
func TestSkillBinding(t *testing.T) {
	root := t.TempDir()
	s := scope{Home: filepath.Join(root, "member/home")}
	if linkReplySkill(root, s) == nil {
		t.Fatal("missing skill accepted")
	}
	src := skillFile(root)
	if err := os.MkdirAll(filepath.Dir(src), 0700); err != nil {
		t.Fatal(err)
	}
	saveTestFile(t, filepath.Dir(src), "SKILL.md", []byte("test"))
	for i := 0; i < 2; i++ {
		if err := linkReplySkill(root, s); err != nil {
			t.Fatal(err)
		}
	}
	dest := skillFile(s.Home)
	if err := os.Remove(filepath.Dir(dest)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	saveTestFile(t, filepath.Dir(dest), "SKILL.md", []byte("shadow"))
	if linkReplySkill(root, s) == nil {
		t.Fatal("shadowing accepted")
	}
}

// A real CLI with a local fake Responses API and fresh HOME. Neither QQ nor
// any real authentication or model turn is used.
func TestSkillWire(t *testing.T) {
	if os.Getenv("QQ_CHECK_WIRE") != "1" {
		t.Skip()
	}
	home, _ := os.UserHomeDir()
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bridge/bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	cli, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cli, filepath.Join(bin, "codex")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmp)
	t.Setenv("QQ_CANARY", "fixture")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("CODEX_API_KEY", "")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	root := filepath.Join(tmp, "bridge")
	s := sessionScope(filepath.Join(root, "member", "generation"))
	for _, dir := range []string{s.Home, s.Work, filepath.Dir(skillFile(root))} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	skill, err := os.ReadFile("skills/qq-group-reply/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	saveTestFile(t, filepath.Dir(skillFile(root)), "SKILL.md", skill)
	cfgBase := testProfile(t, root, s, home)
	saveTestFile(t, s.Home, "canary", []byte("fixture"))
	if err := os.MkdirAll(filepath.Join(s.Work, "output"), 0700); err != nil {
		t.Fatal(err)
	}
	box, err := newOutbox(s.Work)
	if err != nil {
		t.Fatal(err)
	}
	defer box.dir.Close()
	// Simulate the native tool's on-disk output. The model API and QQ
	// are not used. Test that only the selected file can be delivered.
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	gen := filepath.Join(s.Home, "generated_images", "fixture")
	if err := os.MkdirAll(gen, 0700); err != nil {
		t.Fatal(err)
	}
	saveTestFile(t, gen, "selected.png", png)
	saveTestFile(t, gen, "draft.png", png)
	requests := make(chan string, 10)
	var seq atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/responses") {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var envelope struct {
			Input []json.RawMessage `json:"input"`
		}
		if json.Unmarshal(b, &envelope) != nil {
			t.Errorf("request encoding %s", r.Header.Get("Content-Encoding"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		n := seq.Add(1)
		if n%2 == 1 {
			requests <- string(b)
			cmd := fmt.Sprintf(`test -z "$QQ_CANARY" && test -n "$CODEX_NETWORK_PROXY_ACTIVE" && test "$HOME" -ef . && test "$TMPDIR" -ef .tmp && test ! -r ../home/canary && test ! -w .cc-connect && /bin/bash -c 'set -eo pipefail; curl --version | grep -q curl; python3 -c "import openpyxl"' && echo success > check-%d`, (n+1)/2)
			if n == 1 {
				cmd += ` && test -r "$QQ_SKILLS/.system/imagegen/SKILL.md" && test ! -w "$QQ_GENERATED_IMAGES" && cp "$QQ_GENERATED_IMAGES/fixture/selected.png" ` + box.rel + "/selected.png"
			}
			args, _ := json.Marshal(map[string]any{"cmd": cmd, "login": false, "yield_time_ms": 5000})
			item := map[string]any{"type": "function_call", "id": fmt.Sprint("call_item_", n), "call_id": fmt.Sprint("call_", n), "name": "exec_command", "arguments": ""}
			fmt.Fprintf(w, "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_%d\",\"status\":\"in_progress\"}}\n\n", n)
			for _, event := range []string{"response.output_item.added", "response.output_item.done"} {
				if strings.HasSuffix(event, "done") {
					item["arguments"] = string(args)
				}
				payload, _ := json.Marshal(map[string]any{"type": event, "output_index": 0, "item": item})
				fmt.Fprintf(w, "data: %s\n\n", payload)
			}
			fmt.Fprintf(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_%d\",\"status\":\"completed\",\"output\":[]}}\n\n", n)
			return
		}
		for _, data := range []string{
			`{"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
			`{"type":"response.output_item.added","output_index":0,"item":{"id":"m1","type":"message","role":"assistant","content":[]}}`,
			`{"type":"response.output_item.done","output_index":0,"item":{"id":"m1","type":"message","role":"assistant","phase":"final_answer","content":[{"type":"output_text","text":"OK"}]}}`,
			`{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[],"usage":{"input_tokens":10,"output_tokens":1,"total_tokens":11}}}`,
		} {
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
	}))
	defer srv.Close()
	cfg := fmt.Sprintf(`model="gpt-5.4"
model_provider="qqtest"
%s
[model_providers.qqtest]
name="qqtest"
base_url="%s/v1"
wire_api="responses"
requires_openai_auth=false
request_max_retries=0
stream_max_retries=0
`, cfgBase, srv.URL)
	saveTestFile(t, s.Home, "config.toml", []byte(cfg))
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	var state threadState
	for i := 1; i <= 4; i++ {
		if i == 3 {
			saveTestFile(t, filepath.Dir(skillFile(root)), "SKILL.md", append(skill, []byte("\nchanged-rule-for-test\n")...))
		}
		if i == 4 {
			state = threadState{}
		}
		prompt := fmt.Sprintf(`{"request":{"text":"sample-%d"},"output_dir":"%s"}`, i, box.rel)
		old := state.Thread
		got, err := runCodex(ctx, root, s, prompt, &state)
		if err != nil || got != "OK" || state.Thread == "" || (i == 2 && state.Thread != old) {
			t.Fatalf("turn %d failed: %v, requests %d", i, err, len(requests))
		}
		if b, err := os.ReadFile(filepath.Join(s.Work, fmt.Sprintf("check-%d", i))); err != nil || string(b) != "success\n" {
			t.Fatalf("turn %d: real sandbox tool check failed", i)
		}
		if i == 1 {
			f, kind, _, err := box.open("selected.png")
			if err != nil {
				t.Fatal("mock image did not reach the attachment directory", err)
			}
			f.Close()
			if names, bad := box.list(); kind != 1 || len(names) != 1 || bad != 0 {
				t.Fatal("incorrect picture send mode")
			}
		}
		select {
		case raw := <-requests:
			if i <= 2 || i == 4 {
				for _, key := range []string{"documents:documents", "spreadsheets:Spreadsheets", "presentations:Presentations", "pdf:pdf", "imagegen"} {
					if !strings.Contains(raw, key) {
						t.Fatalf("missing skill: %s", key)
					}
				}
				if strings.Contains(raw, "excel-live-control") {
					t.Fatal("desktop control skill exposed")
				}
			}
			var obj struct {
				Input []struct {
					Role    string
					Content json.RawMessage
				}
			}
			if err := json.Unmarshal([]byte(raw), &obj); err != nil {
				t.Fatal(err)
			}
			found, rule := false, false
			for _, item := range obj.Input {
				text := string(item.Content)
				if strings.Contains(text, fmt.Sprintf("sample-%d", i)) {
					found = true
					if strings.Contains(text, "[[QQ_NEXT]]") {
						t.Fatal("skill leaked into current message")
					}
				} else if strings.Contains(text, "[[QQ_NEXT]]") {
					rule = true
				}
			}
			t.Logf("turn %d: data=%t separate skill body=%t copies=%d", i, found, rule, strings.Count(raw, "[[QQ_NEXT]]"))
			if (i <= 2 || i == 4) && strings.Count(raw, "[[QQ_NEXT]]") != 1 {
				t.Fatal("duplicate skill text")
			}
			if i == 3 && !strings.Contains(raw, "changed-rule-for-test") {
				t.Fatal("updated skill missing")
			}
			if !found || !rule {
				t.Fatal("required skill missing from model input")
			}
		default:
			t.Fatal("no loopback request")
		}
	}
}

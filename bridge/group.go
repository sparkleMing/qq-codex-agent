package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type attachment struct {
	URL, Filename string
	Size          int64
}
type envelope struct {
	ID, Content, Timestamp string
	Group                  string `json:"group_openid"`
	Author                 struct {
		Member string `json:"member_openid"`
		Bot    bool
	}
	Mentions []struct {
		ID     string
		IsYou  bool   `json:"is_you"`
		Member string `json:"member_openid"`
		User   string `json:"user_openid"`
	}
	Attachments []attachment
	// Never decode quote bodies or msg_elements. They may contain a different sender's message or file.
}
type event struct {
	id, text  string
	sender    string // QQ delivery metadata only, never serialized to history or the model.
	mentioned bool
	files     []attachment
	received  time.Time
}
type scope struct{ Work, Home, ThreadFile string }

// Only the manager writes this file. Missing flags never extend access.
type policy struct {
	Group    bool `json:"group"`
	History  bool `json:"history"`
	Presence bool `json:"presence"`
}

func (r *router) applyPolicy(owner string, p policy) {
	r.owner = owner
	r.policy = p
}

type router struct {
	owner             string
	policy            policy
	ctx               context.Context
	root, app, group  string
	botID             string
	mu                sync.Mutex
	people            map[string]*member
	agents, downloads chan struct{}
	run               func(context.Context, string, scope, string, *threadState) (string, error)
	reply             func(context.Context, string, string, string) error
	upload            uploader
	replyLimit        atomic.Int32

	fetch func(context.Context, string, attachment) error
}
type member struct {
	r    *router
	base string

	scope  scope
	in     chan event
	turns  chan turn
	ctx    context.Context
	cancel context.CancelFunc
}
type turn struct {
	ctx     context.Context
	s       scope
	e       event
	current string
	before  int64
}

func newRouter(ctx context.Context, root, app, group string) *router {
	r := &router{ctx: ctx, root: root, app: app, group: group, people: map[string]*member{}, agents: make(chan struct{}, 2), downloads: make(chan struct{}, 4)}
	r.replyLimit.Store(5)
	return r
}
func memberKey(app, group, id string) string { return digest(app + "\x00" + group + "\x00" + id) }
func sessionScope(dir string) scope {
	return scope{filepath.Join(dir, "work"), filepath.Join(dir, "home"), filepath.Join(dir, "thread.json")}
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

var leadingAt = regexp.MustCompile("^\\s*<@!?[^>]+>")

func (r *router) decode(kind string, b []byte) (string, event, bool) {
	var d envelope
	if (kind != "GROUP_AT_MESSAGE_CREATE" && kind != "GROUP_MESSAGE_CREATE") || json.Unmarshal(b, &d) != nil || d.Group != r.group || d.ID == "" || d.Author.Bot || d.Author.Member == "" {
		return "", event{}, false
	}
	text := d.Content
	at := kind == "GROUP_AT_MESSAGE_CREATE"
	r.mu.Lock()
	bot := r.botID
	r.mu.Unlock()
	if bot != "" && d.Author.Member == bot {
		return "", event{}, false
	}
	ids := []string{r.app, bot}
	for _, m := range d.Mentions {
		if m.IsYou {
			at = true
			ids = append(ids, m.ID, m.Member, m.User)
		}
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		for _, tag := range []string{"<@!" + id + ">", "<@" + id + ">"} {
			if strings.Contains(text, tag) {
				at = true
				text = strings.ReplaceAll(text, tag, " ")
			}
		}
	}
	if kind == "GROUP_AT_MESSAGE_CREATE" && len(d.Mentions) == 0 {
		text = leadingAt.ReplaceAllString(text, "")
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\u200b", ""))
	when := time.Now()
	if t, err := time.Parse(time.RFC3339, d.Timestamp); err == nil && t.Before(when) {
		when = t
	}
	return d.Author.Member, event{id: d.ID, text: text, sender: d.Author.Member, mentioned: at, files: d.Attachments, received: when}, true
}
func (r *router) observe(bot, setting string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if bot != "" {
		r.botID = bot
	}
	switch setting {
	case "only_mention", "mention_and_context", "all":
	default:
		setting = "unknown"
	}
	slog.Info("group receive scope", "scope", setting)
}
func (r *router) receive(kind string, b json.RawMessage) {
	if kind == "GROUP_BOT_RECV_SCOPE_CHANGE" {
		var v struct {
			Group string `json:"group_openid"`
			Bot   string `json:"bot_openid"`
			Scope string `json:"recv_msg_setting"`
		}
		if json.Unmarshal(b, &v) == nil && v.Group == r.group {
			r.observe(v.Bot, v.Scope)
		}
		return
	}
	id, e, ok := r.decode(kind, b)
	if !ok || (!r.policy.Group && id != r.owner) || (!r.policy.History && !e.mentioned) {
		return
	}
	slog.Info("paired group message", "full", kind == "GROUP_MESSAGE_CREATE", "mentioned", e.mentioned, "files", len(e.files))
	key := memberKey(r.app, r.group, id)
	r.mu.Lock()
	m := r.people[key]
	if m == nil {
		m = &member{r: r, base: filepath.Join(r.root, "group-data", key), in: make(chan event, 128), turns: make(chan turn, 24)}
		r.people[key] = m
		go m.ingestLoop()
		go m.turnLoop()
	}
	r.mu.Unlock()
	select {
	case m.in <- e:
	case <-r.ctx.Done():
	}
}
func (m *member) ingestLoop() {
	for {
		select {
		case <-m.r.ctx.Done():
			return
		case e := <-m.in:
			if err := m.record(e); err != nil {
				slog.Error("member storage unavailable")
				if e.mentioned {
					m.respond(e, "这条消息暂时无法保存，请稍后重试。")
				}
			}
		}
	}
}
func (m *member) open(reset bool) error {
	if !reset && m.ctx != nil {
		return nil
	}
	if err := os.MkdirAll(m.base, 0700); err != nil {
		return err
	}
	state := filepath.Join(m.base, "current.json")
	var gen string
	create := reset

	if !reset {
		err := readJSON(state, &gen)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		create = os.IsNotExist(err)
	}
	if create {
		gen = fmt.Sprintf("%x", randBytes())
	}
	if !validGeneration.MatchString(gen) {
		return fmt.Errorf("invalid generation")
	}
	dir := filepath.Join(m.base, gen)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	s := sessionScope(dir)
	for _, p := range []string{s.Home, s.Work, filepath.Join(s.Work, ".tmp"), filepath.Join(s.Work, ".cc-connect"), filepath.Join(s.Work, "output")} {
		if fi, err := os.Lstat(p); err == nil && !fi.IsDir() {
			return fmt.Errorf("non-directory")
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.MkdirAll(p, 0700); err != nil {
			return err
		}
	}
	if err := installProfile(m.r.root, s); err != nil {
		return err
	}
	auth := filepath.Join(s.Home, "auth.json")
	if _, err := os.Lstat(auth); os.IsNotExist(err) {
		if err = os.Symlink(filepath.Join(m.r.root, "codex-home/auth.json"), auth); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if create {
		if err := putJSON(state, gen); err != nil {
			return err
		}
	}
	// A convenience link for Finder. Routing always uses current.json.
	if err := linkCurrentWork(m.base, gen); err != nil {
		slog.Warn("workspace shortcut unavailable")
	}
	if m.cancel != nil {
		m.cancel()
	}
	m.ctx, m.cancel = context.WithCancel(m.r.ctx)
	m.scope = s
	return nil
}

func linkCurrentWork(base, gen string) error {
	return updateDirLink(filepath.Join(base, "current-work"), filepath.Join(gen, "work"))
}

// Only manage links under bridge-owned directories, never inside work/.
func updateDirLink(dest, rel string) error {
	base := filepath.Dir(dest)
	if current, err := os.Readlink(dest); err == nil {
		if current == rel {
			return nil
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp := filepath.Join(base, fmt.Sprintf(".link-%x", randBytes()))
	if err := os.Symlink(rel, tmp); err != nil {
		return err
	}
	defer os.Remove(tmp)
	return os.Rename(tmp, dest)
}

var validGeneration = regexp.MustCompile("^[0-9a-f]{32}$")

func randBytes() []byte { var b [16]byte; rand.Read(b[:]); return b[:] }
func resetCommand(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "/new", "新会话", "开启新会话", "新对话", "/新会话":
		return true
	}
	return false
}

type record struct {
	Text   string   `json:"text"`
	Files  []string `json:"files,omitempty"`
	Failed int      `json:"failed,omitempty"`
	At     bool     `json:"mentioned"`
	Time   string   `json:"time"`
}

func (m *member) record(e event) error {
	if err := os.MkdirAll(m.base, 0700); err != nil {
		return err
	}
	var seen []string
	cache := filepath.Join(m.base, "seen.json")
	if err := readJSON(cache, &seen); err != nil && !os.IsNotExist(err) {
		return err
	}
	hash := digest(e.id)
	for _, prev := range seen {
		if prev == hash {
			return nil
		}
	}
	seen = append(seen, hash)
	if len(seen) > 2048 {
		seen = seen[len(seen)-2048:]
	}
	reset := e.mentioned && resetCommand(e.text)
	if err := m.open(reset); err != nil {
		return err
	}
	if reset {
		if err := putJSON(cache, seen); err != nil {
			return err
		}
		m.respond(e, "已为你开启新会话，之前的消息和文件不再带入。其他人的会话不变。")
		return nil
	}
	rec := record{Text: e.text, At: e.mentioned, Time: e.received.Format(time.RFC3339)}
	for i, a := range e.files {
		name := fmt.Sprintf("%s-%02d-%s", hash[:20], i, safeName(a.Filename))
		rel := filepath.Join(".cc-connect", name)
		select {
		case m.r.downloads <- struct{}{}:
		case <-m.ctx.Done():
			return m.ctx.Err()
		}
		err := m.r.fetch(m.ctx, filepath.Join(m.scope.Work, rel), a)
		<-m.r.downloads
		if err != nil {
			rec.Failed++
			continue
		}
		rec.Files = append(rec.Files, rel)
	}
	if len(e.files) > 0 {
		slog.Info("member attachments", "files", len(e.files), "downloaded", len(rec.Files))
	}
	path := historyPath(m.scope)
	item, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	_, err = f.Write(append(item, '\n'))
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if err = putJSON(cache, seen); err != nil {
		return err
	}
	if !e.mentioned {
		return nil
	}
	if strings.HasPrefix(e.text, "/") {
		m.respond(e, "只支持 /new（开启个人新会话）。其他请求请直接用文字描述。")
		return nil
	}
	if time.Since(e.received) > 58*time.Minute {
		return nil
	}
	select {
	case m.turns <- turn{ctx: m.ctx, s: m.scope, e: e, current: string(item), before: st.Size()}:
	case <-m.ctx.Done():
		return m.ctx.Err()
	default:
		m.respond(e, "你的待处理消息太多，请稍后再试。")
	}
	return nil
}
func (m *member) turnLoop() {
	for {
		select {
		case <-m.r.ctx.Done():
			return
		case t := <-m.turns:
			m.execute(t)
		}
	}
}
func (m *member) execute(t turn) {
	if !t.e.mentioned || t.ctx.Err() != nil {
		return
	}
	sendCtx, end := context.WithDeadline(t.ctx, t.e.received.Add(59*time.Minute))
	defer end()
	d := delivery{sendCtx, m.r, t.e, int(m.r.replyLimit.Load())}
	if !d.active() {
		return
	}
	ctx, cancel := context.WithDeadline(sendCtx, t.e.received.Add(55*time.Minute))
	defer cancel()
	select {
	case m.r.agents <- struct{}{}:
	case <-ctx.Done():
		d.text("排队超时，请重新 @ 我。", "notice")
		return
	}
	defer func() { <-m.r.agents }()
	if ctx.Err() != nil {
		return
	}
	slog.Info("group task started")
	defer slog.Info("group task ended")
	o, err := newOutbox(t.s.Work)
	if err != nil {
		d.text("本次输出目录不可用，请联系管理员。", "notice")
		return
	}
	defer o.close(t.s.Work)

	answer, err := t.process(ctx, m.r, o)

	if t.ctx.Err() != nil {
		return
	}
	if err != nil || ctx.Err() != nil {
		slog.Warn("group turn failed")
		d.text("这次处理未完成，请稍后再 @ 我重试。", "notice")
		return
	}
	slog.Info("group turn complete")
	d.finish(o, answer)
	slog.Info("group delivery complete")
}
func (m *member) respond(e event, text string) {
	d := delivery{m.r.ctx, m.r, e, 1}
	d.text(text, "notice")
}

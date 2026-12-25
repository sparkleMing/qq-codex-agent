package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/chenhg5/cc-connect/agent/codex"
	"github.com/chenhg5/cc-connect/core"
	"github.com/chenhg5/cc-connect/platform/qqbot"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

type account struct {
	ID, Secret, Member, Group string
	Sandbox                   bool
}

func main() {
	syscall.Umask(0077)
	// Keep production logs free of raw identifiers, model text, errors and temporary URLs.
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.TimeKey, slog.LevelKey, slog.MessageKey, "mentioned", "files", "downloaded", "full", "sandbox", "resumed", "stage", "scope":
			return a
		}
		return slog.Attr{}
	}})
	slog.SetDefault(slog.New(h))
	if err := serve(); err != nil {
		slog.Error("group service unavailable")
		os.Exit(1)
	}
}

func serve() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	root := filepath.Join(home, ".qq-codex-agent")
	var a account
	if err := readJSON(filepath.Join(root, "state/account.json"), &a); err != nil {
		return err
	}
	if a.Group == "" || a.Member == "" || a.ID == "" || a.Secret == "" {
		return errors.New("missing pairing")
	}
	key := "qqbot:" + a.Group + ":" + a.Member
	allowed, err := os.ReadFile(filepath.Join(root, "state/allowed"))
	if err != nil || strings.TrimSpace(string(allowed)) != key {
		return errors.New("pairing mismatch")
	}
	var settings policy
	if err := readJSON(filepath.Join(root, "state/settings.json"), &settings); err != nil {
		return err
	}
	raw, err := qqbot.New(map[string]any{"app_id": a.ID, "app_secret": a.Secret, "sandbox": a.Sandbox, "allow_from": "*", "intents": 1 << 25})
	if err != nil {
		return err
	}
	p := raw.(*qqbot.Platform)
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	slog.Info("group mode enabled")
	router := newRouter(ctx, root, a.ID, a.Group)
	router.applyPolicy(a.Member, settings)
	router.upload = uploader{post: func(c context.Context, endpoint string, body map[string]any, result any) error {
		return p.GroupPost(c, a.Group, endpoint, body, result)
	}, put: putPart}
	router.reply = func(c context.Context, id, sender, text string) error {
		return p.GroupReply(c, a.Group, id, sender, text)
	}
	router.run = runCodex
	router.fetch = fetchFile
	presence := newPresence(func(c context.Context, online bool) error {
		if !settings.Presence {
			return qqbot.ErrPresenceDisabled
		}
		return p.GroupPresence(c, a.Group, online)
	})
	if err = p.StartGroup(router.receive, presence.link); err != nil {
		return err
	}
	defer p.Stop()
	go presence.run()
	defer presence.power("stop")
	if !watchPower(presence) {
		slog.Warn("group power monitor unavailable")
	} else {
		slog.Info("group power monitor ready")
	}
	if p.PairedOwner(a.Group, a.Member) {
		router.replyLimit.Store(50)
	}
	slog.Info("group delivery enabled", "stage", router.replyLimit.Load())
	bot, setting, err := p.GroupState(a.Group)
	if err == nil {
		router.observe(bot, setting)
	} else {
		slog.Warn("group state unavailable")
	}
	select {
	case <-ctx.Done():
		return nil
	case <-p.GroupDone():
		return errors.New("QQ disconnected")
	}
}

func agentFor(root string, s scope) (core.Agent, error) {
	if err := linkReplySkill(root, s); err != nil {
		return nil, err
	}
	return codex.New(map[string]any{
		"cmd":      filepath.Join(root, "bin/codex"),
		"env":      map[string]string{"HOME": s.Home, "ZDOTDIR": s.Home, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null"},
		"work_dir": s.Work, "codex_home": s.Home, "backend": "app_server", "app_server_url": "stdio://",
		"permission_profile": "qq-docs", "mode": "auto-edit", "reasoning_effort": "medium",
	})
}

func sameWorkspace(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && ai.IsDir() && os.SameFile(ai, bi)
}
func runCodex(ctx context.Context, root string, s scope, prompt string, state *threadState) (string, error) {
	a, err := agentFor(root, s)
	if err != nil {
		return "", err
	}
	defer a.Stop()
	session, err := a.StartSession(ctx, state.Thread)
	if err != nil {
		return "", err
	}
	defer session.Close()
	wd, ok := session.(interface{ GetWorkDir() string })
	if !ok || !sameWorkspace(wd.GetWorkDir(), s.Work) {
		return "", errors.New("workspace mismatch")
	}
	if state.Thread != "" && session.CurrentSessionID() != state.Thread {
		return "", errors.New("session mismatch")
	}
	if session.CurrentSessionID() == "" {
		return "", errors.New("empty session")
	}
	slog.Info("group thread started", "resumed", state.Thread != "")
	// Commit the thread only when its first turn finishes. An empty, interrupted
	// app-server thread has no saved rollout and cannot be resumed.
	sender, ok := session.(interface {
		SendQQ(string, string, string, bool) error
		QQCompacted() bool
	})
	if !ok {
		return "", errors.New("native skill support required")
	}
	contents, err := os.ReadFile(skillFile(root))
	if err != nil {
		return "", err
	}
	version := digest(string(contents))
	activate := state.Thread == "" || state.SkillVersion != version
	if err = sender.SendQQ(prompt, replySkill, skillFile(root), activate); err != nil {
		slog.Warn("group skill turn failed")
		return "", err
	}
	if activate {
		slog.Info("group skill activated")
	} else {
		slog.Info("group skill reused")
	}
	var answer string
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case ev, ok := <-session.Events():
			if !ok {
				return "", errors.New("closed")
			}
			switch ev.Type {
			case core.EventText:
				if t := strings.TrimSpace(ev.Content); t != "" {
					answer = t
				}
			case core.EventPermissionRequest, core.EventUserInputRequest:
				_ = session.RespondPermission(ev.RequestID, core.PermissionResult{Behavior: "deny", Message: "无额外权限，请直接在最终回复中说明。"})
			case core.EventError:
				return "", errors.New("turn failed")
			case core.EventResult:
				state.Thread = session.CurrentSessionID()
				state.SkillVersion = version
				if sender.QQCompacted() {
					state.SkillVersion = ""
				}
				return answer, nil
			}
		}
	}
}

func readJSON(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}
func putJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return atomicFile(path, b)
}
func atomicFile(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

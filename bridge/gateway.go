// Integration with cc-connect v1.5.5. Deliver the two group message types and receive-scope changes.
// Never pass these messages to the generic slash command or quoted-history handlers.
package qqbot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
)

func (p *Platform) StartGroup(h func(string, json.RawMessage), link func(string)) error {
	p.groupHandler = h
	p.groupLink = link
	return p.Start(nil)
}

func (p *Platform) linkEvent(event string) {
	if p.groupLink != nil {
		p.groupLink(event)
	}
}

// Separate from GroupPost so agent replies still require a valid trigger.
// The only proactive messages are these two fixed, plain-text notices.
func (p *Platform) GroupPresence(ctx context.Context, group string, online bool) error {
	if group == "" {
		return errors.New("missing group")
	}
	endpoint := p.apiBase() + "/v2/groups/" + url.PathEscape(group)
	var state struct {
		Allowed bool `json:"allow_proactive_msg"`
	}
	if err := p.apiRequestJSONContext(ctx, "GET", endpoint+"/bot_state", nil, &state); err != nil {
		return err
	}
	if !state.Allowed {
		return ErrPresenceDisabled
	}
	text := "机器人已下线，暂时无法处理消息。请等上线后再 @ 我。"
	if online {
		text = "机器人已上线，可以 @ 我处理消息和文件了。"
	}
	var result struct {
		ID   string `json:"id"`
		Code int    `json:"code"`
	}
	if err := p.apiRequestJSONContext(ctx, "POST", endpoint+"/messages", map[string]any{"msg_type": 0, "content": text}, &result); err != nil {
		return err
	}
	if result.Code != 0 || result.ID == "" {
		return errors.New("presence not confirmed")
	}
	return nil
}

var ErrPresenceDisabled = errors.New("proactive group messages disabled")

func (p *Platform) GroupDone() <-chan struct{} { return p.ctx.Done() }
func (p *Platform) GroupState(group string) (string, string, error) {
	var v struct {
		Member string `json:"member_openid"`
		Scope  string `json:"recv_msg_setting"`
	}
	err := p.apiRequestJSON("GET", p.apiBase()+"/v2/groups/"+url.PathEscape(group)+"/bot_state", nil, &v)
	return v.Member, v.Scope, err
}

// GroupPost only accepts internal endpoint names. All public replies are bound
// to the triggering message and share the platform sequence counter.
func (p *Platform) GroupPost(ctx context.Context, group, endpoint string, body map[string]any, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch endpoint {
	case "messages":
		msg, _ := body["msg_id"].(string)
		if msg == "" {
			return fmt.Errorf("missing trigger")
		}
		body["msg_seq"] = p.nextMsgSeq(msg)
	case "files", "upload_prepare", "upload_part_finish":
	default:
		return fmt.Errorf("unknown endpoint")
	}
	var raw json.RawMessage
	err := p.apiRequestJSONContext(ctx, "POST", p.apiBase()+"/v2/groups/"+url.PathEscape(group)+"/"+endpoint, body, &raw)
	if endpoint == "upload_part_finish" && errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	var status struct {
		Code int `json:"code"`
	}
	if err = json.Unmarshal(raw, &status); err != nil {
		return err
	}
	if status.Code != 0 {
		return fmt.Errorf("QQ status %d", status.Code)
	}
	if result != nil {
		return json.Unmarshal(raw, result)
	}
	return nil
}
func (p *Platform) PairedOwner(group, member string) bool {
	var v struct {
		Owner string `json:"owner_openid"`
	}
	return p.apiRequestJSON("GET", p.apiBase()+"/v2/groups/"+url.PathEscape(group)+"/info", nil, &v) == nil && member != "" && v.Owner == member
}

var groupMemberID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,160}$`)
var groupControl = regexp.MustCompile(`(?i)<(\s*(?:qqbot-|@))`)
var groupEveryone = regexp.MustCompile(`(?i)@everyone`)

// GroupReply accepts only the author from the triggering event. Treat any
// mention/command syntax inside model text as inert, including later chunks.
func (p *Platform) GroupReply(ctx context.Context, group, trigger, sender, text string) error {
	text = groupControl.ReplaceAllString(text, "＜$1")
	text = groupEveryone.ReplaceAllString(text, "＠everyone")
	if groupMemberID.MatchString(sender) {
		// Prevent Markdown from embedding arbitrary remote image resources.
		content := `<qqbot-at-user id="` + sender + `" /> ` + strings.ReplaceAll(text, "![", "！[")
		err := p.GroupPost(ctx, group, "messages", map[string]any{
			"msg_id": trigger, "msg_type": 2, "markdown": map[string]any{"content": content},
		}, nil)
		if err == nil {
			slog.Info("group mention sent")
			return nil
		}
		// Only retry an explicit unsupported-format rejection. Never double
		// send on ambiguous I/O failures or a rate limit.
		msg := strings.ToLower(err.Error())
		if !((strings.HasPrefix(msg, "qqbot: api post: http 400 ") || strings.HasPrefix(msg, "qqbot: api post: http 403 ") || strings.HasPrefix(msg, "qqbot: api post: http 422 ")) &&
			(strings.Contains(msg, "markdown") || strings.Contains(msg, "msg_type") || strings.Contains(msg, "qqbot-at-user"))) {
			return err
		}
		slog.Warn("group mention rejected")
	}
	return p.GroupPost(ctx, group, "messages", map[string]any{"msg_id": trigger, "msg_type": 0, "content": text}, nil)
}

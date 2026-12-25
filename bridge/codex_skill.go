// Compiled into cc-connect's Codex adapter only for the QQ bridge.
package codex

import (
	"errors"
	"os"
)

// Check the exact file discovered for this workspace. A same-named skill from
// a member-writable directory must never substitute for the bridge's skill.
func (s *appServerSession) QQSkillPath(name, path string) (string, error) {
	target, err := os.Stat(path)
	if err != nil || !target.Mode().IsRegular() {
		return "", errors.New("missing QQ skill")
	}
	var resp struct {
		Data []struct {
			Skills []struct {
				Name    string
				Path    string
				Enabled bool
			}
		}
	}
	if err := s.request("skills/list", map[string]any{"cwds": []string{s.GetWorkDir()}, "forceReload": true}, &resp); err != nil {
		return "", err
	}
	for _, entry := range resp.Data {
		for _, sk := range entry.Skills {
			if sk.Name != name || !sk.Enabled {
				continue
			}
			if got, err := os.Stat(sk.Path); err == nil && os.SameFile(got, target) {
				return sk.Path, nil
			}
		}
	}
	return "", errors.New("QQ skill unavailable")
}

// The bridge starts or resumes a dedicated idle session on each @. Use the
// native UserInput.Skill alongside the text input, never a textual $mention.
func (s *appServerSession) SendQQ(prompt, name, path string, activate bool) error {
	if !s.alive.Load() || s.CurrentSessionID() == "" {
		return errors.New("inactive QQ session")
	}
	skill, err := s.QQSkillPath(name, path)
	if err != nil {
		return err
	}
	s.stateMu.Lock()
	rev, active := s.turnRevision, s.currentTurn
	s.stateMu.Unlock()
	if active != "" {
		return errors.New("busy QQ session")
	}
	input := []map[string]any{{"type": "text", "text": prompt, "text_elements": []any{}}}
	if activate {
		input = append(input, map[string]any{"type": "skill", "name": name, "path": skill})
	}
	return s.startTurn(s.CurrentSessionID(), input, rev)
}

func (s *appServerSession) QQCompacted() bool { return s.qqCompacted.Load() }

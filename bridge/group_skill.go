package main

import (
	"errors"
	"os"
	"path/filepath"
)

const replySkill = "qq-group-reply"

func skillFile(root string) string { return filepath.Join(root, "skills", replySkill, "SKILL.md") }

// Only QQ's per-session CODEX_HOME sees the shared skill. This runs before
// app-server starts, so old sessions and /new both see the current file.
func linkReplySkill(root string, s scope) error {
	src := skillFile(root)
	st, err := os.Stat(src)
	if err != nil || !st.Mode().IsRegular() {
		return errors.New("missing group skill")
	}
	dir := filepath.Join(s.Home, "skills")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return errors.New("invalid skills directory")
	}
	dest := filepath.Join(dir, replySkill)
	if err := os.Symlink(filepath.Dir(src), dest); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Stat(filepath.Join(dest, "SKILL.md"))
	if err != nil || !os.SameFile(info, st) {
		return errors.New("conflicting group skill")
	}
	return nil
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Only these local-file skills are eligible. Do not load the plugin manifests,
// other skills (e.g. live Excel), desktop apps, or personal Codex settings.
var documentSkills = []string{"documents", "spreadsheets", "presentations", "pdf"}
var releaseNumber = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func installedSkill(host, name string) (string, error) {
	base := filepath.Join(host, ".codex/plugins/cache/openai-primary-runtime", name)
	entries, err := os.ReadDir(base)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	var latest string
	var best [3]int
	for _, entry := range entries {
		if !entry.IsDir() || !releaseNumber.MatchString(entry.Name()) {
			continue
		}
		var v [3]int
		if _, err := fmt.Sscanf(entry.Name(), "%d.%d.%d", &v[0], &v[1], &v[2]); err != nil || slices.Compare(v[:], best[:]) <= 0 {
			continue
		}
		dir := filepath.Join(base, entry.Name(), "skills", name)
		file := filepath.Join(dir, "SKILL.md")
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		// A link in the cache must never expand the sandbox read grant.
		resolved, err := filepath.EvalSymlinks(file)
		if err != nil || resolved != file {
			return "", errors.New("unexpected document skill path")
		}
		latest, best = dir, v
	}
	return latest, nil
}

func linkDocumentSkills(host string, s scope, modules string) (string, error) {
	dir := filepath.Join(s.Home, "skills")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return "", errors.New("invalid skill directory")
	}
	// On macOS a shell cannot follow links inside private CODEX_HOME.
	// Keep native discovery there, and expose the same sources through
	// the existing read-only input directory, without granting home access.
	public := filepath.Join(s.Work, ".cc-connect", "skills")
	for _, path := range []string{s.Work, filepath.Dir(public), public, filepath.Join(public, ".system")} {
		if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
		if st, err := os.Lstat(path); err != nil || !st.IsDir() {
			return "", errors.New("invalid document directory")
		}
	}
	if err := updateDirLink(filepath.Join(public, ".system/imagegen"), filepath.Join(dir, ".system/imagegen")); err != nil {
		return "", err
	}
	var grants strings.Builder
	for _, name := range documentSkills {
		src, err := installedSkill(host, name)
		if err != nil {
			return "", err
		}
		if src == "" {
			continue
		} // Keep text conversations usable during runtime updates.
		if err := updateDirLink(filepath.Join(dir, name), src); err != nil {
			return "", err
		}
		if err := updateDirLink(filepath.Join(public, name), src); err != nil {
			return "", err
		}
		quoted, err := json.Marshal(src)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&grants, "%s = \"read\"\n", quoted)
	}
	// Never follow, replace or write inside a member-created dependency tree.
	if err := os.Symlink(modules, filepath.Join(s.Work, "node_modules")); err != nil && !os.IsExist(err) {
		return "", err
	}
	return grants.String(), nil
}

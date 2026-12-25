package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Only substitute quoted, trusted local paths. Neither the template nor the
// resulting Codex config lives in the model's writable workspace.
func installProfile(root string, s scope) error {
	return installHostProfile(root, s, filepath.Dir(root))
}

func installHostProfile(root string, s scope, host string) error {
	tmpl, err := os.ReadFile(filepath.Join(root, "codex-home/profile.in"))
	if err != nil {
		return err
	}
	deps := filepath.Join(host, ".cache/codex-runtimes/codex-primary-runtime/dependencies")
	py, node, bins := filepath.Join(deps, "python"), filepath.Join(deps, "node"), filepath.Join(deps, "bin/override")
	modules := filepath.Join(node, "node_modules")
	helpers := filepath.Join(root, "skills", replySkill, "scripts")
	images := filepath.Join(s.Home, "generated_images")
	if err := os.MkdirAll(images, 0700); err != nil {
		return err
	}
	if st, err := os.Lstat(images); err != nil || !st.IsDir() {
		return errors.New("invalid generated images directory")
	}
	reads, err := linkDocumentSkills(host, s, modules)
	if err != nil {
		return err
	}
	const marker = "# @OFFICIAL_SKILLS@"
	if strings.Count(string(tmpl), marker) != 1 {
		return errors.New("invalid skill permissions template")
	}
	paths := map[string]string{
		"@PYTHON@": py, "@WORK@": s.Work,
		"@GENERATED@": images, "@IMAGES_ENV@": images,
		"@IMAGE_SKILL@": filepath.Join(s.Home, "skills/.system/imagegen"),
		"@NODE@":        node, "@BINS@": bins, "@HELPERS@": helpers,
		"@SOFFICE@": filepath.Join(deps, "native/libreoffice-headless"),
		"@POPPLER@": filepath.Join(deps, "native/poppler"),
		"@MODULES@": modules, "@SKILLS@": filepath.Join(s.Work, ".cc-connect/skills"),
		"@READONLY@": filepath.Join(s.Work, ".cc-connect"), "@TMP@": filepath.Join(s.Work, ".tmp"),
		"@PATH@": strings.Join([]string{filepath.Join(py, "bin"), filepath.Join(node, "bin"), bins, helpers, "/usr/bin", "/bin", "/usr/sbin", "/sbin"}, ":"),
	}
	pairs := []string{marker, reads}
	for key, value := range paths {
		key = `"` + key + `"`
		if !filepath.IsAbs(value) || strings.Count(string(tmpl), key) != 1 {
			return errors.New("invalid sandbox template")
		}
		quoted, err := json.Marshal(value)
		if err != nil {
			return err
		}
		pairs = append(pairs, key, string(quoted))
	}
	cfg := strings.NewReplacer(pairs...).Replace(string(tmpl))
	return atomicFile(filepath.Join(s.Home, "config.toml"), []byte(cfg))
}

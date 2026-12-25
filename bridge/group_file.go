package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const fileLimit int64 = 100 << 20

func safeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("._- ", c) {
			return c
		}
		return '_'
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "attachment"
	}
	if len(name) > 180 {
		ext := filepath.Ext(name)
		if len(ext) > 24 {
			ext = ""
		}
		name = string([]rune(name)[:38]) + ext
	}
	return name
}
func allowedURL(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	if u.User != nil || u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	for _, domain := range []string{"qq.com", "qpic.cn", "gtimg.cn", "qlogo.cn", "qq.com.cn", "qqmail.com", "qcloud.com", "weiyun.com", "myqcloud.com", "qqfile.cn", "qqcdn.cn", "qfile.qq.com", "qqusercontent.com"} {
		if h == domain || strings.HasSuffix(h, "."+domain) {
			return true
		}
	}
	return false
}

var client = &http.Client{Timeout: 55 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 4 || !allowedURL(req.URL) {
		return errors.New("unapproved redirection")
	}
	return nil
}}

func fetchFile(ctx context.Context, path string, a attachment) error {
	if a.Size > fileLimit {
		return errors.New("file too large")
	}
	raw := strings.TrimSpace(a.URL)
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	} else if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	if req.URL.Scheme == "http" {
		req.URL.Scheme = "https"
	}
	if !allowedURL(req.URL) {
		return errors.New("unapproved origin")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > fileLimit {
		return errors.New("attachment not available")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".incoming-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(resp.Body, fileLimit+1))
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if n > fileLimit || n == 0 || (a.Size > 0 && a.Size != n) {
		return errors.New("incomplete attachment")
	}
	return os.Rename(f.Name(), path)
}

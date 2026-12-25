package main

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// QQ returns some sizes as decimal strings and others as JSON numbers.
type postFunc func(context.Context, string, map[string]any, any) error
type uploader struct {
	post postFunc
	put  func(context.Context, string, io.Reader, int64) error
}
type part struct {
	Index int    `json:"index"`
	URL   string `json:"presigned_url"`
}
type plan struct {
	ID    string      `json:"upload_id"`
	Block json.Number `json:"block_size"`
	Parts []part      `json:"parts"`
}

const directLimit = 4 << 20
const sendLimit = 200 << 20

// Presigned PUT requests never receive the bot token, cookies or redirects.
var partsClient = &http.Client{Timeout: 100 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func putPart(ctx context.Context, target string, src io.Reader, size int64) error {
	req, err := http.NewRequestWithContext(ctx, "PUT", target, src)
	if err != nil || !allowedURL(req.URL) {
		return errors.New("invalid upload host")
	}
	req.ContentLength = size
	resp, err := partsClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("part upload failed")
	}
	return nil
}
func (u uploader) upload(ctx context.Context, name string, kind int, f *os.File, size int64) (string, error) {
	if size <= 0 || size > sendLimit {
		return "", errors.New("invalid size")
	}
	body := map[string]any{"file_type": kind, "file_name": safeName(name), "srv_send_msg": false}
	if size <= directLimit {
		data := make([]byte, size)
		if _, err := f.ReadAt(data, 0); err != nil {
			return "", err
		}
		body["file_data"] = base64.StdEncoding.EncodeToString(data)
	} else {
		id, err := u.chunked(ctx, f, body["file_name"].(string), size, kind)
		if err != nil {
			return "", err
		}
		body["upload_id"] = id
	}
	var result struct {
		Info string `json:"file_info"`
	}
	if err := u.post(ctx, "files", body, &result); err != nil {
		return "", err
	}
	if result.Info == "" {
		return "", errors.New("missing file info")
	}
	return result.Info, nil
}
func (u uploader) chunked(ctx context.Context, f *os.File, name string, size int64, kind int) (string, error) {
	// Protocol checksums required by QQ for transfer integrity.
	full, whole, first := md5.New(), sha1.New(), md5.New()
	reader := io.NewSectionReader(f, 0, size)
	prefix := min(size, 10002432)
	if _, err := io.CopyN(io.MultiWriter(full, whole, first), reader, prefix); err != nil {
		return "", err
	}
	if _, err := io.CopyN(io.MultiWriter(full, whole), reader, size-prefix); err != nil {
		return "", err
	}
	prepare := map[string]any{"file_type": kind, "file_name": name, "file_size": strconv.FormatInt(size, 10), "md5": fmt.Sprintf("%x", full.Sum(nil)), "sha1": fmt.Sprintf("%x", whole.Sum(nil)), "md5_10m": fmt.Sprintf("%x", first.Sum(nil))}
	var p plan
	if err := u.post(ctx, "upload_prepare", prepare, &p); err != nil {
		return "", err
	}
	block, err := p.Block.Int64()
	if err != nil || p.ID == "" || block < 1 || block > sendLimit || int64(len(p.Parts)) != (size+block-1)/block {
		return "", errors.New("invalid part count")
	}
	sort.Slice(p.Parts, func(i, j int) bool { return p.Parts[i].Index < p.Parts[j].Index })
	base := p.Parts[0].Index
	// Both 0-based and 1-based part indices exist. Echo the server's indices.
	for i, part := range p.Parts {
		if (base != 0 && base != 1) || part.Index != base+i || strings.TrimSpace(part.URL) == "" {
			return "", errors.New("invalid part")
		}
	}
	for i, part := range p.Parts {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		off := int64(i) * block
		n := min(block, size-off)
		var sum string
		for attempt := 0; attempt < 2; attempt++ {
			h := md5.New()
			err = u.put(ctx, part.URL, io.TeeReader(io.NewSectionReader(f, off, n), h), n)
			if err == nil {
				sum = fmt.Sprintf("%x", h.Sum(nil))
				break
			}
			if attempt == 1 {
				return "", err
			}
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Second):
			}
		}
		done := map[string]any{"upload_id": p.ID, "part_index": part.Index, "block_size": strconv.FormatInt(n, 10), "md5": sum}
		if err := u.post(ctx, "upload_part_finish", done, nil); err != nil {
			return "", err
		}
		if i < len(p.Parts)-1 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(115 * time.Millisecond):
			}
		}
	}
	return p.ID, nil
}

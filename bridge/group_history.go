package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Commit the thread ID, skill version and history cursor together. The cursor is the first byte
// after the triggering @ in this member's current generation of history.
type threadState struct {
	SkillVersion string `json:"skill_version,omitempty"`
	Thread       string
	HistoryEnd   int64 `json:"history_end"`
}

func historyPath(s scope) string { return filepath.Join(s.Work, ".cc-connect", "history.jsonl") }

func readThread(s scope) (threadState, error) {
	var state threadState
	err := readJSON(s.ThreadFile, &state)
	if os.IsNotExist(err) {
		return threadState{}, nil
	}
	if err != nil {
		return threadState{}, err
	}
	if state.Thread == "" || state.HistoryEnd <= 0 {
		return threadState{}, errors.New("invalid thread state")
	}
	return state, nil
}

const inlineBytes = 32000

// Bound the read to this trigger, even when ingestion runs ahead of inference.
// If many messages accumulated, supply an exact filtered file instead of
// silently dropping earlier records or flooding the model context.
func (data *turnData) pendingHistory(ctx context.Context, s scope, start, stop int64) (func(), error) {
	cleanup := func() {}
	if start < 0 || start > stop {
		return cleanup, errors.New("invalid history bounds")
	}
	if start == stop {
		return cleanup, nil
	}
	f, err := os.Open(historyPath(s))
	if err != nil {
		return cleanup, err
	}
	defer f.Close()
	reader := bufio.NewReader(io.NewSectionReader(f, start, stop-start))
	var size int
	var spill *os.File

	for pos := start; pos < stop; {
		if err := ctx.Err(); err != nil {
			return cleanup, err
		}
		b, err := reader.ReadBytes('\n')
		if err != nil {
			return cleanup, err
		}
		pos += int64(len(b))
		var meta struct {
			Mentioned *bool `json:"mentioned"`
		}
		if err := json.Unmarshal(b, &meta); err != nil || meta.Mentioned == nil {
			return cleanup, errors.New("invalid history row")
		}
		if *meta.Mentioned {
			continue
		}

		if spill == nil && size+len(b) > inlineBytes {
			spill, err = os.CreateTemp(filepath.Dir(historyPath(s)), "pending-*.jsonl")
			if err != nil {
				return cleanup, err
			}
			path := spill.Name()
			data.PendingFile = filepath.Join(".cc-connect", filepath.Base(path))
			cleanup = func() { _ = os.Remove(path) }
			defer func() {
				if spill != nil {
					_ = spill.Close()
				}
			}()
			for _, prev := range data.Pending {
				if _, err = spill.Write(prev); err != nil {
					return cleanup, err
				}
			}
			data.Pending = nil
		}
		if spill == nil {
			data.Pending = append(data.Pending, json.RawMessage(b))
			size += len(b)
		} else if _, err = spill.Write(b); err != nil {
			return cleanup, err
		}
	}
	if spill != nil {
		if err := spill.Close(); err != nil {
			return cleanup, err
		}
		spill = nil
	}
	return cleanup, nil
}

type turnData struct {
	Request       json.RawMessage   `json:"request"`
	Pending       []json.RawMessage `json:"pending,omitempty"`
	PendingFile   string            `json:"pending_file,omitempty"`
	OutputDir     string            `json:"output_dir"`
	HistoryBefore int64             `json:"history_before"`
}

func (t turn) process(ctx context.Context, r *router, o *outbox) (string, error) {
	state, err := readThread(t.s)
	if err != nil {
		return "", err
	}
	data := turnData{Request: json.RawMessage(t.current), OutputDir: o.rel, HistoryBefore: t.before}
	cleanup, err := data.pendingHistory(ctx, t.s, state.HistoryEnd, t.before)
	defer cleanup()
	if err != nil {
		return "", err
	}
	prompt, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	answer, err := r.run(ctx, r.root, t.s, string(prompt), &state)
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if state.Thread == "" {
		return "", errors.New("missing thread")
	}
	if strings.TrimSpace(answer) == "" {
		if names, _ := o.list(); len(names) == 0 {
			return "", errors.New("no text or deliverable")
		}
	}
	state.HistoryEnd = t.before + int64(len(t.current)) + 1 // serialized row plus newline
	if err = putJSON(t.s.ThreadFile, state); err != nil {
		return "", err
	}
	return answer, nil
}

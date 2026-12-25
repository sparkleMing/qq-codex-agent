package codex

import (
	"encoding/json"
	"testing"
)

func TestQQCompactionSignals(t *testing.T) {
	for _, method := range []string{"thread/compacted", "item/completed"} {
		s, _ := newSendTestSession(t, "turn-1")
		if s.QQCompacted() {
			t.Fatal("unexpected compaction")
		}
		s.handleNotification(method, json.RawMessage(`{"threadId":"thread-1","turnId":"turn-1","item":{"type":"contextCompaction","id":"event-1"}}`))
		if !s.QQCompacted() {
			t.Fatal(method)
		}
	}
}

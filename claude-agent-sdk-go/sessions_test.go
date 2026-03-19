package claudeagentsdk_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/anthropics/claude-agent-sdk-go"
)

// writeSession writes JSONL lines to a session file in a temp project dir.
func writeSession(t *testing.T, projectDir, sessionID string, lines []map[string]any) string {
	t.Helper()
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	filePath := filepath.Join(projectDir, sessionID+".jsonl")
	f, err := os.Create(filePath)
	if err != nil {
		t.Fatalf("create session file: %v", err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, line := range lines {
		if err := enc.Encode(line); err != nil {
			t.Fatalf("encode line: %v", err)
		}
	}
	return filePath
}

func TestListSessions_Empty(t *testing.T) {
	// Override HOME to a temp dir with no sessions
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	sessions, err := sdk.ListSessions("", 0, false)
	if err != nil {
		// It's OK if projects dir doesn't exist — should return empty
		if len(sessions) != 0 {
			t.Errorf("expected 0 sessions, got %d", len(sessions))
		}
		return
	}
	if len(sessions) != 0 {
		t.Errorf("expected 0 sessions, got %d", len(sessions))
	}
}

func TestListSessions_SingleSession(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	projectsDir := filepath.Join(tmp, ".claude", "projects", "my-project")
	sessionID := "a1b2c3d4-e5f6-7890-abcd-ef1234567890"

	writeSession(t, projectsDir, sessionID, []map[string]any{
		{
			"type": "user",
			"uuid": "msg-uuid-1",
			"message": map[string]any{
				"role":    "user",
				"content": "Hello Claude",
			},
		},
	})

	sessions, err := sdk.ListSessions("", 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
	if sessions[0].SessionID != sessionID {
		t.Errorf("unexpected SessionID: %q", sessions[0].SessionID)
	}
	if sessions[0].FirstPrompt == "" {
		t.Error("expected FirstPrompt to be set")
	}
}

func TestListSessions_SortedByModTime(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	projectsDir := filepath.Join(tmp, ".claude", "projects", "my-project")
	sess1 := "a1b2c3d4-0000-0000-0000-000000000001"
	sess2 := "a1b2c3d4-0000-0000-0000-000000000002"

	writeSession(t, projectsDir, sess1, []map[string]any{
		{"type": "user", "uuid": "u1", "message": map[string]any{"role": "user", "content": "First"}},
	})
	// Small sleep to ensure different mtimes
	time.Sleep(10 * time.Millisecond)
	writeSession(t, projectsDir, sess2, []map[string]any{
		{"type": "user", "uuid": "u2", "message": map[string]any{"role": "user", "content": "Second"}},
	})

	sessions, err := sdk.ListSessions("", 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) < 2 {
		t.Fatalf("expected at least 2 sessions, got %d", len(sessions))
	}
	// Newest first
	if sessions[0].SessionID != sess2 {
		t.Errorf("expected newest session first (%s), got %s", sess2, sessions[0].SessionID)
	}
}

func TestListSessions_Limit(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	projectsDir := filepath.Join(tmp, ".claude", "projects", "my-project")
	for i := 1; i <= 5; i++ {
		id := "a1b2c3d4-0000-0000-0000-00000000000" + string(rune('0'+i))
		writeSession(t, projectsDir, id, []map[string]any{
			{"type": "user", "uuid": "u", "message": map[string]any{"role": "user", "content": "Hi"}},
		})
		time.Sleep(5 * time.Millisecond)
	}

	sessions, err := sdk.ListSessions("", 3, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 3 {
		t.Errorf("expected 3 sessions (limit), got %d", len(sessions))
	}
}

func TestListSessions_SkipsEmptyFiles(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	projectsDir := filepath.Join(tmp, ".claude", "projects", "my-project")
	if err := os.MkdirAll(projectsDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Create an empty file
	emptyID := "b1b2c3d4-0000-0000-0000-000000000001"
	f, _ := os.Create(filepath.Join(projectsDir, emptyID+".jsonl"))
	f.Close()

	sessions, err := sdk.ListSessions("", 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, s := range sessions {
		if s.SessionID == emptyID {
			t.Error("empty session file should be skipped")
		}
	}
}

func TestListSessions_SkipsNonUUIDFiles(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	projectsDir := filepath.Join(tmp, ".claude", "projects", "my-project")
	if err := os.MkdirAll(projectsDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Create a non-UUID named file
	f, _ := os.Create(filepath.Join(projectsDir, "settings.jsonl"))
	f.WriteString(`{"type":"settings"}\n`)
	f.Close()

	sessions, err := sdk.ListSessions("", 0, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, s := range sessions {
		if s.SessionID == "settings" {
			t.Error("non-UUID session file should be skipped")
		}
	}
}

func TestGetSessionMessages_BasicChain(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	sessionID := "c1b2c3d4-e5f6-7890-abcd-ef1234567890"
	msg1UUID := "11111111-1111-1111-1111-111111111111"
	msg2UUID := "22222222-2222-2222-2222-222222222222"
	msg3UUID := "33333333-3333-3333-3333-333333333333"
	projectsDir := filepath.Join(tmp, ".claude", "projects", "my-project")

	writeSession(t, projectsDir, sessionID, []map[string]any{
		{
			"type": "user", "uuid": msg1UUID, "parentUuid": "",
			"sessionId": sessionID,
			"message":   map[string]any{"role": "user", "content": "Hello"},
		},
		{
			"type": "assistant", "uuid": msg2UUID, "parentUuid": msg1UUID,
			"sessionId": sessionID,
			"message":   map[string]any{"role": "assistant", "content": []any{}},
		},
		{
			"type": "user", "uuid": msg3UUID, "parentUuid": msg2UUID,
			"sessionId": sessionID,
			"message":   map[string]any{"role": "user", "content": "Follow-up"},
		},
	})

	messages, err := sdk.GetSessionMessages(sessionID, "", 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(messages) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(messages))
	}
	if messages[0].Type != "user" {
		t.Errorf("expected first message type 'user', got %q", messages[0].Type)
	}
	if messages[1].Type != "assistant" {
		t.Errorf("expected second message type 'assistant', got %q", messages[1].Type)
	}
}

func TestGetSessionMessages_Pagination(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	sessionID := "d1b2c3d4-e5f6-7890-abcd-ef1234567890"
	u1 := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	u2 := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	u3 := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	projectsDir := filepath.Join(tmp, ".claude", "projects", "my-project")

	writeSession(t, projectsDir, sessionID, []map[string]any{
		{"type": "user", "uuid": u1, "parentUuid": "", "sessionId": sessionID,
			"message": map[string]any{"role": "user", "content": "Msg 1"}},
		{"type": "assistant", "uuid": u2, "parentUuid": u1, "sessionId": sessionID,
			"message": map[string]any{"role": "assistant", "content": []any{}}},
		{"type": "user", "uuid": u3, "parentUuid": u2, "sessionId": sessionID,
			"message": map[string]any{"role": "user", "content": "Msg 3"}},
	})

	// Offset 1, limit 1 — should get only the assistant message
	messages, err := sdk.GetSessionMessages(sessionID, "", 1, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}
	if messages[0].Type != "assistant" {
		t.Errorf("expected 'assistant', got %q", messages[0].Type)
	}
}

func TestGetSessionMessages_NotFound(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", "")

	_, err := sdk.GetSessionMessages("ffffffff-ffff-ffff-ffff-ffffffffffff", "", 0, 0)
	if err == nil {
		t.Error("expected error for missing session, got nil")
	}
}

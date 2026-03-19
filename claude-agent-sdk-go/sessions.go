package claudeagentsdk

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	liteBufferSize     = 65 * 1024 // 65KB head/tail buffer
	maxSanitizedLength = 200
	maxFirstPromptLen  = 100
)

var (
	uuidRegex = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	skipNames = map[string]bool{
		"todos.json": true,
		"settings.json": true,
	}
)

// ListSessions returns session metadata sorted by last modified (newest first).
// If directory is non-empty, scans that project directory.
// Otherwise scans all projects under the Claude config home.
func ListSessions(directory string, limit int, includeWorktrees bool) ([]SDKSessionInfo, error) {
	var sessions []SDKSessionInfo
	seen := map[string]bool{}

	if directory != "" {
		projectDir, err := findProjectDir(directory)
		if err != nil {
			return nil, err
		}
		s, err := scanProjectDir(projectDir, seen)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, s...)

		if includeWorktrees {
			worktrees, err := getWorktreePaths(directory)
			if err == nil {
				for _, wt := range worktrees {
					wtDir, err := findProjectDir(wt)
					if err == nil {
						s, _ := scanProjectDir(wtDir, seen)
						sessions = append(sessions, s...)
					}
				}
			}
		}
	} else {
		projectsDir := getProjectsDir()
		entries, err := os.ReadDir(projectsDir)
		if err != nil {
			return nil, nil // No projects dir yet
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dirPath := filepath.Join(projectsDir, entry.Name())
			s, _ := scanProjectDir(dirPath, seen)
			sessions = append(sessions, s...)
		}
	}

	// Sort by last_modified descending (newest first)
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].LastModified > sessions[j].LastModified
	})

	if limit > 0 && len(sessions) > limit {
		sessions = sessions[:limit]
	}
	return sessions, nil
}

func scanProjectDir(dir string, seen map[string]bool) ([]SDKSessionInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var sessions []SDKSessionInfo
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		if skipNames[name] {
			continue
		}
		sessionID := strings.TrimSuffix(name, ".jsonl")
		if !validateUUID(sessionID) {
			continue
		}
		if seen[sessionID] {
			continue
		}
		seen[sessionID] = true

		filePath := filepath.Join(dir, name)
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.Size() == 0 {
			continue
		}

		session, err := readSessionLite(filePath, sessionID, info.Size(), info.ModTime().UnixMilli())
		if err != nil {
			continue
		}
		sessions = append(sessions, session)
	}
	return sessions, nil
}

// GetSessionMessages returns messages from a session transcript.
func GetSessionMessages(sessionID, directory string, limit, offset int) ([]SessionMessage, error) {
	filePath, err := findSessionFile(sessionID, directory)
	if err != nil {
		return nil, err
	}

	entries, err := parseTranscriptEntries(filePath)
	if err != nil {
		return nil, err
	}

	messages := buildConversationChain(entries)

	// Apply offset and limit
	if offset > 0 && offset < len(messages) {
		messages = messages[offset:]
	}
	if limit > 0 && len(messages) > limit {
		messages = messages[:limit]
	}
	return messages, nil
}

// RenameSession sets a custom title for a session.
func RenameSession(sessionID, title, directory string) error {
	if !validateUUID(sessionID) {
		return fmt.Errorf("invalid session ID: %s", sessionID)
	}
	title = strings.TrimSpace(title)
	entry := map[string]any{
		"type":         "custom-title",
		"sessionId":    sessionID,
		"customTitle":  title,
		"timestamp":    nowMillis(),
	}
	return appendToSession(sessionID, entry, directory)
}

// TagSession sets a tag on a session (pass empty string to clear).
func TagSession(sessionID, tag, directory string) error {
	if !validateUUID(sessionID) {
		return fmt.Errorf("invalid session ID: %s", sessionID)
	}
	entry := map[string]any{
		"type":      "tag",
		"sessionId": sessionID,
		"tag":       tag,
		"timestamp": nowMillis(),
	}
	return appendToSession(sessionID, entry, directory)
}

// --- Internal helpers ---

func readSessionLite(filePath, sessionID string, fileSize, modTime int64) (SDKSessionInfo, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return SDKSessionInfo{}, err
	}
	defer f.Close()

	// Read head
	headBuf := make([]byte, liteBufferSize)
	n, _ := f.Read(headBuf)
	head := string(headBuf[:n])

	// Read tail (if file is large)
	tail := ""
	if fileSize > int64(liteBufferSize) {
		_, err = f.Seek(-int64(liteBufferSize), 2)
		if err == nil {
			tailBuf := make([]byte, liteBufferSize)
			tn, _ := f.Read(tailBuf)
			tail = string(tailBuf[:tn])
		}
	} else {
		tail = head
	}

	sessionInfo := SDKSessionInfo{
		SessionID:    sessionID,
		LastModified: modTime,
		FileSize:     fileSize,
	}

	// Extract fields from head
	headLines := strings.Split(head, "\n")
	for _, line := range headLines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if cwd, ok := entry["cwd"].(string); ok && sessionInfo.Cwd == "" {
			sessionInfo.Cwd = cwd
		}
		if fp := extractFirstPrompt(entry); fp != "" && sessionInfo.FirstPrompt == "" {
			sessionInfo.FirstPrompt = fp
		}
	}

	// Extract custom title and git branch from tail (last wins)
	tailLines := strings.Split(tail, "\n")
	for _, line := range tailLines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if entry["type"] == "custom-title" {
			if ct, ok := entry["customTitle"].(string); ok {
				sessionInfo.CustomTitle = ct
			}
		}
		if branch, ok := entry["gitBranch"].(string); ok && branch != "" {
			sessionInfo.GitBranch = branch
		}
		if sum, ok := entry["summary"].(string); ok && sum != "" {
			sessionInfo.Summary = sum
		}
	}

	// Determine display summary
	if sessionInfo.CustomTitle != "" {
		sessionInfo.Summary = sessionInfo.CustomTitle
	} else if sessionInfo.Summary == "" && sessionInfo.FirstPrompt != "" {
		sessionInfo.Summary = sessionInfo.FirstPrompt
	} else if sessionInfo.Summary == "" {
		sessionInfo.Summary = sessionID
	}

	return sessionInfo, nil
}

func extractFirstPrompt(entry map[string]any) string {
	if entry["type"] != "user" {
		return ""
	}
	msg, ok := entry["message"].(map[string]any)
	if !ok {
		return ""
	}
	switch c := msg["content"].(type) {
	case string:
		return truncate(c, maxFirstPromptLen)
	case []any:
		for _, block := range c {
			if b, ok := block.(map[string]any); ok {
				if b["type"] == "text" {
					if t, ok := b["text"].(string); ok && t != "" {
						return truncate(t, maxFirstPromptLen)
					}
				}
			}
		}
	}
	return ""
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		return string(runes[:n]) + "..."
	}
	return s
}

type transcriptEntry struct {
	Type            string
	UUID            string
	ParentUUID      string
	SessionID       string
	Message         map[string]any
	ParentToolUseID *string
}

func parseTranscriptEntries(filePath string) ([]transcriptEntry, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var entries []transcriptEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			continue
		}

		msgType, _ := raw["type"].(string)
		if msgType != "user" && msgType != "assistant" {
			continue
		}

		uuid, _ := raw["uuid"].(string)
		if !validateUUID(uuid) {
			continue
		}

		parentUUID, _ := raw["parentUuid"].(string)
		sessionID, _ := raw["sessionId"].(string)
		msg, _ := raw["message"].(map[string]any)
		parentToolUseIDRaw, hasParentToolUseID := raw["parentToolUseId"]
		var parentToolUseID *string
		if hasParentToolUseID {
			if s, ok := parentToolUseIDRaw.(string); ok {
				parentToolUseID = &s
			}
		}

		// Skip sidechain (tool use) messages
		if parentToolUseID != nil {
			continue
		}

		entries = append(entries, transcriptEntry{
			Type:            msgType,
			UUID:            uuid,
			ParentUUID:      parentUUID,
			SessionID:       sessionID,
			Message:         msg,
			ParentToolUseID: parentToolUseID,
		})
	}

	return entries, scanner.Err()
}

func buildConversationChain(entries []transcriptEntry) []SessionMessage {
	if len(entries) == 0 {
		return nil
	}

	// Build maps for UUID lookup
	byUUID := map[string]*transcriptEntry{}
	children := map[string][]string{} // parentUUID -> list of child UUIDs

	for i := range entries {
		e := &entries[i]
		byUUID[e.UUID] = e
		children[e.ParentUUID] = append(children[e.ParentUUID], e.UUID)
	}

	// Find the root (entry with no parent in our set)
	var roots []string
	for _, e := range entries {
		if _, ok := byUUID[e.ParentUUID]; !ok {
			roots = append(roots, e.UUID)
		}
	}

	if len(roots) == 0 {
		return nil
	}

	// Walk from root to leaf, picking last child at each branch
	// (matching Python SDK: picks "terminal leaf" of the conversation)
	current := roots[len(roots)-1]
	var chain []SessionMessage
	visited := map[string]bool{}

	for current != "" {
		if visited[current] {
			break
		}
		visited[current] = true
		entry := byUUID[current]
		if entry == nil {
			break
		}

		chain = append(chain, SessionMessage{
			Type:      entry.Type,
			UUID:      entry.UUID,
			SessionID: entry.SessionID,
			Message:   entry.Message,
		})

		kids := children[current]
		if len(kids) == 0 {
			break
		}
		current = kids[len(kids)-1]
	}

	return chain
}

func findSessionFile(sessionID, directory string) (string, error) {
	if !validateUUID(sessionID) {
		return "", fmt.Errorf("invalid session ID: %s", sessionID)
	}
	filename := sessionID + ".jsonl"

	if directory != "" {
		projectDir, err := findProjectDir(directory)
		if err == nil {
			p := filepath.Join(projectDir, filename)
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}

	// Search all project dirs
	projectsDir := getProjectsDir()
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return "", fmt.Errorf("session not found: %s", sessionID)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		p := filepath.Join(projectsDir, entry.Name(), filename)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("session not found: %s", sessionID)
}

func appendToSession(sessionID string, data map[string]any, directory string) error {
	filename := sessionID + ".jsonl"
	filePath, err := findSessionFile(sessionID, directory)
	if err != nil {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	_ = filename

	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	b = append(b, '\n')

	f, err := os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(b)
	return err
}

func validateUUID(s string) bool {
	return uuidRegex.MatchString(strings.ToLower(s))
}

func sanitizePath(p string) string {
	re := regexp.MustCompile(`[^a-zA-Z0-9]`)
	sanitized := re.ReplaceAllString(p, "-")
	if len(sanitized) <= maxSanitizedLength {
		return sanitized
	}
	// Truncate with hash suffix (matches JS SDK)
	suffix := simpleHash(p)
	prefix := sanitized[:maxSanitizedLength-len(suffix)-1]
	return prefix + "-" + suffix
}

func simpleHash(s string) string {
	h := sha256.New()
	h.Write([]byte(s))
	sum := h.Sum(nil)
	// Convert to base36-like string (simplified)
	var n uint32
	for i := 0; i < 4; i++ {
		n = (n << 8) | uint32(sum[i])
	}
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	result := ""
	for n > 0 {
		result = string(alphabet[n%36]) + result
		n /= 36
	}
	if result == "" {
		result = "0"
	}
	return result
}

func getClaudeConfigHomeDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "claude")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

func getProjectsDir() string {
	return filepath.Join(getClaudeConfigHomeDir(), "projects")
}

func getProjectDir(directory string) string {
	return filepath.Join(getProjectsDir(), sanitizePath(directory))
}

func findProjectDir(directory string) (string, error) {
	exact := getProjectDir(directory)
	if _, err := os.Stat(exact); err == nil {
		return exact, nil
	}

	// Prefix fallback: find matching directory
	projectsDir := getProjectsDir()
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return "", fmt.Errorf("projects directory not found")
	}
	sanitized := sanitizePath(directory)
	prefix := sanitized
	if len(prefix) > 50 {
		prefix = prefix[:50]
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			return filepath.Join(projectsDir, entry.Name()), nil
		}
	}
	return "", fmt.Errorf("project directory not found for: %s", directory)
}

func getWorktreePaths(directory string) ([]string, error) {
	cmd := exec.Command("git", "-C", directory, "worktree", "list", "--porcelain")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			wt := strings.TrimPrefix(line, "worktree ")
			wt = strings.TrimSpace(wt)
			if wt != directory {
				paths = append(paths, wt)
			}
		}
	}
	return paths, nil
}

func nowMillis() int64 {
	return time.Now().UnixMilli()
}

package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// SDKSessionInfo contains session metadata returned by ListSessions.
type SDKSessionInfo struct {
	// SessionID is the unique session identifier (UUID).
	SessionID string `json:"session_id"`

	// Summary is the display title for the session.
	Summary string `json:"summary"`

	// LastModified is the last modified time in milliseconds since epoch.
	LastModified int64 `json:"last_modified"`

	// FileSize is the session file size in bytes.
	FileSize int64 `json:"file_size"`

	// CustomTitle is the user-set session title via /rename.
	CustomTitle string `json:"custom_title,omitempty"`

	// FirstPrompt is the first meaningful user prompt in the session.
	FirstPrompt string `json:"first_prompt,omitempty"`

	// GitBranch is the git branch at the end of the session.
	GitBranch string `json:"git_branch,omitempty"`

	// Cwd is the working directory for the session.
	Cwd string `json:"cwd,omitempty"`
}

// SessionMessage represents a user or assistant message from a session transcript.
type SessionMessage struct {
	// Type is the message type: "user" or "assistant".
	Type string `json:"type"`

	// UUID is the unique message identifier.
	UUID string `json:"uuid"`

	// SessionID is the ID of the session this message belongs to.
	SessionID string `json:"session_id"`

	// Message is the raw message data (role, content, etc.).
	Message any `json:"message"`

	// ParentToolUseID is always nil for top-level conversation messages.
	ParentToolUseID *string `json:"parent_tool_use_id"`
}

// ListSessionsOptions configures the ListSessions function.
type ListSessionsOptions struct {
	// Directory is the project directory to list sessions for. When empty,
	// returns sessions across all projects.
	Directory string

	// Limit is the maximum number of sessions to return. Zero means no limit.
	Limit int

	// IncludeWorktrees includes sessions from git worktree paths when true.
	IncludeWorktrees bool
}

// GetSessionMessagesOptions configures the GetSessionMessages function.
type GetSessionMessagesOptions struct {
	// Directory is the project directory to find the session in.
	Directory string

	// Limit is the maximum number of messages to return. Zero means no limit.
	Limit int

	// Offset is the number of messages to skip from the start.
	Offset int
}

// Constants matching the Python SDK.
const (
	liteReadBufSize    = 65536
	maxSanitizedLength = 200
)

var (
	uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

	skipFirstPromptPattern = regexp.MustCompile(
		`^(?:<local-command-stdout>|<session-start-hook>|<tick>|<goal>|` +
			`\[Request interrupted by user[^\]]*\]|` +
			`\s*<ide_opened_file>[\s\S]*</ide_opened_file>\s*$|` +
			`\s*<ide_selection>[\s\S]*</ide_selection>\s*$)`,
	)

	commandNameRE = regexp.MustCompile(`<command-name>(.*?)</command-name>`)
	sanitizeRE    = regexp.MustCompile(`[^a-zA-Z0-9]`)
)

// transcriptEntryTypes that carry uuid + parentUuid chain links.
var transcriptEntryTypes = map[string]bool{
	"user":       true,
	"assistant":  true,
	"progress":   true,
	"system":     true,
	"attachment": true,
}

// ListSessions lists recent Claude sessions with metadata extracted from
// stat + head/tail reads.
func ListSessions(_ context.Context, opts *ListSessionsOptions) ([]SDKSessionInfo, error) {
	if opts == nil {
		opts = &ListSessionsOptions{}
	}

	if opts.Directory != "" {
		return listSessionsForProject(opts.Directory, opts.Limit, opts.IncludeWorktrees)
	}
	return listAllSessions(opts.Limit)
}

// GetSessionMessages retrieves messages from a session by parsing its JSONL transcript.
func GetSessionMessages(_ context.Context, sessionID string, opts *GetSessionMessagesOptions) ([]SessionMessage, error) {
	if opts == nil {
		opts = &GetSessionMessagesOptions{}
	}

	if !isValidUUID(sessionID) {
		return nil, nil
	}

	content, err := readSessionFile(sessionID, opts.Directory)
	if err != nil || content == "" {
		return nil, nil
	}

	entries := parseTranscriptEntries(content)
	chain := buildConversationChain(entries)

	var visible []map[string]any
	for _, e := range chain {
		if isVisibleMessage(e) {
			visible = append(visible, e)
		}
	}

	messages := make([]SessionMessage, 0, len(visible))
	for _, e := range visible {
		messages = append(messages, toSessionMessage(e))
	}

	// Apply offset and limit
	if opts.Offset > 0 {
		if opts.Offset >= len(messages) {
			return nil, nil
		}
		messages = messages[opts.Offset:]
	}
	if opts.Limit > 0 && opts.Limit < len(messages) {
		messages = messages[:opts.Limit]
	}

	return messages, nil
}

// RenameSession adds a custom title to a session.
func RenameSession(_ context.Context, sessionID string, title string, directory string) error {
	if !isValidUUID(sessionID) {
		return fmt.Errorf("invalid session_id: %s", sessionID)
	}
	stripped := strings.TrimSpace(title)
	if stripped == "" {
		return fmt.Errorf("title must be non-empty")
	}

	entry := map[string]string{
		"type":        "custom-title",
		"customTitle": stripped,
		"sessionId":   sessionID,
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	return appendToSession(sessionID, string(data)+"\n", directory)
}

// TagSession adds or removes a tag from a session. Pass nil to clear the tag.
func TagSession(_ context.Context, sessionID string, tag *string, directory string) error {
	if !isValidUUID(sessionID) {
		return fmt.Errorf("invalid session_id: %s", sessionID)
	}

	tagValue := ""
	if tag != nil {
		sanitized := strings.TrimSpace(*tag)
		if sanitized == "" {
			return fmt.Errorf("tag must be non-empty (use nil to clear)")
		}
		tagValue = sanitized
	}

	entry := map[string]string{
		"type":      "tag",
		"tag":       tagValue,
		"sessionId": sessionID,
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	return appendToSession(sessionID, string(data)+"\n", directory)
}

// --- Internal helpers ---

func isValidUUID(s string) bool {
	return uuidRE.MatchString(strings.ToLower(s))
}

func getClaudeConfigHomeDir() string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return norm.NFC.String(dir)
	}
	home, _ := os.UserHomeDir()
	return norm.NFC.String(filepath.Join(home, ".claude"))
}

func getProjectsDir() string {
	return filepath.Join(getClaudeConfigHomeDir(), "projects")
}

func simpleHash(s string) string {
	var h int32
	for _, ch := range s {
		h = (h << 5) - h + int32(ch)
	}
	if h < 0 {
		h = -h
	}
	if h == 0 {
		return "0"
	}
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	var out []byte
	n := h
	for n > 0 {
		out = append(out, digits[n%36])
		n /= 36
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

func sanitizePath(name string) string {
	sanitized := sanitizeRE.ReplaceAllString(name, "-")
	if utf8.RuneCountInString(sanitized) <= maxSanitizedLength {
		return sanitized
	}
	h := simpleHash(name)
	runes := []rune(sanitized)
	return string(runes[:maxSanitizedLength]) + "-" + h
}

func getProjectDir(projectPath string) string {
	return filepath.Join(getProjectsDir(), sanitizePath(projectPath))
}

func canonicalizePath(d string) string {
	resolved, err := filepath.EvalSymlinks(d)
	if err != nil {
		resolved = d
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		abs = resolved
	}
	return norm.NFC.String(abs)
}

func findProjectDir(projectPath string) string {
	exact := getProjectDir(projectPath)
	if info, err := os.Stat(exact); err == nil && info.IsDir() {
		return exact
	}

	sanitized := sanitizePath(projectPath)
	if utf8.RuneCountInString(sanitized) <= maxSanitizedLength {
		return ""
	}

	runes := []rune(sanitized)
	prefix := string(runes[:maxSanitizedLength])
	projectsDir := getProjectsDir()
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), prefix+"-") {
			return filepath.Join(projectsDir, entry.Name())
		}
	}
	return ""
}

type liteSessionFile struct {
	mtime int64
	size  int64
	head  string
	tail  string
}

func readSessionLite(filePath string) *liteSessionFile {
	f, err := os.Open(filePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return nil
	}

	size := stat.Size()
	mtime := stat.ModTime().UnixMilli()

	headBuf := make([]byte, liteReadBufSize)
	n, _ := f.Read(headBuf)
	if n == 0 {
		return nil
	}
	head := string(headBuf[:n])

	var tail string
	tailOffset := size - int64(liteReadBufSize)
	if tailOffset <= 0 {
		tail = head
	} else {
		if _, err := f.Seek(tailOffset, 0); err != nil {
			return nil
		}
		tailBuf := make([]byte, liteReadBufSize)
		tn, _ := f.Read(tailBuf)
		tail = string(tailBuf[:tn])
	}

	return &liteSessionFile{
		mtime: mtime,
		size:  size,
		head:  head,
		tail:  tail,
	}
}

func extractJSONStringField(text, key string) string {
	patterns := []string{
		`"` + key + `":"`,
		`"` + key + `": "`,
	}
	for _, pattern := range patterns {
		idx := strings.Index(text, pattern)
		if idx < 0 {
			continue
		}
		valueStart := idx + len(pattern)
		i := valueStart
		for i < len(text) {
			if text[i] == '\\' {
				i += 2
				continue
			}
			if text[i] == '"' {
				return unescapeJSONString(text[valueStart:i])
			}
			i++
		}
	}
	return ""
}

func extractLastJSONStringField(text, key string) string {
	patterns := []string{
		`"` + key + `":"`,
		`"` + key + `": "`,
	}
	lastValue := ""
	for _, pattern := range patterns {
		searchFrom := 0
		for {
			idx := strings.Index(text[searchFrom:], pattern)
			if idx < 0 {
				break
			}
			idx += searchFrom
			valueStart := idx + len(pattern)
			i := valueStart
			for i < len(text) {
				if text[i] == '\\' {
					i += 2
					continue
				}
				if text[i] == '"' {
					lastValue = unescapeJSONString(text[valueStart:i])
					break
				}
				i++
			}
			searchFrom = i + 1
		}
	}
	return lastValue
}

func unescapeJSONString(raw string) string {
	if !strings.Contains(raw, `\`) {
		return raw
	}
	var result string
	err := json.Unmarshal([]byte(`"`+raw+`"`), &result)
	if err != nil {
		return raw
	}
	return result
}

func extractFirstPromptFromHead(head string) string {
	commandFallback := ""
	lines := strings.Split(head, "\n")

	for _, line := range lines {
		if !strings.Contains(line, `"type":"user"`) && !strings.Contains(line, `"type": "user"`) {
			continue
		}
		if strings.Contains(line, `"tool_result"`) {
			continue
		}
		if strings.Contains(line, `"isMeta":true`) || strings.Contains(line, `"isMeta": true`) {
			continue
		}
		if strings.Contains(line, `"isCompactSummary":true`) || strings.Contains(line, `"isCompactSummary": true`) {
			continue
		}

		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry["type"] != "user" {
			continue
		}

		message, ok := entry["message"].(map[string]any)
		if !ok {
			continue
		}

		var texts []string
		switch content := message["content"].(type) {
		case string:
			texts = append(texts, content)
		case []any:
			for _, block := range content {
				blockMap, ok := block.(map[string]any)
				if !ok {
					continue
				}
				if blockMap["type"] == "text" {
					if text, ok := blockMap["text"].(string); ok {
						texts = append(texts, text)
					}
				}
			}
		}

		for _, raw := range texts {
			result := strings.TrimSpace(strings.ReplaceAll(raw, "\n", " "))
			if result == "" {
				continue
			}

			if cmdMatch := commandNameRE.FindStringSubmatch(result); cmdMatch != nil {
				if commandFallback == "" {
					commandFallback = cmdMatch[1]
				}
				continue
			}

			if skipFirstPromptPattern.MatchString(result) {
				continue
			}

			runes := []rune(result)
			if len(runes) > 200 {
				result = strings.TrimRight(string(runes[:200]), " ") + "\u2026"
			}
			return result
		}
	}

	return commandFallback
}

func getWorktreePaths(cwd string) []string {
	cmd := exec.Command("git", "worktree", "list", "--porcelain")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			path := norm.NFC.String(line[len("worktree "):])
			paths = append(paths, path)
		}
	}
	return paths
}

func readSessionsFromDir(projectDir string, projectPath string) []SDKSessionInfo {
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		return nil
	}

	var results []SDKSessionInfo
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		sessionID := strings.TrimSuffix(name, ".jsonl")
		if !isValidUUID(sessionID) {
			continue
		}

		filePath := filepath.Join(projectDir, name)
		lite := readSessionLite(filePath)
		if lite == nil {
			continue
		}

		firstLine := lite.head
		if idx := strings.Index(firstLine, "\n"); idx >= 0 {
			firstLine = lite.head[:idx]
		}
		if strings.Contains(firstLine, `"isSidechain":true`) || strings.Contains(firstLine, `"isSidechain": true`) {
			continue
		}

		customTitle := extractLastJSONStringField(lite.tail, "customTitle")
		firstPrompt := extractFirstPromptFromHead(lite.head)

		summary := customTitle
		if summary == "" {
			summary = extractLastJSONStringField(lite.tail, "summary")
		}
		if summary == "" {
			summary = firstPrompt
		}
		if summary == "" {
			continue
		}

		gitBranch := extractLastJSONStringField(lite.tail, "gitBranch")
		if gitBranch == "" {
			gitBranch = extractJSONStringField(lite.head, "gitBranch")
		}

		sessionCwd := extractJSONStringField(lite.head, "cwd")
		if sessionCwd == "" {
			sessionCwd = projectPath
		}

		results = append(results, SDKSessionInfo{
			SessionID:    sessionID,
			Summary:      summary,
			LastModified: lite.mtime,
			FileSize:     lite.size,
			CustomTitle:  customTitle,
			FirstPrompt:  firstPrompt,
			GitBranch:    gitBranch,
			Cwd:          sessionCwd,
		})
	}

	return results
}

func deduplicateBySessionID(sessions []SDKSessionInfo) []SDKSessionInfo {
	byID := make(map[string]SDKSessionInfo)
	for _, s := range sessions {
		existing, ok := byID[s.SessionID]
		if !ok || s.LastModified > existing.LastModified {
			byID[s.SessionID] = s
		}
	}
	result := make([]SDKSessionInfo, 0, len(byID))
	for _, s := range byID {
		result = append(result, s)
	}
	return result
}

func applySortAndLimit(sessions []SDKSessionInfo, limit int) []SDKSessionInfo {
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].LastModified > sessions[j].LastModified
	})
	if limit > 0 && limit < len(sessions) {
		return sessions[:limit]
	}
	return sessions
}

func listSessionsForProject(directory string, limit int, includeWorktrees bool) ([]SDKSessionInfo, error) {
	canonicalDir := canonicalizePath(directory)

	var worktreePaths []string
	if includeWorktrees {
		worktreePaths = getWorktreePaths(canonicalDir)
	}

	if len(worktreePaths) <= 1 {
		projectDir := findProjectDir(canonicalDir)
		if projectDir == "" {
			return nil, nil
		}
		sessions := readSessionsFromDir(projectDir, canonicalDir)
		return applySortAndLimit(sessions, limit), nil
	}

	projectsDir := getProjectsDir()
	allDirents, err := os.ReadDir(projectsDir)
	if err != nil {
		projectDir := findProjectDir(canonicalDir)
		if projectDir == "" {
			return nil, nil
		}
		sessions := readSessionsFromDir(projectDir, canonicalDir)
		return applySortAndLimit(sessions, limit), nil
	}

	type indexedWorktree struct {
		path   string
		prefix string
	}
	var indexed []indexedWorktree
	for _, wt := range worktreePaths {
		sanitized := sanitizePath(wt)
		indexed = append(indexed, indexedWorktree{path: wt, prefix: sanitized})
	}
	sort.Slice(indexed, func(i, j int) bool {
		return len(indexed[i].prefix) > len(indexed[j].prefix)
	})

	var allSessions []SDKSessionInfo
	seenDirs := make(map[string]bool)

	canonicalProjectDir := findProjectDir(canonicalDir)
	if canonicalProjectDir != "" {
		dirBase := filepath.Base(canonicalProjectDir)
		seenDirs[dirBase] = true
		sessions := readSessionsFromDir(canonicalProjectDir, canonicalDir)
		allSessions = append(allSessions, sessions...)
	}

	for _, entry := range allDirents {
		if !entry.IsDir() {
			continue
		}
		dirName := entry.Name()
		if seenDirs[dirName] {
			continue
		}

		for _, iw := range indexed {
			isMatch := dirName == iw.prefix ||
				(utf8.RuneCountInString(iw.prefix) >= maxSanitizedLength && strings.HasPrefix(dirName, iw.prefix+"-"))
			if isMatch {
				seenDirs[dirName] = true
				sessions := readSessionsFromDir(filepath.Join(projectsDir, dirName), iw.path)
				allSessions = append(allSessions, sessions...)
				break
			}
		}
	}

	deduped := deduplicateBySessionID(allSessions)
	return applySortAndLimit(deduped, limit), nil
}

func listAllSessions(limit int) ([]SDKSessionInfo, error) {
	projectsDir := getProjectsDir()
	projectDirs, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil, nil
	}

	var allSessions []SDKSessionInfo
	for _, pd := range projectDirs {
		if !pd.IsDir() {
			continue
		}
		sessions := readSessionsFromDir(filepath.Join(projectsDir, pd.Name()), "")
		allSessions = append(allSessions, sessions...)
	}

	deduped := deduplicateBySessionID(allSessions)
	return applySortAndLimit(deduped, limit), nil
}

func readSessionFile(sessionID string, directory string) (string, error) {
	fileName := sessionID + ".jsonl"

	if directory != "" {
		canonicalDir := canonicalizePath(directory)

		projectDir := findProjectDir(canonicalDir)
		if projectDir != "" {
			content, err := tryReadSessionFile(filepath.Join(projectDir, fileName))
			if err == nil && content != "" {
				return content, nil
			}
		}

		worktreePaths := getWorktreePaths(canonicalDir)
		for _, wt := range worktreePaths {
			if wt == canonicalDir {
				continue
			}
			wtProjectDir := findProjectDir(wt)
			if wtProjectDir != "" {
				content, err := tryReadSessionFile(filepath.Join(wtProjectDir, fileName))
				if err == nil && content != "" {
					return content, nil
				}
			}
		}
		return "", nil
	}

	projectsDir := getProjectsDir()
	dirents, err := os.ReadDir(projectsDir)
	if err != nil {
		return "", nil
	}
	for _, entry := range dirents {
		content, err := tryReadSessionFile(filepath.Join(projectsDir, entry.Name(), fileName))
		if err == nil && content != "" {
			return content, nil
		}
	}
	return "", nil
}

func tryReadSessionFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func parseTranscriptEntries(content string) []map[string]any {
	var entries []map[string]any
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		entryType, _ := entry["type"].(string)
		uuid, hasUUID := entry["uuid"].(string)
		if transcriptEntryTypes[entryType] && hasUUID && uuid != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

func buildConversationChain(entries []map[string]any) []map[string]any {
	if len(entries) == 0 {
		return nil
	}

	byUUID := make(map[string]map[string]any)
	entryIndex := make(map[string]int)
	for i, entry := range entries {
		uuid, _ := entry["uuid"].(string)
		byUUID[uuid] = entry
		entryIndex[uuid] = i
	}

	parentUUIDs := make(map[string]bool)
	for _, entry := range entries {
		if parent, ok := entry["parentUuid"].(string); ok && parent != "" {
			parentUUIDs[parent] = true
		}
	}

	var terminals []map[string]any
	for _, e := range entries {
		uuid, _ := e["uuid"].(string)
		if !parentUUIDs[uuid] {
			terminals = append(terminals, e)
		}
	}

	var leaves []map[string]any
	for _, terminal := range terminals {
		cur := terminal
		seen := make(map[string]bool)
		for cur != nil {
			uid, _ := cur["uuid"].(string)
			if seen[uid] {
				break
			}
			seen[uid] = true
			curType, _ := cur["type"].(string)
			if curType == "user" || curType == "assistant" {
				leaves = append(leaves, cur)
				break
			}
			parent, _ := cur["parentUuid"].(string)
			if parent == "" {
				break
			}
			cur = byUUID[parent]
		}
	}

	if len(leaves) == 0 {
		return nil
	}

	var mainLeaves []map[string]any
	for _, leaf := range leaves {
		isSidechain, _ := leaf["isSidechain"].(bool)
		_, hasTeamName := leaf["teamName"].(string)
		isMeta, _ := leaf["isMeta"].(bool)
		if !isSidechain && !hasTeamName && !isMeta {
			mainLeaves = append(mainLeaves, leaf)
		}
	}

	pickBest := func(candidates []map[string]any) map[string]any {
		best := candidates[0]
		bestIdx := entryIndex[best["uuid"].(string)]
		for _, cur := range candidates[1:] {
			curIdx := entryIndex[cur["uuid"].(string)]
			if curIdx > bestIdx {
				best = cur
				bestIdx = curIdx
			}
		}
		return best
	}

	var leaf map[string]any
	if len(mainLeaves) > 0 {
		leaf = pickBest(mainLeaves)
	} else {
		leaf = pickBest(leaves)
	}

	var chain []map[string]any
	chainSeen := make(map[string]bool)
	cur := leaf
	for cur != nil {
		uid, _ := cur["uuid"].(string)
		if chainSeen[uid] {
			break
		}
		chainSeen[uid] = true
		chain = append(chain, cur)
		parent, _ := cur["parentUuid"].(string)
		if parent == "" {
			break
		}
		cur = byUUID[parent]
	}

	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

func isVisibleMessage(entry map[string]any) bool {
	entryType, _ := entry["type"].(string)
	if entryType != "user" && entryType != "assistant" {
		return false
	}
	if isMeta, _ := entry["isMeta"].(bool); isMeta {
		return false
	}
	if isSidechain, _ := entry["isSidechain"].(bool); isSidechain {
		return false
	}
	_, hasTeamName := entry["teamName"].(string)
	return !hasTeamName
}

func toSessionMessage(entry map[string]any) SessionMessage {
	entryType, _ := entry["type"].(string)
	msgType := "user"
	if entryType == "assistant" {
		msgType = "assistant"
	}

	uuid, _ := entry["uuid"].(string)
	sessionID, _ := entry["sessionId"].(string)

	return SessionMessage{
		Type:      msgType,
		UUID:      uuid,
		SessionID: sessionID,
		Message:   entry["message"],
	}
}

func appendToSession(sessionID, data, directory string) error {
	fileName := sessionID + ".jsonl"

	if directory != "" {
		canonical := canonicalizePath(directory)

		projectDir := findProjectDir(canonical)
		if projectDir != "" {
			if tryAppend(filepath.Join(projectDir, fileName), data) {
				return nil
			}
		}

		worktreePaths := getWorktreePaths(canonical)
		for _, wt := range worktreePaths {
			if wt == canonical {
				continue
			}
			wtProjectDir := findProjectDir(wt)
			if wtProjectDir != "" {
				if tryAppend(filepath.Join(wtProjectDir, fileName), data) {
					return nil
				}
			}
		}
		return fmt.Errorf("session %s not found in project directory for %s", sessionID, directory)
	}

	projectsDir := getProjectsDir()
	dirents, err := os.ReadDir(projectsDir)
	if err != nil {
		return fmt.Errorf("session %s not found (no projects directory)", sessionID)
	}
	for _, entry := range dirents {
		if tryAppend(filepath.Join(projectsDir, entry.Name(), fileName), data) {
			return nil
		}
	}
	return fmt.Errorf("session %s not found in any project directory", sessionID)
}

func tryAppend(path, data string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return false
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil || stat.Size() == 0 {
		return false
	}

	_, err = f.WriteString(data)
	return err == nil
}

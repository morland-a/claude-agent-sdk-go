package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

const (
	defaultMaxBufferSize     = 1024 * 1024 // 1 MB
	MinimumClaudeCodeVersion = "2.0.0"
	sdkVersion               = "0.1.0"
)

// SubprocessCLITransport implements Transport by spawning the Claude Code CLI
// as a subprocess and communicating over stdin/stdout.
type SubprocessCLITransport struct {
	prompt  string
	options ClaudeAgentOptions

	cliPath string
	cwd     string

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr io.ReadCloser

	ready     bool
	mu        sync.Mutex
	maxBuffer int
	exitError error
}

// NewSubprocessCLITransport creates a new subprocess transport.
func NewSubprocessCLITransport(opts *ClaudeAgentOptions) *SubprocessCLITransport {
	if opts == nil {
		opts = &ClaudeAgentOptions{}
	}

	cliPath := opts.CLIPath
	if cliPath == "" {
		found, err := findCLI()
		if err == nil {
			cliPath = found
		}
	}

	maxBuf := defaultMaxBufferSize
	if opts.MaxBufferSize > 0 {
		maxBuf = opts.MaxBufferSize
	}

	return &SubprocessCLITransport{
		options:   *opts,
		cliPath:   cliPath,
		cwd:       opts.CWD,
		maxBuffer: maxBuf,
	}
}

// findCLI locates the Claude Code CLI binary.
func findCLI() (string, error) {
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}

	home, _ := os.UserHomeDir()
	candidates := []string{
		home + "/.npm-global/bin/claude",
		"/usr/local/bin/claude",
		home + "/.local/bin/claude",
		home + "/node_modules/.bin/claude",
		home + "/.yarn/bin/claude",
		home + "/.claude/local/claude",
	}

	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}

	return "", NewCLINotFoundError(
		"Claude Code not found. Install with: npm install -g @anthropic-ai/claude-code",
		"",
	)
}

// Connect starts the CLI subprocess.
func (t *SubprocessCLITransport) Connect(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.cmd != nil {
		return nil
	}

	if os.Getenv("CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK") == "" {
		if err := t.checkVersion(ctx); err != nil {
			if t.options.Stderr != nil {
				t.options.Stderr(err.Error())
			}
		}
	}

	args := t.buildCommand()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)

	env := os.Environ()
	env = append(env, "CLAUDE_CODE_ENTRYPOINT=sdk-go")
	env = append(env, "CLAUDE_AGENT_SDK_VERSION="+sdkVersion)
	for k, v := range t.options.Env {
		env = append(env, k+"="+v)
	}
	if t.options.EnableFileCheckpointing {
		env = append(env, "CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING=true")
	}
	if t.cwd != "" {
		env = append(env, "PWD="+t.cwd)
	}
	cmd.Env = env

	if t.cwd != "" {
		cmd.Dir = t.cwd
	}

	var err error
	t.stdin, err = cmd.StdinPipe()
	if err != nil {
		return NewCLIConnectionError(fmt.Sprintf("failed to create stdin pipe: %v", err), err)
	}

	t.stdout, err = cmd.StdoutPipe()
	if err != nil {
		return NewCLIConnectionError(fmt.Sprintf("failed to create stdout pipe: %v", err), err)
	}

	shouldPipeStderr := t.options.Stderr != nil
	if t.options.ExtraArgs != nil {
		if _, ok := t.options.ExtraArgs["debug-to-stderr"]; ok {
			shouldPipeStderr = true
		}
	}
	if shouldPipeStderr {
		t.stderr, err = cmd.StderrPipe()
		if err != nil {
			return NewCLIConnectionError(fmt.Sprintf("failed to create stderr pipe: %v", err), err)
		}
	}

	if err := cmd.Start(); err != nil {
		if t.cwd != "" {
			if _, statErr := os.Stat(t.cwd); statErr != nil {
				connErr := NewCLIConnectionError(fmt.Sprintf("working directory does not exist: %s", t.cwd), err)
				t.exitError = connErr
				return connErr
			}
		}
		connErr := NewCLIConnectionError(fmt.Sprintf("failed to start Claude Code: %v", err), err)
		t.exitError = connErr
		return connErr
	}

	t.cmd = cmd
	t.ready = true

	if t.stderr != nil {
		go t.handleStderr()
	}

	return nil
}

// buildCommand constructs the CLI invocation arguments.
func (t *SubprocessCLITransport) buildCommand() []string {
	cmd := []string{t.cliPath, "--output-format", "stream-json", "--verbose"}

	opts := &t.options

	// System prompt
	if opts.AppendSystemPrompt != "" {
		cmd = append(cmd, "--append-system-prompt", opts.AppendSystemPrompt)
	} else if opts.SystemPrompt != nil {
		cmd = append(cmd, "--system-prompt", *opts.SystemPrompt)
	} else {
		cmd = append(cmd, "--system-prompt", "")
	}

	if len(opts.Tools) > 0 {
		cmd = append(cmd, "--tools", strings.Join(opts.Tools, ","))
	}

	if len(opts.AllowedTools) > 0 {
		cmd = append(cmd, "--allowedTools", strings.Join(opts.AllowedTools, ","))
	}

	if opts.MaxTurns != nil && *opts.MaxTurns > 0 {
		cmd = append(cmd, "--max-turns", strconv.Itoa(*opts.MaxTurns))
	}

	if opts.MaxBudgetUSD != nil && *opts.MaxBudgetUSD > 0 {
		cmd = append(cmd, "--max-budget-usd", strconv.FormatFloat(*opts.MaxBudgetUSD, 'f', -1, 64))
	}

	if len(opts.DisallowedTools) > 0 {
		cmd = append(cmd, "--disallowedTools", strings.Join(opts.DisallowedTools, ","))
	}

	if opts.Model != "" {
		cmd = append(cmd, "--model", opts.Model)
	}

	if opts.FallbackModel != "" {
		cmd = append(cmd, "--fallback-model", opts.FallbackModel)
	}

	if len(opts.Betas) > 0 {
		cmd = append(cmd, "--betas", strings.Join(opts.Betas, ","))
	}

	if opts.PermissionPromptToolName != "" {
		cmd = append(cmd, "--permission-prompt-tool", opts.PermissionPromptToolName)
	}

	if opts.PermissionMode != nil && *opts.PermissionMode != "" {
		cmd = append(cmd, "--permission-mode", *opts.PermissionMode)
	}

	if opts.ContinueConversation {
		cmd = append(cmd, "--continue")
	}

	if opts.Resume != "" {
		cmd = append(cmd, "--resume", opts.Resume)
	}

	if settingsValue := buildSettingsValue(opts); settingsValue != "" {
		cmd = append(cmd, "--settings", settingsValue)
	}

	for _, dir := range opts.AddDirs {
		cmd = append(cmd, "--add-dir", dir)
	}

	if opts.MCPServersJSON != "" {
		cmd = append(cmd, "--mcp-config", opts.MCPServersJSON)
	} else if len(opts.MCPServers) > 0 {
		serversForCLI := make(map[string]any)
		for name, cfg := range opts.MCPServers {
			serversForCLI[name] = cfg
		}
		if data, err := json.Marshal(map[string]any{"mcpServers": serversForCLI}); err == nil {
			cmd = append(cmd, "--mcp-config", string(data))
		}
	}

	if opts.IncludePartialMessages {
		cmd = append(cmd, "--include-partial-messages")
	}

	if opts.ForkSession {
		cmd = append(cmd, "--fork-session")
	}

	if opts.SettingSources != nil {
		cmd = append(cmd, "--setting-sources", strings.Join(opts.SettingSources, ","))
	} else {
		cmd = append(cmd, "--setting-sources", "")
	}

	for _, plugin := range opts.Plugins {
		if plugin.Type == "local" {
			cmd = append(cmd, "--plugin-dir", plugin.Path)
		}
	}

	if opts.ExtraArgs != nil {
		for flag, value := range opts.ExtraArgs {
			if value == nil {
				cmd = append(cmd, "--"+flag)
			} else {
				cmd = append(cmd, "--"+flag, *value)
			}
		}
	}

	// Thinking config
	resolvedMaxThinking := opts.MaxThinkingTokens
	if opts.Thinking != nil {
		switch opts.Thinking.Type {
		case "adaptive":
			if resolvedMaxThinking == 0 {
				resolvedMaxThinking = 32000
			}
		case "enabled":
			if opts.Thinking.BudgetTokens != nil {
				resolvedMaxThinking = *opts.Thinking.BudgetTokens
			}
		case "disabled":
			resolvedMaxThinking = 0
		}
	}
	if resolvedMaxThinking > 0 || (opts.Thinking != nil && opts.Thinking.Type == "disabled") {
		cmd = append(cmd, "--max-thinking-tokens", strconv.Itoa(resolvedMaxThinking))
	}

	if opts.Effort != nil && *opts.Effort != "" {
		cmd = append(cmd, "--effort", *opts.Effort)
	}

	if opts.OutputFormat != nil && opts.OutputFormat.Type == "json_schema" && len(opts.OutputFormat.Schema) > 0 {
		cmd = append(cmd, "--json-schema", string(opts.OutputFormat.Schema))
	}

	cmd = append(cmd, "--input-format", "stream-json")

	return cmd
}

// buildSettingsValue merges settings with sandbox config if needed.
func buildSettingsValue(opts *ClaudeAgentOptions) string {
	hasSettings := opts.Settings != ""
	hasSandbox := opts.Sandbox != nil

	if !hasSettings && !hasSandbox {
		return ""
	}

	if hasSettings && !hasSandbox {
		return opts.Settings
	}

	settingsObj := make(map[string]any)
	if hasSettings {
		s := strings.TrimSpace(opts.Settings)
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			_ = json.Unmarshal([]byte(s), &settingsObj)
		} else {
			data, err := os.ReadFile(s)
			if err == nil {
				_ = json.Unmarshal(data, &settingsObj)
			}
		}
	}

	if hasSandbox {
		settingsObj["sandbox"] = opts.Sandbox
	}

	out, err := json.Marshal(settingsObj)
	if err != nil {
		return ""
	}
	return string(out)
}

// handleStderr reads stderr in the background and forwards to the callback.
func (t *SubprocessCLITransport) handleStderr() {
	scanner := bufio.NewScanner(t.stderr)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if t.options.Stderr != nil {
			t.options.Stderr(line)
		}
	}
}

// Write sends data to the CLI's stdin.
func (t *SubprocessCLITransport) Write(_ context.Context, data []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.ready || t.stdin == nil {
		return NewCLIConnectionError("transport is not ready for writing", nil)
	}

	if t.cmd != nil && t.cmd.ProcessState != nil && t.cmd.ProcessState.Exited() {
		code := t.cmd.ProcessState.ExitCode()
		return NewCLIConnectionError(
			fmt.Sprintf("cannot write to terminated process (exit code: %d)", code), nil,
		)
	}

	if t.exitError != nil {
		return NewCLIConnectionError(
			fmt.Sprintf("cannot write to process that exited with error: %v", t.exitError),
			t.exitError,
		)
	}

	_, err := t.stdin.Write(data)
	if err != nil {
		t.ready = false
		t.exitError = NewCLIConnectionError(fmt.Sprintf("failed to write to stdin: %v", err), err)
		return t.exitError
	}
	return nil
}

// ReadMessages returns channels for receiving parsed JSON messages and errors.
func (t *SubprocessCLITransport) ReadMessages(ctx context.Context) (<-chan json.RawMessage, <-chan error) {
	msgCh := make(chan json.RawMessage, 64)
	errCh := make(chan error, 1)

	go func() {
		defer close(msgCh)
		defer close(errCh)

		if t.stdout == nil {
			errCh <- NewCLIConnectionError("not connected", nil)
			return
		}

		scanner := bufio.NewScanner(t.stdout)
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, t.maxBuffer)

		jsonBuffer := ""

		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}

			parts := strings.Split(line, "\n")
			for _, part := range parts {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}

				jsonBuffer += part

				if len(jsonBuffer) > t.maxBuffer {
					errCh <- NewCLIJSONDecodeError(
						fmt.Sprintf("JSON message exceeded maximum buffer size of %d bytes", t.maxBuffer),
						fmt.Errorf("buffer size %d exceeds limit %d", len(jsonBuffer), t.maxBuffer),
					)
					jsonBuffer = ""
					continue
				}

				var raw json.RawMessage
				if err := json.Unmarshal([]byte(jsonBuffer), &raw); err != nil {
					continue
				}

				jsonBuffer = ""

				select {
				case <-ctx.Done():
					return
				case msgCh <- raw:
				}
			}
		}

		if err := scanner.Err(); err != nil {
			errCh <- NewCLIConnectionError(fmt.Sprintf("stdout read error: %v", err), err)
		}

		if t.cmd != nil {
			if err := t.cmd.Wait(); err != nil {
				if exitErr, ok := err.(*exec.ExitError); ok {
					code := exitErr.ExitCode()
					procErr := NewProcessError("command failed", &code, "check stderr output for details")
					t.mu.Lock()
					t.exitError = procErr
					t.mu.Unlock()
					errCh <- procErr
				}
			}
		}
	}()

	return msgCh, errCh
}

// EndInput closes stdin, signalling that no more input will be sent.
func (t *SubprocessCLITransport) EndInput() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.stdin != nil {
		err := t.stdin.Close()
		t.stdin = nil
		return err
	}
	return nil
}

// Close terminates the subprocess and releases all resources.
func (t *SubprocessCLITransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.ready = false

	if t.stdin != nil {
		_ = t.stdin.Close()
		t.stdin = nil
	}

	if t.cmd != nil && t.cmd.Process != nil {
		_ = t.cmd.Process.Kill()
		_ = t.cmd.Wait()
	}

	t.cmd = nil
	t.stdout = nil
	t.stderr = nil
	t.exitError = nil

	return nil
}

// IsReady reports whether the transport is connected and ready.
func (t *SubprocessCLITransport) IsReady() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ready
}

// checkVersion verifies the CLI version meets the minimum requirement.
func (t *SubprocessCLITransport) checkVersion(ctx context.Context) error {
	versionCtx, cancel := context.WithTimeout(ctx, 2_000_000_000)
	defer cancel()

	out, err := exec.CommandContext(versionCtx, t.cliPath, "-v").Output()
	if err != nil {
		return nil
	}

	versionStr := strings.TrimSpace(string(out))
	re := regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+)`)
	match := re.FindStringSubmatch(versionStr)
	if len(match) < 2 {
		return nil
	}

	version := match[1]
	if compareVersions(version, MinimumClaudeCodeVersion) < 0 {
		return fmt.Errorf(
			"Claude Code version %s is unsupported in the Agent SDK. Minimum required version is %s",
			version, MinimumClaudeCodeVersion,
		)
	}
	return nil
}

// compareVersions compares two semver strings. Returns -1, 0, or 1.
func compareVersions(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var av, bv int
		if i < len(aParts) {
			av, _ = strconv.Atoi(aParts[i])
		}
		if i < len(bParts) {
			bv, _ = strconv.Atoi(bParts[i])
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

// cliNameForPlatform returns the CLI binary name for the current platform.
func cliNameForPlatform() string {
	if runtime.GOOS == "windows" {
		return "claude.exe"
	}
	return "claude"
}

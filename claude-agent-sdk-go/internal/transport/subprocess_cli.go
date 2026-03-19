package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

const (
	defaultMaxBufferSize     = 1024 * 1024 // 1MB
	minimumClaudeCodeVersion = "2.0.0"
	sdkVersion               = "0.1.0"
)

// CLIConnectionError is a connection error (defined here to avoid import cycle).
type CLIConnectionError struct {
	Msg string
}

func (e *CLIConnectionError) Error() string { return e.Msg }

// CLINotFoundError is returned when the CLI is not found.
type CLINotFoundError struct {
	CLIConnectionError
	CLIPath string
}

// ProcessError is returned when the CLI process exits with an error.
type ProcessError struct {
	Msg      string
	ExitCode int
	Stderr   string
}

func (e *ProcessError) Error() string { return e.Msg }

// CLIJSONDecodeError is returned when JSON decoding fails.
type CLIJSONDecodeError struct {
	Msg           string
	Line          string
	OriginalError error
}

func (e *CLIJSONDecodeError) Error() string { return e.Msg }
func (e *CLIJSONDecodeError) Unwrap() error { return e.OriginalError }

// pipeWriteCloser adapts an io.WriteCloser.
type pipeWriteCloser struct {
	wc interface {
		Write(p []byte) (n int, err error)
		Close() error
	}
}

func (p *pipeWriteCloser) WriteString(s string) (int, error) {
	return p.wc.Write([]byte(s))
}
func (p *pipeWriteCloser) Close() error { return p.wc.Close() }

// syncWriter wraps a writer with a mutex for concurrent safety.
type syncWriter struct {
	mu     sync.Mutex
	w      interface {
		WriteString(s string) (int, error)
		Close() error
	}
	closed bool
}

func (sw *syncWriter) Write(data string) error {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.closed {
		return fmt.Errorf("writer is closed")
	}
	_, err := sw.w.WriteString(data)
	return err
}

func (sw *syncWriter) Close() error {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.closed {
		return nil
	}
	sw.closed = true
	return sw.w.Close()
}

// SubprocessCLITransport communicates with the Claude Code CLI via a subprocess.
type SubprocessCLITransport struct {
	config        *TransportConfig
	cliPath       string
	maxBufferSize int

	writeMu   sync.Mutex
	cmd       *exec.Cmd
	cmdStdin  *syncWriter
	cmdStdout *bufio.Scanner
	ready     bool
	exitErr   error
}

// NewSubprocessCLITransport creates a new transport from a TransportConfig.
func NewSubprocessCLITransport(config *TransportConfig) (*SubprocessCLITransport, error) {
	t := &SubprocessCLITransport{
		config:        config,
		maxBufferSize: defaultMaxBufferSize,
	}
	if config.MaxBufferSize > 0 {
		t.maxBufferSize = config.MaxBufferSize
	}
	if config.CLIPath != "" {
		t.cliPath = config.CLIPath
	} else {
		cli, err := t.findCLI()
		if err != nil {
			return nil, err
		}
		t.cliPath = cli
	}
	return t, nil
}

func (t *SubprocessCLITransport) findCLI() (string, error) {
	if bundled := t.findBundledCLI(); bundled != "" {
		return bundled, nil
	}
	if cli, err := exec.LookPath("claude"); err == nil {
		return cli, nil
	}
	home, _ := os.UserHomeDir()
	locations := []string{
		filepath.Join(home, ".npm-global", "bin", "claude"),
		"/usr/local/bin/claude",
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, "node_modules", ".bin", "claude"),
		filepath.Join(home, ".yarn", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
	}
	for _, loc := range locations {
		if info, err := os.Stat(loc); err == nil && !info.IsDir() {
			return loc, nil
		}
	}
	return "", &CLINotFoundError{
		CLIConnectionError: CLIConnectionError{
			Msg: "Claude Code not found. Install with:\n  npm install -g @anthropic-ai/claude-code\n\nOr provide the path via CLIPath option",
		},
	}
}

func (t *SubprocessCLITransport) findBundledCLI() string {
	cliName := "claude"
	if runtime.GOOS == "windows" {
		cliName = "claude.exe"
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	candidates := []string{
		filepath.Join(filepath.Dir(exe), "_bundled", cliName),
		filepath.Join(filepath.Dir(exe), cliName),
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func (t *SubprocessCLITransport) buildSettingsValue() string {
	hasSandbox := t.config.Sandbox != nil
	hasSettings := t.config.Settings != ""

	if !hasSettings && !hasSandbox {
		return ""
	}
	if hasSettings && !hasSandbox {
		return t.config.Settings
	}

	settingsObj := map[string]any{}
	if hasSettings {
		s := strings.TrimSpace(t.config.Settings)
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			if err := json.Unmarshal([]byte(s), &settingsObj); err != nil {
				log.Printf("Failed to parse settings as JSON: %v", err)
			}
		} else {
			data, err := os.ReadFile(s)
			if err == nil {
				_ = json.Unmarshal(data, &settingsObj)
			}
		}
	}
	if hasSandbox {
		settingsObj["sandbox"] = t.config.Sandbox
	}
	b, _ := json.Marshal(settingsObj)
	return string(b)
}

func (t *SubprocessCLITransport) buildCommand() []string {
	cfg := t.config
	cmd := []string{t.cliPath, "--output-format", "stream-json", "--verbose"}

	// System prompt
	if cfg.SystemPromptPreset != nil {
		if cfg.SystemPromptPreset.Append != "" {
			cmd = append(cmd, "--append-system-prompt", cfg.SystemPromptPreset.Append)
		}
	} else if cfg.SystemPrompt != nil {
		cmd = append(cmd, "--system-prompt", *cfg.SystemPrompt)
	} else {
		cmd = append(cmd, "--system-prompt", "")
	}

	// Tools
	if cfg.ToolsPreset != nil {
		cmd = append(cmd, "--tools", "default")
	} else if cfg.Tools != nil {
		if len(cfg.Tools) == 0 {
			cmd = append(cmd, "--tools", "")
		} else {
			cmd = append(cmd, "--tools", strings.Join(cfg.Tools, ","))
		}
	}

	if len(cfg.AllowedTools) > 0 {
		cmd = append(cmd, "--allowedTools", strings.Join(cfg.AllowedTools, ","))
	}
	if cfg.MaxTurns > 0 {
		cmd = append(cmd, "--max-turns", strconv.Itoa(cfg.MaxTurns))
	}
	if cfg.MaxBudgetUSD != nil {
		cmd = append(cmd, "--max-budget-usd", strconv.FormatFloat(*cfg.MaxBudgetUSD, 'f', -1, 64))
	}
	if len(cfg.DisallowedTools) > 0 {
		cmd = append(cmd, "--disallowedTools", strings.Join(cfg.DisallowedTools, ","))
	}
	if cfg.Model != "" {
		cmd = append(cmd, "--model", cfg.Model)
	}
	if cfg.FallbackModel != "" {
		cmd = append(cmd, "--fallback-model", cfg.FallbackModel)
	}
	if len(cfg.Betas) > 0 {
		cmd = append(cmd, "--betas", strings.Join(cfg.Betas, ","))
	}
	if cfg.PermissionPromptToolName != "" {
		cmd = append(cmd, "--permission-prompt-tool", cfg.PermissionPromptToolName)
	}
	if cfg.PermissionMode != "" {
		cmd = append(cmd, "--permission-mode", cfg.PermissionMode)
	}
	if cfg.ContinueConversation {
		cmd = append(cmd, "--continue")
	}
	if cfg.Resume != "" {
		cmd = append(cmd, "--resume", cfg.Resume)
	}

	if sv := t.buildSettingsValue(); sv != "" {
		cmd = append(cmd, "--settings", sv)
	}

	for _, dir := range cfg.AddDirs {
		cmd = append(cmd, "--add-dir", dir)
	}

	// MCP servers
	if len(cfg.MCPServers) > 0 {
		serversForCLI := map[string]any{}
		for name, config := range cfg.MCPServers {
			if config["type"] == "sdk" {
				stripped := map[string]any{}
				for k, v := range config {
					if k != "instance" {
						stripped[k] = v
					}
				}
				serversForCLI[name] = stripped
			} else {
				serversForCLI[name] = config
			}
		}
		if len(serversForCLI) > 0 {
			b, _ := json.Marshal(map[string]any{"mcpServers": serversForCLI})
			cmd = append(cmd, "--mcp-config", string(b))
		}
	} else if cfg.MCPServersPath != "" {
		cmd = append(cmd, "--mcp-config", cfg.MCPServersPath)
	}

	if cfg.IncludePartialMessages {
		cmd = append(cmd, "--include-partial-messages")
	}
	if cfg.ForkSession {
		cmd = append(cmd, "--fork-session")
	}

	if cfg.SettingSources != nil {
		parts := make([]string, len(cfg.SettingSources))
		for i, s := range cfg.SettingSources {
			parts[i] = s
		}
		cmd = append(cmd, "--setting-sources", strings.Join(parts, ","))
	} else {
		cmd = append(cmd, "--setting-sources", "")
	}

	for _, plugin := range cfg.Plugins {
		if plugin.Type == "local" {
			cmd = append(cmd, "--plugin-dir", plugin.Path)
		}
	}

	for flag, value := range cfg.ExtraArgs {
		if value == "" {
			cmd = append(cmd, "--"+flag)
		} else {
			cmd = append(cmd, "--"+flag, value)
		}
	}

	// Thinking tokens
	maxThinkingTokens := cfg.MaxThinkingTokens
	if cfg.Thinking != nil {
		switch cfg.Thinking.Type {
		case "adaptive":
			if maxThinkingTokens == 0 {
				maxThinkingTokens = 32000
			}
		case "enabled":
			maxThinkingTokens = cfg.Thinking.BudgetTokens
		case "disabled":
			maxThinkingTokens = 0
		}
	}
	if maxThinkingTokens > 0 || (cfg.Thinking != nil && cfg.Thinking.Type == "disabled") {
		cmd = append(cmd, "--max-thinking-tokens", strconv.Itoa(maxThinkingTokens))
	}

	if cfg.Effort != "" {
		cmd = append(cmd, "--effort", cfg.Effort)
	}

	if cfg.OutputFormat != nil {
		if schemaType, ok := cfg.OutputFormat["type"].(string); ok && schemaType == "json_schema" {
			if schema, ok := cfg.OutputFormat["schema"]; ok {
				b, _ := json.Marshal(schema)
				cmd = append(cmd, "--json-schema", string(b))
			}
		}
	}

	// Always streaming
	cmd = append(cmd, "--input-format", "stream-json")
	return cmd
}

// Connect starts the CLI subprocess.
func (t *SubprocessCLITransport) Connect(ctx context.Context) error {
	if t.cmd != nil {
		return nil
	}

	if os.Getenv("CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK") == "" {
		_ = t.checkVersion(ctx)
	}

	args := t.buildCommand()
	//nolint:gosec
	c := exec.CommandContext(ctx, args[0], args[1:]...)

	cwd := t.config.Cwd
	if cwd != "" {
		if _, err := os.Stat(cwd); os.IsNotExist(err) {
			return &CLIConnectionError{Msg: fmt.Sprintf("Working directory does not exist: %s", cwd)}
		}
		c.Dir = cwd
	}

	// Build environment
	envMap := map[string]string{}
	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			envMap[parts[0]] = parts[1]
		}
	}
	envMap["CLAUDE_CODE_ENTRYPOINT"] = "sdk-go"
	for k, v := range t.config.Env {
		envMap[k] = v
	}
	envMap["CLAUDE_AGENT_SDK_VERSION"] = sdkVersion
	if t.config.EnableFileCheckpointing {
		envMap["CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING"] = "true"
	}
	if cwd != "" {
		envMap["PWD"] = cwd
	}
	finalEnv := make([]string, 0, len(envMap))
	for k, v := range envMap {
		finalEnv = append(finalEnv, k+"="+v)
	}
	c.Env = finalEnv

	stdinPipe, err := c.StdinPipe()
	if err != nil {
		return &CLIConnectionError{Msg: fmt.Sprintf("Failed to create stdin pipe: %v", err)}
	}
	stdoutPipe, err := c.StdoutPipe()
	if err != nil {
		return &CLIConnectionError{Msg: fmt.Sprintf("Failed to create stdout pipe: %v", err)}
	}

	if t.config.Stderr != nil {
		stderrPipe, err := c.StderrPipe()
		if err == nil {
			go func() {
				scanner := bufio.NewScanner(stderrPipe)
				for scanner.Scan() {
					line := scanner.Text()
					if line != "" && t.config.Stderr != nil {
						t.config.Stderr(line)
					}
				}
			}()
		}
	}

	if t.config.User != "" {
		log.Printf("Warning: User option is not fully supported in Go SDK. Ignoring user: %s", t.config.User)
	}

	if err := c.Start(); err != nil {
		if cwd != "" {
			if _, statErr := os.Stat(cwd); os.IsNotExist(statErr) {
				return &CLIConnectionError{Msg: fmt.Sprintf("Working directory does not exist: %s", cwd)}
			}
		}
		return &CLINotFoundError{
			CLIConnectionError: CLIConnectionError{Msg: fmt.Sprintf("Failed to start Claude Code at %s: %v", t.cliPath, err)},
			CLIPath:            t.cliPath,
		}
	}

	t.cmd = c
	t.cmdStdin = &syncWriter{w: &pipeWriteCloser{wc: stdinPipe}}
	scanner := bufio.NewScanner(stdoutPipe)
	scanner.Buffer(make([]byte, t.maxBufferSize), t.maxBufferSize)
	t.cmdStdout = scanner
	t.ready = true
	return nil
}

// Write sends data to the CLI's stdin.
func (t *SubprocessCLITransport) Write(ctx context.Context, data string) error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	if !t.ready || t.cmdStdin == nil {
		return &CLIConnectionError{Msg: "transport is not ready for writing"}
	}
	if t.exitErr != nil {
		return &CLIConnectionError{Msg: fmt.Sprintf("cannot write: %v", t.exitErr)}
	}
	return t.cmdStdin.Write(data)
}

// EndInput closes stdin.
func (t *SubprocessCLITransport) EndInput() error {
	if t.cmdStdin != nil {
		return t.cmdStdin.Close()
	}
	return nil
}

// ReadMessages reads JSON messages from stdout and sends them on the returned channel.
func (t *SubprocessCLITransport) ReadMessages(ctx context.Context) (<-chan map[string]any, <-chan error) {
	msgCh := make(chan map[string]any, 64)
	errCh := make(chan error, 1)

	go func() {
		defer close(msgCh)
		defer close(errCh)

		if t.cmdStdout == nil {
			errCh <- &CLIConnectionError{Msg: "not connected"}
			return
		}

		jsonBuffer := ""
		for t.cmdStdout.Scan() {
			select {
			case <-ctx.Done():
				return
			default:
			}

			line := strings.TrimSpace(t.cmdStdout.Text())
			if line == "" {
				continue
			}

			jsonBuffer += line
			if len(jsonBuffer) > t.maxBufferSize {
				bufLen := len(jsonBuffer)
				jsonBuffer = ""
				errCh <- &CLIJSONDecodeError{
					Msg:           fmt.Sprintf("JSON message exceeded maximum buffer size of %d bytes (got %d)", t.maxBufferSize, bufLen),
					Line:          line,
					OriginalError: fmt.Errorf("buffer size %d exceeds limit %d", bufLen, t.maxBufferSize),
				}
				return
			}

			var data map[string]any
			if err := json.Unmarshal([]byte(jsonBuffer), &data); err != nil {
				continue // partial JSON, keep buffering
			}
			jsonBuffer = ""

			select {
			case msgCh <- data:
			case <-ctx.Done():
				return
			}
		}

		if err := t.cmdStdout.Err(); err != nil {
			errCh <- &CLIJSONDecodeError{Msg: err.Error(), Line: "", OriginalError: err}
			return
		}

		// Check exit code
		if t.cmd != nil {
			if err := t.cmd.Wait(); err != nil {
				if exitErr, ok := err.(*exec.ExitError); ok {
					code := exitErr.ExitCode()
					pe := &ProcessError{
						Msg:      fmt.Sprintf("Command failed with exit code %d", code),
						ExitCode: code,
						Stderr:   "Check stderr output for details",
					}
					t.exitErr = pe
					errCh <- pe
				}
			}
		}
	}()

	return msgCh, errCh
}

// Close terminates the subprocess.
func (t *SubprocessCLITransport) Close() error {
	t.writeMu.Lock()
	t.ready = false
	if t.cmdStdin != nil {
		_ = t.cmdStdin.Close()
		t.cmdStdin = nil
	}
	t.writeMu.Unlock()

	if t.cmd != nil && t.cmd.Process != nil {
		_ = t.cmd.Process.Kill()
		t.cmd = nil
	}
	return nil
}

// IsReady reports whether the transport is ready.
func (t *SubprocessCLITransport) IsReady() bool {
	return t.ready
}

func (t *SubprocessCLITransport) checkVersion(ctx context.Context) error {
	//nolint:gosec
	c := exec.CommandContext(ctx, t.cliPath, "-v")
	out, err := c.Output()
	if err != nil {
		return nil
	}
	version := strings.TrimSpace(string(out))
	re := regexp.MustCompile(`(\d+\.\d+\.\d+)`)
	m := re.FindStringSubmatch(version)
	if m == nil {
		return nil
	}
	if compareVersions(m[1], minimumClaudeCodeVersion) < 0 {
		fmt.Fprintf(os.Stderr,
			"Warning: Claude Code version %s is unsupported. Minimum required: %s\n",
			m[1], minimumClaudeCodeVersion,
		)
	}
	return nil
}

func compareVersions(a, b string) int {
	partsA := strings.Split(a, ".")
	partsB := strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var na, nb int
		if i < len(partsA) {
			na, _ = strconv.Atoi(partsA[i])
		}
		if i < len(partsB) {
			nb, _ = strconv.Atoi(partsB[i])
		}
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
	}
	return 0
}

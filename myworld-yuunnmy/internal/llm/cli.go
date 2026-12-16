package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// CLITimeout bounds one claude -p run.
const CLITimeout = 5 * time.Minute

/*
cliArgs run claude headless as a plain text generator:
  - -p with --output-format json: one JSON result on stdout, the prompt read from stdin
  - --tools "": no built-in tool at all (no Bash, no file tools, no web)
  - --strict-mcp-config with no --mcp-config: no MCP server
  - --disable-slash-commands: no skills or commands
  - --permission-mode dontAsk and --permission-prompts none: anything that would ask is denied
  - --no-session-persistence: nothing saved to resume

The run also happens in a new empty folder that is HOME as well, so no CLAUDE.md, settings,
plugins or memory from anywhere are read.
*/
var cliArgs = []string{
	"-p",
	"--output-format", "json",
	"--tools", "",
	"--strict-mcp-config",
	"--disable-slash-commands",
	"--permission-mode", "dontAsk",
	"--permission-prompts", "none",
	"--no-session-persistence",
}

/* cliBackend runs the claude CLI, one process at a time. */
type cliBackend struct {
	path    string
	token   string
	timeout time.Duration
	/* extraEnv is added to the process environment. Tests use it to drive the fake CLI. */
	extraEnv []string
	slot     chan struct{}
}

func newCLI(path, token string) *cliBackend {
	if path == "" {
		path = "claude"
	}
	return &cliBackend{path: path, token: token, timeout: CLITimeout, slot: make(chan struct{}, 1)}
}

type cliOutput struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
	Usage   struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

func (c *cliBackend) call(ctx context.Context, req Request) (Result, error) {
	select {
	case c.slot <- struct{}{}:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	defer func() { <-c.slot }()

	dir, err := os.MkdirTemp("", "yuunnmy-claude-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)

	runCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	args := append(append([]string{}, cliArgs...), "--model", req.Model)
	if req.System != "" {
		args = append(args, "--system-prompt", req.System)
	}
	cmd := exec.CommandContext(runCtx, c.path, args...)
	cmd.Dir = dir
	cmd.Env = c.env(dir)
	cmd.Stdin = strings.NewReader(req.Prompt)
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if runCtx.Err() != nil && errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return Result{}, &CallError{Backend: BackendCLI, Type: "timeout", Message: "claude CLI가 " + c.timeout.String() + " 안에 끝나지 않음"}
	}
	var out cliOutput
	if jerr := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &out); jerr != nil {
		msg := strings.TrimSpace(stderr.String())
		if runErr != nil {
			msg = strings.TrimSpace(runErr.Error() + " " + msg)
		}
		if msg == "" {
			msg = "출력을 읽지 못함: " + jerr.Error()
		}
		return Result{}, &CallError{Backend: BackendCLI, Message: truncate(msg, 500)}
	}
	if out.IsError || runErr != nil {
		msg := out.Result
		if msg == "" && runErr != nil {
			msg = runErr.Error()
		}
		return Result{}, &CallError{Backend: BackendCLI, Type: out.Subtype, Message: truncate(msg, 500)}
	}
	if strings.TrimSpace(out.Result) == "" {
		return Result{}, &CallError{Backend: BackendCLI, Message: errNoText.Error()}
	}
	in := out.Usage.InputTokens + out.Usage.CacheCreationInputTokens + out.Usage.CacheReadInputTokens
	return Result{Text: out.Result, Model: req.Model, InputTokens: in, OutputTokens: out.Usage.OutputTokens}, nil
}

/*
env is the whole environment of the CLI process. Nothing is inherited but PATH, so the API key
the service holds never reaches it, and HOME is the empty run folder. The CLI authenticates with
CLAUDE_CODE_OAUTH_TOKEN only.
*/
func (c *cliBackend) env(dir string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"USERPROFILE=" + dir,
		"TMPDIR=" + dir,
		"DISABLE_AUTOUPDATER=1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	}
	if v := os.Getenv("SYSTEMROOT"); v != "" {
		env = append(env, "SYSTEMROOT="+v)
	}
	if c.token != "" {
		env = append(env, "CLAUDE_CODE_OAUTH_TOKEN="+c.token)
	}
	return append(env, c.extraEnv...)
}

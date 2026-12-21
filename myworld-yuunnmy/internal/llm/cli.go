package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CLITimeout bounds one claude -p run. It matches apiTotalTimeout, so the longest answer a
// request may ask for (MaxOutputTokens) fits on the CLI as well; the CLI streams on its own.
const CLITimeout = 60 * time.Minute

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

A call with images gets one change, imageArgs: the images are written to a second new folder,
which becomes the working folder, and --tools "Read" with --allowedTools "Read(./**)" lets the
CLI open files in that folder and nothing else. dontAsk denies every read outside it, and no
other tool, web access or MCP server is there. Both folders are removed when the run ends.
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
	/* TotalCostUSD is what the CLI says the run would cost on the API; absent in older versions. */
	TotalCostUSD *float64 `json:"total_cost_usd"`
	Usage        struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		/* CacheCreation splits the cache writes by lifetime; older CLI versions leave it out. */
		CacheCreation *cacheCreation `json:"cache_creation"`
	} `json:"usage"`
}

/*
spent is the tokens a run used, success or not. Without cache_creation the cache writes count as
five-minute ones, and the result says that is an estimate.
*/
func (o cliOutput) spent(model string) Result {
	u := o.Usage
	r := Result{Model: model, InputTokens: u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens,
		OutputTokens: u.OutputTokens, CacheWriteTokens: u.CacheCreationInputTokens, CacheReadTokens: u.CacheReadInputTokens, CLICostUSD: o.TotalCostUSD}
	if u.CacheCreation != nil {
		r.CacheWrite1hTokens = u.CacheCreation.Ephemeral1hInputTokens
	} else {
		r.CacheTTLEstimated = u.CacheCreationInputTokens > 0
	}
	return r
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

	work, prompt := dir, req.Prompt
	args := append([]string{}, cliArgs...)
	if len(req.Images) > 0 {
		imgDir, err := os.MkdirTemp("", "yuunnmy-claude-img-")
		if err != nil {
			return Result{}, err
		}
		defer os.RemoveAll(imgDir)
		if prompt, err = writeImages(imgDir, req); err != nil {
			return Result{}, err
		}
		work, args = imgDir, imageArgs()
	}

	runCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	args = append(args, "--model", req.Model)
	if req.System != "" {
		args = append(args, "--system-prompt", req.System)
	}
	cmd := exec.CommandContext(runCtx, c.path, args...)
	cmd.Dir = work
	cmd.Env = c.env(dir, req.MaxTokens)
	cmd.Stdin = strings.NewReader(prompt)
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if runCtx.Err() != nil && errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return Result{}, &CallError{Backend: BackendCLI, Type: TypeTimeout, Message: "claude CLI가 " + c.timeout.String() + " 안에 끝나지 않음"}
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
		typ := out.Subtype
		if cutAtCap(msg) {
			typ = StopMaxTokens
		}
		return out.spent(req.Model), &CallError{Backend: BackendCLI, Type: typ, Message: truncate(msg, 500)}
	}
	res := out.spent(req.Model)
	if strings.TrimSpace(out.Result) == "" {
		return res, &CallError{Backend: BackendCLI, Message: errNoText.Error()}
	}
	res.Text = out.Result
	return res, nil
}

/* cutAtCap reports whether the CLI's error says the answer ran past its output token maximum. */
func cutAtCap(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "output token maximum") || strings.Contains(m, "max_output_tokens") || strings.Contains(m, "max_tokens")
}

/* imageArgs are cliArgs with the one tool a call with images needs: Read, inside the working folder only. */
func imageArgs() []string {
	out := []string{}
	for i := 0; i < len(cliArgs); i++ {
		if cliArgs[i] == "--tools" {
			out = append(out, "--tools", "Read", "--allowedTools", "Read(./**)")
			i++
			continue
		}
		out = append(out, cliArgs[i])
	}
	return out
}

/*
writeImages puts the images a call sends into dir as image01.jpg, image02.jpg, ... (names the
server makes, never the owner's file names) and returns the prompt that tells the CLI to open
them, each with its label, before the request.
*/
func writeImages(dir string, req Request) (string, error) {
	images, note := req.images()
	var p strings.Builder
	p.WriteString("# 사진 이미지\n아래 파일은 이 폴더(./)에 있는 사진이다. Read 도구로 하나씩 열어 본 뒤 요청을 처리한다. 이 폴더 밖의 파일은 읽지 않는다.\n")
	for i, im := range images {
		name := fmt.Sprintf("image%02d.jpg", i+1)
		if err := os.WriteFile(filepath.Join(dir, name), im.JPEG, 0o600); err != nil {
			return "", err
		}
		fmt.Fprintf(&p, "- ./%s: %s\n", name, im.Label)
	}
	if note != "" {
		p.WriteString(note + "\n")
	}
	p.WriteString("\n")
	p.WriteString(req.Prompt)
	return p.String(), nil
}

/*
env is the whole environment of the CLI process. Nothing is inherited but PATH, so the API key
the service holds never reaches it, and HOME is the empty run folder. The CLI authenticates with
CLAUDE_CODE_OAUTH_TOKEN only. CLAUDE_CODE_MAX_OUTPUT_TOKENS carries the request's output cap, so
the CLI answers within the same limit as the API. The CLI lowers a value above the model's own
maximum (128000 for the current models), and MaxOutputTokens is that maximum, so it passes unchanged.
*/
func (c *cliBackend) env(dir string, maxTokens int) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"USERPROFILE=" + dir,
		"TMPDIR=" + dir,
		"DISABLE_AUTOUPDATER=1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	}
	if maxTokens > 0 {
		env = append(env, fmt.Sprintf("CLAUDE_CODE_MAX_OUTPUT_TOKENS=%d", maxTokens))
	}
	if v := os.Getenv("SYSTEMROOT"); v != "" {
		env = append(env, "SYSTEMROOT="+v)
	}
	if c.token != "" {
		env = append(env, "CLAUDE_CODE_OAUTH_TOKEN="+c.token)
	}
	return append(env, c.extraEnv...)
}

package thumb

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Defaults of the HEIC tool.
const (
	// HeifTimeout bounds one conversion; a 48MP photo takes a few seconds.
	HeifTimeout = 20 * time.Second
	/* maxHeifOutput bounds the JPEG the tool writes before it is read into memory. */
	maxHeifOutput = 64 << 20
)

/*
HeifConvert runs libheif's heif-convert (Debian's libheif-examples) as its own process. Every
call gets a new folder under Dir with the input written as in.heic; the tool writes out.jpg there
and the folder is removed when the call ends, whatever happened. The arguments are only those two
paths, made here, never anything from the upload, so nothing in a file name or a photo can become
a flag. The process gets an empty environment, no stdin, and is killed after Timeout. The tool is
a local decoder and opens no network connections. If its decoding blows up, only that process
dies, not the server.
*/
type HeifConvert struct {
	// Path is the tool, heif-convert in PATH by default.
	Path string
	// Dir is the parent of the per-call folders, os.TempDir() (/tmp, an emptyDir in k8s) by default.
	Dir     string
	Timeout time.Duration
	/* env is the process environment. Empty in production; tests use it to drive a fake tool. */
	env []string
}

func NewHeifConvert(path string) *HeifConvert {
	if path == "" {
		path = "heif-convert"
	}
	return &HeifConvert{Path: path, Timeout: HeifTimeout}
}

// ErrHeifTimeout is returned when the tool did not finish within its time.
var ErrHeifTimeout = errors.New("thumb: heif-convert timed out")

func (c *HeifConvert) ToJPEG(ctx context.Context, heic []byte) ([]byte, error) {
	dir, err := os.MkdirTemp(c.Dir, "yuunnmy-heic-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in.heic"), filepath.Join(dir, "out.jpg")
	if err := os.WriteFile(in, heic, 0o600); err != nil {
		return nil, err
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = HeifTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, c.Path, "-q", "90", in, out)
	cmd.Dir = dir
	cmd.Env = append([]string{}, c.env...)
	cmd.WaitDelay = 2 * time.Second
	runErr := cmd.Run()
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, ErrHeifTimeout
	}
	if runErr != nil {
		return nil, fmt.Errorf("heif-convert: %w", runErr)
	}
	return readOutput(dir, out)
}

/*
readOutput reads the tool's JPEG. A file with several top-level images is written as out-1.jpg,
out-2.jpg and so on; the first is taken then.
*/
func readOutput(dir, out string) ([]byte, error) {
	for _, p := range []string{out, filepath.Join(dir, "out-1.jpg")} {
		st, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if st.Size() > maxHeifOutput {
			return nil, fmt.Errorf("heif-convert wrote %d bytes", st.Size())
		}
		return os.ReadFile(p)
	}
	return nil, errors.New("heif-convert wrote no jpeg")
}

/*
heicSize is the largest image size a HEIC file declares in its ispe properties (a grid's
covers its tiles). It lets a pixel bomb be refused before the tool decodes anything. A file
without one gives 0x0 and is left to the tool and to the check on its JPEG.
*/
func heicSize(b []byte) (int64, int64) {
	var w, h int64
	for i := 0; ; {
		k := bytes.Index(b[i:], []byte("ispe"))
		if k < 0 {
			return w, h
		}
		p := i + k
		if p+16 <= len(b) {
			pw, ph := int64(binary.BigEndian.Uint32(b[p+8:])), int64(binary.BigEndian.Uint32(b[p+12:]))
			if pw*ph > w*h {
				w, h = pw, ph
			}
		}
		i = p + 4
	}
}

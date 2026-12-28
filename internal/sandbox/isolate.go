package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/cutiep4nda/pandarun/internal/config"
)

const (
	// cgroupRootFile is written by isolate.service.
	cgroupRootFile = "/run/isolate/cgroup"
	// maxProgramBytes limits the compiled program copied between sandboxes.
	maxProgramBytes = 32 << 20
	manageTimeout   = 15 * time.Second
	// killDelay is how long isolate gets to stop a canceled program.
	killDelay = 5 * time.Second
)

var errProgramTooLarge = fmt.Errorf("compiled program exceeds %d MB", maxProgramBytes>>20)

// Isolate runs programs with https://github.com/ioi/isolate.
type Isolate struct {
	run     config.Limits
	compile config.Limits
	// slots holds the first box ID of each free slot. A slot has two boxes:
	// one to compile in and one to run in.
	slots   chan int
	boxes   []int
	started atomic.Bool
}

// NewIsolate uses box IDs firstBox to firstBox+2*slots-1. No other isolate
// user may share them.
func NewIsolate(run, compile config.Limits, firstBox, slots int) *Isolate {
	s := &Isolate{run: run, compile: compile, slots: make(chan int, slots)}
	for i := range slots {
		box := firstBox + 2*i
		s.slots <- box
		s.boxes = append(s.boxes, box, box+1)
	}
	return s
}

// Start removes boxes left by a previous process. Ready fails until it succeeds.
func (s *Isolate) Start(ctx context.Context) error {
	if err := installed(); err != nil {
		return err
	}
	for _, box := range s.boxes {
		if err := cleanup(ctx, box); err != nil {
			return err
		}
	}
	s.started.Store(true)
	return nil
}

// Ready checks the sandbox without running anything.
func (s *Isolate) Ready(context.Context) error {
	if !s.started.Load() {
		return errors.New("sandbox failed to start")
	}
	return installed()
}

func installed() error {
	if _, err := exec.LookPath("isolate"); err != nil {
		return err
	}
	root, err := os.ReadFile(cgroupRootFile)
	if err != nil {
		return fmt.Errorf("isolate.service is not running: %w", err)
	}
	if _, err := os.Stat(strings.TrimSpace(string(root))); err != nil {
		return fmt.Errorf("isolate control group: %w", err)
	}
	return nil
}

// Version runs the language's version command in a sandbox and returns the
// first line. This also proves that the toolchain is visible in there.
func (s *Isolate) Version(ctx context.Context, lang config.Language) (string, error) {
	box, release, err := s.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()

	if _, err := prepare(ctx, box); err != nil {
		return "", err
	}
	defer discard(box)
	out := &limitedBuffer{max: 4096}
	m, err := execute(ctx, box, s.run, lang.VersionCommand, false, out, out)
	if err != nil {
		return "", err
	}
	status, err := m.outcome()
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(out.data))
	if status != StatusOK {
		return "", fmt.Errorf("%s: %s: %s", lang.VersionCommand[0], status, text)
	}
	line, _, _ := strings.Cut(text, "\n")
	return line, nil
}

// Run compiles the program if needed, then runs it in a fresh sandbox.
func (s *Isolate) Run(ctx context.Context, req Request) (Result, error) {
	if err := s.Ready(ctx); err != nil {
		return Result{}, err
	}
	compileBox, release, err := s.acquire(ctx)
	if err != nil {
		return Result{}, err
	}
	defer release()
	runBox := compileBox + 1

	var res Result
	compiled := len(req.Language.Compile) > 0
	var compileDir string
	if compiled {
		if compileDir, err = prepare(ctx, compileBox); err != nil {
			return Result{}, err
		}
		defer discard(compileBox)
		ok, err := s.compileSource(ctx, compileBox, compileDir, req, &res)
		if err != nil || !ok {
			return res, err
		}
	}

	runDir, err := prepare(ctx, runBox)
	if err != nil {
		return Result{}, err
	}
	defer discard(runBox)
	if compiled {
		err = copyProgram(compileDir, runDir)
		// A huge initialized array is enough to cause this, so blame the program.
		if errors.Is(err, errProgramTooLarge) {
			res.Status = StatusCompileError
			res.CompileOutput += "\n" + err.Error() + "\n"
			return res, nil
		}
	} else {
		err = writeFile(runDir, req.Language.SourceFile, req.Source)
	}
	if err != nil {
		return Result{}, err
	}
	if err := writeFile(runDir, config.StdinFile, req.Stdin); err != nil {
		return Result{}, err
	}

	limits := req.Language.RunLimits(s.run)
	stdout := &limitedBuffer{max: limits.OutputBytes}
	stderr := &limitedBuffer{max: limits.OutputBytes}
	m, err := execute(ctx, runBox, limits, req.Language.Run, true, stdout, stderr)
	if err != nil {
		return Result{}, err
	}
	if res.Status, err = m.outcome(); err != nil {
		return Result{}, err
	}
	res.Stdout, res.Stderr = string(stdout.data), string(stderr.data)
	res.Truncated = res.Truncated || stdout.truncated || stderr.truncated
	res.ExitCode, res.Signal = m.exitCode, m.signal
	res.CPUMS, res.WallMS, res.MemoryKB = m.cpuMS, m.wallMS, m.memoryKB
	return res, nil
}

// compileSource reports whether compilation succeeded and fills in the
// compiler's part of res.
func (s *Isolate) compileSource(ctx context.Context, box int, dir string, req Request, res *Result) (bool, error) {
	if err := writeFile(dir, req.Language.SourceFile, req.Source); err != nil {
		return false, err
	}
	out := &limitedBuffer{max: s.compile.OutputBytes}
	m, err := execute(ctx, box, s.compile, req.Language.Compile, false, out, out)
	if err != nil {
		return false, err
	}
	status, err := m.outcome()
	if err != nil {
		return false, err
	}
	res.CompileOutput, res.Truncated = string(out.data), out.truncated
	switch status {
	case StatusOK:
		return true, nil
	case StatusTimeLimit:
		res.CompileOutput += "\nCompilation exceeded the time limit.\n"
	case StatusMemoryLimit:
		res.CompileOutput += "\nCompilation exceeded the memory limit.\n"
	}
	res.Status = StatusCompileError
	return false, nil
}

func (s *Isolate) acquire(ctx context.Context) (int, func(), error) {
	select {
	case box := <-s.slots:
		return box, func() { s.slots <- box }, nil
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	}
}

// prepare creates an empty box and returns its working directory.
func prepare(ctx context.Context, box int) (string, error) {
	// Also clears a box whose earlier cleanup failed.
	if err := cleanup(ctx, box); err != nil {
		return "", err
	}
	out, err := manage(ctx, box, "--init")
	if err != nil {
		return "", err
	}
	return filepath.Join(strings.TrimSpace(out), "box"), nil
}

// discard cleans up after a run, even when the run's context is canceled.
// A failure is not fatal: prepare cleans again and reports the error.
func discard(box int) { _ = cleanup(context.Background(), box) }

func cleanup(ctx context.Context, box int) error {
	_, err := manage(ctx, box, "--cleanup")
	return err
}

func manage(ctx context.Context, box int, action string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, manageTimeout)
	defer cancel()
	cmd := isolateCommand(ctx, box, action)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("isolate %s box %d: %w: %s", action, box, err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func isolateCommand(ctx context.Context, box int, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "isolate", append([]string{"--cg", "--box-id=" + strconv.Itoa(box)}, args...)...)
	// A non-nil empty environment keeps the service's own out of the sandbox.
	cmd.Env = []string{}
	// On SIGTERM isolate kills the program and exits; SIGKILL would orphan it.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = killDelay
	return cmd
}

func execute(ctx context.Context, box int, limits config.Limits, command []string, stdin bool, stdout, stderr io.Writer) (meta, error) {
	metaFile, err := os.CreateTemp("", "pandarun-meta-")
	if err != nil {
		return meta{}, err
	}
	defer os.Remove(metaFile.Name()) //nolint:errcheck // Best effort; holds no user data.
	defer metaFile.Close()           //nolint:errcheck // Only read from.

	args := []string{
		"--silent",
		"--meta=" + metaFile.Name(),
		"--time=" + strconv.FormatFloat(limits.CPU.Seconds(), 'f', -1, 64),
		"--wall-time=" + strconv.FormatFloat(limits.Wall.Seconds(), 'f', -1, 64),
		"--cg-mem=" + strconv.Itoa(limits.MemoryKB),
		"--processes=" + strconv.Itoa(limits.Processes),
		"--env=PATH=/usr/local/bin:/usr/bin:/bin",
		"--env=HOME=/box",
		"--env=LANG=C.UTF-8",
	}
	if stdin {
		args = append(args, "--stdin=/box/"+config.StdinFile)
	}
	args = append(args, "--run", "--")
	cmd := isolateCommand(ctx, box, append(args, command...)...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return meta{}, ctx.Err()
	}
	// Exit code 1 means the program failed; the metadata has the details.
	var exitErr *exec.ExitError
	if runErr != nil && (!errors.As(runErr, &exitErr) || exitErr.ExitCode() != 1) {
		return meta{}, fmt.Errorf("isolate --run box %d: %w", box, runErr)
	}
	data, err := os.ReadFile(metaFile.Name())
	if err != nil {
		return meta{}, err
	}
	return parseMeta(string(data))
}

func writeFile(dir, name, content string) error {
	return os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
}

// copyProgram copies the compiled program between boxes. The compile box held
// untrusted input, so only a regular file of limited size is accepted. Nothing
// runs in either box at this point, so the file cannot change after the check.
func copyProgram(fromDir, toDir string) error {
	from := filepath.Join(fromDir, config.ProgramFile)
	info, err := os.Lstat(from)
	if err != nil {
		return fmt.Errorf("compiled program: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("compiled program is not a regular file: %s", info.Mode())
	}
	if info.Size() > maxProgramBytes {
		return errProgramTooLarge
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close() //nolint:errcheck // Read-only file.
	dst, err := os.OpenFile(filepath.Join(toDir, config.ProgramFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}

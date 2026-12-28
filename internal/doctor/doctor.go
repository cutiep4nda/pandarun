// Package doctor checks the host requirements. It changes no settings.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/cutiep4nda/pandarun/internal/config"
	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

const (
	boxRoot = "/var/local/lib/isolate"
	// firstBox keeps the test runs away from the boxes of a running server.
	firstBox = 998
)

type check struct {
	name string
	run  func(context.Context) (detail string, err error)
	fix  string
}

// Run prints one line per check to w and reports whether all passed.
func Run(ctx context.Context, w io.Writer, cfg config.Config) bool {
	runner := sandbox.NewIsolate(cfg.Run, cfg.Compile, firstBox, 1)
	checks := []check{
		{"cgroup v2", cgroupV2, "Boot with systemd.unified_cgroup_hierarchy=1, or use a distribution that defaults to cgroup v2."},
		{"kernel", kernel, "Upgrade to Linux 5.19 or newer. Older kernels cannot report memory use."},
		{"isolate", isolateBinary, "Install isolate from source at commit 4d629ab or newer with 'sudo make install'. See docs/installation.md."},
		{"sandbox storage", storage, "Mount a size-limited tmpfs on " + boxRoot + ". See docs/installation.md."},
		{"sandbox", func(ctx context.Context) (string, error) { return trial(ctx, runner) }, "Run 'sudo systemctl enable --now isolate.service' and check that /etc/subuid and /etc/subgid have an 'isolate' entry with 1000 IDs."},
	}

	languages, err := config.LoadLanguages(cfg.LanguagesFile, cfg.Run)
	checks = append(checks, check{
		"languages file",
		func(context.Context) (string, error) { return cfg.LanguagesFile, err },
		"Correct the file, or set PANDARUN_LANGUAGES_FILE to its location.",
	})
	for _, lang := range languages {
		checks = append(checks, check{
			"language " + lang.ID,
			func(ctx context.Context) (string, error) { return runner.Version(ctx, lang) },
			"Install " + lang.VersionCommand[0] + " (the sandbox only sees system directories such as /usr), or remove the language from the file.",
		})
	}
	return report(ctx, w, checks)
}

func report(ctx context.Context, w io.Writer, checks []check) bool {
	passed := true
	for _, c := range checks {
		detail, err := c.run(ctx)
		if err != nil {
			passed = false
			_, _ = fmt.Fprintf(w, "[FAIL] %s: %v\n       Fix: %s\n", c.name, err, c.fix)
			continue
		}
		_, _ = fmt.Fprintf(w, "[ ok ] %s: %s\n", c.name, detail)
	}
	return passed
}

func cgroupV2(context.Context) (string, error) {
	data, err := os.ReadFile("/sys/fs/cgroup/cgroup.controllers")
	if err != nil {
		return "", err
	}
	controllers := strings.Fields(string(data))
	for _, want := range []string{"cpuset", "memory"} {
		found := false
		for _, c := range controllers {
			found = found || c == want
		}
		if !found {
			return "", fmt.Errorf("controller %q is not available", want)
		}
	}
	return "available", nil
}

func kernel(context.Context) (string, error) {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return "", err
	}
	release := strings.TrimSpace(string(data))
	return release, checkKernel(release)
}

func checkKernel(release string) error {
	var major, minor int
	if _, err := fmt.Sscanf(release, "%d.%d", &major, &minor); err != nil {
		return fmt.Errorf("cannot parse version %q", release)
	}
	if major < 5 || major == 5 && minor < 19 {
		return fmt.Errorf("version %s is older than 5.19", release)
	}
	return nil
}

func isolateBinary(ctx context.Context) (string, error) {
	path, err := exec.LookPath("isolate")
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSetuid == 0 {
		return "", fmt.Errorf("%s is not setuid root", path)
	}
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", err
	}
	return checkIsolateVersion(string(out))
}

var (
	isolateVersion = regexp.MustCompile(`isolator (\d+)\.(\d+)`)
	isolateCommits = regexp.MustCompile(`Git commit v2\.7-(\d+)-g`)
)

// checkIsolateVersion requires the control group race fix, which is the third
// commit after v2.7.
func checkIsolateVersion(out string) (string, error) {
	v := isolateVersion.FindStringSubmatch(out)
	if v == nil {
		return "", errors.New("cannot parse 'isolate --version'")
	}
	major, _ := strconv.Atoi(v[1])
	minor, _ := strconv.Atoi(v[2])
	if major > 2 || major == 2 && minor > 7 {
		return v[1] + "." + v[2], nil
	}
	if c := isolateCommits.FindStringSubmatch(out); c != nil {
		if n, _ := strconv.Atoi(c[1]); n >= 3 {
			return "2.7 plus " + c[1] + " commits", nil
		}
	}
	return "", fmt.Errorf("version %s.%s lacks the fix for ioi/isolate issue #202", v[1], v[2])
}

func storage(context.Context) (string, error) {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return "", err
	}
	return checkStorage(string(data))
}

func checkStorage(mounts string) (string, error) {
	for line := range strings.Lines(mounts) {
		f := strings.Fields(line)
		if len(f) < 4 || f[1] != boxRoot || f[2] != "tmpfs" {
			continue
		}
		for _, option := range strings.Split(f[3], ",") {
			if strings.HasPrefix(option, "size=") {
				return "tmpfs, " + option, nil
			}
		}
		return "", fmt.Errorf("tmpfs on %s has no size limit", boxRoot)
	}
	return "", fmt.Errorf("%s is not a tmpfs, so programs could fill the disk", boxRoot)
}

// trial runs a real program and checks that memory is reported.
func trial(ctx context.Context, runner *sandbox.Isolate) (string, error) {
	if err := runner.Start(ctx); err != nil {
		return "", err
	}
	res, err := runner.Run(ctx, sandbox.Request{Language: config.Language{
		SourceFile: "input",
		Run:        []string{"/bin/true"},
	}})
	if err != nil {
		return "", err
	}
	if res.Status != sandbox.StatusOK {
		return "", fmt.Errorf("test program ended with %s: %s", res.Status, res.Stderr)
	}
	if res.MemoryKB == nil {
		return "", errors.New("memory use is not reported")
	}
	return "test program ran, memory use is reported", nil
}

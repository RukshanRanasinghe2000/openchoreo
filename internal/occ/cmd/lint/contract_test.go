// Copyright 2025 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package lint_test

// TestCLIContractGolden records the linter's observable behavior as a golden
// file: exit code, stdout and stderr for every documented invocation.
//
// The fixture is inherited verbatim from the toolkit, where the linter shipped
// as its own binary. The point of inheriting it rather than writing a new one is
// that this test is the evidence that moving the linter into occ changed nothing
// a user can see: the same invocations, run against the same fork, must produce
// the same bytes. The fork's golden is the toolkit's minus four scenarios - the
// ones that only existed because the linter used to be the whole `occ` binary -
// and every other scenario is byte-for-byte identical.
//
// Everything a rewrite is expected to change is normalized away: help/usage
// blocks, temp paths, durations, version numbers, and worker counts (which are
// GOMAXPROCS and therefore machine-dependent). Everything else is pinned exactly.
//
//	go test ./internal/occ/cmd/lint/ -update
//
// regenerates cli_contract.golden. Review the diff before committing it: a
// changed exit code or message is a behavior change, not a test update.

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/openchoreo/openchoreo/internal/occ/cmd/config"
	"github.com/openchoreo/openchoreo/internal/occ/testutil"
	"github.com/openchoreo/openchoreo/tools/language-server/lint/templateconfig"
)

var updateGolden = flag.Bool("update", false, "rewrite the CLI contract golden file")

// modulePath is the fork's occ entry point. The linter has no binary of its own;
// it is reached as `occ lint`, so the contract is exercised through this one.
const modulePath = "github.com/openchoreo/openchoreo/cmd/occ"

// versionPackage is linked so the JSON report includes a predictable version.
// internal/version defaults to "not-set", which the version normalizer would not
// mask and which would therefore make the golden depend on how the test binary
// happened to be built.
const versionPackage = "github.com/openchoreo/openchoreo/internal/version.version"

var binPath string

// TestMain builds the occ binary once, so the scenarios exercise the real
// process: entry point, flag parsing, exit codes, and the stdout/stderr split.
// Building here rather than expecting a prebuilt binary keeps the test
// self-contained; the linter's per-process state (color, selected template
// version) also cannot leak between scenarios this way.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "occ-lint-test-")
	if err != nil {
		panic(err)
	}
	binPath = filepath.Join(dir, "occ")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}

	build := exec.Command("go", "build", "-o", binPath, "-ldflags", "-X "+versionPackage+"=1.2.3", modulePath)
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		os.RemoveAll(dir)
		panic(fmt.Sprintf("building occ binary: %v", err))
	}

	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type scenario struct {
	name string
	args []string
}

var (
	durationRe = regexp.MustCompile(`\b\d+(\.\d+)?(ns|µs|ms|s)\b`)
	versionRe  = regexp.MustCompile(`\b\d+\.\d+\.\d+\b`)
	// parallelRe masks the -v worker count, which is GOMAXPROCS and therefore
	// machine-dependent.
	parallelRe = regexp.MustCompile(`(parallel: )\d+`)
	// workersRe masks the "N workers" summary, for the same reason.
	workersRe = regexp.MustCompile(`\(\d+ workers\)`)
)

// usageSentinels mark the start of a trailing usage/help block, which is
// replaced wholesale rather than line by line.
var usageSentinels = []string{
	"\nUsage:",
	"\nusage:",
	"\nUsage of vali:",
	"\nFlags:",
	"\n  occ lint",
	"\n  occ lint",
	"\nOpenChoreo linter",
}

func normalize(s, fixtureDir, configPath string) string {
	// JSON escapes native Windows separators. Normalize only fixture paths,
	// keeping the production output contract and message text unchanged.
	for _, base := range []string{fixtureDir, filepath.ToSlash(fixtureDir)} {
		s = strings.ReplaceAll(s, strings.ReplaceAll(base, `\`, `\\`), "<FIXTURE>")
		s = strings.ReplaceAll(s, base, "<FIXTURE>")
	}
	s = strings.ReplaceAll(s, `<FIXTURE>\\`, "<FIXTURE>/")
	s = strings.ReplaceAll(s, `<FIXTURE>\`, "<FIXTURE>/")
	if configPath != "" {
		s = strings.ReplaceAll(s, strings.ReplaceAll(configPath, `\`, `\\`), "<CONFIG>")
		s = strings.ReplaceAll(s, configPath, "<CONFIG>")
	}
	s = durationRe.ReplaceAllString(s, "<DUR>")
	s = versionRe.ReplaceAllString(s, "<VER>")
	s = parallelRe.ReplaceAllString(s, "${1}<N>")
	s = workersRe.ReplaceAllString(s, "(<N> workers)")
	return trimUsage(s)
}

// trimUsage replaces the trailing usage/help block with a sentinel. Help text is
// expected to change as commands move between binaries; everything before it is
// not.
func trimUsage(s string) string {
	for _, sentinel := range usageSentinels {
		if i := strings.Index(s, sentinel); i >= 0 {
			return s[:i] + "\n<HELP PRINTED>"
		}
	}
	return s
}

// scenarios cover CLI routing, reports, and validation exit codes.
var scenarios = []scenario{
	{name: "lint-clean-file", args: []string{"lint", "{dir}/valid.yaml"}},
	{name: "lint-invalid-file", args: []string{"lint", "{dir}/invalid.yaml"}},
	{name: "lint-json-invalid", args: []string{"lint", "-ojson", "{dir}/invalid.yaml"}},
	{name: "lint-json-clean", args: []string{"lint", "-ojson", "{dir}/valid.yaml"}},
	{name: "lint-batch-brief", args: []string{"lint", "-b", "{dir}"}},
	{name: "lint-recursive-folder", args: []string{"lint", "-recursive", "-p", "1", "{dir}"}},
	{name: "lint-fix", args: []string{"lint", "-fix", "{dir}/typo.yaml"}},
	{name: "removed-dry-run-with-fix", args: []string{"lint", "-fix", "-dry-run", "{dir}/typo.yaml"}},
	{name: "lint-quiet", args: []string{"lint", "-recursive", "-q", "-p", "1", "{dir}"}},
	{name: "lint-verbose", args: []string{"lint", "-recursive", "-v", "-p", "1", "{dir}"}},
	{name: "lint-no-color", args: []string{"lint", "-recursive", "--no-color", "-p", "1", "{dir}"}},
	{name: "lint-explicit-template", args: []string{"lint", "-template-version", "v1.2.0", "{dir}/invalid.yaml"}},
	{name: "lint-long-output-json", args: []string{"lint", "--output", "json", "{dir}/invalid.yaml"}},
	{name: "removed-double-dash-dry-run", args: []string{"lint", "--dry-run", "{dir}/typo.yaml"}},
	{name: "removed-schema-list", args: []string{"lint", "schema", "list"}},
	{name: "removed-schema-select", args: []string{"lint", "schema", "select", "v1.2.0"}},
	{name: "removed-version-subcommand", args: []string{"lint", "version"}},
	{name: "removed-version-flag", args: []string{"lint", "--version"}},
	{name: "removed-single-dash-version-flag", args: []string{"lint", "-version"}},
	{name: "removed-linter-alias", args: []string{"linter", "vali", "{dir}/valid.yaml"}},

	{name: "removed-vali", args: []string{"lint", "vali", "{dir}/valid.yaml"}},
	{name: "removed-validate", args: []string{"lint", "validate", "{dir}/valid.yaml"}},
	{name: "lint-not-a-command", args: []string{"lint", "config"}},
	{name: "lint-renamed-templates", args: []string{"lint", "templates"}},
	{name: "lint-help", args: []string{"lint", "help"}},
	{name: "lint-help-flag", args: []string{"lint", "--help"}},

	// Arity and flag-spelling edges.
	{name: "lint-extra-positional-ignored", args: []string{"lint", "{dir}/invalid.yaml", "ignored"}},
	{name: "lint-long-flag-batch", args: []string{"lint", "--batch", "-p", "1", "{dir}"}},
	{name: "lint-long-flag-parallel", args: []string{"lint", "--parallel", "1", "{dir}/invalid.yaml"}},
	{name: "lint-missing-flag-value", args: []string{"lint", "-p"}},
	{name: "lint-invalid-flag-value", args: []string{"lint", "-p", "abc", "{dir}/valid.yaml"}},
	{name: "lint-unknown-long-flag", args: []string{"lint", "--nope", "{dir}/valid.yaml"}},
	{name: "lint-short-help", args: []string{"lint", "-h"}},

	// Usage errors, all of which must exit 2.
	{name: "usage-missing-path", args: []string{"lint", "--recursive"}},
	{name: "usage-unknown-flag", args: []string{"lint", "-nope", "{dir}/valid.yaml"}},
}

func TestCLIContractGolden(t *testing.T) {
	var sb strings.Builder
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			dir := t.TempDir()
			configPath := filepath.Join(t.TempDir(), "config.json")
			t.Setenv(templateconfig.EnvConfigPath, configPath)

			writeFixture(t, dir, "valid.yaml", validComponent)
			writeFixture(t, dir, "invalid.yaml", invalidComponent)
			writeFixture(t, dir, "typo.yaml", typoComponent)

			args := make([]string, len(sc.args))
			for i, a := range sc.args {
				args[i] = strings.ReplaceAll(a, "{dir}", dir)
			}

			code, stdout, stderr := runCLI(t, args...)

			fmt.Fprintf(&sb, "### %s\n$ occ %s\nexit: %d\n--- stdout ---\n%s\n--- stderr ---\n%s\n",
				sc.name, normalize(strings.Join(args, " "), dir, configPath), code,
				normalize(stdout, dir, configPath), normalize(stderr, dir, configPath))
		})
	}

	goldenPath := "cli_contract.golden"
	if *updateGolden {
		if err := os.WriteFile(goldenPath, []byte(sb.String()), 0o600); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		t.Logf("wrote %s (%d bytes, %d scenarios)", goldenPath, sb.Len(), len(scenarios))
		return
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden (run with -update to create it): %v", err)
	}
	got := sb.String()
	if got != string(want) {
		t.Fatalf("CLI contract changed.\n%s", firstDiff(string(want), got))
	}
	t.Logf("%d scenarios match %s", len(scenarios), goldenPath)
}

// runCLI runs the built occ binary and returns exit code, stdout and stderr.
func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runCLIAt(t, "", authenticatedHome(t), args...)
}

func runCLIAt(t *testing.T, dir, home string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	// Golden contracts use plain markers regardless of the invoking environment.
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "HOME="+home, "USERPROFILE="+home)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("running %s %v: %v", binPath, args, err)
		}
		code = ee.ExitCode()
	}
	return code, out.String(), errBuf.String()
}

func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// firstDiff reports the first differing line plus a little context, so a failure
// points at the behavior that moved rather than dumping the whole file.
func firstDiff(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return fmt.Sprintf("first difference at line %d:\n  golden: %q\n  actual: %q", i+1, w, g)
		}
	}
	return "outputs are equal line by line but differ in length"
}

func authenticatedHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("test-only"))
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteOCConfig(t, home, &config.StoredConfig{
		CurrentContext: "test", ControlPlanes: []config.ControlPlane{{Name: "test", URL: "http://127.0.0.1:1"}}, Credentials: []config.Credential{{Name: "test", Token: token}},
		Contexts: []config.Context{{Name: "test", ControlPlane: "test", Credentials: "test"}},
	})
	return home
}

func TestRemovedDryRunDoesNotWrite(t *testing.T) {
	home := authenticatedHome(t)
	t.Setenv(templateconfig.EnvConfigPath, filepath.Join(t.TempDir(), "config.json"))

	for _, flag := range []string{"-dry-run", "--dry-run"} {
		for _, target := range []string{".", "./typo.yaml"} {
			t.Run(flag+"/"+target, func(t *testing.T) {
				dir := t.TempDir()
				writeFixture(t, dir, "typo.yaml", typoComponent)

				code, stdout, stderr := runCLIAt(t, dir, home, "lint", "--fix", target, flag)
				if code != 2 {
					t.Fatalf("exit %d, want 2\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
				}
				data, err := os.ReadFile(filepath.Join(dir, "typo.yaml"))
				if err != nil {
					t.Fatal(err)
				}
				if string(data) != typoComponent {
					t.Fatal("rejected dry-run invocation modified the source file")
				}
			})
		}
	}
}

// Copyright 2027 The OpenRiti Authors
// SPDX-License-Identifier: Apache-2.0

package lint_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"

	"github.com/openriti-platform/openriti/tools/language-server/lint/templateconfig"
)

func TestFolderReportsUnreadableYAML(t *testing.T) {
	for _, mode := range []string{"batch", "recursive"} {
		for _, scenario := range []struct {
			name, readable string
		}{
			{"only unreadable", ""},
			{"with valid resource", validComponent},
			{"with invalid resource", invalidComponent},
		} {
			t.Run(mode+"/"+scenario.name, func(t *testing.T) {
				root, home := t.TempDir(), authenticatedHome(t)
				t.Setenv(templateconfig.EnvConfigPath, filepath.Join(t.TempDir(), "config.json"))
				folder := root
				if mode == "recursive" {
					folder = filepath.Join(root, "nested")
					require.NoError(t, os.Mkdir(folder, 0o700))
				}
				for _, name := range []string{"a-unreadable.yaml", "z-unreadable.YML"} {
					writeFixture(t, folder, name, validComponent)
					makeYAMLUnreadable(t, filepath.Join(folder, name))
				}
				writeFixture(t, folder, "unrelated.yaml", "apiVersion: v1\nkind: ConfigMap\n")
				if scenario.readable != "" {
					writeFixture(t, folder, "m-readable.yaml", scenario.readable)
				}
				wantFiles := 2
				if scenario.readable != "" {
					wantFiles++
				}
				for _, format := range []string{"text", "json", "yaml"} {
					t.Run(format, func(t *testing.T) {
						args := []string{"lint", "--" + mode, "--run-render-validation=skip", "-o" + format, "."}
						if format == "text" {
							args = append(args, "--verbose")
						}
						code, stdout, stderr := runCLIAt(t, root, home, args...)
						require.Equal(t, 1, code, "stdout: %s\nstderr: %s", stdout, stderr)
						require.NotContains(t, stdout, "unrelated.yaml")
						if format == "text" {
							require.Equal(t, 2, strings.Count(stdout, "[file-read-error]"), stdout)
							require.Contains(t, stdout, "Validation failed:")
							require.Contains(t, stdout, fmt.Sprintf("Validating %d YAML file(s)", wantFiles))
							require.Equal(t, scenario.readable == invalidComponent, strings.Contains(stdout, "[name-invalid]"), stdout)
							return
						}
						require.Empty(t, stderr)
						data := []byte(stdout)
						if format == "yaml" {
							var err error
							data, err = yaml.YAMLToJSON(data)
							require.NoError(t, err)
						}
						var report struct {
							Runs []struct {
								Results []struct {
									RuleID, Level string
									Locations     []struct {
										PhysicalLocation struct{ ArtifactLocation struct{ URI string } }
									}
								}
							}
						}
						require.NoError(t, json.Unmarshal(data, &report))
						require.Len(t, report.Runs, 1)
						var failures []string
						var invalid bool
						for _, finding := range report.Runs[0].Results {
							if finding.RuleID == "file-read-error" {
								require.Equal(t, "error", finding.Level)
								require.Len(t, finding.Locations, 1)
								failures = append(failures, filepath.Base(finding.Locations[0].PhysicalLocation.ArtifactLocation.URI))
							}
							invalid = invalid || finding.RuleID == "name-invalid"
						}
						require.Equal(t, []string{"a-unreadable.yaml", "z-unreadable.YML"}, failures)
						require.Equal(t, scenario.readable == invalidComponent, invalid)
						if format == "json" {
							_, repeated, _ := runCLIAt(t, root, home, args...)
							require.Equal(t, stdout, repeated, "report ordering must be deterministic")
						}
					})
				}
			})
		}
	}
}

func makeYAMLUnreadable(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits do not make Windows files unreadable")
	}
	require.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("current privileges can read files without read permission")
	} else {
		require.True(t, os.IsPermission(err), "expected a permission error: %v", err)
	}
}

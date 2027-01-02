// Copyright 2027 The OpenRiti Authors
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCollectYAMLFilesWithReadErrors(t *testing.T) {
	for _, recursive := range []bool{false, true} {
		t.Run(map[bool]string{false: "batch", true: "recursive"}[recursive], func(t *testing.T) {
			dir := t.TempDir()
			valid := filepath.Join(dir, "component.yaml")
			writeFile(t, valid, openChoreoYAML)
			writeFile(t, filepath.Join(dir, "unrelated.yml"), "apiVersion: v1\nkind: ConfigMap\n")
			blocked := filepath.Join(dir, "blocked.yaml")
			nested := filepath.Join(dir, "nested", "blocked.YML")
			for _, path := range []string{blocked, nested, filepath.Join(dir, "ignored.txt")} {
				// Even unrelated content must be reported if it cannot be read
				// to determine whether it declares a supported API version.
				writeFile(t, path, "apiVersion: v1\nkind: ConfigMap\n")
				makeCandidateUnreadable(t, path)
			}
			files, readErrors, err := CollectYAMLFilesWithReadErrors(dir, recursive)
			require.NoError(t, err)
			require.Equal(t, []string{valid}, files)
			want := []string{blocked}
			if recursive {
				want = append(want, nested)
			}
			require.Len(t, readErrors, len(want))
			for _, path := range want {
				require.Contains(t, readErrors, path)
				require.True(t, os.IsPermission(readErrors[path]), "%s: %v", path, readErrors[path])
				var pathError *os.PathError
				require.ErrorAs(t, readErrors[path], &pathError)
				require.Equal(t, path, pathError.Path)
			}
			legacy, err := CollectYAMLFiles(dir, recursive)
			require.NoError(t, err)
			require.Equal(t, files, legacy, "existing collector must continue ignoring read failures")
		})
	}
}

func TestCollectYAMLFilesWithReadErrorsMissingFolder(t *testing.T) {
	for _, recursive := range []bool{false, true} {
		files, readErrors, err := CollectYAMLFilesWithReadErrors(filepath.Join(t.TempDir(), "missing"), recursive)
		require.Error(t, err)
		require.Empty(t, files)
		require.Empty(t, readErrors)
	}
}

func makeCandidateUnreadable(t *testing.T, path string) {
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

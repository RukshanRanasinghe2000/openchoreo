// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/openriti-platform/openriti/internal/pathutil"
)

// CollectYAMLFiles returns the .yaml/.yml files under folder that declare an
// OpenChoreo apiVersion. When recursive is true it scans every subfolder;
// otherwise it only looks at the files directly inside folder. Unreadable and
// non-OpenChoreo YAML files are ignored.
func CollectYAMLFiles(folder string, recursive bool) ([]string, error) {
	files, _, err := CollectYAMLFilesWithReadErrors(folder, recursive)
	return files, err
}

// CollectYAMLFilesWithReadErrors selects readable OpenRiti and legacy OpenChoreo
// YAML files and reports read failures for .yaml/.yml candidates separately.
// The final error reports a directory discovery failure, as in CollectYAMLFiles.
func CollectYAMLFilesWithReadErrors(folder string, recursive bool) ([]string, map[string]error, error) {
	files, err := collectYAMLCandidates(folder, recursive)
	if err != nil {
		return nil, nil, err
	}
	files, readErrors := filterOpenChoreoFiles(files)
	return files, readErrors, nil
}

func collectYAMLCandidates(folder string, recursive bool) ([]string, error) {
	if folder != "" {
		folder = pathutil.Clean(folder)
	}
	var files []string
	if recursive {
		err := filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".yaml" || ext == ".yml" {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return files, nil
	}

	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	for _, d := range entries {
		if d.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".yaml" || ext == ".yml" {
			files = append(files, filepath.Join(folder, d.Name()))
		}
	}
	return files, nil
}

// filterOpenChoreoFiles keeps only the YAML files whose content declares an
// OpenChoreo apiVersion, returning unreadable candidates and their read errors.
func filterOpenChoreoFiles(files []string) ([]string, map[string]error) {
	kept := files[:0]
	var readErrors map[string]error
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			if readErrors == nil {
				readErrors = make(map[string]error)
			}
			readErrors[f] = err
			continue
		}
		if HasOpenChoreoAPIVersion(data) {
			kept = append(kept, f)
		}
	}
	return kept, readErrors
}

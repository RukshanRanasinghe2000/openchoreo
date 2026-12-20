// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package parser

import "strings"

// OpenChoreoAPIPrefix is the apiVersion group that identifies an OpenChoreo
// YAML document.
const (
	OpenChoreoAPIGroup  = "openchoreo.dev"
	OpenRitiAPIGroup    = "openriti.dev"
	OpenChoreoAPIPrefix = OpenChoreoAPIGroup + "/"
	OpenRitiAPIPrefix   = OpenRitiAPIGroup + "/"
	OpenChoreoV1Alpha1  = OpenChoreoAPIPrefix + "v1alpha1"
	OpenRitiV1Alpha1    = OpenRitiAPIPrefix + "v1alpha1"
)

// PlatformAPIPrefix uses the legacy prefix for legacy documents and the
// current prefix for OpenRiti or new documents without a version yet.
func PlatformAPIPrefix(apiVersion string) string {
	if apiVersion == OpenChoreoAPIGroup || strings.HasPrefix(apiVersion, OpenChoreoAPIPrefix) {
		return OpenChoreoAPIPrefix
	}
	return OpenRitiAPIPrefix
}

// IsOpenChoreoAPIVersion reports whether the given apiVersion value belongs to
// either the OpenRiti or legacy OpenChoreo group, including unsupported versions.
func IsOpenChoreoAPIVersion(apiVersion string) bool {
	group, _, _ := strings.Cut(apiVersion, "/")
	return group == OpenChoreoAPIGroup || group == OpenRitiAPIGroup
}

// SameAPIVersion matches identical versions or the same version across the rename.
func SameAPIVersion(a, b string) bool {
	other := AlternateAPIVersion(a)
	return a == b || (other != "" && other == b)
}

// AlternateAPIVersion returns the same version in the other platform API group.
// An unrelated API group has no alternate version.
func AlternateAPIVersion(apiVersion string) string {
	if version, ok := strings.CutPrefix(apiVersion, OpenRitiAPIPrefix); ok {
		return OpenChoreoAPIPrefix + version
	}
	if version, ok := strings.CutPrefix(apiVersion, OpenChoreoAPIPrefix); ok {
		return OpenRitiAPIPrefix + version
	}
	return ""
}

// HasOpenChoreoAPIVersion reports whether the raw YAML text declares an
// OpenRiti or legacy OpenChoreo apiVersion. Validation
// only runs on files that pass this check; every other YAML file is ignored.
func HasOpenChoreoAPIVersion(data []byte) bool {
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || !strings.HasPrefix(trimmed, "apiVersion:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(trimmed, "apiVersion:"))
		value = strings.Trim(value, `"' `)
		if IsOpenChoreoAPIVersion(value) {
			return true
		}
	}
	return false
}

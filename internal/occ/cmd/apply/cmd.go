// Copyright 2026 The OpenRiti Authors
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/openriti-platform/openriti/internal/occ/auth"
	lintcmd "github.com/openriti-platform/openriti/internal/occ/cmd/lint"
	"github.com/openriti-platform/openriti/internal/occ/resources/client"
	"github.com/openriti-platform/openriti/tools/language-server/lint/parser"
)

func NewApplyCmd(f client.NewClientFunc) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Apply OpenRiti resources by file name or stdin",
		Long: `Apply a configuration file, directory, or standard input to create or update OpenRiti resources.

Examples:
  # Apply a namespace configuration
  occ apply -f namespace.yaml

  # Apply all YAML manifests in a directory
  occ apply -f manifests/

  # Apply resources from standard input
  cat namespace.yaml | occ apply -f -

  # Preview resources that would be created or updated without making changes
  occ apply -f namespace.yaml --dry-run`,
		PreRunE: applyPreflight,
		RunE: func(cmd *cobra.Command, args []string) error {
			filePath, _ := cmd.Flags().GetString("file")
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			cl, err := f()
			if err != nil {
				return err
			}
			return Apply(cl.(*client.Client), Params{
				FilePath: filePath,
				DryRun:   dryRun,
			})
		},
	}
	cmd.Flags().StringP("file", "f", "", "Path to the configuration file or directory to apply, or '-' to read from standard input")
	cmd.Flags().Bool("dry-run", false, "Preview client-side changes without sending requests or performing server-side validation")
	return cmd
}

func applyPreflight(cmd *cobra.Command, args []string) error {
	path, _ := cmd.Flags().GetString("file")
	if path != "" && path != "-" {
		// The local linter supports a single regular file whose API group it
		// recognizes. Apply handles stdin, directories, and the other API groups.
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			if data, err := os.ReadFile(path); err == nil && parser.HasOpenChoreoAPIVersion(data) {
				if err := lintcmd.RunValidate(path); err != nil {
					return err
				}
			}
		}
	}
	return auth.RequireLogin()(cmd, args)
}

// Package cli constructs the memorypackgen command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/arisu-archive/memorypack-go/v2/internal/generator"
)

// NewRootCommand constructs a fresh root Cobra command for memorypackgen.
func NewRootCommand(version string) *cobra.Command {
	var (
		dir    string
		output string
		tags   string
	)
	root := &cobra.Command{
		Use:           "memorypackgen [flags] <Type>...",
		Short:         "Generate MemoryPack codecs for ordinary Go struct types",
		Version:       version,
		Args:          cobra.MinimumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			err := generator.Generate(cmd.Context(), generator.Options{
				Dir:       dir,
				Output:    output,
				Tags:      tags,
				TypeNames: args,
			})
			if errors.Is(err, context.Canceled) && cmd.Context().Err() != nil {
				return nil //nolint:nilerr // User cancellation exits cleanly without an error message.
			}
			if err != nil {
				return fmt.Errorf("generate memorypack codecs: %w", err)
			}
			return nil
		},
	}
	root.Flags().StringVar(&dir, "dir", ".", "Target Go package directory")
	root.Flags().StringVarP(&output, "output", "o", generator.DefaultOutput, "Output Go source file name")
	root.Flags().StringVar(&tags, "tags", "", "Comma-separated build tags passed to go list")
	return root
}

package cli

import (
	"fmt"

	"github.com/jponge/sheaf/internal/bundle"
	"github.com/jponge/sheaf/internal/ops"
	"github.com/spf13/cobra"
)

func addAgentsCommands(root *cobra.Command, d Deps) { root.AddCommand(newAgentsCmd(d)) }

func newAgentsCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "agents",
		Short: "Generate " + bundle.AgentsFileName + " for coding agents",
		Long: "Generate " + bundle.AgentsFileName + " next to sheaf.yaml, describing the bundle's repositories,\n" +
			"layout conventions and sheaf commands for coding agents working across projects.\n" +
			"The file is overwritten on each run; re-run it after adding or removing repositories.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			w, err := openWorkspace(c, d)
			if err != nil {
				return err
			}
			data := ops.GenerateAgentsMD(w.Bundle(), w.Root)
			if err := ops.WriteAgentsMD(w.Root, data); err != nil {
				return fmt.Errorf("writing %s: %w", bundle.AgentsFileName, err)
			}
			fmt.Fprintf(c.OutOrStdout(), "wrote %s\n", bundle.AgentsFileName)
			return nil
		},
	}
}

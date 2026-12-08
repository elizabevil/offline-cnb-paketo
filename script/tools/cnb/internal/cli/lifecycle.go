package cli

import "github.com/spf13/cobra"

// newLifecycleCmd runs one build (lifecycle phases) from env and flags.
// Flag parsing lives in lifecycle_flags.go; env defaults in lifecycle_env.go.
func newLifecycleCmd() *cobra.Command {
	parent := &cobra.Command{Use: "lifecycle", Short: "CNB lifecycle runner"}
	run := &cobra.Command{
		Use:   "run",
		Short: "run detect → analyze → restore → build → export",
	}
	flags := bindLifecycleFlags(run)
	run.RunE = func(*cobra.Command, []string) error {
		cfg, err := flags.resolve()
		if err != nil {
			return failUsage(err)
		}
		if err := cfg.Prepare(); err != nil {
			return failExecution(err)
		}
		if err := cfg.Run(); err != nil {
			return failExecution(err)
		}
		return nil
	}
	parent.AddCommand(run)
	return parent
}

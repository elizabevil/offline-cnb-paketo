package cli

import (
	"os"

	"learn-cnb-paketo/tools/cnb/internal/log"
)

// setupLogger initializes the process logger from --log-level.
func setupLogger(level string) {
	log.SetDefault(log.NewLogger(os.Stderr, level))
}

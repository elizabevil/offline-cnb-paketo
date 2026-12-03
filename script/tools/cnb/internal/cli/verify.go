package cli

import (
	"learn-cnb-paketo/tools/cnb/internal/log"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/materials"
)

// printReport prints the verification report and reports success.
func printReport(rep materials.Report, strict, quiet bool) bool {
	log.Info("verify assets", "platform", rep.Platform)
	for _, r := range rep.Results {
		switch r.Status {
		case materials.StatusOK:
			if !quiet {
				log.Info("asset ok", "ref", r.Ref)
			}
		case materials.StatusUnpinned:
			log.Warn("asset unpinned", "ref", r.Ref, "problems", strings.Join(r.Problems, "; "))
		default:
			log.Error("asset broken", "ref", r.Ref, "problems", strings.Join(r.Problems, "; "))
		}
	}
	if rep.OK(strict) {
		log.Info("verify passed", "unpinned", rep.Unpinned())
		return true
	}
	if rep.Unpinned() > 0 && !strict {
		log.Warn("assets without pinned sha256", "count", rep.Unpinned())
	}
	log.Error("verify failed", "broken", rep.Failures())
	return false
}

// printSuggestions prints sha256 pin suggestions.
func printSuggestions(suggests []materials.Suggestion) bool {
	if len(suggests) == 0 {
		log.Warn("no archives to pin")
		return false
	}
	log.Info("review snippets before writing assets.lock.toml")
	for _, s := range suggests {
		log.Info("sha256 suggestion", "ref", s.Ref, "platform", s.Platform, "sha256", s.SHA256)
	}
	return true
}

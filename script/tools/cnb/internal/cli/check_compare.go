package cli

import (
	"fmt"

	"learn-cnb-paketo/tools/cnb/internal/check"
	"learn-cnb-paketo/tools/cnb/internal/project"
)

// compareProjects cross-checks the image contracts of several projects.
//
// project.Compare has always existed but was never called: two projects could
// declare different components or variants for the same logical component and
// `cnb check` still passed. The comparison needs every project at once, so it
// lives here rather than in the per-project check scope.
//
// The first project is the reference (the producer); the others are compared
// against it.
func compareProjects(reports []check.Report) []check.Finding {
	if len(reports) < 2 {
		return nil
	}
	names := make([]string, 0, len(reports))
	results := make([]project.Result, 0, len(reports))
	for _, r := range reports {
		res := project.Check(r.Project)
		names = append(names, projectLabel(r.Project))
		results = append(results, res)
	}
	var out []check.Finding
	reference := results[0]
	for i := 1; i < len(results); i++ {
		for _, msg := range project.Compare(names[0], reference, names[i], results[i]) {
			out = append(out, check.Finding{
				Scope:   check.ScopeImages,
				Level:   check.LevelError,
				Message: msg,
			})
		}
	}
	return out
}

// projectLabel is the directory name of a project, used in messages.
func projectLabel(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	if path == "" {
		return "?"
	}
	return path
}

// compareScopeSelected reports whether the images scope is among the selected
// ones (the comparison only makes sense together with it).
func compareScopeSelected(scopes []string) bool {
	if len(scopes) == 0 {
		return true
	}
	for _, s := range scopes {
		if s == check.ScopeImages {
			return true
		}
	}
	return false
}

// compareMessage renders a comparison finding for text output.
func compareMessage(f check.Finding) string {
	if f.Path == "" {
		return fmt.Sprintf("[%s] %s", f.Scope, f.Message)
	}
	return fmt.Sprintf("[%s] %s: %s", f.Scope, f.Path, f.Message)
}

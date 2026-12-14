package dockerfile

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// ArgDecl is one ARG declaration in a Dockerfile.
type ArgDecl struct {
	Name string
	// Default is the declared default value (empty when HasDefault is false).
	Default string
	// HasDefault reports whether the ARG declares a default value.
	HasDefault bool
}

// EnvDecl is one NAME=value assignment of an ENV instruction.
type EnvDecl struct {
	Name  string
	Value string
}

// Args is the ARG/ENV surface of one Dockerfile.
//
// Multi-stage files are treated as a union: a --build-arg reaches every stage
// that declares the ARG, so the required key set is the union of declarations.
type Args struct {
	Args map[string]ArgDecl
	Envs map[string]EnvDecl
}

// envBuiltins are variables every image has, so an ENV may reference them
// without a matching ARG (PRT-004 section 5.1.3, rule R1).
var envBuiltins = map[string]bool{
	"HOME": true, "HOSTNAME": true, "PATH": true, "PWD": true,
	"SHELL": true, "TERM": true, "USER": true,
}

// EnvRenames is the ARG -> ENV rename registry of PRT-004 section 5.1.3, rule
// R3: when the runtime variable is named differently from the build arg, the
// pair must be registered here instead of being inferred by reading the
// Dockerfile.
var EnvRenames = map[string]string{
	"CNB_TARGET_LIBC": "TARGET_LIBC",
}

// Prefixes of ArgFinding.Field, matching the pipeline.toml field names.
const (
	fieldBuildArgs = "build_args."
	fieldEnv       = "env."
)

// ArgFinding reports one build-arg or ENV-to-ARG inconsistency.
type ArgFinding struct {
	// Stage labels the finding (the pipeline stage name).
	Stage string
	// Field is the config field at fault, e.g. "build_args.UV_VERSION".
	Field string
	// Reason explains what is wrong and what to do instead.
	Reason string
}

// Describe renders a finding for CLI output.
func (f ArgFinding) Describe() string {
	if f.Field == "" {
		return f.Reason
	}
	return f.Field + ": " + f.Reason
}

// dockerfileVar renders the Dockerfile syntax for referencing an ARG/ENV
// value: ${NAME}.
func dockerfileVar(name string) string { return "${" + name + "}" }

// ParseArgs reads the ARG and ENV surface of a Dockerfile.
func ParseArgs(path string) (Args, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Args{}, err
	}
	return parseArgs(string(data)), nil
}

// parseArgs parses ARG/ENV instructions, joining continuation lines.
func parseArgs(text string) Args {
	out := Args{Args: map[string]ArgDecl{}, Envs: map[string]EnvDecl{}}
	for _, line := range logicalLines(text) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "ARG":
			for _, d := range argDecls(fields[1:]) {
				// A later declaration wins, mirroring Docker scoping.
				out.Args[d.name] = ArgDecl{Name: d.name, Default: d.value, HasDefault: d.hasDeft}
			}
		case "ENV":
			for name, value := range envPairs(strings.Join(fields[1:], " ")) {
				out.Envs[name] = EnvDecl{Name: name, Value: value}
			}
		}
	}
	return out
}

// argDecl is one (name, default) pair of an ARG instruction.
type argDecl struct {
	name    string
	value   string
	hasDeft bool
}

// argDecls yields the declarations of an ARG instruction.
func argDecls(fields []string) []argDecl {
	out := make([]argDecl, 0, len(fields))
	for _, f := range fields {
		name, value, has := strings.Cut(f, "=")
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		out = append(out, argDecl{name: name, value: strings.Trim(value, `"`), hasDeft: has})
	}
	return out
}

// envPairs parses the argument list of an ENV instruction. Both the modern
// "NAME=value NAME2=value2" form and the legacy "NAME value with spaces" form
// are supported; quoted values keep their spaces.
func envPairs(rest string) map[string]string {
	out := map[string]string{}
	toks := tokenize(rest)
	if len(toks) == 0 {
		return out
	}
	if !strings.Contains(toks[0], "=") {
		if len(toks) >= 2 {
			out[toks[0]] = strings.Join(toks[1:], " ")
		}
		return out
	}
	for _, tok := range toks {
		if name, value, ok := strings.Cut(tok, "="); ok && name != "" {
			out[name] = value
		}
	}
	return out
}

// tokenize splits on blanks that are outside double quotes and drops the
// quotes. Backslash escapes are kept inside quotes only.
func tokenize(s string) []string {
	var out []string
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			inQuote = !inQuote
		case c == '\\' && inQuote && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case (c == ' ' || c == '\t') && !inQuote:
			if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
		default:
			b.WriteByte(c)
		}
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

// logicalLines joins backslash continuations and drops comment lines.
func logicalLines(text string) []string {
	var out []string
	var cur strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if rest, ok := strings.CutSuffix(trimmed, "\\"); ok {
			cur.WriteString(rest)
			cur.WriteString(" ")
			continue
		}
		cur.WriteString(trimmed)
		if v := strings.TrimSpace(cur.String()); v != "" {
			out = append(out, v)
		}
		cur.Reset()
	}
	if v := strings.TrimSpace(cur.String()); v != "" {
		out = append(out, v)
	}
	return out
}

// ValidateBuildArgs compares a stage's build args with the ARG declarations of
// the Dockerfile it builds (PRT-004 section 5.1.2, rules 1, 2 and 4):
//
//  1. every passed key must be declared as ARG, otherwise the container runtime
//     silently ignores the value;
//  2. every ARG without a default must be passed;
//  4. every passed value must be derived from a placeholder, never a literal.
func (df Args) ValidateBuildArgs(buildArgs map[string]string) []ArgFinding {
	var out []ArgFinding
	for _, name := range slices.Sorted(maps.Keys(buildArgs)) {
		value := buildArgs[name]
		if _, ok := df.Args[name]; !ok {
			out = append(out, ArgFinding{
				Field:  fieldBuildArgs + name,
				Reason: "the Dockerfile declares no ARG with this name, so the container runtime would ignore the value",
			})
		}
		if !strings.Contains(value, "${") {
			out = append(out, ArgFinding{
				Field:  fieldBuildArgs + name,
				Reason: fmt.Sprintf("value %q is a literal; derive it from a placeholder (${asset.*} / ${target.*} / ${variant.*} / ${output.*})", value),
			})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(df.Args)) {
		if df.Args[name].HasDefault {
			continue
		}
		if _, ok := buildArgs[name]; ok {
			continue
		}
		out = append(out, ArgFinding{
			Field:  fieldBuildArgs + name,
			Reason: "the Dockerfile declares this ARG without a default, but the stage does not pass it",
		})
	}
	return out
}

// ValidateEnv verifies PRT-004 section 5.1.3 rules R1-R3 for the ENV
// instructions of a Dockerfile:
//
//	R1  every ${VAR} reference resolves to an ARG, an earlier ENV or a builtin;
//	R2  an ENV that shadows an ARG name must be written as ${NAME};
//	R3  an ENV that renames an ARG must be registered in EnvRenames.
func (df Args) ValidateEnv() []ArgFinding {
	var out []ArgFinding
	for _, name := range slices.Sorted(maps.Keys(df.Envs)) {
		decl := df.Envs[name]
		refs := referencedVars(decl.Value)
		for _, ref := range refs {
			if _, ok := df.Args[ref]; ok {
				continue
			}
			if _, ok := df.Envs[ref]; ok {
				continue
			}
			if envBuiltins[ref] {
				continue
			}
			out = append(out, ArgFinding{
				Field:  fieldEnv + name,
				Reason: fmt.Sprintf("references ${%s}, which is neither an ARG in this Dockerfile nor a Docker builtin", ref),
			})
		}
		// R3: a single reference to a differently named ARG is a rename.
		if len(refs) == 1 && refs[0] != name {
			if _, isArg := df.Args[refs[0]]; !isArg {
				continue // not a rename of an ARG; R1 already covered the reference
			}
			if registered, ok := EnvRenames[name]; ok && registered == refs[0] {
				continue
			}
			out = append(out, ArgFinding{
				Field:  fieldEnv + name,
				Reason: "renames ARG " + refs[0] + "; register the mapping in the ENV mapping table (PRT-004 section 5.1.3, rule R3)",
			})
			continue
		}
		// R2: an ENV that shadows an ARG name must transport it verbatim.
		if _, ok := df.Args[name]; !ok {
			continue // class 2: image capability, unrelated to ARG
		}
		if decl.Value == dockerfileVar(name) {
			continue
		}
		out = append(out, ArgFinding{
			Field:  fieldEnv + name,
			Reason: "shadows ARG " + name + " but is not written as " + dockerfileVar(name) + "; a literal duplicates the ARG default",
		})
	}
	return out
}

// referencedVars returns the ${VAR} / $VAR names referenced by a value.
func referencedVars(value string) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i < len(value); i++ {
		if value[i] != '$' {
			continue
		}
		var name string
		if i+1 < len(value) && value[i+1] == '{' {
			end := strings.IndexByte(value[i+2:], '}')
			if end < 0 {
				continue
			}
			name = value[i+2 : i+2+end]
			i += 2 + end
		} else {
			j := i + 1
			for j < len(value) && (isNameByte(value[j])) {
				j++
			}
			name = value[i+1 : j]
			i = j - 1
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// isNameByte reports whether b may appear in a variable name.
func isNameByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

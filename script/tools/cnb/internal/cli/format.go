package cli

import (
	"fmt"
	"learn-cnb-paketo/tools/cnb/internal/jsonx"

	"gopkg.in/yaml.v3"
)

const formatYAML = "yaml"

func formatStruct(v any, format string) (string, error) {
	switch format {
	case formatJSON:
		b, err := jsonx.MarshalIndent(v, "", "  ")
		if err != nil {
			return "", err
		}
		return string(b) + "\n", nil
	case formatYAML, "":
		b, err := yaml.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(b), nil
	default:
		return "", fmt.Errorf("unsupported format %q (yaml|json)", format)
	}
}

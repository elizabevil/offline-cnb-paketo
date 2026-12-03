package cli

import (
	"encoding/json"
	"fmt"

	"github.com/pkg/errors"

	"bksmartpacker/pkg/smartpkg"
)

// Inspect 输出 s-mart 包的结构摘要。
func Inspect(path string) error {
	rep, err := smartpkg.Inspect(path)
	if err != nil {
		return errors.Wrap(err, "inspect s-mart package")
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

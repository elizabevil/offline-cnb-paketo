package plan

import (
	"fmt"
	"os"
	"strings"
)

// Validate 在真正执行前检查计划中的输入路径与结构。
func (p BuildPlan) Validate() error {
	if strings.TrimSpace(p.Src) == "" {
		return fmt.Errorf("src is required")
	}
	info, err := os.Stat(p.Src)
	if err != nil {
		return fmt.Errorf("src %s: %w", p.Src, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("src %s is not a directory", p.Src)
	}
	if strings.TrimSpace(p.Dest) == "" {
		return fmt.Errorf("dest is required")
	}
	if info, err := os.Stat(p.Dest); err == nil && info.IsDir() {
		return fmt.Errorf("dest %s is a directory", p.Dest)
	}
	if p.PackagingVersion != PackagingVersionV1 && p.PackagingVersion != PackagingVersionV2 {
		return fmt.Errorf("unsupported packaging version %q", p.PackagingVersion)
	}
	if strings.TrimSpace(p.AppCode) == "" {
		return fmt.Errorf("app code is required")
	}
	if len(p.Steps) == 0 && len(p.Groups) == 0 {
		return fmt.Errorf("build plan has no modules")
	}
	for _, step := range p.Steps {
		if err := validateModule("module "+step.ModuleName, step.Src, step.ModuleName, step.AppCode); err != nil {
			return err
		}
	}
	for _, group := range p.Groups {
		if err := validateModule("group "+group.ModuleName, group.Src, group.ModuleName, group.AppCode); err != nil {
			return err
		}
	}
	return nil
}

func validateModule(label, src, module, appCode string) error {
	if strings.TrimSpace(module) == "" {
		return fmt.Errorf("%s: module name is required", label)
	}
	if strings.TrimSpace(appCode) == "" {
		return fmt.Errorf("%s: app code is required", label)
	}
	if strings.TrimSpace(src) == "" {
		return fmt.Errorf("%s: source is required", label)
	}
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("%s source %s: %w", label, src, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s source %s is not a directory", label, src)
	}
	return nil
}

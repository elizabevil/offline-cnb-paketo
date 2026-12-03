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
		if err := step.Validate(); err != nil {
			return err
		}
	}
	for _, group := range p.Groups {
		if err := group.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate 检查 v1 模块的源目录与标识。
func (s *ModuleBuildStep) Validate() error {
	if s == nil {
		return fmt.Errorf("module step is nil")
	}
	if strings.TrimSpace(s.ModuleName) == "" {
		return fmt.Errorf("module step: module name is required")
	}
	if strings.TrimSpace(s.AppCode) == "" {
		return fmt.Errorf("module step %s: app code is required", s.ModuleName)
	}
	if strings.TrimSpace(s.Src) == "" {
		return fmt.Errorf("module %s: source is required", s.ModuleName)
	}
	info, err := os.Stat(s.Src)
	if err != nil {
		return fmt.Errorf("module %s source %s: %w", s.ModuleName, s.Src, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("module %s source %s is not a directory", s.ModuleName, s.Src)
	}
	return nil
}

// Validate 检查 v2 构建组的源目录与标识。
func (g *ModuleBuildGroup) Validate() error {
	if g == nil {
		return fmt.Errorf("module group is nil")
	}
	if strings.TrimSpace(g.ModuleName) == "" {
		return fmt.Errorf("module group: module name is required")
	}
	if strings.TrimSpace(g.AppCode) == "" {
		return fmt.Errorf("module group %s: app code is required", g.ModuleName)
	}
	if strings.TrimSpace(g.Src) == "" {
		return fmt.Errorf("module group %s: source is required", g.ModuleName)
	}
	info, err := os.Stat(g.Src)
	if err != nil {
		return fmt.Errorf("module group %s source %s: %w", g.ModuleName, g.Src, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("module group %s source %s is not a directory", g.ModuleName, g.Src)
	}
	return nil
}

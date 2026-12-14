package lifecycle

import (
	"slices"
	"strings"
	"testing"
)

func baseConfig() Config {
	return Config{
		Paths: Paths{Layers: "/layers", App: "/app", Platform: "/platform"},
		Build: BuildInput{Order: "/cnb/order.toml"},
		Bins:  Bins{Detector: "detector", Builder: "builder", Analyzer: "analyzer", Restorer: "restorer", Exporter: "exporter"},
		Export: ExportTarget{
			OutputImage: "example/app:1",
			Mode:        ExportLayout,
		},
	}
}

func TestDetectArgsUsesGeneratedOrder(t *testing.T) {
	c := baseConfig()
	c.Build.Required = "paketo-buildpacks/go"
	got := c.detectArgs()
	want := []string{"-layers=/layers", "-app=/app", "-platform=/platform", "-order=/layers/order.toml"}
	if !slices.Equal(got, want) {
		t.Errorf("detectArgs = %v, want %v", got, want)
	}
}

func TestAnalyzeArgsLayoutMode(t *testing.T) {
	c := baseConfig()
	got := c.analyzeArgs()
	want := []string{"-layers=/layers", "-layout", "-layout-dir=/layers/oci", "example/app:1"}
	if !slices.Equal(got, want) {
		t.Errorf("analyzeArgs = %v, want %v", got, want)
	}
}

func TestAnalyzeArgsDaemonMode(t *testing.T) {
	c := baseConfig()
	c.Export.Mode = ExportDaemon
	c.Export.RunImage = "example/run:1"
	got := c.analyzeArgs()
	want := []string{"-layers=/layers", "-run-image=example/run:1", "-daemon", "example/app:1"}
	if !slices.Equal(got, want) {
		t.Errorf("analyzeArgs = %v, want %v", got, want)
	}
}

func TestExportArgsPerMode(t *testing.T) {
	cases := []struct {
		mode ExportMode
		want []string
	}{
		{ExportLayout, []string{"-layers=/layers", "-app=/app", "-layout", "-layout-dir=/layers/oci", "example/app:1"}},
		{ExportDaemon, []string{"-layers=/layers", "-app=/app", "-daemon", "-run-image=example/run:1", "example/app:1"}},
	}
	for _, c := range cases {
		cfg := baseConfig()
		cfg.Export.Mode = c.mode
		cfg.Export.RunImage = "example/run:1"
		if got := cfg.exportArgs(); !slices.Equal(got, c.want) {
			t.Errorf("mode %s: exportArgs = %v, want %v", c.mode, got, c.want)
		}
	}
}

func TestExportNoneAddsNoMode(t *testing.T) {
	c := baseConfig()
	c.Export.Mode = ExportNone
	got := c.exportArgs()
	want := []string{"-layers=/layers", "-app=/app", "example/app:1"}
	if !slices.Equal(got, want) {
		t.Errorf("exportArgs = %v, want %v", got, want)
	}
}

func TestRestoreArgs(t *testing.T) {
	c := baseConfig()
	got := c.restoreArgs()
	want := []string{"-layers=/layers", "-group=/layers/group.toml"}
	if !slices.Equal(got, want) {
		t.Errorf("restoreArgs = %v, want %v", got, want)
	}
}

// 缓存目录只认平台注入：cnb 不替平台约定缓存挂在哪。
func TestNoCacheDirWithoutPlatformInjection(t *testing.T) {
	c := baseConfig()
	if got := c.cacheDir(); got != "" {
		t.Errorf("cacheDir = %q, want 空（未注入 CNB_CACHE_DIR）", got)
	}
	for _, arg := range c.exportArgs() {
		if strings.HasPrefix(arg, "-cache-dir") {
			t.Errorf("未注入缓存目录时不该出现 %s", arg)
		}
	}
}

func TestRestoreArgsHonoursPlatformCacheDir(t *testing.T) {
	c := baseConfig()
	c.Export.CacheDir = "/mnt/cache"
	got := c.restoreArgs()
	want := []string{"-layers=/layers", "-cache-dir=/mnt/cache", "-group=/layers/group.toml"}
	if !slices.Equal(got, want) {
		t.Errorf("restoreArgs = %v, want %v", got, want)
	}
}

// 顺序必须与官方一致：detect → analyze → restore → build → export。
// restore 在 build 之前，buildpack 才能看到已恢复的 cache=true 层。
func TestPhaseOrderPutsRestoreBeforeBuild(t *testing.T) {
	c := baseConfig()
	c.Export.RunImage = "example/run:1"
	phases := c.Phases()
	names := make([]string, 0, len(phases))
	for _, p := range phases {
		names = append(names, p.Name)
	}
	want := []string{PhaseDetect, PhaseAnalyze, PhaseRestore, PhaseBuild, PhaseExport}
	if !slices.Equal(names, want) {
		t.Errorf("phase order = %v, want %v", names, want)
	}
}

func TestPhaseOrderSkipsRestoreWithoutBin(t *testing.T) {
	c := baseConfig()
	c.Bins.Restorer = ""
	names := make([]string, 0, 4)
	for _, p := range c.Phases() {
		names = append(names, p.Name)
	}
	if slices.Contains(names, PhaseRestore) {
		t.Errorf("restore 不应在 Restorer 为空时执行: %v", names)
	}
}

// 导出方式在构造处补全：空值不再被 usesLayout 隐式解释成 layout。
func TestSetDefaultsFillsExportMode(t *testing.T) {
	var c Config
	c.SetDefaults()
	if c.Export.Mode != ExportLayout {
		t.Errorf("Mode = %q, want %q", c.Export.Mode, ExportLayout)
	}
	if !c.usesLayout() {
		t.Error("补全后应走 layout")
	}
	// 幂等：显式值不被覆盖
	c.Export.Mode = ExportDaemon
	c.SetDefaults()
	if c.Export.Mode != ExportDaemon {
		t.Errorf("Mode = %q, want %q（显式值不应被覆盖）", c.Export.Mode, ExportDaemon)
	}
}

// 空导出方式不再被当成 layout：Validate 直接报错，不静默。
func TestEmptyExportModeIsRejected(t *testing.T) {
	if err := (ExportTarget{}).Validate(); err == nil {
		t.Fatal("空导出方式应报错")
	}
}

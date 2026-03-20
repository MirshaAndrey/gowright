package gowright

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// ============================================================================
// Configuration — gowright.config.yaml
// ============================================================================

// Config is the root configuration structure.
// Load it with LoadConfig("gowright.config.yaml").
//
// Example gowright.config.yaml:
//
//	browser:
//	  headless: true
//	  slow_mo_ms: 0
//	  timeout_s: 30
//	  args:
//	    - "--window-size=1280,800"
//
//	base_url: "https://staging.example.com"
//
//	retries: 2
//
//	screenshots:
//	  on_failure: true
//	  dir: "testdata/screenshots"
//
//	snapshots:
//	  dir: "testdata/snapshots"
//	  threshold: 0.1
//
//	reporters:
//	  html:
//	    enabled: true
//	    output: "testdata/report.html"
//	    title:  "E2E Test Report"
//	  allure:
//	    enabled: false
//	    output_dir: "allure-results"
type Config struct {
	// Browser controls the browser launch options.
	Browser BrowserConfig `yaml:"browser"`

	// BaseURL is prepended to relative Goto() calls when set.
	BaseURL string `yaml:"base_url"`

	// Retries is the global default number of retry attempts for flaky tests.
	Retries int `yaml:"retries"`

	// Screenshots controls automatic screenshot behaviour.
	Screenshots ScreenshotConfig `yaml:"screenshots"`

	// Snapshots controls visual snapshot testing defaults.
	Snapshots SnapshotConfig `yaml:"snapshots"`

	// Reporters configures test result reporters.
	Reporters ReportersConfig `yaml:"reporters"`
}

// BrowserConfig mirrors LaunchOptions in declarative form.
type BrowserConfig struct {
	Headless  bool     `yaml:"headless"`
	SlowMoMs  int      `yaml:"slow_mo_ms"`
	TimeoutS  int      `yaml:"timeout_s"`
	Args      []string `yaml:"args"`
}

// ScreenshotConfig controls screenshot behaviour.
type ScreenshotConfig struct {
	OnFailure bool   `yaml:"on_failure"`
	Dir       string `yaml:"dir"`
}

// SnapshotConfig controls visual snapshot defaults.
type SnapshotConfig struct {
	Dir       string  `yaml:"dir"`
	Threshold float64 `yaml:"threshold"`
}

// ReportersConfig lists all reporter configurations.
type ReportersConfig struct {
	HTML   HTMLReporterConfig   `yaml:"html"`
	Allure AllureReporterConfig `yaml:"allure"`
}

// HTMLReporterConfig configures the HTML reporter.
type HTMLReporterConfig struct {
	Enabled bool   `yaml:"enabled"`
	Output  string `yaml:"output"`
	Title   string `yaml:"title"`
}

// AllureReporterConfig configures the Allure reporter.
type AllureReporterConfig struct {
	Enabled   bool   `yaml:"enabled"`
	OutputDir string `yaml:"output_dir"`
}

// defaults fills zero-value fields with sensible defaults.
func (c *Config) defaults() {
	if c.Browser.TimeoutS == 0 {
		c.Browser.TimeoutS = 30
	}
	if !c.Browser.Headless {
		// yaml zero value for bool is false; treat it as "not set" and
		// default to headless=true ONLY if the entire browser block was omitted.
		// Since YAML parses false explicitly, we leave it as-is.
	}
	if c.Screenshots.Dir == "" {
		c.Screenshots.Dir = "testdata/screenshots"
	}
	if c.Snapshots.Dir == "" {
		c.Snapshots.Dir = "testdata/snapshots"
	}
	if c.Snapshots.Threshold == 0 {
		c.Snapshots.Threshold = 0.1
	}
	if c.Reporters.HTML.Output == "" {
		c.Reporters.HTML.Output = "testdata/report.html"
	}
	if c.Reporters.HTML.Title == "" {
		c.Reporters.HTML.Title = "gowright Test Report"
	}
	if c.Reporters.Allure.OutputDir == "" {
		c.Reporters.Allure.OutputDir = "allure-results"
	}
}

// LoadConfig reads and parses a YAML config file.
// If path is empty, it tries "gowright.config.yaml" in the working directory.
// Missing file is not an error — a default Config is returned.
//
//	cfg, err := gowright.LoadConfig("")
//	cfg, err := gowright.LoadConfig("ci/gowright.config.yaml")
func LoadConfig(path string) (*Config, error) {
	if path == "" {
		path = "gowright.config.yaml"
	}

	cfg := &Config{}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		cfg.defaults()
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gowright: LoadConfig: read %q: %w", path, err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("gowright: LoadConfig: parse %q: %w", path, err)
	}

	cfg.defaults()
	return cfg, nil
}

// ToLaunchOptions converts the browser section to a LaunchOptions struct.
func (c *Config) ToLaunchOptions() LaunchOptions {
	timeout := time.Duration(c.Browser.TimeoutS) * time.Second
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	return LaunchOptions{
		Headless: c.Browser.Headless,
		SlowMo:   time.Duration(c.Browser.SlowMoMs) * time.Millisecond,
		Timeout:  timeout,
		Args:     c.Browser.Args,
	}
}

// ToTestOptions converts the config to a TestOptions struct for Suite.
func (c *Config) ToTestOptions() TestOptions {
	return TestOptions{
		Headless:            c.Browser.Headless,
		Timeout:             time.Duration(c.Browser.TimeoutS) * time.Second,
		SlowMo:              time.Duration(c.Browser.SlowMoMs) * time.Millisecond,
		ScreenshotOnFailure: c.Screenshots.OnFailure,
		ScreenshotDir:       c.Screenshots.Dir,
	}
}

// NewSuiteFromConfig creates a Suite pre-configured from a config file.
//
//	cfg, _ := gowright.LoadConfig("")
//	suite := gowright.NewSuiteFromConfig(cfg)
func NewSuiteFromConfig(cfg *Config) *Suite {
	return NewSuite(cfg.ToTestOptions())
}

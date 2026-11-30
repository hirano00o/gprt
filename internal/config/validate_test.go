package config

import (
	"strings"
	"testing"
	"time"
)

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(c *Config)
		wantErr string // substring expected in the error, "" means no error
	}{
		{"valid default", func(c *Config) {}, ""},
		{"invalid icons", func(c *Config) { c.Icons = "emoji" }, "icons:"},
		{"unknown image protocol", func(c *Config) { c.ImageProtocol = "sixel" }, "image_protocol:"},
		{"image protocol auto", func(c *Config) { c.ImageProtocol = "auto" }, ""},
		{"image protocol kitty", func(c *Config) { c.ImageProtocol = "kitty" }, ""},
		{"image protocol none", func(c *Config) { c.ImageProtocol = "none" }, ""},
		{"empty image protocol means auto", func(c *Config) { c.ImageProtocol = "" }, ""},
		{"diff layout unified", func(c *Config) { c.Diff.Layout = "unified" }, ""},
		{"diff layout split", func(c *Config) { c.Diff.Layout = "split" }, ""},
		{"empty diff layout means unified", func(c *Config) { c.Diff.Layout = "" }, ""},
		{"unknown diff layout", func(c *Config) { c.Diff.Layout = "side-by-side" }, "diff.layout:"},
		{"invalid list state", func(c *Config) { c.List.State = "draft" }, "list.state:"},
		{"refresh interval too short", func(c *Config) { c.RefreshInterval = 29 * time.Second }, "refresh_interval:"},
		{"refresh interval exactly minimum is valid", func(c *Config) { c.RefreshInterval = 30 * time.Second }, ""},
		{"tab width too small", func(c *Config) { c.TabWidth = 0 }, "tab_width:"},
		{"tab width too large", func(c *Config) { c.TabWidth = 17 }, "tab_width:"},
		{"tab width boundaries are valid", func(c *Config) { c.TabWidth = 1 }, ""},
		{"cache memory_mb zero", func(c *Config) { c.Cache.MemoryMB = 0 }, "cache.memory_mb:"},
		{"cache memory_mb negative", func(c *Config) { c.Cache.MemoryMB = -1 }, "cache.memory_mb:"},
		{"cache memory_mb too large", func(c *Config) { c.Cache.MemoryMB = 1048577 }, "cache.memory_mb:"},
		{"cache memory_mb bounds are valid", func(c *Config) { c.Cache.MemoryMB = 1048576 }, ""},
		{"cache memory_mb minimum is valid", func(c *Config) { c.Cache.MemoryMB = 1 }, ""},
		{"cache disk_mb zero", func(c *Config) { c.Cache.DiskMB = 0 }, "cache.disk_mb:"},
		{"cache disk_mb negative", func(c *Config) { c.Cache.DiskMB = -1 }, "cache.disk_mb:"},
		{"cache disk_mb too large", func(c *Config) { c.Cache.DiskMB = 1048577 }, "cache.disk_mb:"},
		{"cache disk_mb bounds are valid", func(c *Config) { c.Cache.DiskMB = 1048576 }, ""},
		{"cache max_age_days zero", func(c *Config) { c.Cache.MaxAgeDays = 0 }, "cache.max_age_days:"},
		{"cache max_age_days negative", func(c *Config) { c.Cache.MaxAgeDays = -1 }, "cache.max_age_days:"},
		{"cache max_age_days too large", func(c *Config) { c.Cache.MaxAgeDays = 36501 }, "cache.max_age_days:"},
		{"cache max_age_days bounds are valid", func(c *Config) { c.Cache.MaxAgeDays = 36500 }, ""},
		{
			"section missing name",
			func(c *Config) { c.List.Sections = []Section{{Name: "", Query: "is:open"}} },
			"list.sections[0]",
		},
		{
			"section missing query",
			func(c *Config) { c.List.Sections = []Section{{Name: "Backend", Query: ""}} },
			"list.sections[0]",
		},
		{
			"section valid",
			func(c *Config) { c.List.Sections = []Section{{Name: "Backend", Query: "org:acme"}} },
			"",
		},
		{
			"key with empty sequence",
			func(c *Config) { c.Keys = map[string]string{"list.filter": ""} },
			"keys[list.filter]",
		},
		{
			"key with non-empty sequence is valid",
			func(c *Config) { c.Keys = map[string]string{"list.filter": "/"} },
			"",
		},
		{
			"unknown highlight style",
			func(c *Config) { c.HighlightStyle = "not-a-real-chroma-style" },
			"is not a chroma style name",
		},
		{
			"known highlight style is valid",
			func(c *Config) { c.HighlightStyle = "monokai" },
			"",
		},
		{
			"empty highlight style is valid (theme.SetHighlightStyle treats it as \"use the default\")",
			func(c *Config) { c.HighlightStyle = "" },
			"",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := Default()
			tc.mutate(&c)
			err := c.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() = nil, want error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Validate() = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

// TestConfig_Validate_HighlightStyleErrorMentionsExamples guards against
// the highlight_style error regressing to a bare "unknown style %q" with no
// pointer to where a valid name actually comes from (M2 review round 3,
// item 27): a user hitting this at startup has no obvious way to discover
// chroma's own style names otherwise.
func TestConfig_Validate_HighlightStyleErrorMentionsExamples(t *testing.T) {
	c := Default()
	c.HighlightStyle = "not-a-real-chroma-style"

	err := c.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want error")
	}
	for _, want := range []string{"chroma", "github-dark", "monokai", "dracula"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error %q does not mention %q", err.Error(), want)
		}
	}
}

func TestConfig_Validate_MultipleProblemsJoined(t *testing.T) {
	c := Default()
	c.Icons = "emoji"
	c.TabWidth = 99

	err := c.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want error")
	}
	for _, want := range []string{"icons:", "tab_width:"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error %q does not contain %q", err.Error(), want)
		}
	}
}

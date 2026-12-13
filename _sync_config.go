package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
)

// Plot is one desktop group. Its rectangle is stored relative to the
// monitor it lives on, so plots survive monitor re-arrangement.
// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

type Plot struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Color      string   `json:"color"`   // #RRGGBB
	Opacity    int      `json:"opacity"` // 0-100, background opacity
	Monitor    string   `json:"monitor"` // device name, e.g. \\.\DISPLAY1
	X          int      `json:"x"`       // physical px, relative to monitor top-left
	Y          int      `json:"y"`
	W          int      `json:"w"`
	H          int      `json:"h"`
	Items      []string `json:"items,omitempty"` // legacy single list; migrated into Tabs
	Tabs       []*Tab   `json:"tabs"`
	ActiveTab  int      `json:"activeTab"`
	Collapsed  bool     `json:"collapsed"`            // rolled up to the title bar
	Scroll     int      `json:"scroll"`               // first visible row when the plot scrolls
	Folder     string   `json:"folder,omitempty"`     // live folder: show this folder's contents
	FolderSort string   `json:"folderSort,omitempty"` // "name" (default), "date", "type", "size"
	IconSize   int      `json:"iconSize,omitempty"`   // live folder icon size in px at 100% (0 = same as the desktop)
	Locked     bool     `json:"locked,omitempty"`     // can't be moved, resized, merged or split
	SortBy     string   `json:"sortBy,omitempty"`     // keep icons sorted: SortManual (""), SortName, SortDate, SortType, SortSize
	TitleColor string   `json:"titleColor,omitempty"` // "" = Appearance setting, "auto" = best contrast, or #RRGGBB
	Background string   `json:"background,omitempty"` // image file shown behind the icons
	BgFit      string   `json:"bgFit,omitempty"`      // BgFill (""), BgFit, BgStretch, BgTile
	BgOpacity  int      `json:"bgOpacity,omitempty"`  // 10-100 (0 = 100)
}

type Config struct {
	Version            int      `json:"version"`
	Plots              []*Plot  `json:"plots"`
	InboxPlot          string   `json:"inboxPlot"` // plot that receives new items
	DoubleClickHide    bool     `json:"doubleClickHide"`
	StartWithWindows   bool     `json:"startWithWindows"`
	MoveDownloads      bool     `json:"moveDownloads"`
	DownloadsDir       string   `json:"downloadsDir"`
	ManageDesktopFlags bool     `json:"manageDesktopFlags"` // keep auto-arrange / align-to-grid off
	IconOffsetX        int      `json:"iconOffsetX"`
	IconOffsetY        int      `json:"iconOffsetY"`
	TitleSize          int      `json:"titleSize"` // title font size in pt
	TitleFont          string   `json:"titleFont"` // font display name ("" = Segoe UI Semibold)
	TitleColor         string   `json:"titleColor"`
	TitleAuto          bool     `json:"titleAuto"`   // title text picks black or white for contrast
	HeaderStyle        int      `json:"headerStyle"` // HeaderShade, HeaderSame, HeaderCustom, HeaderNone
	HeaderColor        string   `json:"headerColor"`
	UniformLook        bool     `json:"uniformLook"` // same colour & opacity for every plot
	UniformColor       string   `json:"uniformColor"`
	UniformOpacity     int      `json:"uniformOpacity"`
	Hidden             bool     `json:"hidden"`
	CornerRadius       int      `json:"cornerRadius"` // px at 100% scale, 0 = square
	Padding            int      `json:"padding"`      // icon inset inside plots, px at 100% scale
	SnapToGrid         bool     `json:"snapToGrid"`
	GrowToFit          bool     `json:"growToFit"` // grow plots instead of scrolling
	Rules              []*Rule  `json:"rules"`
	AutoUpdateCheck    bool     `json:"autoUpdateCheck"`
	LastUpdateCheck    int64    `json:"lastUpdateCheck"`
	PollMs             int      `json:"pollMs"`      // how often the desktop is checked, 100-500 ms
	DirectEdit         bool     `json:"directEdit"`  // move/resize plots without edit mode
	PanelMode          string   `json:"panelMode"`   // "", "slwa", "plain", "ulw" (how panels are drawn on the desktop layer)
	Known              []string `json:"known"`       // every desktop item seen, to detect new ones across restarts
	BackupEvery        string   `json:"backupEvery"` // "", "daily", "weekly", "monthly"
	BackupDir          string   `json:"backupDir"`
	BackupKeep         int      `json:"backupKeep"` // how many scheduled backups to keep
	LastBackup         int64    `json:"lastBackup"` // unix seconds
	PeekEnabled        bool     `json:"peekEnabled"`
	PeekKey            int      `json:"peekKey"`  // virtual-key code
	PeekMods           int      `json:"peekMods"` // MOD_ALT 1, MOD_CONTROL 2, MOD_SHIFT 4, MOD_WIN 8
	TintMode           int      `json:"tintMode"` // live-folder icon tint: TintOff, TintPlot, TintCustom
	TintColor          string   `json:"tintColor"`
	TintStrength       int      `json:"tintStrength"`    // 0-100
	FadeIdle           bool     `json:"fadeIdle"`        // plots rest faded and come into focus on hover
	FadeLevel          int      `json:"fadeLevel"`       // resting strength, 10-90 %
	FadeIcons          bool     `json:"fadeIcons"`       // fade the desktop icons too (all together)
	Language           string   `json:"language"`        // UI language code, "" = follow Windows
	Theme              string   `json:"theme"`           // "", "light" or "dark" ("" = follow Windows)
	Season             string   `json:"season"`          // seasonal theme: "" off, "auto", or a theme key to always use
	SeasonsOff         []string `json:"seasonsOff"`      // themes Automatic skips
	SeasonsInit        bool     `json:"seasonsInit"`     // SeasonsOff has been given its defaults
	SeasonDecorOnly    bool     `json:"seasonDecorOnly"` // keep plot colours, only add decorations
	MoveAsked          bool     `json:"moveAsked"`       // already offered to move Plots.exe to its own folder
}

const (
	TintOff = iota
	TintPlot
	TintCustom
)

func DefaultConfig() *Config {
	return &Config{
		Version:            1,
		ManageDesktopFlags: true,
		SnapToGrid:         true,
		Padding:            10,
		CornerRadius:       8,
		TitleColor:         "#FFFFFF",
		TitleAuto:          true,
		HeaderColor:        "#202020",
		UniformColor:       "#2B2B2B",
		UniformOpacity:     60,
		DirectEdit:         true,
		PollMs:             300,
		AutoUpdateCheck:    true,
		TitleSize:          11,
		BackupKeep:         10,
		PeekEnabled:        true,
		PeekKey:            0x20,  // Space
		PeekMods:           2 | 1, // Ctrl+Alt
		TintColor:          "#4FC3F7",
		TintStrength:       60,
		FadeLevel:          35,
		FadeIcons:          true,
	}
}

func (c *Config) Plot(id string) *Plot {
	for _, p := range c.Plots {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (c *Config) RemovePlot(id string) {
	out := c.Plots[:0]
	for _, p := range c.Plots {
		if p.ID != id {
			out = append(out, p)
		}
	}
	c.Plots = out
	if c.InboxPlot == id {
		c.InboxPlot = ""
	}
}

func NewID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var palette = []string{"#1E6B1E", "#3B2A8C", "#6B1E1E", "#3A3A3A", "#0E5A7A", "#7A4A0E", "#5A1E6B", "#1E5A5A"}

func (c *Config) NextColor() string {
	return palette[len(c.Plots)%len(palette)]
}

func ParseHex(s string) color.NRGBA {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	var r, g, b uint8
	if len(s) == 6 {
		fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b)
	} else {
		r, g, b = 40, 40, 40
	}
	return color.NRGBA{r, g, b, 255}
}

func ToHex(c color.NRGBA) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(b, cfg); err != nil {
		// keep a copy of the broken file so nothing is lost
		os.WriteFile(path+".broken", b, 0o644)
		return DefaultConfig(), err
	}
	cfg.Sanitize()
	return cfg, nil
}

// Limits on what a config or imported layout may hold. A hand-edited or
// hostile file can't make Plots allocate absurd amounts of memory, crash
// on start-up, or grab a plain key as a global shortcut.
const (
	maxPlots, maxTabs, maxItems, maxRules = 200, 32, 5000, 500
	maxKnown                              = 50000
	maxPlotSide                           = 16384 // px; bigger than any monitor
	maxText, maxPathLen                   = 200, 1024
)

func clampInt(v, lo, hi, def int) int {
	if v < lo || v > hi {
		return def
	}
	return v
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func clipList(l []string, n, each int) []string {
	if len(l) > n {
		l = l[:n]
	}
	for i, s := range l {
		if len(s) > each {
			l[i] = clipText(s, each)
		}
	}
	return l
}

// Sanitize makes any decoded config safe to use: it drops empty entries,
// gives every plot a unique ID, and brings every number back into range.
func (c *Config) Sanitize() {
	seen := map[string]bool{}
	plots := c.Plots[:0]
	for _, p := range c.Plots {
		if p == nil || len(plots) >= maxPlots {
			continue
		}
		tabs := p.Tabs[:0]
		for _, t := range p.Tabs {
			if t == nil || len(tabs) >= maxTabs {
				continue
			}
			t.Name = clipText(t.Name, maxText)
			t.Items = clipList(t.Items, maxItems, maxPathLen)
			tabs = append(tabs, t)
		}
		p.Tabs = tabs
		p.Items = clipList(p.Items, maxItems, maxPathLen)
		p.Norm()
		if p.ID == "" || len(p.ID) > 64 || seen[p.ID] {
			p.ID = NewID()
		}
		seen[p.ID] = true
		p.Title = clipText(p.Title, maxText)
		p.Monitor = clipText(p.Monitor, maxText)
		p.Folder = clipText(p.Folder, maxPathLen)
		p.Background = clipText(p.Background, maxPathLen)
		p.Opacity = clampInt(p.Opacity, 0, 100, 60)
		p.BgOpacity = clampInt(p.BgOpacity, 0, 100, 0)
		p.IconSize = clampInt(p.IconSize, 0, 256, 0)
		p.Scroll = clampInt(p.Scroll, 0, 1<<20, 0)
		switch p.SortBy {
		case SortManual, SortName, SortDate, SortType, SortSize:
		default:
			p.SortBy = SortManual
		}
		if p.W < 40 || p.H < 24 || p.W > maxPlotSide || p.H > maxPlotSide {
			p.W, p.H = 400, 240
		}
		p.X, p.Y = clampInt(p.X, -1<<17, 1<<17, 0), clampInt(p.Y, -1<<17, 1<<17, 0)
		plots = append(plots, p)
	}
	c.Plots = plots
	rules := c.Rules[:0]
	for _, r := range c.Rules {
		if r == nil || len(rules) >= maxRules {
			continue
		}
		r.Pattern, r.Tab = clipText(r.Pattern, maxPathLen), clipText(r.Tab, maxText)
		rules = append(rules, r)
	}
	c.Rules = rules
	if len(c.Known) > maxKnown {
		c.Known = c.Known[len(c.Known)-maxKnown:]
	}
	if len(c.SeasonsOff) > 64 {
		c.SeasonsOff = c.SeasonsOff[:64]
	}
	if c.Plot(c.InboxPlot) == nil {
		c.InboxPlot = ""
	}
	c.PollMs = clampInt(c.PollMs, 100, 500, 300)
	c.TitleSize = clampInt(c.TitleSize, 6, 48, 11)
	c.TitleFont = clipText(c.TitleFont, maxText)
	c.CornerRadius = clampInt(c.CornerRadius, 0, 64, 8)
	c.Padding = clampInt(c.Padding, 0, 64, 10)
	c.IconOffsetX, c.IconOffsetY = clampInt(c.IconOffsetX, -500, 500, 0), clampInt(c.IconOffsetY, -500, 500, 0)
	c.UniformOpacity = clampInt(c.UniformOpacity, 0, 100, 60)
	c.HeaderStyle = clampInt(c.HeaderStyle, HeaderShade, HeaderNone, HeaderShade)
	c.TintMode = clampInt(c.TintMode, TintOff, TintCustom, TintOff)
	c.TintStrength = clampInt(c.TintStrength, 0, 100, 60)
	c.FadeLevel = clampInt(c.FadeLevel, 10, 90, 35)
	c.BackupKeep = clampInt(c.BackupKeep, 1, 365, 10)
	c.DownloadsDir, c.BackupDir = clipText(c.DownloadsDir, maxPathLen), clipText(c.BackupDir, maxPathLen)
	if c.TintColor == "" {
		c.TintColor = "#4FC3F7"
	}
	switch c.PanelMode {
	case "", "slwa", "plain", "ulw":
	default:
		c.PanelMode = ""
	}
	switch c.BackupEvery {
	case "", "daily", "weekly", "monthly":
	default:
		c.BackupEvery = ""
	}
	// a global shortcut needs Ctrl, Alt or Win: a bare (or Shift-only) key
	// would swallow that key in every program
	c.PeekMods &= 15
	if c.PeekKey <= 0 || c.PeekKey > 255 || c.PeekMods&(1|2|8) == 0 {
		c.PeekKey, c.PeekMods = 'P', 3
	}
}

func SaveConfig(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A hostile or damaged file must never crash Plots or make it allocate wildly.
func TestSanitizeHostileConfig(t *testing.T) {
	hostile := `{"plots":[null,
	  {"id":"a","title":"` + strings.Repeat("x", 5000) + `","w":2000000,"h":2000000,"opacity":900,"tabs":[null,{"name":"t","items":null}],"activeTab":7,"iconSize":99999,"scroll":-4},
	  {"id":"a","w":10,"h":3,"x":-99999999},
	  {"id":"","tabs":[]}],
	 "rules":[null,{"pattern":"*.pdf","plot":"a"}],
	 "inboxPlot":"nope","pollMs":1,"titleSize":9000,"cornerRadius":-5,"padding":4000,"headerStyle":42,"tintMode":-3,
	 "fadeLevel":0,"backupKeep":0,"panelMode":"evil","backupEvery":"hourly","peekKey":69,"peekMods":0}`
	for name, load := range map[string]func() (*Config, error){
		"import": func() (*Config, error) { return ParseExport([]byte(hostile)) },
		"config.json": func() (*Config, error) {
			p := filepath.Join(t.TempDir(), "config.json")
			os.WriteFile(p, []byte(hostile), 0o644)
			return LoadConfig(p)
		},
	} {
		c, err := load()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(c.Plots) != 3 {
			t.Fatalf("%s: %d plots", name, len(c.Plots))
		}
		ids := map[string]bool{}
		for _, p := range c.Plots {
			if p.ID == "" || ids[p.ID] {
				t.Errorf("%s: bad or duplicate id %q", name, p.ID)
			}
			ids[p.ID] = true
			if p.W < 40 || p.H < 24 || p.W > maxPlotSide || p.H > maxPlotSide {
				t.Errorf("%s: size %dx%d", name, p.W, p.H)
			}
			if len(p.Tabs) == 0 || p.Cur() == nil || p.Opacity > 100 || p.IconSize > 256 || p.Scroll < 0 || len([]rune(p.Title)) > maxText {
				t.Errorf("%s: plot not normalised: %+v", name, p)
			}
			for _, tb := range p.Tabs {
				if tb == nil {
					t.Errorf("%s: nil tab kept", name)
				}
			}
			_ = p.AllItems()
		}
		if len(c.Rules) != 1 || c.InboxPlot != "" || c.PollMs != 300 || c.TitleSize != 11 || c.CornerRadius != 8 || c.Padding != 10 ||
			c.HeaderStyle != HeaderShade || c.TintMode != TintOff || c.FadeLevel != 35 || c.BackupKeep != 10 || c.PanelMode != "" || c.BackupEvery != "" {
			t.Errorf("%s: settings not clamped: %+v", name, c)
		}
		// a bare letter must not become a global shortcut
		if c.PeekMods&(1|2|8) == 0 {
			t.Errorf("%s: shortcut without Ctrl/Alt/Win kept (key %d mods %d)", name, c.PeekKey, c.PeekMods)
		}
		// and it renders without trouble
		for _, p := range c.Plots {
			RenderPlot(RenderOpts{W: p.W, H: p.H, Scale: 1, TitleH: 32, Title: p.Title, Opacity: p.Opacity, TitlePt: c.TitleSize, Radius: c.CornerRadius})
		}
	}
	// limits on counts
	big := &Config{}
	for i := 0; i < maxPlots+50; i++ {
		big.Plots = append(big.Plots, &Plot{W: 100, H: 100})
	}
	b, _ := json.Marshal(big)
	if c, err := ParseExport(b); err != nil || len(c.Plots) != maxPlots {
		t.Errorf("plot count not capped: %v %d", err, len(c.Plots))
	}
	if _, err := ParseExport(make([]byte, maxImportBytes+1)); err == nil {
		t.Error("oversized import accepted")
	}
	// a valid shortcut survives
	ok := DefaultConfig()
	ok.PeekKey, ok.PeekMods = 'K', 2|4
	ok.Sanitize()
	if ok.PeekKey != 'K' || ok.PeekMods != 6 {
		t.Error("valid shortcut was changed")
	}
}

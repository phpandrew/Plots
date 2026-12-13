//go:build windows

package main

import (
	"os"
	"time"
)

// Keeping plots sorted. A plot with a sort order is put back in that order
// whenever its icons change, and every half minute for date and size, which
// change without the list of icons changing.

type statEntry struct {
	info ItemInfo
	at   time.Time
}

var (
	statCache = map[string]statEntry{}
	lastSort  time.Time
	lastSig   uint64
)

func itemInfo(path string) ItemInfo {
	if e, ok := statCache[path]; ok && time.Since(e.at) < 30*time.Second {
		return e.info
	}
	var inf ItemInfo
	if st, err := os.Stat(path); err == nil {
		inf = ItemInfo{Dir: st.IsDir(), Mod: st.ModTime().UnixNano(), Size: st.Size()}
	}
	if len(statCache) > 20000 {
		statCache = map[string]statEntry{}
	}
	statCache[path] = statEntry{inf, time.Now()}
	return inf
}

// sortPlots re-sorts the plots that have a sort order. It reports whether
// any icon needs to move.
func (a *App) sortPlots() bool {
	var sig uint64 = 1469598103934665603
	any := false
	for _, p := range a.cfg.Plots {
		if p.SortBy == SortManual || p.Folder != "" {
			continue
		}
		any = true
		for _, s := range append([]string{p.ID, p.SortBy}, p.AllItems()...) {
			sig = (sig ^ hashString(s)) * 1099511628211
		}
	}
	if !any || (sig == lastSig && time.Since(lastSort) < 30*time.Second) {
		return false
	}
	lastSort = time.Now()
	changed := false
	for _, p := range a.cfg.Plots {
		if SortPlot(p, itemInfo) {
			changed = true
		}
	}
	// the signature of the order we just made, so an unchanged plot isn't re-sorted every tick
	sig = 1469598103934665603
	for _, p := range a.cfg.Plots {
		if p.SortBy == SortManual || p.Folder != "" {
			continue
		}
		for _, s := range append([]string{p.ID, p.SortBy}, p.AllItems()...) {
			sig = (sig ^ hashString(s)) * 1099511628211
		}
	}
	lastSig = sig
	return changed
}

// setSort changes how a plot is sorted and applies it straight away.
func (a *App) setSort(p *Plot, by string) {
	p.SortBy = by
	lastSig = 0
	a.plotChanged()
	a.tick()
}

package main

import (
	"reflect"
	"testing"
)

func TestSortItems(t *testing.T) {
	info := map[string]ItemInfo{
		`C:\D\file10.txt`: {Mod: 5, Size: 10},
		`C:\D\File2.txt`:  {Mod: 9, Size: 300},
		`C:\D\notes.pdf`:  {Mod: 7, Size: 20},
		`C:\D\Zeta`:       {Dir: true, Mod: 1},
		`C:\D\apple.PDF`:  {Mod: 3, Size: 20},
	}
	items := []string{`C:\D\file10.txt`, `C:\D\notes.pdf`, `C:\D\Zeta`, `C:\D\File2.txt`, `C:\D\apple.PDF`}
	get := func(p string) ItemInfo { return info[p] }
	want := map[string][]string{
		SortName: {`C:\D\Zeta`, `C:\D\apple.PDF`, `C:\D\File2.txt`, `C:\D\file10.txt`, `C:\D\notes.pdf`},
		SortDate: {`C:\D\File2.txt`, `C:\D\notes.pdf`, `C:\D\file10.txt`, `C:\D\apple.PDF`, `C:\D\Zeta`},
		SortType: {`C:\D\Zeta`, `C:\D\apple.PDF`, `C:\D\notes.pdf`, `C:\D\File2.txt`, `C:\D\file10.txt`},
		SortSize: {`C:\D\Zeta`, `C:\D\File2.txt`, `C:\D\apple.PDF`, `C:\D\notes.pdf`, `C:\D\file10.txt`},
	}
	for by, w := range want {
		if got := SortItems(items, by, get); !reflect.DeepEqual(got, w) {
			t.Errorf("%s:\n got %v\nwant %v", by, got, w)
		}
	}
	if got := SortItems(items, SortManual, get); !reflect.DeepEqual(got, items) {
		t.Error("manual order changed")
	}
	p := &Plot{SortBy: SortName, Tabs: []*Tab{{Items: append([]string(nil), items...)}}}
	if !SortPlot(p, get) || SortPlot(p, get) {
		t.Error("SortPlot should report a change once, then none")
	}
	if SortPlot(&Plot{SortBy: SortName, Folder: `C:\X`, Tabs: []*Tab{{Items: items}}}, get) {
		t.Error("live folders have their own sort")
	}
	for _, c := range [][2]string{{"a2", "a10"}, {"A", "b"}, {"x9", "x09a"}, {"img", "img1"}} {
		if !naturalLess(c[0], c[1]) || naturalLess(c[1], c[0]) {
			t.Errorf("naturalLess(%q, %q)", c[0], c[1])
		}
	}
}

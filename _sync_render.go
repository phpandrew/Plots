package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

var (
	fontMu    sync.Mutex
	fonts     = map[string]*opentype.Font{}
	faceCache = map[string]font.Face{}
)

// readFontFile reads a font file; on Windows it maps system fonts instead.
var readFontFile = os.ReadFile

// loadFontFile parses a .ttf/.otf/.ttc file ("" = default Segoe UI Semibold).
func loadFontFile(path string) *opentype.Font {
	if f, ok := fonts[path]; ok {
		return f
	}
	var f *opentype.Font
	try := func(p string) {
		if f != nil || p == "" {
			return
		}
		b, err := readFontFile(p)
		if err != nil {
			return
		}
		if ff, err := opentype.Parse(b); err == nil {
			f = ff
			return
		}
		if c, err := opentype.ParseCollection(b); err == nil && c.NumFonts() > 0 {
			f, _ = c.Font(0)
		}
	}
	try(path)
	win := os.Getenv("WINDIR")
	if win == "" {
		win = `C:\Windows`
	}
	for _, name := range []string{"seguisb.ttf", "segoeuib.ttf", "segoeui.ttf"} {
		try(filepath.Join(win, "Fonts", name))
	}
	if f == nil {
		f, _ = opentype.Parse(gobold.TTF)
	}
	fonts[path] = f
	return f
}

func faceFor(path string, px float64) font.Face {
	fontMu.Lock()
	defer fontMu.Unlock()
	px = math.Round(px*2) / 2
	key := fmt.Sprintf("%s|%.1f", path, px)
	if f, ok := faceCache[key]; ok {
		return f
	}
	ff, err := opentype.NewFace(loadFontFile(path), &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	fb := &fallbackFace{Face: ff, px: px}
	faceCache[key] = fb
	return fb
}

func face(px float64) font.Face { return faceFor("", px) }

// fallbackFaceFiles are Windows fonts tried, in order, for characters the
// chosen font doesn't have (Chinese, Japanese, Korean, symbols), so titles,
// file names and translated text never show as empty boxes.
var fallbackFaceFiles = []string{"msyh.ttc", "YuGothM.ttc", "meiryo.ttc", "malgun.ttf", "seguisym.ttf"}

var (
	fallbackMu    sync.Mutex
	fallbackFonts = make([]*opentype.Font, len(fallbackFaceFiles))
	fallbackDone  = make([]bool, len(fallbackFaceFiles))
)

// fallbackFont loads fallback font i the first time it's needed (they're
// big: Microsoft YaHei alone is about 20 MB), or returns nil if missing.
func fallbackFont(i int) *opentype.Font {
	fallbackMu.Lock()
	defer fallbackMu.Unlock()
	if fallbackDone[i] {
		return fallbackFonts[i]
	}
	fallbackDone[i] = true
	win := os.Getenv("WINDIR")
	if win == "" {
		win = `C:\Windows`
	}
	b, err := readFontFile(filepath.Join(win, "Fonts", fallbackFaceFiles[i]))
	if err != nil {
		return nil
	}
	if f, err := opentype.Parse(b); err == nil {
		fallbackFonts[i] = f
	} else if c, err := opentype.ParseCollection(b); err == nil && c.NumFonts() > 0 {
		fallbackFonts[i], _ = c.Font(0)
	}
	return fallbackFonts[i]
}

// fallbackFace draws with Face and borrows missing glyphs from fallback fonts.
type fallbackFace struct {
	font.Face
	px    float64
	extra map[int]font.Face // fallback faces made so far, by index
	none  map[rune]bool     // characters no font has
}

// fallbackOrder tries the symbol font first for symbols and emoji.
func fallbackOrder(r rune) []int {
	n := len(fallbackFaceFiles)
	if (r >= 0x2000 && r < 0x2E00) || r >= 0x1F000 {
		return []int{n - 1, 0, 1, 2, 3}
	}
	return []int{0, 1, 2, 3, n - 1}
}

func (f *fallbackFace) pick(r rune) font.Face {
	if r < 0x80 || f.none[r] {
		return f.Face
	}
	if _, ok := f.Face.GlyphAdvance(r); ok {
		return f.Face
	}
	for _, i := range fallbackOrder(r) {
		e := f.extra[i]
		if e == nil {
			ff := fallbackFont(i)
			if ff == nil {
				continue
			}
			fc, err := opentype.NewFace(ff, &opentype.FaceOptions{Size: f.px, DPI: 72, Hinting: font.HintingFull})
			if err != nil {
				continue
			}
			if f.extra == nil {
				f.extra = map[int]font.Face{}
			}
			f.extra[i], e = fc, fc
		}
		if _, ok := e.GlyphAdvance(r); ok {
			return e
		}
	}
	if f.none == nil {
		f.none = map[rune]bool{}
	}
	f.none[r] = true
	return f.Face
}

func (f *fallbackFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	return f.pick(r).Glyph(dot, r)
}

func (f *fallbackFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return f.pick(r).GlyphBounds(r)
}

func (f *fallbackFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return f.pick(r).GlyphAdvance(r)
}

func (f *fallbackFace) Kern(r0, r1 rune) fixed.Int26_6 {
	if f.pick(r0) != f.Face || f.pick(r1) != f.Face {
		return 0
	}
	return f.Face.Kern(r0, r1)
}

// Header styles
const (
	HeaderShade  = 0 // darker shade of the plot colour
	HeaderSame   = 1 // same as the plot body
	HeaderCustom = 2 // HeaderColor
	HeaderNone   = 3 // no band, title only
)

type RenderOpts struct {
	W, H       int
	Scale      float64
	TitleH     int
	Title      string
	Color      color.NRGBA
	Opacity    int // 0-100
	TitlePt    int
	FontFile   string
	Header     int
	HeaderCol  color.NRGBA
	TitleCol   color.NRGBA
	TitleAuto  bool        // pick black or white text for the best contrast
	Backdrop   *image.RGBA // what's behind the plot (wallpaper), for automatic contrast
	BackdropAt image.Point // the plot's top-left in Backdrop
	Grip       bool        // show the "drag to move" indicator
	Locked     bool        // show a padlock instead of the move indicator
	Radius     int         // corner radius in px at 100% scale; -1 = default (8)
	Collapsed  bool
	Chevron    bool // draw the roll-up button
	TabNames   []string
	ActiveTab  int
	TabRects   []Rect // relative to the plot
	TabBar     Rect
	ScrollPos  int // first visible row
	ScrollMax  int
	Rows       int
	Inbox      bool
	Edit       bool // edit-mode overlay look
	Selected   bool
	EmptyHint  bool
	DropTarget bool        // another plot or tab is being dropped here
	Ornament   string      // seasonal decoration ("" = none)
	BgImage    *image.RGBA // background image, already laid out at W x H
	BgOpacity  int         // 0-100
	BgKey      string      // identifies the background image, for caching
}

const kappa = 0.5522848

func roundRectPath(z *vector.Rasterizer, x0, y0, x1, y1, rt, rb float32, ccw bool) {
	if !ccw {
		z.MoveTo(x0+rt, y0)
		z.LineTo(x1-rt, y0)
		z.CubeTo(x1-rt+rt*kappa, y0, x1, y0+rt-rt*kappa, x1, y0+rt)
		z.LineTo(x1, y1-rb)
		z.CubeTo(x1, y1-rb+rb*kappa, x1-rb+rb*kappa, y1, x1-rb, y1)
		z.LineTo(x0+rb, y1)
		z.CubeTo(x0+rb-rb*kappa, y1, x0, y1-rb+rb*kappa, x0, y1-rb)
		z.LineTo(x0, y0+rt)
		z.CubeTo(x0, y0+rt-rt*kappa, x0+rt-rt*kappa, y0, x0+rt, y0)
		z.ClosePath()
		return
	}
	z.MoveTo(x0+rt, y0)
	z.CubeTo(x0+rt-rt*kappa, y0, x0, y0+rt-rt*kappa, x0, y0+rt)
	z.LineTo(x0, y1-rb)
	z.CubeTo(x0, y1-rb+rb*kappa, x0+rb-rb*kappa, y1, x0+rb, y1)
	z.LineTo(x1-rb, y1)
	z.CubeTo(x1-rb+rb*kappa, y1, x1, y1-rb+rb*kappa, x1, y1-rb)
	z.LineTo(x1, y0+rt)
	z.CubeTo(x1, y0+rt-rt*kappa, x1-rt+rt*kappa, y0, x1-rt, y0)
	z.ClosePath()
}

func fill(dst *image.RGBA, c color.NRGBA, build func(z *vector.Rasterizer)) {
	b := dst.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	build(z)
	z.Draw(dst, b, image.NewUniform(c), image.Point{})
}

func shade(c color.NRGBA, f float64) color.NRGBA {
	m := func(v uint8) uint8 { return uint8(math.Max(0, math.Min(255, float64(v)*f))) }
	return color.NRGBA{m(c.R), m(c.G), m(c.B), c.A}
}

func alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(math.Max(0, math.Min(255, a*255)))
	return c
}

// RenderPlot draws a plot panel into a premultiplied RGBA image.
func RenderPlot(o RenderOpts) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, o.W, o.H))
	s := o.Scale
	w, h := float32(o.W), float32(o.H)
	r := float32(float64(o.Radius) * s)
	if o.Radius < 0 {
		r = float32(8 * s)
	}
	if maxR := float32(math.Min(float64(o.W), float64(o.H))) / 2; r > maxR {
		r = maxR
	}
	op := float64(o.Opacity) / 100
	if o.Edit {
		op = math.Max(op, 0.35) * 0.85
	}
	th := float32(o.TitleH)
	hb := float32(0) // header bottom radius
	if o.Collapsed {
		hb = r
	}

	// body
	fill(img, alpha(o.Color, op), func(z *vector.Rasterizer) { roundRectPath(z, 0, 0, w, h, r, r, false) })
	// background image, clipped to the rounded panel
	if o.BgImage != nil && o.BgImage.Bounds().Dx() == o.W && o.BgImage.Bounds().Dy() == o.H && o.BgOpacity > 0 {
		layer := image.NewRGBA(img.Bounds())
		z := vector.NewRasterizer(o.W, o.H)
		roundRectPath(z, 0, 0, w, h, r, r, false)
		z.Draw(layer, layer.Bounds(), o.BgImage, image.Point{})
		a := uint8(math.Min(100, float64(o.BgOpacity)) * 255 / 100)
		draw.DrawMask(img, img.Bounds(), layer, image.Point{}, image.NewUniform(color.Alpha{a}), image.Point{}, draw.Over)
	}
	// title band
	switch o.Header {
	case HeaderShade:
		tc := shade(o.Color, 0.72)
		fill(img, alpha(tc, math.Min(1, op*0.6+0.25)), func(z *vector.Rasterizer) { roundRectPath(z, 0, 0, w, th, r, hb, false) })
	case HeaderCustom:
		fill(img, alpha(o.HeaderCol, math.Min(1, op*0.6+0.25)), func(z *vector.Rasterizer) { roundRectPath(z, 0, 0, w, th, r, hb, false) })
	}
	// border ring
	bw := float32(math.Max(1, math.Round(1*s)))
	bc := color.NRGBA{255, 255, 255, 46}
	if o.Edit {
		bw = float32(math.Max(2, math.Round(2*s)))
		bc = color.NRGBA{120, 200, 255, 230}
		if o.Selected {
			bc = color.NRGBA{255, 210, 90, 240}
		}
	}
	if o.DropTarget {
		bw = float32(math.Max(3, math.Round(3*s)))
		bc = color.NRGBA{79, 195, 247, 255}
	}
	fill(img, bc, func(z *vector.Rasterizer) {
		roundRectPath(z, 0, 0, w, h, r, r, false)
		roundRectPath(z, bw, bw, w-bw, h-bw, max(0, r-bw), max(0, r-bw), true)
	})

	// title colour: chosen for contrast against what's actually behind it, or the user's colour
	titleInk, titleShadow := o.TitleCol, shadowFor(o.TitleCol)
	if o.TitleCol.A == 0 {
		titleInk, titleShadow = color.NRGBA{255, 255, 255, 245}, color.NRGBA{0, 0, 0, 110}
	}
	if o.TitleAuto {
		band := image.Rect(int(o.TitleH), 0, o.W-int(o.TitleH), o.TitleH)
		titleInk, titleShadow = Ink(Lum(img, o.Backdrop, o.BackdropAt, band))
	}
	glyph := withA(titleInk, 170) // lock, move, roll-up and inbox marks

	// title text
	f := faceFor(o.FontFile, float64(o.TitlePt)*96/72*s)
	if f != nil {
		title := o.Title
		maxW := fixed.I(o.W) - fixed.I(int(60*s)) - fixed.I(o.TitleH)
		d := &font.Drawer{Dst: img, Face: f}
		if d.MeasureString(title) > maxW {
			rs := []rune(title)
			for len(rs) > 0 && d.MeasureString(string(rs)+"…") > maxW {
				rs = rs[:len(rs)-1]
			}
			title = string(rs) + "…"
		}
		m := f.Metrics()
		tw := d.MeasureString(title)
		x := (fixed.I(o.W) - tw) / 2
		y := (fixed.I(o.TitleH)-(m.Ascent+m.Descent))/2 + m.Ascent
		d.Src = image.NewUniform(titleShadow)
		d.Dot = fixed.Point26_6{X: x + fixed.I(1), Y: y + fixed.I(1)}
		d.DrawString(title)
		d.Src = image.NewUniform(titleInk)
		d.Dot = fixed.Point26_6{X: x, Y: y}
		d.DrawString(title)
		if o.Ornament != "" {
			// one either side of the title, if there's room
			or := float32(o.TitleH) * 0.3
			gap := float32(8 * s)
			lo, hi := float32(8*s), w-float32(8*s)
			if o.Grip || o.Locked {
				lo = float32(28 * s)
			}
			if o.Chevron {
				hi = w - th
			}
			if o.Inbox {
				hi -= th - float32(6*s)
			}
			l, rr := float32(x.Round())-gap-or, float32((x+tw).Round())+gap+or
			if strings.TrimSpace(title) == "" {
				DrawOrnament(img, o.Ornament, w/2, th/2, or, 1)
			} else if l-or >= lo && rr+or <= hi {
				DrawOrnament(img, o.Ornament, l, th/2, or, 1)
				DrawOrnament(img, o.Ornament, rr, th/2, or, 1)
			}
		}
	}
	// a larger, faint ornament in the bottom-right corner
	if o.Ornament != "" && !o.Collapsed {
		R := float32(math.Min(math.Min(float64(o.W), float64(o.H-o.TitleH))*0.16, 40*s))
		if R >= float32(10*s) {
			DrawOrnament(img, o.Ornament, w-R*1.45, h-R*1.45, R, 0.4)
		}
	}

	// padlock for locked plots
	if o.Locked {
		cx, cy := float32(16*s), th/2
		u := float32(s)
		col := glyph
		// body
		fill(img, col, func(z *vector.Rasterizer) {
			roundRectPath(z, cx-5*u, cy-1*u, cx+5*u, cy+6*u, 1.5*u, 1.5*u, false)
		})
		// shackle
		fill(img, col, func(z *vector.Rasterizer) {
			roundRectPath(z, cx-3.6*u, cy-6.5*u, cx+3.6*u, cy+1*u, 3.6*u, 3.6*u, false)
			roundRectPath(z, cx-2.1*u, cy-5*u, cx+2.1*u, cy+1*u, 2.1*u, 2.1*u, true)
		})
	}
	// move indicator: four-way arrow at the title's left
	if o.Grip && !o.Locked {
		cx, cy := float32(16*s), th/2
		u := float32(s)
		col := glyph
		a, l, t := 6*u, 2.6*u, 0.9*u // arm length, head size, shaft half-width
		fill(img, col, func(z *vector.Rasterizer) {
			// horizontal shaft
			z.MoveTo(cx-a+l, cy-t)
			z.LineTo(cx+a-l, cy-t)
			z.LineTo(cx+a-l, cy+t)
			z.LineTo(cx-a+l, cy+t)
			z.ClosePath()
			// vertical shaft
			z.MoveTo(cx-t, cy-a+l)
			z.LineTo(cx+t, cy-a+l)
			z.LineTo(cx+t, cy+a-l)
			z.LineTo(cx-t, cy+a-l)
			z.ClosePath()
			// heads
			z.MoveTo(cx+a, cy)
			z.LineTo(cx+a-l, cy-l)
			z.LineTo(cx+a-l, cy+l)
			z.ClosePath()
			z.MoveTo(cx-a, cy)
			z.LineTo(cx-a+l, cy+l)
			z.LineTo(cx-a+l, cy-l)
			z.ClosePath()
			z.MoveTo(cx, cy-a)
			z.LineTo(cx+l, cy-a+l)
			z.LineTo(cx-l, cy-a+l)
			z.ClosePath()
			z.MoveTo(cx, cy+a)
			z.LineTo(cx-l, cy+a-l)
			z.LineTo(cx+l, cy+a-l)
			z.ClosePath()
		})
	}

	// roll-up chevron: ^ collapses, v expands
	if o.Chevron {
		cx, cy := w-th/2, th/2
		u := float32(s)
		a, sw := 5*u, 1.7*u
		col := withA(titleInk, 200)
		dir := float32(1) // pointing up
		if o.Collapsed {
			dir = -1
		}
		fill(img, col, func(z *vector.Rasterizer) {
			y0 := cy + dir*a/2
			y1 := cy - dir*a/2
			z.MoveTo(cx-a, y0)
			z.LineTo(cx, y1)
			z.LineTo(cx+a, y0)
			z.LineTo(cx+a, y0+dir*sw)
			z.LineTo(cx, y1+dir*sw)
			z.LineTo(cx-a, y0+dir*sw)
			z.ClosePath()
		})
	}

	// tab strip
	if len(o.TabNames) > 1 && o.TabBar.H() > 0 && !o.Collapsed {
		tb := o.TabBar
		band := shade(o.Color, 0.82)
		fill(img, alpha(band, math.Min(1, op*0.5+0.18)), func(z *vector.Rasterizer) {
			z.MoveTo(0, float32(tb.T))
			z.LineTo(w, float32(tb.T))
			z.LineTo(w, float32(tb.B))
			z.LineTo(0, float32(tb.B))
			z.ClosePath()
		})
		tf := faceFor(o.FontFile, float64(max(8, o.TitlePt-1))*96/72*s)
		for i, tr := range o.TabRects {
			if i >= len(o.TabNames) {
				break
			}
			active := i == o.ActiveTab
			ink := titleInk
			if o.TitleAuto {
				ink, _ = Ink(Lum(img, o.Backdrop, o.BackdropAt, image.Rect(tr.L, tr.T, tr.R, tr.B)))
			}
			if active {
				fill(img, withA(ink, 34), func(z *vector.Rasterizer) {
					roundRectPath(z, float32(tr.L)+2, float32(tr.T)+3, float32(tr.R)-2, float32(tr.B), float32(5*s), 0, false)
				})
				ul := float32(math.Max(2, math.Round(2*s)))
				fill(img, withA(ink, 230), func(z *vector.Rasterizer) {
					roundRectPath(z, float32(tr.L)+float32(8*s), float32(tr.B)-ul, float32(tr.R)-float32(8*s), float32(tr.B), ul/2, ul/2, false)
				})
			}
			if tf == nil {
				continue
			}
			name := o.TabNames[i]
			d := &font.Drawer{Dst: img, Face: tf}
			maxTW := fixed.I(tr.W() - int(12*s))
			if d.MeasureString(name) > maxTW {
				rs := []rune(name)
				for len(rs) > 0 && d.MeasureString(string(rs)+"…") > maxTW {
					rs = rs[:len(rs)-1]
				}
				name = string(rs) + "…"
			}
			m := tf.Metrics()
			tw := d.MeasureString(name)
			alphaT := uint8(150)
			if active {
				alphaT = 250
			}
			d.Src = image.NewUniform(withA(ink, alphaT))
			d.Dot = fixed.Point26_6{X: fixed.I(tr.L) + (fixed.I(tr.W())-tw)/2, Y: fixed.I(tr.T) + (fixed.I(tr.H())-(m.Ascent+m.Descent))/2 + m.Ascent}
			d.DrawString(name)
		}
	}

	// scroll bar
	if o.ScrollMax > 0 && !o.Collapsed && o.Rows > 0 {
		top := float32(o.TitleH + o.TabBar.H() + int(6*s))
		bot := h - float32(8*s)
		x1 := w - float32(4*s)
		x0 := x1 - float32(math.Max(3, 4*s))
		total := float32(o.Rows + o.ScrollMax)
		th0 := (bot - top) * float32(o.Rows) / total
		ty := top + (bot-top-th0)*float32(o.ScrollPos)/float32(o.ScrollMax)
		rr := (x1 - x0) / 2
		fill(img, color.NRGBA{255, 255, 255, 40}, func(z *vector.Rasterizer) { roundRectPath(z, x0, top, x1, bot, rr, rr, false) })
		fill(img, color.NRGBA{255, 255, 255, 190}, func(z *vector.Rasterizer) { roundRectPath(z, x0, ty, x1, ty+th0, rr, rr, false) })
	}

	// inbox marker: a small "download" arrow in the title's right corner
	if o.Inbox {
		cx, cy := w-float32(18*s), th/2
		if o.Chevron {
			cx -= th - float32(6*s)
		}
		u := float32(s)
		col := withA(titleInk, 200)
		fill(img, col, func(z *vector.Rasterizer) {
			z.MoveTo(cx-1.5*u, cy-7*u)
			z.LineTo(cx+1.5*u, cy-7*u)
			z.LineTo(cx+1.5*u, cy-1*u)
			z.LineTo(cx+4.5*u, cy-1*u)
			z.LineTo(cx, cy+4*u)
			z.LineTo(cx-4.5*u, cy-1*u)
			z.LineTo(cx-1.5*u, cy-1*u)
			z.ClosePath()
			z.MoveTo(cx-6*u, cy+5.5*u)
			z.LineTo(cx+6*u, cy+5.5*u)
			z.LineTo(cx+6*u, cy+7*u)
			z.LineTo(cx-6*u, cy+7*u)
			z.ClosePath()
		})
	}

	if o.Edit {
		// resize grip (bottom-right)
		g := float32(14 * s)
		gc := color.NRGBA{255, 255, 255, 170}
		for i := float32(0); i < 3; i++ {
			off := (i*4 + 3) * float32(s)
			fill(img, gc, func(z *vector.Rasterizer) {
				z.MoveTo(w-off-bw, h-bw-1)
				z.LineTo(w-bw-1, h-off-bw)
				z.LineTo(w-bw-1, h-off-bw+1.6*float32(s))
				z.LineTo(w-off-bw+1.6*float32(s), h-bw-1)
				z.ClosePath()
			})
		}
		_ = g
		hf := face(9 * 96 / 72 * s)
		if hf != nil {
			lines := []string{T("Drag to move · drag edges to resize"), T("Double-click to edit · right-click for options")}
			d := &font.Drawer{Dst: img, Face: hf, Src: image.NewUniform(color.NRGBA{255, 255, 255, 220})}
			m := hf.Metrics()
			lh := (m.Ascent + m.Descent) * 5 / 4
			y := fixed.I(o.TitleH) + (fixed.I(o.H-o.TitleH)-lh*2)/2 + m.Ascent
			for _, ln := range lines {
				tw := d.MeasureString(ln)
				if tw > fixed.I(o.W-8) {
					y += lh
					continue
				}
				d.Dot = fixed.Point26_6{X: (fixed.I(o.W) - tw) / 2, Y: y}
				d.DrawString(ln)
				y += lh
			}
		}
	}
	return img
}

// ToBGRA converts premultiplied RGBA to premultiplied BGRA in place.
func ToBGRA(img *image.RGBA) []byte {
	p := img.Pix
	for i := 0; i+3 < len(p); i += 4 {
		p[i], p[i+2] = p[i+2], p[i]
	}
	return p
}

var _ = draw.Over

// RenderToggleRow draws a white row with a Windows 11 style toggle switch
// right-aligned (the label is drawn by GDI on top).
func RenderToggleRow(w, h int, s float64, on, enabled, dark bool, bg color.NRGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	tw, th := float32(40*s), float32(20*s)
	x1 := float32(w) - float32(4*s)
	x0 := x1 - tw
	y0 := (float32(h) - th) / 2
	y1 := y0 + th
	rr := th / 2
	accent := color.NRGBA{0, 103, 192, 255}
	grey := color.NRGBA{120, 120, 120, 255}
	knob := color.NRGBA{255, 255, 255, 255}
	if dark {
		accent, grey, knob = color.NRGBA{76, 194, 255, 255}, color.NRGBA{200, 200, 200, 255}, color.NRGBA{0, 0, 0, 255}
	}
	if !enabled {
		accent = color.NRGBA{170, 190, 215, 255}
		grey = color.NRGBA{190, 190, 190, 255}
		if dark {
			accent, grey = color.NRGBA{70, 90, 110, 255}, color.NRGBA{100, 100, 100, 255}
		}
	}
	kr := float32(6 * s)
	if on {
		fill(img, accent, func(z *vector.Rasterizer) { roundRectPath(z, x0, y0, x1, y1, rr, rr, false) })
		circle(img, x1-rr, y0+rr, kr+float32(0.5*s), knob)
	} else {
		bw := float32(math.Max(1, math.Round(s)))
		fill(img, grey, func(z *vector.Rasterizer) {
			roundRectPath(z, x0, y0, x1, y1, rr, rr, false)
			roundRectPath(z, x0+bw, y0+bw, x1-bw, y1-bw, rr-bw, rr-bw, true)
		})
		circle(img, x0+rr, y0+rr, kr-float32(0.5*s), grey)
	}
	return img
}

func circle(img *image.RGBA, cx, cy, r float32, c color.NRGBA) {
	fill(img, c, func(z *vector.Rasterizer) { roundRectPath(z, cx-r, cy-r, cx+r, cy+r, r, r, false) })
}

// FolderCell is one entry drawn inside a live-folder plot (coords relative to the plot).
type FolderCell struct {
	Icon     image.Image
	Name     string
	X, Y     int // cell top-left
	W, H     int // cell size
	Selected bool
	Dim      bool        // drawn faint (doesn't match the Peek search)
	Ink      color.NRGBA // label colour (zero = white)
}

// DrawFolderCells paints icons and two-line labels, Explorer style.
func DrawFolderCells(img *image.RGBA, cells []FolderCell, iconPx int, scale float64) {
	f := labelFace(9 * 96 / 72 * scale)
	for _, c := range cells {
		if c.Selected {
			fill(img, color.NRGBA{255, 255, 255, 60}, func(z *vector.Rasterizer) {
				roundRectPath(z, float32(c.X+2), float32(c.Y), float32(c.X+c.W-2), float32(c.Y+c.H-4), float32(4*scale), float32(4*scale), false)
			})
		}
		ix := c.X + (c.W-iconPx)/2
		iy := c.Y + int(4*scale)
		if c.Icon != nil {
			b := c.Icon.Bounds()
			dst := image.Rect(ix, iy, ix+iconPx, iy+iconPx)
			scaled := b.Dx() != iconPx || b.Dy() != iconPx
			if scaled {
				// keep aspect ratio (thumbnails)
				s := math.Min(float64(iconPx)/float64(b.Dx()), float64(iconPx)/float64(b.Dy()))
				w, h := int(float64(b.Dx())*s), int(float64(b.Dy())*s)
				dst = image.Rect(ix+(iconPx-w)/2, iy+(iconPx-h), ix+(iconPx-w)/2+w, iy+iconPx)
			}
			switch {
			case c.Dim && dst.Dx() > 0 && dst.Dy() > 0:
				tmp := image.NewRGBA(image.Rect(0, 0, dst.Dx(), dst.Dy()))
				if scaled {
					xdrawScale(tmp, tmp.Bounds(), c.Icon)
				} else {
					draw.Draw(tmp, tmp.Bounds(), c.Icon, b.Min, draw.Src)
				}
				draw.DrawMask(img, dst, tmp, image.Point{}, image.NewUniform(color.Alpha{56}), image.Point{}, draw.Over)
			case scaled:
				xdrawScale(img, dst, c.Icon)
			default:
				draw.Draw(img, dst, c.Icon, b.Min, draw.Over)
			}
		}
		if f == nil {
			continue
		}
		lines := wrapLabel(f, c.Name, fixed.I(c.W-int(6*scale)), 2)
		m := f.Metrics()
		lh := m.Ascent + m.Descent
		y := fixed.I(iy+iconPx+int(4*scale)) + m.Ascent
		for _, ln := range lines {
			d := &font.Drawer{Dst: img, Face: f}
			tw := d.MeasureString(ln)
			x := fixed.I(c.X) + (fixed.I(c.W)-tw)/2
			ink := c.Ink
			if ink.A == 0 {
				ink = color.NRGBA{255, 255, 255, 250}
			}
			sh := shadowFor(ink)
			sh.A = 150
			if c.Dim {
				ink.A, sh.A = 80, 40
			}
			d.Src = image.NewUniform(sh)
			d.Dot = fixed.Point26_6{X: x + fixed.I(1), Y: y + fixed.I(1)}
			d.DrawString(ln)
			d.Src = image.NewUniform(ink)
			d.Dot = fixed.Point26_6{X: x, Y: y}
			d.DrawString(ln)
			y += lh
		}
	}
}

// wrapLabel splits a file name into at most n lines that fit maxW, with an
// ellipsis on the last line when it doesn't fit.
func wrapLabel(f font.Face, s string, maxW fixed.Int26_6, n int) []string {
	d := &font.Drawer{Face: f}
	var lines []string
	rs := []rune(s)
	for len(rs) > 0 && len(lines) < n {
		if len(lines) == n-1 || d.MeasureString(string(rs)) <= maxW {
			line := string(rs)
			if d.MeasureString(line) > maxW {
				for len(rs) > 0 && d.MeasureString(string(rs)+"…") > maxW {
					rs = rs[:len(rs)-1]
				}
				line = string(rs) + "…"
			}
			lines = append(lines, line)
			break
		}
		// longest prefix that fits, preferring a break at a space / . / - / _
		cut := 1
		for cut < len(rs) && d.MeasureString(string(rs[:cut+1])) <= maxW {
			cut++
		}
		brk := cut
		for i := cut; i > cut/2; i-- {
			if strings.ContainsRune(" ._-", rs[i-1]) {
				brk = i
				break
			}
		}
		lines = append(lines, strings.TrimSpace(string(rs[:brk])))
		rs = rs[brk:]
	}
	return lines
}

func xdrawScale(dst *image.RGBA, r image.Rectangle, src image.Image) {
	xdraw.ApproxBiLinear.Scale(dst, r, src, src.Bounds(), draw.Over, nil)
}

// labelFace is the regular-weight UI font used for icon labels.
func labelFace(px float64) font.Face {
	win := os.Getenv("WINDIR")
	if win == "" {
		win = `C:\Windows`
	}
	return faceFor(filepath.Join(win, "Fonts", "segoeui.ttf"), px)
}

// TintImage recolours img towards c (strength 0-100), keeping its light and
// shade so the icon stays recognisable. Alpha is untouched.
func TintImage(img image.Image, c color.NRGBA, strength int) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	if strength <= 0 {
		return out
	}
	k := float64(min(strength, 100)) / 100
	tr, tg, tb := float64(c.R), float64(c.G), float64(c.B)
	for i := 0; i+3 < len(out.Pix); i += 4 {
		a := float64(out.Pix[i+3])
		if a == 0 {
			continue
		}
		r, g, bl := float64(out.Pix[i]), float64(out.Pix[i+1]), float64(out.Pix[i+2])
		// premultiplied: luminance in 0..a
		l := (0.299*r + 0.587*g + 0.114*bl) / a
		// map dark->deep tint, light->pale tint
		lift := func(t float64) float64 {
			if l < 0.5 {
				return t * l * 2
			}
			return t + (255-t)*(l-0.5)*2
		}
		nr, ng, nb := lift(tr)*a/255, lift(tg)*a/255, lift(tb)*a/255
		out.Pix[i] = uint8(r + (nr-r)*k)
		out.Pix[i+1] = uint8(g + (ng-g)*k)
		out.Pix[i+2] = uint8(bl + (nb-bl)*k)
	}
	return out
}

// FadeImage scales a premultiplied image's strength (0..1).
func FadeImage(img *image.RGBA, k float64) *image.RGBA { return FadeInto(nil, img, k) }

// FadeInto is FadeImage writing into dst, reusing it when it's the right size.
func FadeInto(dst, img *image.RGBA, k float64) *image.RGBA {
	out := dst
	if out == nil || out.Bounds() != img.Bounds() {
		out = image.NewRGBA(img.Bounds())
	}
	f := uint32(math.Round(math.Max(0, math.Min(1, k)) * 256))
	for i, v := range img.Pix {
		out.Pix[i] = uint8(uint32(v) * f >> 8)
	}
	return out
}

// Lum is the perceived brightness (0-1) of a region of img composited over
// backdrop (what's behind the plot). With no backdrop a dark desktop is assumed.
func Lum(img *image.RGBA, backdrop *image.RGBA, at image.Point, r image.Rectangle) float64 {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return 0.2
	}
	step := max(2, min(r.Dx(), r.Dy())/12)
	var sum float64
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y += step {
		for x := r.Min.X; x < r.Max.X; x += step {
			i := img.PixOffset(x, y)
			sa := float64(img.Pix[i+3]) / 255
			br, bg, bb := 40.0, 40.0, 40.0
			if backdrop != nil {
				bp := image.Pt(x+at.X, y+at.Y)
				if bp.In(backdrop.Bounds()) {
					j := backdrop.PixOffset(bp.X, bp.Y)
					br, bg, bb = float64(backdrop.Pix[j]), float64(backdrop.Pix[j+1]), float64(backdrop.Pix[j+2])
				}
			}
			cr := float64(img.Pix[i]) + br*(1-sa)
			cg := float64(img.Pix[i+1]) + bg*(1-sa)
			cb := float64(img.Pix[i+2]) + bb*(1-sa)
			sum += (0.2126*cr + 0.7152*cg + 0.0722*cb) / 255
			n++
		}
	}
	if n == 0 {
		return 0.2
	}
	return sum / float64(n)
}

// Ink is the text colour (and its soft shadow) that reads best on a
// background of brightness lum.
func Ink(lum float64) (text, shadow color.NRGBA) {
	if lum > 0.55 {
		return color.NRGBA{20, 20, 20, 240}, color.NRGBA{255, 255, 255, 110}
	}
	return color.NRGBA{255, 255, 255, 245}, color.NRGBA{0, 0, 0, 120}
}

// shadowFor is a soft shadow that sets off text of colour c.
func shadowFor(c color.NRGBA) color.NRGBA {
	if 0.2126*float64(c.R)+0.7152*float64(c.G)+0.0722*float64(c.B) > 140 {
		return color.NRGBA{0, 0, 0, 120}
	}
	return color.NRGBA{255, 255, 255, 110}
}

func withA(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// RenderSearchBar draws the Peek search box: a dark pill with the typed
// text (or a hint) on the left and a note, such as the match count, on the right.
func RenderSearchBar(w, h int, scale float64, text string, hint bool, note string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := float32(h) / 2
	fill(img, color.NRGBA{255, 255, 255, 70}, func(z *vector.Rasterizer) { roundRectPath(z, 0, 0, float32(w), float32(h), r, r, false) })
	fill(img, color.NRGBA{28, 28, 30, 240}, func(z *vector.Rasterizer) {
		roundRectPath(z, 1, 1, float32(w)-1, float32(h)-1, r-1, r-1, false)
	})
	f := labelFace(11 * 96 / 72 * scale)
	if f == nil {
		return img
	}
	m := f.Metrics()
	y := (fixed.I(h)-(m.Ascent+m.Descent))/2 + m.Ascent
	d := &font.Drawer{Dst: img, Face: f}
	pad := fixed.I(int(18 * scale))
	noteW := fixed.Int26_6(0)
	if note != "" {
		noteW = d.MeasureString(note) + pad
		d.Src = image.NewUniform(color.NRGBA{255, 255, 255, 140})
		d.Dot = fixed.Point26_6{X: fixed.I(w) - noteW, Y: y}
		d.DrawString(note)
	}
	ink := color.NRGBA{255, 255, 255, 255}
	if hint {
		ink.A = 130
	}
	room := fixed.I(w) - pad*2 - noteW
	rs := []rune(text)
	for len(rs) > 1 && d.MeasureString(string(rs)) > room {
		rs = rs[1:] // keep the end of long text in view
	}
	d.Src = image.NewUniform(ink)
	d.Dot = fixed.Point26_6{X: pad, Y: y}
	d.DrawString(string(rs))
	return img
}

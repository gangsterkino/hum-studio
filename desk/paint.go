package desk

import (
	"embed"
	"fmt"
	"math"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/icons/*.svg
var assets embed.FS

//go:embed assets/mark.png
var markPNG []byte

//go:embed assets/singer.png
var portraitPNG []byte

var icons sync.Map

func icon(name string) *ui.SVG {
	if x, ok := icons.Load(name); ok {
		return x.(*ui.SVG)
	}
	data, err := assets.ReadFile("assets/icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	v := ui.MustParseSVG(data)
	icons.Store(name, v)
	return v
}
func bitmap(data []byte) *ui.Bitmap {
	b, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return b
}

var logo = bitmap(markPNG)
var portrait = bitmap(portraitPNG)

type col = s.Color
type box = ui.Rect

var (
	bg            = s.Hex("#14151B")
	night         = s.Hex("#14151C")
	panel         = s.Hex("#1C1E26")
	panelAlt      = s.Hex("#20222B")
	raised        = s.Hex("#292C37")
	hoverFill     = s.Hex("#343743")
	line          = s.Hex("#30333E")
	lineBright    = s.Hex("#414453")
	ink           = s.Hex("#F3F2FA")
	soft          = s.Hex("#D5D6E1")
	muted         = s.Hex("#A3A6B9")
	faint         = s.Hex("#797E94")
	accent        = s.Hex("#B6A2FF")
	lavenderLight = s.Hex("#CFBFFF")
	gold          = s.Hex("#FFD083")
	mint          = s.Hex("#6DDBC2")
	coral         = s.Hex("#FF737D")
	palette       = []col{accent, mint, s.Hex("#F7BD75"), s.Hex("#72B3FF"), s.Hex("#FA8DA8"), s.Hex("#D995FF"), s.Hex("#9BD683"), s.Hex("#82D4EA")}
)

func R(x, y, w, h float32) box        { return box{X: x, Y: y, W: max(0, w), H: max(0, h)} }
func right(a box) float32             { return a.X + a.W }
func bottom(a box) float32            { return a.Y + a.H }
func mid(a box) float32               { return a.Y + a.H/2 }
func cx(a box) float32                { return a.X + a.W/2 }
func pad(a box, x, y float32) box     { return R(a.X+x, a.Y+y, a.W-2*x, a.H-2*y) }
func inside(a box, x, y float32) bool { return x >= a.X && y >= a.Y && x < right(a) && y < bottom(a) }
func inter(r, a box) box {
	x, y := max(a.X, r.X), max(a.Y, r.Y)
	return R(x, y, min(right(a), right(r))-x, min(bottom(a), bottom(r))-y)
}
func square(x, y, h float32) box { return R(x-h/2, y-h/2, h, h) }
func ri(x float32) float32       { return float32(math.Round(float64(x))) }
func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
func choose[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

type brush struct {
	*ui.Painter
	d       *Studio
	clip    box
	overlay bool
}

func (b *brush) crop(r box, fn func()) {
	last := b.clip
	b.clip = inter(r, b.clip)
	if b.clip.W > 0 && b.clip.H > 0 {
		b.Clip(r, 0, fn)
	}
	b.clip = last
}
func (b *brush) flat(r box, c col) {
	if r.W > 0 && r.H > 0 {
		b.Fill(r, c, 0)
	}
}
func (b *brush) h(x, y, w float32, c col)   { b.flat(R(x, ri(y), w, 1), c) }
func (b *brush) v(x, y, h float32, c col)   { b.flat(R(ri(x), y, 1, h), c) }
func (b *brush) dot(x, y, r float32, c col) { b.Fill(square(x, y, r*2), c, r) }
func (b *brush) ic(name string, x, y, size float32, c col) {
	if name != "" {
		b.Icon(icon(name), square(x, y, size), c)
	}
}
func (b *brush) lbl(text string, r box, size float32, c col, weight s.Weight, align float32, mono bool) {
	if r.W <= 1 || r.H <= 0 || text == "" {
		return
	}
	font := "Segoe UI"
	if mono {
		font = "Consolas"
	} else if strings.IndexFunc(text, func(r rune) bool { return r > 0x2e80 }) >= 0 {
		font = "Microsoft YaHei UI"
	}
	attr := s.Of(s.Font(font), s.FontSize(size), s.FontWeight(weight), s.SingleLine(true))
	layout := b.ShapeText(text, attr, r.W)
	b.Text(layout, ri(r.X+(r.W-layout.Width)*align), ri(r.Y+(r.H-layout.Height)/2), c)
}
func (b *brush) text(text string, x, y, w, size float32, c col) {
	b.lbl(text, R(x, y-12, w, 24), size, c, s.Regular, 0, false)
}
func (b *brush) bold(text string, x, y, w, size float32, c col) {
	b.lbl(text, R(x, y-12, w, 24), size, c, s.Semibold, 0, false)
}
func (b *brush) center(text string, r box, size float32, c col) {
	b.lbl(text, r, size, c, s.Medium, .5, false)
}
func (b *brush) end(text string, x, y, w, size float32, c col) {
	b.lbl(text, R(x-w, y-12, w, 24), size, c, s.Regular, 1, false)
}
func (b *brush) mono(text string, r box, size float32, c col, align float32) {
	b.lbl(text, r, size, c, s.Medium, align, true)
}
func (b *brush) hot(key string) bool {
	return b.d.hover == key && (b.d.menu == nil || b.overlay)
}
func (b *brush) hit(r box, key, tip string, fn func()) *zone {
	z := &zone{r: inter(r, b.clip), key: key, tip: tip, click: fn, cursor: s.CursorPointer}
	if z.r.W > 0 && z.r.H > 0 {
		b.d.zones = append(b.d.zones, z)
	}
	return z
}
func (b *brush) wheel(r box, fn func(e ui.ScrollEvent)) {
	b.d.scrolls = append(b.d.scrolls, wheelZone{inter(r, b.clip), fn})
}
func (b *brush) tool(r box, key, symbol, tip string, active bool, fn func()) {
	color := muted
	if active {
		b.Fill(pad(r, 1, 1), accent.Alpha(.15), 6)
		color = accent
	}
	if b.hot(key) {
		b.Fill(pad(r, 1, 1), ink.Alpha(.075), 6)
		color = ink
	}
	b.ic(symbol, cx(r), mid(r), min(17, r.H*.58), color)
	b.hit(r, key, tip, fn)
}
func (b *brush) pill(r box, key, symbol, text, tip string, kind int, fn func()) {
	fill, fg := raised, soft
	switch kind {
	case 1:
		fill = accent
		fg = night
	case 2:
		fill = accent.Alpha(.135)
		fg = lavenderLight
	case 3:
		fill = coral.Alpha(.14)
		fg = coral
	case 4:
		fill = panel
		fg = muted
	case 5:
		fill = mint.Alpha(.12)
		fg = mint
	}
	if b.hot(key) {
		fill = fill.Mix(ink, .12)
	}
	b.Fill(r, fill, 6)
	if kind == 4 {
		b.Border(r, lineBright, 1, 6)
	}
	if symbol != "" {
		offset := float32(13)
		if r.W > 90 {
			offset = 17
		}
		b.ic(symbol, r.X+offset+1, mid(r), 15, fg)
		b.lbl(text, R(r.X+offset+13, r.Y, r.W-offset-16, r.H), 12.5, fg, s.Semibold, 0, false)
	} else {
		b.lbl(text, pad(r, 3, 0), 12.5, fg, s.Semibold, .5, false)
	}
	b.hit(r, key, tip, fn)
}
func (b *brush) field(r box, key, name, tip string, fn func()) {
	b.Fill(r, choose(b.hot(key), hoverFill, raised), 5)
	b.text(name, r.X+10, mid(r), r.W-30, 12.5, ink)
	b.ic("chevron-down", right(r)-14, mid(r), 13, muted)
	b.hit(r, key, tip, fn)
}
func (b *brush) empty(r box, symbol, title, action string, fn func()) {
	x, y := cx(r), mid(r)
	b.ic(symbol, x, y-34, 26, faint)
	b.center(title, R(r.X+5, y-18, r.W-10, 28), 13, muted)
	if action != "" {
		b.pill(R(x-60, y+17, 120, 30), "empty:"+action, "", action, action, 2, fn)
	}
}
func (b *brush) scrollY(r box, contentH float32, value *float32) {
	limit := max(0, contentH-r.H)
	if limit == 0 {
		*value = 0
		return
	}
	*value = clamp(*value, 0, limit)
	ratio := r.H / contentH
	h := max(24., r.H*ratio)
	y := r.Y + *value/limit*(r.H-h)
	bar := R(right(r)-6, y, 4, h)
	b.Fill(bar, faint.Alpha(.62), 2)
	b.wheel(r, func(e ui.ScrollEvent) { _, dy := e.Distance(); *value = clamp(*value+dy, 0, limit) })
	z := b.hit(pad(bar, -3, 0), fmt.Sprintf("scroll:%p", value), "滚动", nil)
	z.cursor = s.CursorGrab
	z.press = func(e ui.PointerEvent) {
		orig := *value
		b.d.drag = &dragging{move: func(x, y float32) { *value = clamp(orig+(y-e.Y)*limit/(r.H-h), 0, limit) }}
	}
}
func (b *brush) meter(r box, value float32) {
	b.Fill(r, line, 2)
	v := clamp(float32(math.Sqrt(float64(max(value, 0)))), 0, 1)
	if v > 0 {
		b.Fill(R(r.X, r.Y, r.W*v, r.H), choose(v > .91, gold, mint), 2)
	}
}
func (b *brush) slider(r box, key, label, value string, norm float64, color col, set func(float64), commit string) {
	y := r.Y + 10
	b.text(label, r.X, y, r.W-64, 12.5, soft)
	b.end(value, right(r), y, 72, 12.3, muted)
	start, end := r.X+4, right(r)-4
	yy := r.Y + 30
	x := start + (end-start)*float32(clamp(norm, 0, 1))
	b.Fill(R(start, yy-2, end-start, 4), lineBright, 2)
	b.Fill(R(start, yy-2, x-start, 4), color, 2)
	b.dot(x, yy, choose(b.hot(key), float32(6), float32(5)), ink)
	z := b.hit(R(r.X-2, yy-10, r.W+4, 20), key, label+" · 拖动调整", nil)
	z.cursor = s.CursorResizeEW
	z.press = func(e ui.PointerEvent) {
		d := b.d
		if !d.available() {
			return
		}
		if (strings.HasPrefix(key, "note:") || key == "track-vib" || key == "track-breath") && d.track().Locked {
			d.message("请先解除音轨锁定", true)
			return
		}
		m := func(x, y float32) { set(clamp(float64((x-start)/(end-start)), 0, 1)) }
		m(e.X, e.Y)
		d.drag = &dragging{move: m, changed: true, finish: func() {
			if commit != "" {
				d.commit(commit)
			}
		}}
	}
}

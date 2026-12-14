package desk

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"math"
	"slices"
	"strings"
)

const (
	selectTool = iota
	drawTool
	eraseTool
	cutTool
	bendTool
)

var toolNames = []string{"选择与移动  V", "绘制音符  P", "擦除  E", "分割  X", "画音高曲线  B"}
var grids = []int{music.PPQ, music.PPQ / 2, music.PPQ / 3, music.PPQ / 4, music.PPQ / 6, music.PPQ / 8, music.PPQ / 16, 1}
var gridNames = []string{"1/4", "1/8", "1/8T", "1/16", "1/16T", "1/32", "1/64", "自由"}

func (b *brush) editor(r box) {
	d := b.d
	t := d.track()
	h := float32(42)
	if r.H < 303 {
		h = 36
	}
	row := R(r.X, r.Y, r.W, h)
	b.flat(r, bg)
	b.flat(row, panel)
	b.h(r.X, r.Y, r.W, line)
	b.h(r.X, bottom(row)-1, r.W, line)
	x := r.X + 9
	names := []string{choose(t.Kind == music.Audio, "音频波形", choose(t.Kind == music.Drums, "节奏编辑", "钢琴卷帘")), "歌词", "混音器", "历史"}
	for i, name := range names {
		w := float32(22 + 13*len([]rune(name)))
		if r.W < 704 {
			w -= 9
		}
		a := R(x, row.Y, w, h)
		key := fmt.Sprint("tab:", i)
		active := d.editorTab == i
		fg := choose(active, lavenderLight, muted)
		if active {
			b.Fill(R(x+9, bottom(a)-2, w-18, 2), accent, 1)
		}
		if b.hot(key) {
			fg = ink
		}
		b.lbl(name, a, 12.5, fg, s.Semibold, .5, false)
		b.hit(a, key, "显示"+name, func() { d.editorTab = i })
		x += w
	}
	cy := mid(row)
	x += 9
	body := R(r.X, bottom(row), r.W, r.H-h)
	switch d.editorTab {
	case 1:
		b.pill(R(right(r)-115, cy-14, 103, 28), "lyrics-open", "pencil", "填写歌词", "逐音符绑定歌词", 2, d.lyricsSheet)
		b.lyrics(body)
	case 2:
		b.mixer(body)
	case 3:
		b.historyList(body)
	default:
		if t.Kind == music.Audio {
			b.pill(R(right(r)-125, cy-14, 112, 28), "transcribe", "scan-line", "识别音符", "从原始音频新建旋律或鼓组", 2, d.reanalyze)
			b.audioView(body)
			return
		}
		b.v(x, cy-9, 18, lineBright)
		x += 10
		btn := clamp((r.W-390)/6, 23, 30)
		for i, name := range []string{"mouse-pointer-2", "pencil", "eraser", "scissors", "chart-spline"} {
			a := square(x+btn/2, cy, btn)
			b.tool(a, "tool:"+name, name, toolNames[i], d.tool == i, func() { d.tool = i })
			x += btn + 1
		}
		x += 7
		if right(r)-x > 267 {
			b.v(x, cy-9, 18, lineBright)
			x += 7
			b.tool(square(x+14, cy, btn), "merge", "combine", "合并选中音符  Ctrl+J", false, d.mergeNotes)
			x += 31
		}
		if right(r)-x > 235 {
			b.tool(square(x+14, cy, btn), "quantize", "align-horizontal-space-around", "量化选中音符  Q", false, d.quantize)
			x += 31
		}
		if right(r)-x > 318 && len(t.Regions) > 0 {
			tick := R(x+9, cy-12, 103, 24)
			b.h(tick.X, cy, 15, choose(d.curve, gold, faint))
			b.text("原始音高", tick.X+22, cy, 70, 11.5, choose(d.curve, gold, muted))
			b.hit(tick, "raw-curve", "显示或隐藏哼唱音高", func() { d.curve = !d.curve })
		}
		groupW := float32(182)
		if r.W < 630 {
			groupW = 158
		}
		gx := right(r) - groupW
		b.tool(square(gx+12, cy, 26), "snap", "magnet", "网格吸附  G", d.grid > 1, d.toggleGrid)
		selector := R(gx+30, cy-12, 63, 24)
		b.field(selector, "grid", gridNames[slices.Index(grids, d.grid)], "网格精度", func() {
			d.choices(selector, 119, gridNames, slices.Index(grids, d.grid), func(i int) {
				d.grid = grids[i]
				if d.grid > 1 {
					d.lastGrid = d.grid
				}
			})
		})
		b.tool(square(right(r)-51, cy, 25), "roll-out", "zoom-out", "缩小时间轴  −", false, func() { d.zoom(false, 1) })
		b.tool(square(right(r)-21, cy, 25), "roll-in", "zoom-in", "放大时间轴  +", false, func() { d.zoom(false, -1) })
		b.piano(body)
	}
}

type roll struct {
	scale
	keys      box
	top, rows int
	rowH      float32
	drum      bool
}

func (v roll) y(key float32) float32 { return v.Y + (float32(v.top)-key+.5)*v.rowH }
func (v roll) pitch(y float32) int {
	return clamp(v.top-int(math.Floor(float64((y-v.Y)/v.rowH))), 0, 127)
}
func (v roll) rect(n music.Note) box {
	return R(v.x(n.Start)+.7, ri(v.y(float32(n.Pitch))-v.rowH/2)+1, max(3, v.x(n.End())-v.x(n.Start)-1.7), max(6, ri(v.rowH)-2))
}
func (b *brush) piano(r box) {
	d := b.d
	t := d.track()
	p := d.shown()
	kw := float32(68)
	if t.Kind == music.Drums {
		kw = 86
	}
	rh := float32(24)
	showLyric := t.Kind != music.Drums && r.H >= 193 && slices.ContainsFunc(t.Notes, func(n music.Note) bool { return n.Lyric != "" })
	lyricH := float32(0)
	if showLyric {
		lyricH = choose(r.H < 286, float32(20), float32(24))
	}
	laneH := ri(clamp(r.H*.195, 47, 85))
	if r.H < 211 {
		laneH = 34
	}
	keys := R(r.X, r.Y+rh+lyricH, kw, r.H-rh-laneH-lyricH)
	area := R(right(keys), keys.Y, r.W-kw, keys.H)
	unitH := clamp(area.H/15, 9.5, 24)
	if p.LinkedHum(t.ID) != nil {
		// Fit both phrases of the hum example, including its low pickup.
		unitH = min(unitH, area.H/22)
	}
	if d.pitchHeight > 0 {
		unitH = d.pitchHeight
	}
	rows := max(6, int(area.H/unitH+.35))
	unitH = area.H / float32(rows)
	top := clamp(d.centerPitch+rows/2, rows-1, 127)
	v := roll{makeScale(area, p, d.rollStart, d.rollBars), keys, top, rows, unitH, t.Kind == music.Drums}
	rangeBox := R(r.X, r.Y, kw, rh)
	b.flat(rangeBox, panelAlt)
	for j, k := range []string{"chevron-left", "chevron-right"} {
		b.tool(square(r.X+kw*(.26+float32(j)*.48), mid(rangeBox), 21), k, k, choose(j == 0, "前一页", "后一页"), false, func() {
			d.rollStart = clamp(d.rollStart+choose(j == 0, -1, 1)*d.rollBars, 0, len(p.Bars)-d.rollBars)
		})
	}
	b.ruler(makeScale(R(area.X, r.Y, area.W, rh), p, d.rollStart, d.rollBars), false)
	if showLyric {
		b.lyricLane(v, t, R(r.X, r.Y+rh, r.W, lyricH))
	}
	b.crop(keys, func() { b.keys(v) })
	b.crop(area, func() {
		b.gridRoll(v, t)
		b.noteBlocks(v, t)
		if d.curve && len(t.Regions) > 0 && !v.drum {
			b.contour(v)
		}
		if d.rectSelect != nil {
			b.Fill(*d.rectSelect, accent.Alpha(.12), 2)
			b.Border(*d.rectSelect, accent, 1, 2)
		}
	})
	b.wheel(R(r.X, area.Y, r.W, area.H), func(e ui.ScrollEvent) {
		dx, dy := e.Distance()
		if e.Mods&(ui.Cmd|ui.Shift) != 0 || abs(dx) > abs(dy) {
			d.scrollTime(false, e)
			return
		}
		if e.Mods&ui.Alt != 0 {
			d.pitchHeight = clamp(v.rowH-float32(math.Copysign(1.6, float64(dy))), 10, 34)
			return
		}
		d.centerPitch = clamp(d.centerPitch-int(math.Copysign(math.Ceil(math.Abs(float64(dy/26))), float64(dy))), rows/2, 127-rows/2)
	})
	b.lane(v, R(r.X, bottom(area), r.W, laneH), t)
	b.playhead(v.scale, r.Y, bottom(r))
}

var drumNames = map[int]string{35: "底鼓", 36: "底鼓", 37: "边击", 38: "军鼓", 39: "拍手", 40: "电军鼓", 41: "低嗵鼓", 42: "闭镲", 43: "嗵鼓", 44: "踏镲", 45: "中嗵鼓", 46: "开镲", 47: "中嗵鼓", 48: "高嗵鼓", 49: "吊镲"}

// Keep words on the note time axis but clear of the recorded and edited
// pitch curves. Short syllables may use adjacent rest space, never overlap.
func (b *brush) lyricLane(v roll, t *music.Track, r box) {
	d := b.d
	b.flat(r, night)
	b.flat(R(r.X, r.Y, v.X-r.X, r.H), panelAlt)
	b.center("歌词", R(r.X, r.Y, v.X-r.X, r.H), 11.4, lavenderLight)
	b.hit(R(r.X, r.Y, v.X-r.X, r.H), "lane-lyrics", "填写歌词", d.lyricsSheet)
	b.crop(R(v.X, r.Y, v.W, r.H), func() {
		rightEdge := v.X
		for _, n := range t.Notes {
			if n.End() <= v.start || n.Start >= v.start+v.span || n.Lyric == "" {
				continue
			}
			w := v.x(n.End()) - v.x(n.Start)
			x := v.x(n.Start) + w/2
			rect := R(x-max(16, w)/2, r.Y, max(16, w), r.H)
			if right(rect)-rightEdge < 12 {
				continue
			}
			rect.W = right(rect) - max(rightEdge, rect.X)
			rect.X = max(rightEdge, rect.X)
			k := fmt.Sprint("syllable", n.ID)
			active := d.selected[n.ID] || d.player != nil && n.Start <= d.tick && d.tick < n.End()
			if active || b.hot(k) {
				b.Fill(pad(rect, 0, 1), accent.Alpha(.22), 4)
			}
			b.center(n.Lyric, rect, choose(r.H < 22, float32(11.3), float32(12.5)), choose(active, ink, lavenderLight))
			z := b.hit(rect, k, "选择「"+n.Lyric+"」 · 双击编辑发音", func() { d.only(n.ID) })
			z.double = func() { d.only(n.ID); d.noteSheet(n.ID) }
			rightEdge = right(rect)
		}
	})
	b.h(r.X, bottom(r)-1, r.W, line)
}

func black(m int) bool { return strings.Contains(music.Keys[m%12], "#") }
func (b *brush) keys(v roll) {
	d := b.d
	t := d.track()
	r := v.keys
	b.flat(r, panel)
	if !v.drum {
		b.flat(r, s.Hex("#BDC0CF"))
	}
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < v.rows; i++ {
			key := v.top - i
			dark := black(key) && !v.drum
			if dark != (pass == 1) {
				continue
			}
			rc := R(r.X, v.Y+float32(i)*v.rowH, r.W-1, v.rowH)
			if v.drum {
				b.flat(rc, choose(i%2 == 0, panelAlt, panel))
				label := drumNames[key]
				if label == "" {
					label = music.PitchName(key)
				}
				b.text(label, r.X+12, mid(rc), r.W-16, min(v.rowH*.68, 11.5), soft)
			} else if dark {
				b.Fill(R(rc.X, rc.Y+.7, rc.W*.57, v.rowH-1), s.Hex("#31333E"), 2)
				b.h(rc.X, rc.Y+v.rowH-2, rc.W*.53, night)
			} else {
				if key%12 == 0 || key%12 == 5 {
					b.h(r.X, bottom(rc)-1, rc.W, faint)
				} else {
					b.h(r.X, bottom(rc)+v.rowH/2-1, rc.W, faint)
				}
				if key%12 == 0 {
					b.lbl(music.PitchName(key), R(right(rc)-28, rc.Y, 24, rc.H), min(rc.H*.81, 11.8), night, s.Bold, .5, false)
				}
			}
			id := fmt.Sprint("key", key)
			if b.hot(id) {
				b.flat(rc, accent.Alpha(.56))
			}
			b.hit(rc, id, music.PitchName(key)+" · 试听", nil).press = func(e ui.PointerEvent) { d.audition(t, music.Note{Pitch: key, Vel: 86, Dur: music.PPQ / 2}) }
		}
	}
	b.v(right(r)-1, r.Y, r.H, line)
}
func (b *brush) gridRoll(v roll, t *music.Track) {
	d := b.d
	r := v.box
	p := d.shown()
	for i := 0; i < v.rows; i++ {
		key := v.top - i
		y := v.Y + v.rowH*float32(i)
		c := choose(black(key), s.Hex("#191B23"), s.Hex("#20222B"))
		if v.drum {
			c = choose(i%2 == 0, panel, panelAlt)
		}
		if !p.Diatonic(key) && !v.drum {
			c = c.Mix(night, .15)
		}
		b.flat(R(r.X, y, r.W, v.rowH), c)
		b.h(r.X, y+v.rowH-1, r.W, choose(key%12 == 0, lineBright, night.Alpha(.55)))
	}
	step := max(1, d.grid)
	if step == 1 {
		step = music.PPQ / 4
	}
	for v.x(v.start+step)-r.X < 7 {
		step *= 2
	}
	for tick := v.start; tick < v.start+v.span; tick += step {
		c := line.Alpha(.51)
		if tick%v.unit == 0 {
			c = s.Hex("#484B5A")
		} else if tick%music.PPQ == 0 {
			c = s.Hex("#353844")
		}
		b.v(v.x(tick), r.Y, r.H, c)
	}
	z := b.hit(r, "roll-bg", "双击写入 · 框选音符 · 滚轮移调区，Ctrl 缩放，Shift 横移", nil)
	z.cursor = choose(d.tool == selectTool, s.CursorDefault, s.CursorCrosshair)
	z.double = func() {
		if d.tool == selectTool {
			d.addNote(v, d.mx, d.my, false)
		}
	}
	z.right = func() { d.noteMenu(0, v.tick(d.mx)) }
	z.press = func(e ui.PointerEvent) {
		if d.tool == drawTool || v.drum && d.tool == selectTool {
			d.addNote(v, e.X, e.Y, true)
			return
		}
		if d.tool != selectTool {
			return
		}
		if e.Mods&(ui.Shift|ui.Cmd) == 0 {
			d.only(0)
		}
		moved := false
		initial := map[int]bool{}
		for k := range d.selected {
			initial[k] = true
		}
		d.drag = &dragging{move: func(x, y float32) {
			if abs(x-e.X)+abs(y-e.Y) < 4 {
				return
			}
			moved = true
			rr := R(min(x, e.X), min(y, e.Y), max(2, abs(x-e.X)), max(2, abs(y-e.Y)))
			d.rectSelect = &rr
			for _, n := range t.Notes {
				a := inter(v.rect(n), rr)
				if a.H > 0 && a.W > 0 || initial[n.ID] {
					d.selected[n.ID] = true
				} else {
					delete(d.selected, n.ID)
				}
			}
		}, finish: func() {
			d.rectSelect = nil
			if !moved {
				d.seek(music.Snap(v.tick(e.X), d.grid))
			}
		}}
	}
	if b.hot("roll-bg") && d.tool == drawTool {
		n := music.Note{Start: max(0, music.Snap(v.tick(d.mx), d.grid)), Dur: max(120, d.grid), Pitch: v.pitch(d.my)}
		b.Fill(v.rect(n), palette[t.Color].Alpha(.32), 3)
	}
	if len(t.Notes) == 0 && d.tool == selectTool {
		b.center("双击写入音符，或点击顶部「录音」开始哼唱", R(r.X, mid(r)-16, r.W, 32), 13, muted)
	}
}
func (d *Studio) addNote(v roll, x, y float32, drag bool) {
	if !d.editable() {
		return
	}
	t := d.track()
	grid := d.grid
	at := clamp(music.Snap(v.tick(x), grid), 0, d.project.End()-max(grid, 60))
	n := t.NewNote(d.project, at, max(120, grid), v.pitch(y), 88)
	d.only(n.ID)
	d.audition(t, *n)
	if !drag {
		d.commit("写入音符")
		return
	}
	d.drag = &dragging{changed: true, move: func(x1, y1 float32) {
		if abs(x1-x) > 4 {
			n.Dur = max(music.MinDuration, music.Snap(v.tick(x1), grid)-at)
		}
	}, finish: func() { d.commit("绘制音符") }}
}
func (b *brush) noteBlocks(v roll, t *music.Track) {
	d := b.d
	playing := d.player != nil
	c := palette[t.Color]
	if t.Kind == music.Audio {
		return
	}
	for i := range t.Notes {
		n := &t.Notes[i]
		if n.End() <= v.start || n.Start >= v.start+v.span || n.Pitch > v.top || n.Pitch <= v.top-v.rows {
			continue
		}
		r := v.rect(*n)
		k := fmt.Sprint("n", n.ID)
		fill := c.Mix(night, float32(max(0, 110-n.Vel))*.0027)
		selected := d.selected[n.ID]
		if b.hot(k) {
			fill = fill.Mix(ink, .17)
		}
		if selected {
			fill = fill.Mix(ink, .33)
		}
		if playing && n.Start <= d.tick && n.End() > d.tick {
			fill = ink
		}
		b.Fill(r, fill, 3)
		if selected {
			b.Border(pad(r, -1, -1), ink, 1.5, 4)
		}
		if r.W > 15 && v.rowH >= 12 && !v.drum {
			label := n.Lyric
			if label == "" {
				label = music.PitchName(n.Pitch)
			}
			if n.Locked {
				b.ic("lock", r.X+8, mid(r), 10, night)
			} else if (r.W >= 21 || n.Lyric != "") && !(d.curve && len(t.Regions) > 0) && len(n.Bend) == 0 {
				b.lbl(label, pad(r, 3, 0), min(11.6, r.H*.85), night, s.Semibold, 0, false)
			}
			if r.W > 32 {
				b.v(right(r)-4, r.Y+3, r.H-6, night.Alpha(.34))
			}
		}
		if len(n.Bend) > 0 {
			var path ui.Path
			for j, z := range n.Bend {
				xx := r.X + r.W*float32(j)/float32(max(1, len(n.Bend)-1))
				yy := mid(r) - float32(z)*v.rowH/100
				if j == 0 {
					path.MoveTo(xx, yy)
				} else {
					path.LineTo(xx, yy)
				}
			}
			b.StrokePath(&path, 1.45, mint)
		}
		z := b.hit(r, k, fmt.Sprintf("%s · %s   %.2f 拍   力度 %d   拖尾端改时值 · 双击编辑", n.Lyric, music.PitchName(n.Pitch), float64(n.Dur)/music.PPQ, n.Vel), nil)
		z.cursor = choose(d.tool == selectTool, s.CursorMove, s.CursorCrosshair)
		z.press = func(e ui.PointerEvent) { d.pressNote(v, n, e, false) }
		z.right = func() { d.noteMenu(n.ID, v.tick(d.mx)) }
		z.double = func() {
			if d.tool == selectTool {
				d.only(n.ID)
				d.noteSheet(n.ID)
			}
		}
		if d.tool == selectTool && r.W >= 13 {
			handle := b.hit(R(right(r)-min(7, r.W*.26), r.Y, min(8, r.W*.26+1), r.H), k+":size", "拖动调整时值", nil)
			handle.press = func(e ui.PointerEvent) { d.pressNote(v, n, e, true) }
			handle.cursor = s.CursorResizeEW
			handle.right = z.right
			handle.double = z.double
		}
	}
}
func (d *Studio) pressNote(v roll, n *music.Note, e ui.PointerEvent, resize bool) {
	t := d.track()
	if e.Mods&(ui.Shift|ui.Cmd) != 0 && d.tool == selectTool {
		if d.selected[n.ID] {
			delete(d.selected, n.ID)
		} else {
			d.selected[n.ID] = true
		}
		return
	}
	if !d.selected[n.ID] {
		d.only(n.ID)
	}
	if !d.editable() || n.Locked {
		return
	}
	switch d.tool {
	case eraseTool:
		d.only(n.ID)
		d.deleteNotes()
		return
	case cutTool:
		at := music.Snap(v.tick(e.X), d.grid)
		if at <= n.Start || at >= n.End() {
			at = n.Start + n.Dur/2
		}
		d.splitNote(n.ID, at)
		return
	case bendTool:
		if len(n.Bend) < 2 {
			n.Bend = make([]int, 48)
		}
		last := -1
		edit := func(x, y float32) {
			f := clamp(float64(v.tick(x)-n.Start)/float64(n.Dur), 0, 1)
			j := int(math.Round(f * float64(len(n.Bend)-1)))
			value := clamp(int((v.y(float32(n.Pitch))-y)*100/v.rowH), -200, 200)
			if last >= 0 && j != last {
				for k := min(last, j) + 1; k < max(last, j); k++ {
					n.Bend[k] = n.Bend[last] + (value-n.Bend[last])*(k-last)/(j-last)
				}
			}
			n.Bend[j] = value
			last = j
		}
		edit(e.X, e.Y)
		d.drag = &dragging{changed: true, move: edit, finish: func() { d.commit("编辑音高曲线") }}
		return
	}
	originals := map[int]music.Note{}
	minStart, low, high := d.project.End(), 127, 0
	for i, item := range t.Notes {
		if !d.selected[item.ID] || item.Locked {
			continue
		}
		originals[i] = item
		minStart = min(minStart, item.Start)
		low = min(low, item.Pitch)
		high = max(high, item.Pitch)
	}
	if d.player == nil {
		d.audition(t, *n)
	}
	g := &dragging{}
	d.drag = g
	g.move = func(x, y float32) {
		if abs(x-e.X)+abs(y-e.Y) < 3 && !g.changed {
			return
		}
		delta := music.Snap(v.tick(x)-v.tick(e.X), d.grid)
		dp := clamp(int(math.Round(float64((e.Y-y)/v.rowH))), -low, 127-high)
		for i, item := range originals {
			if resize {
				t.Notes[i].Dur = max(music.MinDuration, item.Dur+delta)
			} else {
				t.Notes[i].Start = item.Start + max(-minStart, delta)
				t.Notes[i].Pitch = item.Pitch + dp
			}
		}
		if delta != 0 || !resize && dp != 0 {
			g.changed = true
		}
	}
	g.finish = func() {
		if !g.changed {
			return
		}
		note := *n
		if d.commit(choose(resize, "调整音符时值", "移动音符")) && d.player == nil {
			d.audition(t, note)
		}
	}
}
func (b *brush) contour(v roll) {
	d := b.d
	t := d.track()
	p := d.shown()
	for _, reg := range t.Regions {
		take := p.Take(reg.TakeID)
		if take == nil || len(take.Curve) == 0 {
			continue
		}
		first := max(0, (reg.Offset+p.Frames(v.start-reg.Start))/music.Hop)
		last := min(len(take.Curve), 1+(reg.Offset+min(reg.Frames, p.Frames(v.start+v.span-reg.Start)))/music.Hop)
		var path ui.Path
		prev := float32(0)
		drew := false
		step := max(1, (last-first)/max(1, int(v.W*1.5)))
		for i := first; i < last; i += step {
			f := take.Curve[i]
			if f == 0 || i*music.Hop < reg.Offset {
				prev = 0
				continue
			}
			x := v.x(reg.Start + p.Ticks(i*music.Hop-reg.Offset))
			y := v.y(f)
			if prev == 0 || abs(f-prev) > 2.8 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
				drew = true
			}
			prev = f
		}
		if drew {
			b.StrokePath(&path, 3.0, night.Alpha(.41))
			b.StrokePath(&path, 1.55, gold)
		}
	}
}
func (b *brush) lane(v roll, r box, t *music.Track) {
	d := b.d
	b.flat(r, panel)
	b.h(r.X, r.Y, r.W, lineBright)
	head := R(r.X, r.Y, v.keys.W, r.H)
	names := []string{"力度", "颤音", "气声", "音分"}
	b.text(names[d.lane], r.X+10, r.Y+17, 34, 11.5, soft)
	b.ic("chevron-down", right(head)-14, r.Y+17, 12, muted)
	if r.H > 50 {
		b.text(choose(d.lane == 0, "1–127", choose(d.lane == 3, "±200", "0–100")), r.X+10, r.Y+39, head.W-13, 10.3, faint)
	}
	b.hit(head, "expression", "切换演奏参数", func() { d.choices(head, 121, names, d.lane, func(i int) { d.lane = i }) })
	b.v(right(head)-1, r.Y, r.H, line)
	b.crop(R(v.X, r.Y, v.W, r.H), func() {
		for bar := v.first(); bar < v.last(); bar++ {
			b.v(v.x(bar*v.unit), r.Y+1, r.H-1, lineBright)
		}
		b.h(v.X, mid(r), v.W, line)
		for i := range t.Notes {
			n := &t.Notes[i]
			if n.Start < v.start || n.Start >= v.start+v.span {
				continue
			}
			x := v.x(n.Start) + 4
			norm := []float32{float32(n.Vel) / 127, float32(n.Vibrato) / 100, float32(n.Breath) / 100, (float32(n.Cents) + 200) / 400}[d.lane]
			h := (r.H - 14) * norm
			c := choose(d.selected[n.ID], ink, palette[t.Color])
			y := bottom(r) - 7 - h
			b.Fill(R(x-1.5, y, 3, h+2), c.Alpha(.65), 1.5)
			b.dot(x, y, 3.3, c)
			key := fmt.Sprint("lane", n.ID)
			z := b.hit(R(x-5, r.Y, 10, r.H), key, "上下拖动调整"+names[d.lane], nil)
			z.cursor = s.CursorResizeNS
			z.press = func(e ui.PointerEvent) {
				if !d.editable() || n.Locked {
					return
				}
				d.only(n.ID)
				edit := func(x, y float32) {
					f := clamp((bottom(r)-7-y)/(r.H-14), 0, 1)
					switch d.lane {
					case 0:
						n.Vel = max(1, int(ri(f*127)))
					case 1:
						n.Vibrato = int(ri(f * 100))
					case 2:
						n.Breath = int(ri(f * 100))
					case 3:
						n.Cents = int(ri(f*400)) - 200
					}
				}
				edit(e.X, e.Y)
				d.drag = &dragging{changed: true, move: edit, finish: func() { d.commit("修改" + names[d.lane]) }}
			}
		}
	})
}
func (d *Studio) noteMenu(id, at int) {
	if !d.selected[id] {
		d.only(id)
	}
	items := []option{{"全选音符", "", "Ctrl+A", d.selectAll}, {"粘贴到这里", "clipboard-paste", "Ctrl+V", func() { d.pasteNotes(at) }}}
	if id != 0 {
		items = []option{
			{"音符与歌词…", "pencil", "Enter", func() { d.noteSheet(id) }},
			{"复制", "copy", "Ctrl+C", func() { d.copyNotes() }}, {"重复", "copy-plus", "Ctrl+D", d.duplicateNotes},
			{"从这里切分", "scissors", "", func() { d.splitNote(id, at) }}, {"合并", "combine", "Ctrl+J", d.mergeNotes},
			{"量化", "magnet", "Q", d.quantize}, {"锁定 / 解锁", "lock", "Ctrl+L", d.lockNotes},
			{"重置音高曲线", "rotate-ccw", "", func() { d.modify("重置音高曲线", func(n *music.Note) { n.Bend = nil; n.Slide = 0; n.Cents = 0 }) }}, {},
			{"删除", "trash-2", "Del", d.deleteNotes},
		}
	}
	d.pop(R(d.mx, d.my, 0, 0), 203, items...)
}

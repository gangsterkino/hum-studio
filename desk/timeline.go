package desk

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/singers"
	"math"
	"slices"
)

type scale struct {
	box
	start, span, unit int
}

func makeScale(r box, p *music.Project, first, count int) scale {
	return scale{r, first * p.BarTicks(), count * p.BarTicks(), p.BarTicks()}
}
func (a scale) x(tick int) float32 { return a.X + float32(tick-a.start)*a.W/float32(a.span) }
func (a scale) tick(x float32) int {
	return a.start + int(math.Round(float64((x-a.X)/a.W*float32(a.span))))
}
func (a scale) barWidth() float32 { return a.W * float32(a.unit) / float32(a.span) }
func (a scale) first() int        { return a.start / a.unit }
func (a scale) last() int         { return (a.start + a.span) / a.unit }

func (b *brush) ruler(a scale, arr bool) {
	d := b.d
	p := d.shown()
	r := a.box
	b.flat(r, panelAlt)
	l, h := max(r.X, a.x(d.loopL)), min(right(r), a.x(d.loopR))
	if d.loop && h > l {
		b.flat(R(l, r.Y, h-l, r.H), accent.Alpha(.12))
		b.flat(R(l, r.Y, h-l, 2), accent)
	}
	step := 1
	for a.barWidth()*float32(step) < 31 {
		step *= 2
	}
	for i := a.first(); i < a.last(); i++ {
		x := a.x(i * a.unit)
		if i%step == 0 {
			b.v(x, bottom(r)-7, 7, faint)
			b.mono(fmt.Sprint(i+1), R(x+7, r.Y, 42, r.H-1), 11.5, soft, 0)
		}
		if a.barWidth() > 42 {
			for beat := 1; beat < p.Beats; beat++ {
				xx := a.x(i*a.unit + beat*music.PPQ)
				b.v(xx, bottom(r)-5, 5, lineBright)
				if a.barWidth() > float32(p.Beats)*55 {
					b.mono(fmt.Sprintf("%d.%d", i+1, beat+1), R(xx+5, r.Y, 38, r.H), 10.5, faint, 0)
				}
			}
		}
	}
	b.h(r.X, bottom(r)-1, r.W, line)
	z := b.hit(r, choose(arr, "arr-ruler", "roll-ruler"), "单击定位 · 拖出循环范围 · Ctrl + 滚轮缩放", nil)
	z.press = func(e ui.PointerEvent) {
		if d.recording {
			return
		}
		at := clamp(a.tick(e.X), 0, p.End()-1)
		moved := false
		d.drag = &dragging{move: func(x, y float32) {
			if abs(x-e.X) < 5 {
				return
			}
			moved = true
			now := clamp(a.tick(x), 0, p.End())
			d.loopL = max(0, music.Snap(min(at, now), max(d.grid, 60)))
			d.loopR = min(p.End(), music.Snap(max(at, now), max(d.grid, 60)))
			d.loopL = min(d.loopL, p.End()-60)
			d.loopR = max(d.loopR, d.loopL+60)
			d.loop = true
		}, finish: func() {
			if moved {
				d.seek(d.loopL)
				d.refresh()
			} else {
				d.seek(music.Snap(at, d.grid))
			}
		}}
	}
	z.right = func() { d.loopL = 0; d.loopR = p.End(); d.loop = false; d.refresh() }
	b.wheel(r, func(e ui.ScrollEvent) { d.scrollTime(arr, e) })
}
func (b *brush) playhead(a scale, top, end float32) {
	d := b.d
	tick := d.tick
	if d.recording {
		tick = d.recordStart + d.project.Ticks(d.recordFrames)
	}
	x := ri(a.x(tick))
	if x < a.X || x > right(a.box) {
		return
	}
	c := choose(d.recording, coral, lavenderLight)
	b.v(x, top+4, end-top-4, c)
	var marker ui.Path
	marker.MoveTo(x-5, top+1).LineTo(x+5, top+1).LineTo(x+5, top+7).LineTo(x, top+12).LineTo(x-5, top+7).Close()
	b.FillPath(&marker, c)
}
func (b *brush) arrangement(r box) {
	d := b.d
	p := d.shown()
	head := ri(clamp(r.W*.184, 166, 191))
	headerH := float32(32)
	band := float32(26)
	if r.H < 295 {
		headerH = 28
		band = 22
	}
	rail := R(r.X, r.Y, head, r.H)
	area := R(right(rail), r.Y, r.W-head, r.H)
	b.flat(r, bg)
	b.flat(rail, panel)
	b.flat(R(r.X, r.Y, head, headerH), panelAlt)
	b.bold("音轨", r.X+15, r.Y+headerH/2, 49, 13, ink)
	b.text(fmt.Sprintf("%02d", len(p.Tracks)), r.X+51, r.Y+headerH/2, 22, 11.5, faint)
	for i, ic := range []string{"minus", "plus"} {
		x := right(rail) - 84 + float32(i)*24
		b.tool(square(x, r.Y+headerH/2, 22), "arrZoom"+ic, ic, choose(i == 0, "缩小编曲视图", "放大编曲视图"), false, func() { d.zoom(true, choose(i == 0, 1, -1)) })
	}
	add := square(right(rail)-22, r.Y+headerH/2, 25)
	b.tool(add, "addtrack", "plus", "新增音轨", true, func() { d.addTrackMenu(add) })
	a := makeScale(R(area.X, area.Y, area.W, headerH), p, d.arrStart, d.arrBars)
	b.ruler(a, true)
	base := bottom(a.box)
	for i, it := range []struct{ name, icon string }{{"段落", "flag"}, {"和弦", "music"}} {
		top := base + float32(i)*band
		rr := R(rail.X, top, head, band)
		id := "lane:" + it.name
		b.flat(rr, choose(b.hot(id), raised, panel))
		b.ic(it.icon, r.X+22, mid(rr), 13, muted)
		b.text(it.name, r.X+38, mid(rr), 52, 11.8, muted)
		b.ic(choose(i == 0, "ellipsis", "sparkles"), right(rail)-21, mid(rr), 14, choose(i == 0, muted, accent))
		b.hit(rr, id, choose(i == 0, "编辑当前段落", "选择一组和弦并生成伴奏"), func() {
			if i == 0 {
				d.sectionSheet(d.bar())
			} else {
				d.arrangeSheet()
			}
		})
		b.h(rr.X, bottom(rr)-1, head, line)
	}
	b.crop(R(area.X, base, area.W, band*2), func() {
		aFirst := a.first()
		for i := aFirst; i < a.last(); {
			lo, hi := p.SectionAt(i)
			bar := p.Bars[lo]
			x := a.x(i * a.unit)
			end := a.x(min(hi, a.last()) * a.unit)
			part := R(x+1, base+1, end-x-2, band-3)
			key := fmt.Sprint("part", lo)
			c := choose(lo == 0, accent, palette[(lo+2)%len(palette)])
			if i > 0 && lo != 0 {
				c = choose(lo%3 == 0, mint, palette[3])
			}
			b.Fill(part, c.Alpha(choose(b.hot(key), float32(.25), float32(.13))), 3)
			if part.W > 42 {
				b.dot(x+13, mid(part), 2.6, c)
				b.text(choose(bar.Section != "", bar.Section, "段落"), x+24, mid(part), part.W-24, 11.8, c)
			}
			b.hit(part, key, "编辑段落 · 复制、移动或延长", func() { d.sectionSheet(lo) })
			i = hi
		}
		step := 1
		for a.barWidth()*float32(step) < 28 {
			step *= 2
		}
		for i := a.first(); i < a.last(); i += step {
			x := a.x(i * a.unit)
			rr := R(x+1, base+band+1, a.barWidth()*float32(step)-2, band-3)
			bar := p.Bars[i]
			key := fmt.Sprint("chord", i)
			b.Fill(rr, choose(b.hot(key), hoverFill, raised), 3)
			if bar.Chord != "" {
				b.lbl(bar.Chord, pad(rr, 8, 0), 12.5, soft, s.Semibold, 0, false)
			} else {
				b.ic("plus", rr.X+14, mid(rr), 12, faint)
			}
			if bar.Locked {
				b.ic("lock", right(rr)-12, mid(rr), 11, gold)
			}
			z := b.hit(rr, key, fmt.Sprintf("第 %d 小节 · 编辑和弦与转位", i+1), func() { d.chordSheet(i) })
			z.right = func() { d.edit("切换和弦锁定", func() { d.project.Bars[i].Locked = !bar.Locked }) }
		}
	})
	tr := R(r.X, base+2*band, r.W, r.H-headerH-2*band)
	rowH := ri(clamp(tr.H/5, 37, 62))
	if rowH*5 > tr.H && tr.H >= 185 {
		rowH = tr.H / 5
	}
	content := rowH * float32(len(p.Tracks))
	d.trackOffset = clamp(d.trackOffset, 0, max(0, content-tr.H))
	b.crop(tr, func() {
		for i := a.first(); i < a.last(); i++ {
			if a.barWidth() > 3 {
				b.v(a.x(i*a.unit), tr.Y, tr.H, line)
			}
		}
		for i, t := range p.Tracks {
			y := tr.Y + rowH*float32(i) - d.trackOffset
			if y >= bottom(tr) || y+rowH <= tr.Y {
				continue
			}
			h := R(rail.X, y, rail.W, rowH)
			clip := R(area.X, y, area.W, rowH)
			b.trackHead(h, t, i)
			b.clips(clip, a, t)
			b.h(r.X, y+rowH-1, r.W, line.Alpha(.72))
		}
		if content+34 < tr.H {
			a := R(r.X+8, tr.Y+content+7, head-16, 27)
			b.pill(a, "newtrack", "plus", "添加音轨", "新增音轨", 4, func() { d.addTrackMenu(a) })
			if len(p.Tracks) < 2 && len(p.Tracks[0].Notes) == 0 && len(p.Tracks[0].Regions) == 0 && tr.H-content > 100 {
				b.empty(R(area.X, tr.Y+content, area.W, tr.H-content), "mic", "哼一段旋律，或拖入音频和 MIDI", "录制哼唱", d.recordSheet)
			}
		}
	})
	if content > tr.H {
		b.scrollY(tr, content, &d.trackOffset)
	}
	b.wheel(tr, func(e ui.ScrollEvent) {
		dx, dy := e.Distance()
		if e.Mods&(ui.Shift|ui.Cmd) != 0 || abs(dx) > abs(dy) || content <= tr.H {
			d.scrollTime(true, e)
		} else {
			d.trackOffset = clamp(d.trackOffset+dy, 0, max(0, content-tr.H))
		}
	})
	b.v(area.X-1, r.Y, r.H, line)
	b.playhead(a, r.Y, bottom(r))
}
func (b *brush) trackHead(r box, t *music.Track, index int) {
	d := b.d
	selected := t.ID == d.trackID
	c := palette[t.Color]
	y := mid(r)
	x := r.X
	k := fmt.Sprint("track", t.ID)
	b.flat(r, choose(selected, panel.Mix(c, .105), choose(b.hot(k), panelAlt, panel)))
	b.flat(R(x, r.Y+1, 3, r.H-2), c.Alpha(choose(selected, float32(1), float32(.5))))
	z := b.hit(r, k, t.Name+" · 双击重命名 · 右键更多", func() { d.focusTrack(t.ID); d.editorTab = 0 })
	z.right = func() { d.focusTrack(t.ID); d.trackMenu(t.ID) }
	z.double = func() { d.renameTrack(t.ID) }
	x += 12
	b.Fill(square(x+13, y, 27), c.Alpha(.125), 6)
	b.ic(music.Inst(t.Kind).Icon, x+13, y, 16, c)
	x += 35
	avail := right(r) - x - 55
	if r.H >= 46 {
		b.bold(t.Name, x, y-8, avail, 12.4, choose(selected, ink, soft))
		desc := choose(t.Kind == music.Audio, "Audio", choose(t.Kind == music.Voice, "Vocal", "MIDI"))
		if v, ok := singers.Lookup(t.SingerID); ok && t.Kind == music.Voice {
			desc = "→ " + v.Name
		}
		b.text(desc, x, y+9, avail-choose(t.Locked || b.hot(k), float32(12), 0), 10.5, muted)
		if t.Locked || b.hot(k) {
			b.ic(choose(t.Locked, "lock", "lock-open"), x+avail-5, y+9, 11, choose(t.Locked, gold, faint))
		}
	} else {
		b.bold(t.Name, x, y, avail, 12.2, soft)
		if t.Locked {
			b.ic("lock", x-8, y-10, 10, gold)
		}
	}
	for i, symbol := range []string{"M", "S"} {
		a := square(right(r)-42+float32(i)*23, y, 20)
		key := fmt.Sprint("toggle", t.ID, symbol)
		flag := choose(i == 0, t.Mute, t.Solo)
		color := choose(i == 0, coral, gold)
		b.Fill(a, choose(flag, color, choose(b.hot(key), lineBright, raised)), 4)
		b.lbl(symbol, a, 10.5, choose(flag, night, muted), s.Semibold, .5, false)
		b.hit(a, key, choose(i == 0, "静音", "独奏")+" · "+t.Name, func() { d.toggleTrack(choose(i == 0, "mute", "solo"), t.ID) })
	}
	if d.player != nil {
		b.meter(R(x, bottom(r)-5, right(r)-x-12, 2), d.meters[t.ID])
	}
}
func (b *brush) clips(r box, a scale, t *music.Track) {
	d := b.d
	p := d.shown()
	c := palette[t.Color]
	selected := t.ID == d.trackID
	if selected {
		b.flat(r, c.Alpha(.038))
	}
	lo, hi := 127, 0
	for _, n := range t.Notes {
		lo = min(lo, n.Pitch)
		hi = max(hi, n.Pitch)
	}
	id := fmt.Sprint("cliplane", t.ID)
	z := b.hit(r, id, "定位并打开音轨 · 右键音轨选项", nil)
	z.press = func(e ui.PointerEvent) {
		if d.recording {
			return
		}
		d.focusTrack(t.ID)
		d.editorTab = 0
		d.seek(music.Snap(a.tick(e.X), d.grid))
	}
	z.right = func() { d.focusTrack(t.ID); d.trackMenu(t.ID) }
	b.crop(r, func() {
		if t.Kind == music.Audio {
			for _, reg := range t.Regions {
				take := p.Take(reg.TakeID)
				x, end := a.x(reg.Start), a.x(reg.Start+p.Ticks(reg.Frames))
				rc := R(x+2, r.Y+4, end-x-4, r.H-9)
				b.Fill(rc, c.Alpha(.135), 5)
				b.Border(rc, c.Alpha(.4), 1, 5)
				b.waveform(pad(rc, 4, 4), take, reg, c.Alpha(.91))
				if t.Mute && rc.W > 80 {
					b.ic("volume-x", rc.X+14, rc.Y+10, 11, c)
				}
			}
			return
		}
		for i := a.first(); i < a.last(); {
			_, endBar := p.SectionAt(i)
			endBar = min(a.last(), endBar)
			start, end := i*a.unit, endBar*a.unit
			any := false
			for _, n := range t.Notes {
				if n.Start < end && n.End() > start {
					any = true
					break
				}
			}
			if any {
				x, ex := a.x(start), a.x(end)
				rc := R(x+2, r.Y+4, ex-x-4, r.H-9)
				c1 := c
				if t.Mute {
					c1 = c.Mix(panel, .54)
				}
				bgOn := choose(selected, float32(.31), float32(.16))
				b.Fill(rc, c1.Alpha(bgOn), 5)
				b.Border(rc, c1.Alpha(choose(selected, float32(.92), float32(.42))), 1, 5)
				b.Fill(R(rc.X+1, rc.Y+4, 2, rc.H-8), c1.Alpha(.89), 1)
				inside := pad(rc, 5, 6)
				for _, n := range t.Notes {
					if n.Start >= end || n.End() <= start {
						continue
					}
					left := max(inside.X, a.x(n.Start)+1)
					w := max(1, min(right(inside), a.x(n.End())-1)-left)
					y := mid(rc)
					if hi != lo {
						y = inside.Y + float32(hi-n.Pitch)/float32(hi-lo)*inside.H
					}
					if t.Kind == music.Drums {
						w = min(w, 4)
					}
					b.Fill(R(left, ri(y)-1, w, choose(selected, float32(3), float32(2.5))), c1.Alpha(.96), 1)
				}
			}
			i = endBar
		}
	})
}
func (b *brush) waveform(r box, take *music.Take, reg music.Region, c col) {
	if take == nil || len(take.Peaks) == 0 || r.W < 1 {
		return
	}
	b.h(r.X, mid(r), r.W, c.Alpha(.28))
	step := float32(2)
	if r.W < 300 {
		step = 1.45
	}
	for x := max(r.X, b.clip.X); x < min(right(r), right(b.clip)); x += step {
		lo := (reg.Offset + int((x-r.X)/r.W*float32(reg.Frames))) / 256
		hi := (reg.Offset+int((x+step-r.X)/r.W*float32(reg.Frames)))/256 + 1
		if lo < 0 || lo >= len(take.Peaks) {
			continue
		}
		bins := take.Peaks[lo:min(len(take.Peaks), hi)]
		var sum float32
		for _, v := range bins {
			sum += v
		}
		peak := slices.Max(bins)
		level := sum / float32(len(bins))
		// The dim outer envelope keeps transients visible even when zoomed
		// far out. The brighter core follows sustained energy rather than peaks.
		// A square-root scale brings out quiet notes without drawing loud
		// but unclipped vocals as a solid block.
		h := max(1, float32(math.Sqrt(float64(min(1, peak))))*r.H)
		body := max(1, float32(math.Sqrt(float64(min(1, level))))*r.H*.83)
		b.Fill(R(x, mid(r)-h/2, step*.91, h), c.Alpha(.48), .55)
		b.Fill(R(x, mid(r)-body/2, step*.76, body), c, .55)
	}
}

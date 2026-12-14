package desk

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"humstudio/music"
	"math"
)

func (b *brush) audioView(r box) {
	d := b.d
	t := d.track()
	p := d.shown()
	a := makeScale(R(r.X, r.Y, r.W, 25), p, d.rollStart, d.rollBars)
	b.ruler(a, false)
	area := R(r.X, r.Y+25, r.W, r.H-64)
	b.crop(area, func() {
		for i := a.first(); i < a.last(); i++ {
			b.v(a.x(i*a.unit), area.Y, area.H, line)
		}
		for i, reg := range t.Regions {
			take := p.Take(reg.TakeID)
			rc := R(a.x(reg.Start), area.Y+16, a.x(reg.Start+p.Ticks(reg.Frames))-a.x(reg.Start), area.H-32)
			c := palette[t.Color]
			b.Fill(rc, c.Alpha(.08), 7)
			b.Border(rc, c.Alpha(.4), 1, 7)
			b.waveform(pad(rc, 5, 10), take, reg, c)
			z := b.hit(rc, fmt.Sprint("reg", i), "拖动定位录音 · 双击试听原始素材", nil)
			z.cursor = s.CursorGrab
			z.double = func() { d.listen(take) }
			z.press = func(e ui.PointerEvent) {
				if !d.editable() {
					return
				}
				drag := &dragging{}
				drag.move = func(x, y float32) {
					dt := music.Snap(a.tick(x)-a.tick(e.X), d.grid)
					t.Regions[i].Start = max(0, reg.Start+dt)
					drag.changed = drag.changed || dt != 0
				}
				drag.finish = func() {
					if drag.changed {
						d.commit("移动音频片段")
					} else {
						d.seek(a.tick(e.X))
					}
				}
				d.drag = drag
			}
		}
	})
	b.wheel(area, func(e ui.ScrollEvent) { d.scrollTime(false, e) })
	b.playhead(a, r.Y, bottom(area))
	b.text("拖动移动录音  ·  双击试听原始素材  ·  Ctrl + 滚轮缩放", r.X+17, bottom(r)-21, r.W-150, 12, muted)
	if len(t.Regions) > 0 {
		b.pill(R(right(r)-114, bottom(r)-34, 100, 27), "listen", "headphones", "试听原音", "试听未处理的录音", 2, func() { d.listen(p.Take(t.Regions[0].TakeID)) })
	}
}
func (b *brush) lyrics(r box) {
	d := b.d
	p := d.shown()
	t := d.track()
	if len(t.Notes) == 0 || t.Kind == music.Drums {
		b.empty(r, "whole-word", "请选择一条有旋律的音轨", "返回卷帘", func() { d.editorTab = 0 })
		return
	}
	cols := max(2, int((r.W-88)/70))
	height := float32(78)
	list := pad(r, 11, 7)
	y := list.Y - d.lyricOffset
	b.crop(list, func() {
		for i := 0; i < len(t.Notes); {
			bar := t.Notes[i].Start / p.BarTicks()
			b.mono(fmt.Sprintf("%02d", bar+1), R(r.X+13, y, 40, height), 13, muted, .5)
			for col := 0; i < len(t.Notes) && col < cols && t.Notes[i].Start/p.BarTicks() == bar; col++ {
				n := t.Notes[i]
				i++
				rc := R(list.X+47+float32(col)*70, y+4, 63, height-8)
				if inter(rc, list).H <= 0 {
					continue
				}
				key := fmt.Sprint("lyric:", n.ID)
				active := d.selected[n.ID] || d.player != nil && n.Start <= d.tick && n.End() > d.tick
				b.Fill(rc, choose(active, accent.Alpha(.19), choose(b.hot(key), hoverFill, raised)), 6)
				if active {
					b.Border(rc, accent, 1, 6)
				}
				b.mono(music.PitchName(n.Pitch), R(rc.X, rc.Y+3, rc.W, 16), 11.5, accent, .5)
				b.lbl(choose(n.Lyric != "", n.Lyric, "—"), R(rc.X+4, rc.Y+17, rc.W-8, 29), 17, ink, s.Semibold, .5, false)
				b.center(engine.Pronounce(n), R(rc.X+3, rc.Y+45, rc.W-6, 20), 11.7, muted)
				z := b.hit(rc, key, "单击试听 · 双击改字与发音", func() { d.only(n.ID); d.seek(n.Start); d.audition(t, n) })
				z.double = func() { d.only(n.ID); d.noteSheet(n.ID) }
			}
			y += height
		}
	})
	b.scrollY(r, y-list.Y+d.lyricOffset+12, &d.lyricOffset)
}
func (b *brush) mixer(r box) {
	d := b.d
	p := d.shown()
	width := clamp(r.W/float32(min(7, len(p.Tracks)+1)), 120, 180)
	master := R(right(r)-width, r.Y, width, r.H)
	list := R(r.X, r.Y, r.W-width, r.H)
	content := float32(len(p.Tracks)) * width
	d.mixOffset = clamp(d.mixOffset, 0, max(0, content-list.W))
	b.crop(list, func() {
		for i, t := range p.Tracks {
			rc := R(list.X+float32(i)*width-d.mixOffset, list.Y, width, list.H)
			if inter(rc, list).W > 0 {
				b.channel(rc, t)
			}
		}
	})
	if content > list.W {
		b.wheel(list, func(e ui.ScrollEvent) {
			dx, dy := e.Distance()
			d.mixOffset = clamp(d.mixOffset+dx+dy, 0, content-list.W)
		})
		b.Fill(R(list.X+d.mixOffset*list.W/content, bottom(list)-4, list.W*list.W/content, 3), faint, 2)
	}
	b.channel(master, nil)
}
func (b *brush) channel(r box, t *music.Track) {
	d := b.d
	title := "主输出"
	id := 0
	c := mint
	field := &d.shown().Master
	value := max(d.masterL, d.masterR)
	if t != nil {
		title = t.Name
		id = t.ID
		c = palette[t.Color]
		field = &t.Gain
		value = d.meters[id]
	}
	b.flat(r, choose(id == d.trackID || id == 0, panelAlt, panel))
	b.v(right(r)-1, r.Y, r.H, line)
	b.flat(R(r.X+6, r.Y+3, r.W-12, 2), c)
	name := R(r.X+5, r.Y+8, r.W-10, 27)
	b.lbl(title, name, 12.5, ink, s.Semibold, .5, false)
	bottomPad := float32(36)
	y := r.Y + 39
	if t != nil {
		b.hit(name, fmt.Sprint("mixtrack", id), "在检查器编辑效果器", func() { d.focusTrack(id); d.showInspector = true })
		for i, symbol := range []string{"M", "S"} {
			flag := choose(i == 0, t.Mute, t.Solo)
			b.pill(R(cx(r)-40+float32(i)*43, y, 37, 23), fmt.Sprint(id, symbol), "", symbol, choose(i == 0, "静音", "独奏"), choose(flag, 2, 0), func() { d.toggleTrack(choose(i == 0, "mute", "solo"), id) })
		}
		if r.H >= 235 {
			b.slider(R(r.X+16, y+34, r.W-32, 38), fmt.Sprint("pan", id), "声像", fmtPan(t.Pan), (t.Pan+1)/2, c, func(v float64) {
				t.Pan = v*2 - 1
				if math.Abs(t.Pan) < .04 {
					t.Pan = 0
				}
			}, "声像 · "+title)
		}
		if r.H >= 318 {
			b.slider(R(r.X+16, y+80, r.W-32, 38), fmt.Sprint("fx", id), "混响", pct(t.Reverb), t.Reverb, c, func(v float64) { t.Reverb = v }, "混响 · "+title)
		}
	} else {
		b.ic("headphones", cx(r), y+12, 20, c)
	}
	switch {
	case r.H >= 318:
		y += 129
	case r.H >= 235:
		y += 83
	default:
		y += 33
	}
	h := max(25, bottom(r)-bottomPad-y)
	fx, fy := cx(r)-14, y+h-h*float32(*field/1.5)
	b.Fill(R(fx-3, y, 6, h), bg, 3)
	b.Fill(R(fx-3, fy, 6, y+h-fy), c, 3)
	for i := range 9 {
		b.h(fx-24, y+float32(i)*h/8, choose(i%2 == 0, float32(10), float32(5)), faint)
	}
	b.Fill(R(fx-10, fy-6, 20, 12), soft, 3)
	b.h(fx-8, fy, 16, night)
	for k := range 2 {
		x := cx(r) + 12 + float32(k)*7
		if id == 0 {
			value = choose(k == 0, d.masterL, d.masterR)
		}
		b.Fill(R(x, y, 4, h), bg, 2)
		mh := h * float32(math.Sqrt(float64(clamp(value, 0, 1))))
		b.Fill(R(x, y+h-mh, 4, mh), mint, 2)
	}
	b.mono(fmtDB(*field), R(r.X, bottom(r)-29, r.W, 20), 12.6, c, .5)
	z := b.hit(R(fx-17, y-6, 34, h+12), fmt.Sprint("fader", id), "上下拖动音量推子", nil)
	z.cursor = s.CursorResizeNS
	z.press = func(e ui.PointerEvent) {
		if !d.available() {
			return
		}
		f := func(xx, yy float32) { *field = clamp(1.5*float64(1-(yy-y)/h), 0, 1.5) }
		f(e.X, e.Y)
		d.drag = &dragging{move: f, changed: true, finish: func() { d.commit("调整音量 · " + title) }}
	}
}
func (b *brush) historyList(r box) {
	d := b.d
	b.text("点击任一版本恢复，继续编辑后会替换后续版本。", r.X+20, r.Y+22, r.W-30, 12, muted)
	list := R(r.X+10, r.Y+43, r.W-20, r.H-48)
	h := float32(40)
	b.crop(list, func() {
		for i := len(d.history) - 1; i >= 0; i-- {
			v := d.history[i]
			k := fmt.Sprint("rev", i)
			y := list.Y + float32(len(d.history)-1-i)*h - d.historyOffset
			a := R(list.X, y, list.W, h-3)
			if d.rev == i || b.hot(k) {
				b.Fill(a, choose(d.rev == i, accent.Alpha(.17), raised), 6)
			}
			b.ic(choose(i == d.rev, "check", choose(v.project == d.saved, "save", "history")), a.X+20, mid(a), 14, choose(d.rev == i, accent, muted))
			b.text(v.label, a.X+42, mid(a), a.W-149, 12.5, ink)
			b.end(v.when.Format("15:04:05"), right(a)-22, mid(a), 108, 12, muted)
			b.hit(a, k, "恢复到这个版本", func() {
				if d.available() {
					d.restore(i)
				}
			})
		}
	})
	b.scrollY(list, h*float32(len(d.history)), &d.historyOffset)
}

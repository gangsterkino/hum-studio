package desk

import (
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
)

func (b *brush) panelTitle(r box, ic, title string) {
	b.flat(r, panel)
	b.ic(ic, r.X+23, mid(r), 16, muted)
	b.bold(title, r.X+40, mid(r), r.W-78, 13.4, ink)
	b.h(r.X, bottom(r)-1, r.W, line)
}

var libraryColors = []int{0, 2, 2, 6, 3, 5, 4, 7, 1}

func (b *brush) library(r box) {
	d := b.d
	p := d.shown()
	b.flat(r, panel)
	top := R(r.X, r.Y, r.W, 43)
	b.panelTitle(top, "library", "资源库")
	if d.libraryFilter != "" {
		b.tool(square(right(r)-23, mid(top), 26), "clear-search", "x", "清除筛选", true, func() { d.libraryFilter = "" })
	} else {
		b.tool(square(right(r)-23, mid(top), 27), "search", "search", "搜索音源", false, d.searchSheet)
	}
	seg := R(r.X+12, bottom(top)+12, r.W-24, 30)
	b.Fill(seg, bg, 6)
	for i, name := range []string{"音源", "录音", "预设"} {
		btn := R(seg.X+float32(i)*seg.W/3, seg.Y, seg.W/3, seg.H)
		k := "lib:" + name
		if i == d.libraryTab || b.hot(k) {
			b.Fill(pad(btn, 2, 2), choose(i == d.libraryTab, raised, line), 5)
		}
		b.center(name, btn, 12, choose(i == d.libraryTab, ink, muted))
		b.hit(btn, k, name, func() { d.libraryTab = i; d.libOffset = 0 })
	}
	bottomH := float32(78)
	list := R(r.X, bottom(seg)+10, r.W, r.H-(bottom(seg)+10-r.Y)-bottomH)
	count := float32(0)
	b.crop(list, func() {
		at := list.Y - d.libOffset
		if d.libraryTab == 0 {
			if d.libraryFilter == "" {
				b.singerPortal(R(r.X+11, at+1, r.W-22, 36), "voices")
				b.localPortal(R(r.X+11, at+43, r.W-22, 35))
				at += 84
			}
			height := clamp((list.H-194)/9, 39, 53)
			groups := map[int]string{0: "人声", 1: "键盘", 3: "弦乐与贝斯", 6: "节奏与其他"}
			matched := 0
			if d.libraryFilter != "" {
				b.text("搜索 · "+d.libraryFilter, r.X+17, at+14, r.W-32, 11.4, muted)
				at += 27
			}
			for i, inst := range music.Instruments[:len(music.Instruments)-1] {
				if d.libraryFilter != "" && !strings.Contains(inst.Name+inst.Detail+inst.Kind+strings.Join(inst.Modes, ""), strings.ToLower(d.libraryFilter)) {
					continue
				}
				if title, ok := groups[i]; ok && d.libraryFilter == "" {
					b.text(title, r.X+17, at+14, r.W-32, 11.4, muted)
					at += 27
				}
				a := R(r.X+9, at+2, r.W-18, height-4)
				key := "inst:" + inst.Kind
				active := d.track().Kind == inst.Kind
				c := palette[libraryColors[i]]
				if b.hot(key) || active {
					b.Fill(a, choose(active, c.Alpha(.125), raised), 6)
				}
				well := square(a.X+21, mid(a), 29)
				b.Fill(well, c.Alpha(.12), 6)
				b.ic(inst.Icon, cx(well), mid(well), 17, c)
				b.lbl(inst.Name, R(a.X+44, a.Y, a.W-73, a.H), 12.8, choose(active, lavenderLight, soft), choose(active, s.Semibold, s.Regular), 0, false)
				b.hit(a, key, "试听 "+inst.Name+" · 双击添加音轨", func() {
					note := music.Note{ID: 1, Pitch: 64, Dur: 740, Vel: 96, Lyric: "啦"}
					if inst.Kind == music.Drums {
						note.Pitch = 38
					}
					if inst.Kind == music.Bass {
						note.Pitch = 40
					}
					t := music.New().AddTrack(inst.Kind, "")
					d.audition(t, note)
					d.message("试听 · "+inst.Detail, false)
				}).double = func() { d.addTrack(inst.Kind, "") }
				add := square(right(a)-16, mid(a), 23)
				b.tool(add, "plus:"+inst.Kind, "plus", "添加"+inst.Name+"轨", false, func() { d.addTrack(inst.Kind, "") })
				at += height
				matched++
			}
			if matched == 0 {
				b.empty(list, "search", "没有匹配的音源", "清除筛选", func() { d.libraryFilter = "" })
			}
		} else if d.libraryTab == 1 {
			if len(p.Takes) == 0 {
				b.empty(list, "mic", "还没有录音", "录制哼唱", d.recordSheet)
			}
			for i, a := range p.Takes {
				rc := R(r.X+12, at+5, r.W-24, 88)
				k := fmt.Sprint("take:", i)
				b.Fill(rc, choose(b.hot(k), hoverFill, raised), 7)
				b.ic("play", rc.X+16, rc.Y+18, 13, mint)
				b.bold(a.Name, rc.X+30, rc.Y+18, rc.W-58, 12, ink)
				b.waveform(R(rc.X+11, rc.Y+36, rc.W-22, 22), a, music.Region{Frames: a.Frames()}, mint)
				b.text(timeLabel(a.Frames()), rc.X+12, rc.Y+72, rc.W-22, 11, muted)
				b.hit(rc, k, "试听 · "+a.Name, func() { d.listen(a) })
				act := square(right(rc)-16, rc.Y+17, 23)
				b.tool(act, "take-add:"+k, "plus", "从这个素材添加音轨", false, func() { d.useTake(a) })
				at += 98
			}
		} else {
			for i, it := range []struct{ name, desc, icon string }{{"流行组合", "柱式和弦 · 贝斯 · 鼓", "piano"}, {"夜色抒情", "分解和弦 · 弦乐", "music-2"}, {"爵士律动", "七和弦 · 切分鼓点", "drum"}, {"三度和声", "跟随调式叠加新声部", "mic-vocal"}, {"指弹吉他", "分解和弦伴奏", "guitar"}} {
				rc := R(r.X+9, at+2, r.W-18, 55)
				key := "preset:" + it.name
				if b.hot(key) {
					b.Fill(rc, raised, 6)
				}
				b.ic(it.icon, rc.X+18, mid(rc), 17, palette[i])
				b.bold(it.name, rc.X+36, rc.Y+17, rc.W-40, 12.7, ink)
				b.text(it.desc, rc.X+36, rc.Y+38, rc.W-40, 11, muted)
				b.hit(rc, key, "试听新方案 · "+it.name, func() {
					if i < 3 {
						d.arrange(i, i, 0, len(p.Bars), i == 1)
						return
					}
					d.runAssist(choose(i == 3, "加三度和声", "吉他"), 0, len(p.Bars), false)
				})
				at += 59
			}
		}
		count = at - list.Y + d.libOffset
	})
	b.scrollY(list, count, &d.libOffset)
	y := bottom(r) - bottomH
	b.h(r.X+12, y, r.W-24, line)
	b.pill(R(r.X+13, y+12, r.W-26, 31), "lib-import", "upload", "导入素材", "导入音频、曲谱或 MIDI", 0, func() { d.pick(true) })
	b.center("支持拖放文件", R(r.X, y+45, r.W, 23), 11.2, faint)
}

func fmtDB(v float64) string {
	if v < .0001 {
		return "−∞ dB"
	}
	return fmt.Sprintf("%+.1f dB", 20*math.Log10(v))
}
func fmtPan(v float64) string {
	if math.Abs(v) < .02 {
		return "居中"
	}
	return fmt.Sprintf("%s %d", choose(v < 0, "L", "R"), int(math.Round(math.Abs(v)*100)))
}
func pct(v float64) string { return fmt.Sprintf("%.0f%%", v*100) }
func (b *brush) inspector(r box) {
	d := b.d
	t := d.track()
	inst := music.Inst(t.Kind)
	c := palette[t.Color]
	b.flat(r, panel)
	top := R(r.X, r.Y, r.W, 43)
	b.panelTitle(top, "sliders-horizontal", "检查器")
	more := square(right(top)-23, mid(top), 27)
	b.tool(more, "inspector-menu", "ellipsis", "音轨菜单", false, func() { d.trackMenu(t.ID) })
	list := R(r.X, bottom(top), r.W, r.H-top.H)
	x := r.X + 17
	w := r.W - 34
	contentH := float32(0)
	b.crop(list, func() {
		y := list.Y + 16 - d.inspectOffset
		b.ic(inst.Icon, x+9, y+10, 17, c)
		b.bold(t.Name, x+26, y+10, w-53, 14, ink)
		b.hit(R(x+22, y-1, w-48, 24), "rename-this", "重命名音轨  F2", func() { d.renameTrack(t.ID) })
		b.tool(square(x+w-9, y+10, 24), "lock-track", choose(t.Locked, "lock", "lock-open"), "锁定音轨 · 保护内容", t.Locked, func() { d.toggleTrack("lock", t.ID) })
		y += 36
		section := func(name string) {
			b.h(x, y, w, line)
			b.bold(name, x, y+22, w-5, 12.5, soft)
			y += 43
		}
		if n := d.note(); n != nil {
			rc := R(x, y, w, 34)
			b.Fill(rc, c.Alpha(.14), 6)
			b.bold(music.PitchName(n.Pitch), x+10, mid(rc), 40, 13, c)
			desc := fmt.Sprintf("%.2f 拍", float64(n.Dur)/music.PPQ)
			if len(d.selected) > 1 {
				desc = fmt.Sprintf("已选 %d 音", len(d.selected))
			} else if n.Lyric != "" {
				desc = n.Lyric + " · " + engine.Pronounce(*n)
			}
			b.text(desc, x+48, mid(rc), w-80, 12, ink)
			b.ic("pencil", x+w-16, mid(rc), 14, c)
			b.hit(rc, "note-properties", "音高、时值、歌词与发音", func() { d.noteSheet(n.ID) })
			y += 47
			b.noteSliders(t, n, x, w, &y)
			b.pill(R(x, y, w, 28), "lock-note", choose(n.Locked, "lock", "lock-open"), choose(n.Locked, "解锁音符", "锁定音符"), "切换选中音符锁定  Ctrl+L", choose(n.Locked, 2, 0), d.lockNotes)
			y += 44
			section("音轨音色")
		}
		if t.Kind == music.Voice {
			art := R(x, y, w, w*.467)
			name, perf := actualVocal(d, t)
			b.Clip(art, 8, func() {
				b.Image(portrait, art, ui.Cover)
				b.FillGradient(art, ui.LinearGradient{From: night.Alpha(.0), To: night.Alpha(.66), Angle: 180}, 0)
				b.text("实际发声", art.X+13, art.Y+15, w-18, 11.2, soft)
				b.bold(name, art.X+13, bottom(art)-36, w-16, 17.5, ink)
				b.text(perf, art.X+13, bottom(art)-15, w-18, 11.3, ink)
			})
			b.Border(art, ink.Alpha(.09), 1, 8)
			b.hit(art, "singer", "播放当前工程 · 空格", d.togglePlay)
			y += art.H + 10
			b.pill(R(x, y, w, 32), "track-local", "mic-vocal", "换声 / 重新演唱", "按当前歌谱选择实际发声声库  Ctrl+Shift+J", 2, d.localSheet)
			y += 38
			if target, ok := singers.Lookup(t.SingerID); ok {
				b.pill(R(x, y, w, 30), "voice-target", "globe", "外部目标 · "+target.Name, "交给外部编辑器的歌手，不改当前播放", 0, d.openSingers)
				y += 36
				b.pill(R(x, y, (w-6)/2, 29), "track-vocal-export", "", "导出独唱谱", "交给外部歌声编辑器", 2, d.singerExportSheet)
				b.pill(R(x+(w+6)/2, y, (w-6)/2, 29), "track-vocal-return", "", "回填干声", "按节拍对齐导入录音", 0, d.pickVocal)
				y += 38
			} else {
				b.pill(R(x, y, w, 30), "voice-target", "globe", "在线试听 / 外部目标", "试听发布方作品，或指定外部编辑器歌手", 0, d.openSingers)
				y += 36
			}
		}
		if t.Kind != music.Audio {
			if dry := d.lastVocal(t.ID); dry != nil {
				b.vocalMonitor(x, y, w, t, dry)
				y += 39
			}
		}
		if t.Kind != music.Audio {
			rc := R(x, y, w, 30)
			b.field(rc, "instrument", inst.Name, "更换选中轨的音色", func() {
				names := []string{}
				idx := 0
				for i, v := range music.Instruments {
					if v.Kind == music.Audio {
						continue
					}
					names = append(names, v.Name)
					if v.Kind == t.Kind {
						idx = i
					}
				}
				d.choices(rc, w, names, idx, func(i int) {
					if !d.editable() {
						return
					}
					t.Kind = music.Instruments[i].Kind
					if t.Kind != music.Voice {
						t.SingerID = ""
					}
					t.Mode = 0
					d.commit("更换音色")
				})
			})
			y += 42
			b.text(choose(t.Kind == music.Voice, "内置导唱音色", "演奏方式"), x, y+8, w, 12, muted)
			y += 25
			for i, name := range inst.Modes {
				cell := (w + 5) / 3
				a := R(x+cell*float32(i), y, cell-5, 27)
				b.pill(a, fmt.Sprint("mode", i), "", name, "切换为"+name, choose(i == t.Mode, 2, 0), func() {
					if !d.editable() {
						return
					}
					t.Mode = i
					d.commit("切换为" + name)
					if d.player == nil {
						d.audition(t, music.Note{ID: 1, Pitch: choose(t.Kind == music.Drums, 36, 60), Vel: 90, Dur: 700, Lyric: "啦"})
					}
				})
			}
			y += 42
			if t.Kind == music.Voice || t.Kind == music.Wind || t.Kind == music.Strings {
				b.slider(R(x, y, w, 38), "track-vib", "颤音", fmt.Sprintf("%d%%", t.Vibrato), float64(t.Vibrato)/100, c, func(f float64) {
					if !t.Locked {
						t.Vibrato = int(math.Round(f * 100))
					}
				}, "调整颤音")
				y += 44
			}
			if t.Kind == music.Voice || t.Kind == music.Wind {
				b.slider(R(x, y, w, 38), "track-breath", "气声", fmt.Sprintf("%d%%", t.Breath), float64(t.Breath)/100, c, func(f float64) {
					if !t.Locked {
						t.Breath = int(math.Round(f * 100))
					}
				}, "调整气声")
				y += 48
			}
		} else {
			b.text("音频 · 44.1 kHz", x, y+6, w, 12, muted)
			y += 27
			if src := d.linkedScore(t); src != nil {
				b.bold("真人原哼 · CC0", x, y+9, w, 13, mint)
				y += 28
				b.pill(R(x, y, w, 29), "human-source", "external-link", "Freesound 原录音", "查看 PSsoundproject 上传的原始录音", 0, func() { d.ctx.OpenURL(humanSourcePage) })
				y += 36
				b.pill(R(x, y, w, 29), "human-score", "music", "查看校对歌谱", "跳到从这段录音提取的旋律", 2, func() { d.focusTrack(src.ID); d.editorTab = 0; d.trackOffset = 0 })
				y += 38
			}
			if v, ok := singers.Lookup(t.SingerID); (ok || localName(t.SingerID) != "") && t.ReturnOf != 0 {
				b.bold(choose(localName(t.SingerID) != "", "本地演唱 · "+localName(t.SingerID), "外部回填 · "+v.Name), x, y+9, w, 13, mint)
				y += 30
				if src := d.shown().Track(t.ReturnOf); src != nil && src.Kind != music.Audio {
					b.vocalMonitor(x, y, w, src, t)
					y += 36
					b.pill(R(x, y, w, 30), "back-to-guide", "music", "查看原始歌谱", "定位到原轨", 2, func() { d.focusTrack(src.ID); d.editorTab = 0; d.trackOffset = 0 })
					y += 36
					if len(t.Regions) > 0 {
						b.pill(R(x, y, w, 29), "vocal-dry-audition", "headphones", "独听人声", "不改混音设置，单听原人声素材", 5, func() {
							if a := d.project.Take(t.Regions[0].TakeID); a != nil && !d.silent {
								d.listen(a)
							}
						})
						y += 35
					}
					if localName(t.SingerID) != "" {
						b.pill(R(x, y, w, 30), "track-local", "mic-vocal", "换声 / 重新演唱", "从原始歌谱重新生成干声", 0, d.localSheet)
						y += 36
					}
					y += 8
				}
			}
		}
		if len(t.Regions) > 0 {
			section("哼唱分析")
			if t.Kind != music.Audio {
				b.ic("chart-spline", x+9, y+6, 16, gold)
				b.text("原始音高", x+25, y+6, w-56, 12.5, soft)
				b.ic(choose(d.curve, "eye", "eye-off"), x+w-12, y+6, 15, choose(d.curve, muted, faint))
				b.hit(R(x, y-8, w, 28), "toggle-curve", "显示或隐藏原始音高", func() { d.curve = !d.curve })
				y += 29
			}
			rc := R(x, y, w, 29)
			b.pill(rc, "reanalyze", "scan-line", choose(t.Kind == music.Audio, "识别音符", "重新识别"), "原始素材保留，比较新识别结果", 0, d.reanalyze)
			y += 45
		}
		if t.Kind == music.Voice {
			section("人声编辑")
			b.pill(R(x, y, w, 30), "write-lyrics", "text-cursor-input", "填写歌词", "按音符顺序填词", 2, d.lyricsSheet)
			y += 38
			b.pill(R(x, y, w, 30), "harmony", "layers", "添加和声", "生成三度或八度和声", 0, d.harmonySheet)
			y += 46
		}
		section("通道")
		b.trackSliders(t, x, w, &y)
		y += 10
		contentH = y - list.Y + d.inspectOffset
	})
	b.scrollY(list, contentH, &d.inspectOffset)
}
func (b *brush) trackSliders(t *music.Track, x, w float32, y *float32) {
	c := palette[t.Color]
	opts := []struct {
		name, val string
		field     *float64
		lo, hi    float64
	}{
		{"音量", fmtDB(t.Gain), &t.Gain, 0, 1.5}, {"声像", fmtPan(t.Pan), &t.Pan, -1, 1}, {"明亮度", pct(t.Tone), &t.Tone, 0, 1}, {"压缩", pct(t.Comp), &t.Comp, 0, 1}, {"混响", pct(t.Reverb), &t.Reverb, 0, 1},
	}
	for _, a := range opts {
		key := fmt.Sprint(t.ID, "-", a.name)
		b.slider(R(x, *y, w, 37), key, a.name, a.val, (*a.field-a.lo)/(a.hi-a.lo), c, func(v float64) {
			n := a.lo + (a.hi-a.lo)*v
			if a.lo < 0 && math.Abs(n) < .035 {
				n = 0
			}
			*a.field = n
		}, "调整"+a.name+" · "+t.Name)
		*y += 45
	}
}
func (b *brush) noteSliders(t *music.Track, n *music.Note, x, w float32, y *float32) {
	d := b.d
	opts := []struct {
		name        string
		val, lo, hi int
		change      func(*music.Note, int)
	}{
		{"力度", n.Vel, 1, 127, func(n *music.Note, v int) { n.Vel = v }},
		{"微调 / 音分", n.Cents, -200, 200, func(n *music.Note, v int) { n.Cents = v }},
		{"滑音 / 音分", n.Slide, -200, 200, func(n *music.Note, v int) { n.Slide = v }},
		{"颤音", n.Vibrato, 0, 100, func(n *music.Note, v int) { n.Vibrato = v }},
	}
	for _, o := range opts {
		if t.Kind == music.Drums && o.name != "力度" {
			continue
		}
		b.slider(R(x, *y, w, 38), "note:"+o.name, o.name, fmt.Sprint(o.val), float64(o.val-o.lo)/float64(o.hi-o.lo), palette[t.Color], func(v float64) {
			if t.Locked {
				return
			}
			for j, item := range t.Notes {
				if !item.Locked && d.selected[item.ID] {
					value := o.lo + int(math.Round(v*float64(o.hi-o.lo)))
					if o.lo < 0 && value >= -3 && value <= 3 {
						value = 0
					}
					o.change(&t.Notes[j], value)
				}
			}
		}, "编辑音符"+o.name)
		*y += 44
	}
}
func (d *Studio) addTrackMenu(a box) {
	if !d.available() {
		return
	}
	opts := []option{}
	for _, inst := range music.Instruments {
		if inst.Kind == music.Audio {
			continue
		}
		opts = append(opts, option{inst.Name, inst.Icon, "", func() { d.addTrack(inst.Kind, "") }})
	}
	opts = append(opts, option{}, option{"导入音频…", "audio-lines", "Ctrl+I", func() { d.pick(true) }})
	d.pop(a, 185, opts...)
}
func (d *Studio) addTrack(kind, name string) {
	d.edit("添加"+music.Inst(kind).Name+"轨", func() {
		t := d.project.AddTrack(kind, name)
		d.focusTrack(t.ID)
		d.editorTab = 0
		d.trackOffset = 1e5
	})
}
func (d *Studio) trackMenu(id int) {
	t := d.project.Track(id)
	if t == nil {
		return
	}
	shift := func(delta int) {
		d.edit("调整轨道顺序", func() {
			list := d.project.Tracks
			i := slices.Index(list, t)
			j := clamp(i+delta, 0, len(list)-1)
			list[i], list[j] = list[j], list[i]
		})
	}
	opt := []option{
		{"重命名", "pencil", "F2", func() { d.renameTrack(id) }},
		{"复制音轨", "copy-plus", "", func() {
			d.edit("复制音轨", func() {
				u := d.project.Clone().Track(id)
				u.ID = d.project.ID()
				u.Role = ""
				u.Name += " 副本"
				u.Locked = false
				u.Solo = false
				u.Color = len(d.project.Tracks) % len(palette)
				for i := range u.Notes {
					u.Notes[i].ID = d.project.ID()
				}
				d.project.Tracks = append(d.project.Tracks, u)
				d.focusTrack(u.ID)
				d.trackOffset = 1e5
			})
		}},
		{"上移一轨", "arrow-up", "", func() { shift(-1) }}, {"下移一轨", "arrow-down", "", func() { shift(1) }}, {},
		{choose(t.Locked, "解除音轨锁定", "锁定音轨"), "lock", "", func() { d.toggleTrack("lock", id) }},
		{choose(t.LyricsLocked, "解除歌词锁定", "锁定歌词"), "whole-word", "", func() { d.toggleTrack("lyrics", id) }},
		{"添加和声…", "layers", "", d.harmonySheet},
		{"通道混音", "sliders-vertical", "", func() { d.editorTab = 2 }},
		{}, {"删除音轨", "trash-2", "", func() {
			if !d.editable() {
				return
			}
			if len(d.project.Tracks) == 1 {
				d.message("工程中至少保留一条轨道", true)
				return
			}
			if t.LyricsLocked || slices.ContainsFunc(t.Notes, func(n music.Note) bool { return n.Locked }) {
				d.message("请先解锁歌词和音符", true)
				return
			}
			d.edit("删除音轨", func() {
				d.project.Tracks = slices.DeleteFunc(d.project.Tracks, func(t *music.Track) bool { return t.ID == id })
			})
		}},
	}
	d.pop(R(d.mx, d.my, 0, 0), 180, opt...)
}

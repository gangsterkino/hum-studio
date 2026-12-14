package desk

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/singers"
)

type sheet struct {
	title, icon, info, action string
	width                     float32
	body                      func(*form)
}
type form struct {
	*sheet
	submit    func() error
	extraName string
	extra     func()
	preview   func() error
	errorText *ui.Signal[string]
	accept    func()
	hasFocus  bool
}

func (d *Studio) show(title, symbol, info, action string, body func(*form)) {
	d.menu = nil
	d.dialog.Set(&sheet{title: title, icon: symbol, info: info, action: action, body: body, width: 444})
}
func (d *Studio) sheetView(sh *sheet, panelView ui.Element) {
	panelView.Label(sh.title).Style(s.Width(sh.width), s.Padding(23), s.Background(panel), s.BorderWidth(1), s.BorderColor(lineBright), s.Gap(14), s.Radius(13))
	f := &form{sheet: sh, errorText: ui.NewSignal("")}
	close := func() {
		if d.dialog.Peek() == sh {
			d.dialog.Set(nil)
			d.area.Focus()
			d.repaint()
		}
	}
	f.accept = func() {
		if f.submit != nil {
			if err := f.submit(); err != nil {
				f.errorText.Set(err.Error())
				return
			}
		}
		close()
	}
	ui.Row().Style(s.Gap(11), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(33), s.Height(33), s.Background(accent.Alpha(.14)), s.Radius(8)).Draw(func(p *ui.Painter, r ui.Rect) { p.Icon(icon(sh.icon), square(cx(r), mid(r), 18), accent) })
		ui.Text(sh.title).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.Grow(1))
	})
	if sh.info != "" {
		explain(sh.info)
	}
	sh.body(f)
	ui.Show(func() bool { return f.errorText.Get() != "" }, func() {
		ui.Text(f.errorText).Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(coral))
	})
	ui.Row().Style(s.Align(s.Center), s.Width(s.Fill), s.Height(1), s.Background(line))
	ui.Row().Style(s.Justify(s.End), s.Gap(9), s.Width(s.Fill)).Children(func() {
		if f.extra != nil {
			ui.Button(f.extraName).Style(s.Height(34)).OnClick(func() { close(); f.extra() })
			ui.Box().Style(s.Grow(1))
		}
		if f.preview != nil {
			ui.Button("试听").Style(s.Height(34), s.MinWidth(70)).OnClick(func() {
				if err := f.preview(); err != nil {
					f.errorText.Set(err.Error())
					return
				}
				f.errorText.Set("")
			})
			ui.Box().Style(s.Grow(1))
		}
		if sh.action != "知道了" {
			ui.Button("取消").Style(s.Height(34), s.MinWidth(74)).OnClick(close)
		}
		ui.PrimaryButton(sh.action).Style(s.Height(34), s.MinWidth(88)).OnClick(f.accept)
	})
}
func explain(content string) {
	ui.Text(content).Style(s.Width(s.Fill), s.FontSize(12.8), s.TextColor(muted))
}
func fieldLabel(title string) { ui.Text(title).Style(s.Width(103), s.FontSize(13), s.TextColor(soft)) }
func formRow(label string, fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() { fieldLabel(label); fn() })
}
func (f *form) field(label, initial string) *ui.Signal[string] {
	value := ui.NewSignal(initial)
	formRow(label, func() {
		el := ui.TextInput(value).OnSubmit(f.accept).Label(label).Style(s.Grow(1), s.MinWidth(0), s.Height(33), s.FontSize(13))
		if !f.hasFocus {
			el.Focus()
			f.hasFocus = true
		}
	})
	return value
}
func (f *form) selectOne(label string, options []string, selected int) func() int {
	sel := ui.NewSignal(options[clamp(selected, 0, len(options)-1)])
	formRow(label, func() {
		ui.Select(sel, options).Label(label).Style(s.Grow(1), s.MinWidth(0), s.Height(33), s.FontSize(13))
	})
	return func() int { return max(0, slices.Index(options, sel.Get())) }
}
func (f *form) check(text string, initial bool) *ui.Signal[bool] {
	state := ui.NewSignal(initial)
	ui.Checkbox(state, text)
	return state
}
func (f *form) readOnly(name, value string) {
	formRow(name, func() { ui.Text(value).Style(s.Grow(1), s.FontSize(13), s.TextColor(ink)) })
}
func intValue(s *ui.Signal[string], lo, hi int, label string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(s.Peek()))
	if err != nil || v < lo || v > hi {
		return 0, fmt.Errorf("%s须在 %d 到 %d 之间", label, lo, hi)
	}
	return v, nil
}
func (d *Studio) projectSheet() {
	if !d.available() {
		return
	}
	p := d.project
	d.show("工程设置", "settings-2", "改速会改变音符的播放时长。录音保持原速，按起始拍点对齐。", "应用", func(f *form) {
		title := f.field("工程名称", p.Title)
		bpm := f.field("速度 / BPM", fmt.Sprintf("%g", p.BPM))
		beats := f.selectOne("拍号", []string{"2/4", "3/4", "4/4", "5/4", "6/4", "7/4"}, p.Beats-2)
		keys := append([]string{}, music.Keys...)
		key := f.selectOne("主音", keys, p.Key)
		mode := f.selectOne("调式", []string{"大调", "自然小调"}, choose(p.Minor, 1, 0))
		bars := f.field("小节数", fmt.Sprint(len(p.Bars)))
		f.submit = func() error {
			if strings.TrimSpace(title.Peek()) == "" {
				return errors.New("请填写工程名称")
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(bpm.Peek()), 64)
			if err != nil || math.IsNaN(v) || v < 30 || v > 300 {
				return errors.New("速度应为 30 到 300 BPM")
			}
			n, err := intValue(bars, 1, music.MaxBars, "小节数")
			if err != nil {
				return err
			}
			q := p.Clone()
			q.BPM = math.Round(v*100) / 100
			q.Title = strings.TrimSpace(title.Peek())
			q.Key = key()
			q.Minor = mode() == 1
			q.Beats = beats() + 2
			if n < len(p.Bars) {
				for _, b := range p.Bars[n:] {
					if b.Locked || b.Section != "" || b.Chord != "" {
						return errors.New("末尾仍有和弦或段落，请保留这些小节")
					}
				}
				q.Bars = q.Bars[:n]
			}
			q.EnsureBars(n)
			q.Fit()
			if len(q.Bars) > n && n < len(p.Bars) {
				return errors.New("小节数不足以容纳已有音符或录音")
			}
			if err = q.Validate(); err != nil {
				return err
			}
			d.project = q
			d.commit("修改工程设置")
			return nil
		}
	})
}
func (d *Studio) gotoSheet() {
	if d.recording {
		return
	}
	p := d.shown()
	d.show("定位", "scan-line", "", "前往", func(f *form) {
		bar := f.field("小节", fmt.Sprint(d.bar()+1))
		beat := f.field("拍", fmt.Sprint(d.tick/music.PPQ%p.Beats+1))
		f.submit = func() error {
			a, err := intValue(bar, 1, len(p.Bars), "小节")
			if err != nil {
				return err
			}
			n, err := intValue(beat, 1, p.Beats, "拍")
			if err != nil {
				return err
			}
			d.seek((a-1)*p.BarTicks() + (n-1)*music.PPQ)
			return nil
		}
	})
}
func (d *Studio) renameTrack(id int) {
	if !d.available() {
		return
	}
	t := d.project.Track(id)
	d.show("音轨设置", "sliders-horizontal", "", "确定", func(f *form) {
		name := f.field("名称", t.Name)
		c := f.selectOne("轨道颜色", []string{"薰衣草", "薄荷", "杏黄", "海蓝", "珊瑚", "丁香", "新绿", "湖蓝"}, t.Color)
		f.submit = func() error {
			x := strings.TrimSpace(name.Peek())
			if x == "" {
				return errors.New("请填写音轨名称")
			}
			t.Name = x
			t.Color = c()
			d.commit("修改音轨设置")
			return nil
		}
	})
}
func (d *Studio) searchSheet() {
	d.show("搜索音源", "search", "输入歌手、音色或演奏方式，例如「初音」「镜音双子」「指弹」。", "筛选", func(f *form) {
		value := f.field("关键词", d.libraryFilter)
		f.submit = func() error {
			term := strings.TrimSpace(value.Peek())
			if term != "" && strings.Contains("本地演唱 本地声库 nit f001 nit song070 f001 sinsy", strings.ToLower(term)) {
				d.libraryFilter = ""
				d.localSheet()
				return nil
			}
			if term != "" && slices.ContainsFunc(singers.Catalog, func(v singers.Singer) bool { return v.Match(term) }) {
				d.libraryFilter = ""
				d.showSingers(term)
				return nil
			}
			d.libraryFilter = term
			d.libraryTab = 0
			d.libOffset = 0
			d.repaint()
			return nil
		}
	})
}
func (d *Studio) noteSheet(id int) {
	if !d.editable() {
		return
	}
	t := d.track()
	n := t.Note(id)
	if n == nil {
		return
	}
	if n.Locked {
		d.message("音符已锁定，按 Ctrl+L 解锁", true)
		return
	}
	d.show("音符与发音", "music-2", "中文多音字可在「发音」填指定拼音，例如「着」填 zhe。试听是即时导唱；应用后重新演唱可更新干声。", "应用", func(f *form) {
		var lyric, pron *ui.Signal[string]
		if !t.LyricsLocked {
			lyric = f.field("歌词", n.Lyric)
			pron = f.field("发音", n.Phoneme)
			if t.Kind == music.Voice && !singers.IsKanaPart(t) && strings.TrimSpace(n.Lyric) != "" {
				if read := singers.SuggestedMandarin(t, n.ID); read != "" {
					f.readOnly("普通话默认读音", read)
				}
			}
		} else {
			f.readOnly("已锁定歌词", n.Lyric)
		}
		pitch := f.field("音高 / MIDI", fmt.Sprint(n.Pitch))
		length := f.field("时值 / 拍", fmt.Sprintf("%.7g", float64(n.Dur)/music.PPQ))
		vel := f.field("力度", fmt.Sprint(n.Vel))
		breath := f.field("气声 / %", fmt.Sprint(n.Breath))
		apply := func(save bool) error {
			k, err := intValue(pitch, 0, 127, "音高")
			if err != nil {
				return err
			}
			v, err := intValue(vel, 1, 127, "力度")
			if err != nil {
				return err
			}
			br, err := intValue(breath, 0, 100, "气声")
			if err != nil {
				return err
			}
			dur, err := strconv.ParseFloat(strings.TrimSpace(length.Peek()), 64)
			if err != nil || math.IsNaN(dur) || dur <= 0 || dur > 1024 {
				return errors.New("请输入大于 0、不超过 1024 的拍数")
			}
			candidate := *n
			if lyric != nil {
				candidate.Lyric = strings.TrimSpace(lyric.Peek())
				candidate.Phoneme = strings.TrimSpace(pron.Peek())
			}
			candidate.Pitch = k
			candidate.Vel = v
			candidate.Breath = br
			candidate.Dur = max(1, int(math.Round(dur*music.PPQ)))
			if save {
				*n = candidate
				if !d.commit("编辑音符与发音") {
					return nil
				}
			}
			d.audition(t, candidate)
			return nil
		}
		f.preview = func() error { return apply(false) }
		f.submit = func() error { return apply(true) }
	})
}
func (d *Studio) lyricsSheet() {
	if !d.editable() {
		return
	}
	t := d.track()
	if t.LyricsLocked || t.Kind == music.Audio || len(t.Notes) == 0 || t.Kind == music.Drums {
		d.message("请选择有音符、歌词未锁定的旋律轨", true)
		return
	}
	count := 0
	var words []string
	for _, n := range t.Notes {
		if len(d.selected) > 0 && !d.selected[n.ID] || n.Locked {
			continue
		}
		count++
		words = append(words, choose(n.Lyric == "", "-", n.Lyric))
	}
	init := strings.Join(words, " ")
	if strings.Trim(init, "- ") == "" {
		init = ""
	}
	d.show(fmt.Sprintf("填写歌词 · %d 个音符", count), "whole-word", "汉字一字一音，日语假名按音拍拆分。拼音或英文用空格分开，短横线留空。", "写入音符", func(f *form) {
		lyrics := ui.NewSignal(init)
		ui.TextArea(lyrics).Lines(4, 7).Label("歌词").Style(s.Width(s.Fill), s.FontSize(15)).Focus()
		asVoice := f.check("用内置虚拟人声试听", true)
		f.submit = func() error {
			_, err := t.AssignLyrics(lyrics.Peek(), d.selected)
			if err != nil {
				return err
			}
			if asVoice.Peek() && t.Kind != music.Voice {
				t.Kind = music.Voice
				t.Mode = 0
			}
			d.editorTab = 1
			d.lyricOffset = 0
			d.commit("填写歌词")
			if asVoice.Peek() && d.player == nil {
				if n := d.note(); n != nil {
					d.audition(t, *n)
				} else {
					d.audition(t, t.Notes[0])
				}
			}
			return nil
		}
	})
}
func (d *Studio) sectionSheet(i int) {
	if !d.available() {
		return
	}
	p := d.project
	lo, hi := p.SectionAt(i)
	d.show(fmt.Sprintf("段落 · 第 %d–%d 小节", lo+1, hi), "flag", "移动、复制和延长会同时处理所有音轨。删除段落可以通过撤销恢复。", "确定", func(f *form) {
		title := f.field("段落名", p.Bars[lo].Section)
		op := f.selectOne("操作", []string{"重命名", "从当前小节新分段", "复制到本段之后", "延长一小节", "与上一段交换", "与下一段交换", "仅循环本段", "删除本段"}, 0)
		f.submit = func() error {
			q := p.Clone()
			kind := op()
			if kind == 6 {
				d.loopL = lo * p.BarTicks()
				d.loopR = hi * p.BarTicks()
				d.loop = true
				d.seek(d.loopL)
				d.refresh()
				return nil
			}
			if kind < 2 {
				name := strings.TrimSpace(title.Peek())
				if name == "" {
					return errors.New("请填写段落名")
				}
				q.Bars[choose(kind == 1, clamp(d.bar(), lo, hi-1), lo)].Section = name
			} else {
				action := map[int]string{2: "copy", 3: "extend", 4: "left", 5: "right", 7: "remove"}[kind]
				if err := q.ChangeSection(lo, action); err != nil {
					return err
				}
			}
			if err := q.Validate(); err != nil {
				return err
			}
			d.project = q
			d.only(0)
			d.commit("修改歌曲段落")
			return nil
		}
	})
}
func (d *Studio) chordSheet(i int) {
	if !d.available() {
		return
	}
	p := d.project
	bar := p.Bars[i]
	root, quality, ok := music.ChordParts(bar.Chord)
	if !ok {
		root = p.Key
		quality = ""
	}
	d.show(fmt.Sprintf("第 %d 小节 · 和弦", i+1), "music", "修改会写入和弦轨，并按选择的织体重排本小节的和弦伴奏。", "应用和弦", func(f *form) {
		base := f.selectOne("根音", music.Keys, root)
		names := []string{"大三和弦", "小三和弦 m", "属七 7", "大七 maj7", "小七 m7", "挂二 sus2", "挂四 sus4", "减三 dim", "半减七 m7♭5", "大六 6", "加九 add9"}
		qualityIdx := f.selectOne("性质", names, slices.Index(music.ChordTypes, quality))
		inversion := f.selectOne("转位", []string{"原位", "第一转位", "第二转位", "第三转位"}, bar.Inversion)
		pat := f.selectOne("演奏方式", music.Patterns, 1)
		lock := f.check("保护此和弦，自动编曲不再替换", bar.Locked)
		f.submit = func() error {
			chord := music.Keys[base()] + music.ChordTypes[qualityIdx()]
			if inversion() >= len(music.Voicing(music.Bar{Chord: chord})) {
				return errors.New("三和弦最多支持第二转位")
			}
			p.Bars[i] = music.Bar{Section: bar.Section, Chord: chord, Inversion: inversion(), Locked: lock.Peek()}
			roles := []string{"chords"}
			for _, r := range []string{"bass", "pad", "guitar"} {
				if p.Role(r) != nil {
					roles = append(roles, r)
				}
			}
			p.Arrange(roles, i, i+1, pat())
			d.commit("第 " + fmt.Sprint(i+1) + " 小节 · " + chord)
			if !d.silent && d.player == nil {
				d.seek(i * p.BarTicks())
				d.previewChord(i)
			}
			return nil
		}
	})
}
func (d *Studio) arrangeSheet() {
	if !d.available() {
		return
	}
	p := d.project
	lead := p.Lead()
	if lead == nil {
		d.message("先哼唱一段或在卷帘写入旋律", true)
		return
	}
	d.show("和弦与伴奏", "music", "根据旋律音与段落落点匹配和弦。生成后可 A/B 试听，锁定的和弦和音轨保持不变。", "预览方案", func(f *form) {
		style := f.selectOne("和声走向", music.Styles, 0)
		pat := f.selectOne("钢琴织体", music.Patterns, 1)
		rng := f.selectOne("范围", []string{"整首歌曲", "当前段落", "当前小节"}, 0)
		stringsOn := f.check("加一轨弦乐铺底", false)
		ui.Text(func() string {
			chords := p.Suggest(lead, style())
			return strings.Join(chords[:min(len(chords), 8)], "   ·   ")
		}).Style(s.Width(s.Fill), s.TextColor(lavenderLight), s.FontSize(14))
		f.submit = func() error {
			lo, hi := d.scope(rng())
			d.arrange(style(), pat(), lo, hi, stringsOn.Peek())
			return nil
		}
	})
}
func (d *Studio) scope(n int) (int, int) {
	if n == 1 {
		return d.project.SectionAt(d.bar())
	}
	if n == 2 {
		return d.bar(), d.bar() + 1
	}
	return 0, len(d.project.Bars)
}
func (d *Studio) arrange(style, pat, lo, hi int, pad bool) {
	if !d.available() {
		return
	}
	q := d.project.Clone()
	q.SetChords(q.Lead(), style, lo, hi)
	roles := []string{"chords", "bass", "kit"}
	if pad {
		roles = append(roles, "pad")
	}
	q.Arrange(roles, lo, hi, pat)
	d.compare(q, music.Styles[style]+" · "+music.Patterns[pat]+"伴奏")
}
func (d *Studio) harmonySheet() {
	if !d.available() {
		return
	}
	d.show("添加和声", "layers", "以当前音轨为基础，生成一条可单独编辑的和声音轨。", "预览和声", func(f *form) {
		sel := f.selectOne("音程", []string{"调内三度和声", "高八度和声", "低八度和声"}, 0)
		only := f.check("只处理选中的音符", len(d.selected) > 0)
		f.submit = func() error {
			return d.tryAssist([]string{"三度和声", "高八度和声", "低八度和声"}[sel()], 0, len(d.project.Bars), only.Peek())
		}
	})
}
func (d *Studio) assistant() {
	if !d.available() {
		return
	}
	d.show("编曲助手", "sparkles", "本地规则编曲，识别和弦、配器、和声、力度与歌声调校等指令。先试听，再决定是否应用。", "生成预览", func(f *form) {
		cmd := ui.NewSignal("")
		ui.TextInput(cmd).Placeholder("例如：让副歌更有爆发力").OnSubmit(f.accept).Label("编曲指令").Style(s.Width(s.Fill), s.Height(39), s.FontSize(13.5)).Focus()
		for _, line := range [][]string{{"改成爵士风格", "加一段小提琴", "写八小节间奏"}, {"增加三度和声", "让人声更自然", "让钢琴不单调"}} {
			ui.Row().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
				for _, v := range line {
					ui.Button(v).Style(s.Grow(1), s.FontSize(12), s.Height(30)).OnClick(func() { cmd.Set(v) })
				}
			})
		}
		rng := f.selectOne("处理范围", []string{"整首歌曲", "当前段落", "当前小节"}, 0)
		only := f.check("和声与力度只处理选中的音符", len(d.selected) > 0)
		f.readOnly("当前音轨", d.track().Name)
		f.submit = func() error {
			lo, hi := d.scope(rng())
			return d.tryAssist(cmd.Peek(), lo, hi, only.Peek())
		}
		f.extraName = "和弦方案"
		f.extra = d.arrangeSheet
	})
}
func (d *Studio) tryAssist(cmd string, lo, hi int, only bool) error {
	if only && len(d.selected) == 0 {
		return errors.New("还没有选中的音符")
	}
	var sel map[int]bool
	if only {
		sel = d.selected
	}
	draft := d.project.Clone()
	summary, err := draft.Assist(cmd, d.trackID, sel, lo, hi)
	if err != nil {
		return err
	}
	d.compare(draft, summary)
	return nil
}
func (d *Studio) runAssist(cmd string, lo, hi int, only bool) {
	if d.available() {
		if err := d.tryAssist(cmd, lo, hi, only); err != nil {
			d.message(err.Error(), true)
		}
	}
}
func (d *Studio) help() {
	d.show("操作与快捷键", "keyboard", "选择「文件 → 新建工程」开始。直接拖入录音，或按 R 选择麦克风、识别方式与目标音色。", "知道了", func(f *form) {
		for _, a := range [][2]string{
			{"播放 / 录音", "空格 暂停或继续，R 录音，Home 回开头"},
			{"循环", "L 切换，拖动标尺选区，右键清除"},
			{"钢琴卷帘", "双击写入或编辑，拖右端改时值"},
			{"编辑工具", "V 选择，P 写入，E 擦除，X 切分，B 弯音"},
			{"批量操作", "框选或 Shift 多选，Ctrl+J 合并，Q 量化"},
			{"移动与缩放", "滚轮上下，Shift 横移，Ctrl 缩放时间"},
			{"音高与位置", "↑ ↓ 半音，Shift 加八度，← → 移动"},
			{"在线歌姬", "Ctrl+Shift+V 试听、导出独唱谱、回填干声"},
			{"换声 / 演唱", "Ctrl+Shift+J 选实际发声的中文或日语声库"},
			{"保护与比较", "Ctrl+L 锁定音符，Ctrl+G 编曲助手"},
			{"工程", "Ctrl+S 保存，Ctrl+I 导入，Ctrl+E 导出"},
		} {
			f.readOnly(a[0], a[1])
		}
	})
}
func (d *Studio) about() {
	d.show("Hum Studio "+Version, "audio-waveform", "把哼唱变成能继续编辑的作品。", "知道了", func(f *form) {
		f.readOnly("桌面工作台", "Go · MyGo Native UI")
		f.readOnly("音频引擎", "44.1 kHz · 立体声 · 本地合成")
		explain("支持单声部哼唱与独立鼓点识别。在线歌姬提供原站试听和授权编辑器交接，试听仅按需联网。编曲助手使用本地乐理规则。")
		explain("普通话 · Vocal: CHiAKi (DiffSinger) v" + singers.MandarinVersion + "。日语 · NIT SONG070 F001 / 名古屋工业大学 / HTS Working Group，CC BY 3.0。许可见 THIRD_PARTY_NOTICES.txt。")
		explain("真人哼唱示例：PSsoundproject 上传的《woman humming》（CC0），来自 FSD50K 录音 183565。")
		f.extraName = "千亚纪条款"
		f.extra = func() { d.ctx.OpenURL(singers.MandarinTerms) }
	})
}

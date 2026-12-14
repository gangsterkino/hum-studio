package desk

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
)

// The preview player lives only for this overlay. It never feeds the DAW
// mixer, and is discarded together with the decoded audio when dismissed.
type singerRoom struct {
	index, filter int
	query         string
	clip          *singers.Clip
	player        *audio.Player
	cancel        context.CancelFunc
	stopPulse     func()
	serial        uint64
	errorText     string
}

func (d *Studio) openSingers() {
	d.showSingers("")
}

func (d *Studio) openDuet(pair singers.Pair, selected string) {
	d.guard(func() {
		p := engine.DuetDemo(pair.Name, pair.First, pair.Second)
		d.reset(p, "")
		if selected == pair.Second {
			d.focusTrack(p.Tracks[1].ID)
		}
		d.showInspector = true
		d.message(pair.Name+" · 两轨均为内置导唱，请分别导出独唱谱与回填干声", false)
	})
}

// Open a ready-to-export original example in the singer's language. Keep
// the active project's usual save/discard/cancel guard, even in the library.
func (d *Studio) openSingerDemo(v singers.Singer) {
	d.guard(func() {
		var p *music.Project
		switch {
		case v.ID == "ia":
			p = engine.ShortDemo()
		case v.Language == "中文":
			p = engine.Demo()
		default:
			p = engine.JapaneseDemo()
		}
		p.Lead().SingerID = v.ID
		d.reset(p, "")
		d.showInspector = true
		d.message("目标 · "+v.Name+"　当前播放内置导唱，点右侧「导出独唱谱」开始试唱", false)
	})
}
func (d *Studio) showSingers(query string) {
	if !d.available() || d.drag != nil {
		return
	}
	d.halt()
	d.menu = nil
	d.toast = ""
	if src := d.vocalSource(); src.ID != d.trackID {
		d.focusTrack(src.ID)
		d.editorTab = 0
		d.trackOffset = 0
	}
	a := &singerRoom{query: query}
	t := d.track()
	a.index = max(0, slices.IndexFunc(singers.Catalog, func(v singers.Singer) bool { return v.ID == t.SingerID }))
	if query != "" {
		ids := a.matches()
		if len(ids) == 0 {
			return
		}
		a.index = ids[0]
		for _, id := range ids {
			v := singers.Catalog[id]
			if strings.EqualFold(v.Name, query) || strings.EqualFold(v.ID, query) {
				a.index = id
				break
			}
		}
	}
	d.room = a
	d.repaint()
}
func (a *singerRoom) matches() []int {
	var list []int
	for id, v := range singers.Catalog {
		if a.filter == 1 && v.Language != "中文" || a.filter == 2 && !strings.Contains(v.Language, "日语") || a.filter == 3 && v.Trial == "" {
			continue
		}
		if v.Match(a.query) {
			list = append(list, id)
		}
	}
	return list
}
func (a *singerRoom) release() {
	a.serial++
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	if a.stopPulse != nil {
		a.stopPulse()
		a.stopPulse = nil
	}
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	a.clip = nil
	a.errorText = ""
}
func (d *Studio) closeSingers() {
	if d.room == nil {
		return
	}
	d.room.release()
	d.room = nil
	d.hint, d.hover = "", ""
	d.repaint()
}
func (d *Studio) selectSinger(i int) {
	a := d.room
	if a != nil && i != a.index {
		a.release()
		a.index = i
		d.repaint()
	}
}
func (d *Studio) singerKeys(e ui.KeyEvent) bool {
	a := d.room
	if e.Repeat && e.Key != ui.KeyUp && e.Key != ui.KeyDown {
		return true
	}
	switch e.Key {
	case ui.KeyEscape:
		d.closeSingers()
	case ui.KeySpace:
		d.toggleExcerpt()
	case ui.KeyUp, ui.KeyDown:
		list := a.matches()
		i := slices.Index(list, a.index)
		if len(list) > 0 {
			d.selectSinger(list[(i+choose(e.Key == ui.KeyDown, 1, -1)+len(list))%len(list)])
		}
	}
	return true
}
func (d *Studio) toggleExcerpt() {
	a := d.room
	if a == nil {
		return
	}
	if a.cancel != nil {
		a.release()
		d.repaint()
		return
	}
	if a.player != nil && a.player.Playing() {
		a.player.Pause()
		if a.stopPulse != nil {
			a.stopPulse()
			a.stopPulse = nil
		}
		d.repaint()
		return
	}
	if a.clip != nil {
		a.errorText = ""
		d.playExcerpt(a)
		return
	}
	a.errorText = ""
	id := singers.Catalog[a.index].ID
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.serial++
	serial := a.serial
	uiCtx := d.ctx
	go func() {
		clip, err := singers.Preview(ctx, id)
		uiCtx.Post(func() {
			defer cancel()
			if d.closed || d.room != a || serial != a.serial {
				return
			}
			a.cancel = nil
			if err != nil {
				a.errorText = strings.Split(err.Error(), "：")[0]
				d.repaint()
				return
			}
			a.clip = clip
			d.playExcerpt(a)
		})
	}()
	d.repaint()
}
func (d *Studio) playExcerpt(a *singerRoom) {
	if a.clip == nil || a != d.room {
		return
	}
	if d.silent {
		d.repaint()
		return
	}
	if a.player == nil {
		a.player = a.clip.Sound.NewPlayer().SetVolume(.68)
	}
	if a.player.Position() >= a.clip.Sound.Duration()-5*time.Millisecond {
		a.player.Seek(0)
	}
	a.player.Play()
	var step func()
	step = func() {
		if d.room != a || a.player == nil {
			return
		}
		d.repaint()
		if a.player.Playing() {
			a.stopPulse = d.ctx.After(time.Second/30, step)
			return
		}
		if a.player.Err() != nil || audio.Err() != nil {
			a.errorText = "无法播放，请检查 Windows 声音输出设备"
		}
		a.stopPulse = nil
	}
	if a.stopPulse != nil {
		a.stopPulse()
	}
	step()
}

// Binding a role never claims we installed a commercial voice. The project
// keeps playing its explicitly labelled local guide until a dry vocal returns.
func (d *Studio) bindSinger(v singers.Singer) {
	a := d.room
	if a == nil {
		return
	}
	t := d.track()
	create := t.Kind == music.Audio || t.Kind == music.Drums
	if !create && t.Locked {
		a.errorText = "音轨已锁定，请先解锁再指定歌手"
		d.repaint()
		return
	}
	if create && len(d.project.Tracks) >= music.MaxTracks {
		a.errorText = "工程已达到 48 轨"
		d.repaint()
		return
	}
	if create {
		t = d.project.AddTrack(music.Voice, "人声")
		d.trackOffset = 1e6
	} else if t.Kind != music.Voice {
		t.Kind = music.Voice
		t.Mode = 0
		t.Vibrato = 20
		t.Breath = 16
	}
	if t.Role != "lead" {
		t.Role = ""
	}
	label := "指定目标歌手 · " + v.Name
	if t.SingerID == v.ID {
		t.SingerID = ""
		label = "解除目标歌手"
	} else {
		t.SingerID = v.ID
	}
	d.focusTrack(t.ID)
	d.showInspector = true
	a.errorText = ""
	d.commit(label)
	d.repaint()
}
func (b *brush) singerPortal(r box, key string) {
	d := b.d
	c := mint
	b.FillGradient(r, ui.LinearGradient{From: c.Alpha(.14), To: accent.Alpha(.13), Angle: 95}, 6)
	if b.hot(key) {
		b.Fill(r, ink.Alpha(.055), 6)
	}
	b.Border(r, c.Alpha(.17), 1, 6)
	b.ic("globe", r.X+19, mid(r), 16, c)
	b.bold("在线歌姬", r.X+35, mid(r), r.W-85, 12.8, ink)
	b.end(fmt.Sprint(len(singers.Catalog)), right(r)-24, mid(r), 25, 12, c)
	b.ic("chevron-right", right(r)-13, mid(r), 13, c)
	b.hit(r, key, "打开歌姬库 · 试听、声库试用、独唱谱与干声回填  Ctrl+Shift+V", d.openSingers)
}

func (b *brush) singerWindow() {
	d := b.d
	a := d.room
	all := d.bounds
	w, h := min(float32(912), all.W-68), min(float32(650), all.H-62)
	r := R(ri(cx(all)-w/2), ri(max(all.Y+47, mid(all)-h/2)), w, h)
	d.zones = d.zones[:0]
	d.scrolls = d.scrolls[:0]
	b.flat(all, s.RGBA(6, 7, 13, .72))
	b.hit(all, "voices-outside", "关闭歌姬库", d.closeSingers).cursor = s.CursorDefault
	b.Shadow(r, 14, 0, 14, 43, 4, s.RGBA(0, 0, 0, .42))
	b.Fill(r, panel, 14)
	b.hit(r, "voices-panel", "", nil).cursor = s.CursorDefault
	header := R(r.X, r.Y, r.W, 59)
	b.ic("globe", r.X+30, mid(header), 20, mint)
	b.bold("在线歌姬", r.X+50, mid(header), 105, 18, ink)
	b.v(r.X+148, mid(header)-8, 16, lineBright)
	b.text("公开试听 · 外部编辑器", r.X+169, mid(header), 210, 13, muted)
	b.end("↑ ↓ 切换     空格 试听     Esc 关闭", right(r)-65, mid(header), 298, 12, muted)
	b.tool(square(right(r)-30, mid(header), 33), "voices-close", "x", "关闭  Esc", false, d.closeSingers)
	b.h(r.X, bottom(header)-1, r.W, line)
	left := R(r.X, bottom(header), 289, h-header.H)
	b.v(right(left), left.Y, left.H, line)
	seg := R(left.X+14, left.Y+13, left.W-28, 32)
	b.Fill(seg, night, 7)
	if a.query != "" {
		b.text("筛选 · "+a.query, seg.X+10, mid(seg), seg.W-48, 12.5, soft)
		b.tool(square(right(seg)-16, mid(seg), 25), "voices-reset", "x", "清除搜索", false, func() { a.query = "" })
	} else {
		for i, title := range []string{"全部", "中文", "日语", "可试用"} {
			key := "voice-filter:" + title
			tab := R(seg.X+seg.W*float32(i)/4, seg.Y, seg.W/4, seg.H)
			if a.filter == i || b.hot(key) {
				b.Fill(pad(tab, 2, 2), choose(a.filter == i, hoverFill, raised), 5)
			}
			b.center(title, tab, 12.5, choose(a.filter == i, ink, muted))
			b.hit(tab, key, "筛选 · "+title, func() {
				a.filter = i
				list := a.matches()
				if len(list) > 0 && !slices.Contains(list, a.index) {
					d.selectSinger(list[0])
				}
			})
		}
	}
	rowH := (left.H - 65) / float32(len(singers.Catalog))
	list := a.matches()
	for j, i := range list {
		v := singers.Catalog[i]
		c := s.Hex(v.Color)
		z := R(left.X+11, bottom(seg)+8+float32(j)*rowH, left.W-22, rowH-2)
		key := "voice:" + v.ID
		active := i == a.index
		if active || b.hot(key) {
			b.Fill(z, choose(active, c.Alpha(.115), raised), 7)
		}
		iconBox := square(z.X+25, mid(z), 32)
		b.Fill(iconBox, c.Alpha(.13), 9)
		b.lbl(v.Code, iconBox, 13, c, s.Bold, .5, true)
		b.bold(v.Name, z.X+53, mid(z)-9, z.W-94, 13.5, choose(active, c, ink))
		b.text(v.Native, z.X+53, mid(z)+9, z.W-103, 11.4, muted)
		b.hit(z, key, "查看 "+v.Name+" · 双击试听", func() { d.selectSinger(i) }).double = func() { d.selectSinger(i); d.toggleExcerpt() }
		if d.track().SingerID == v.ID {
			b.ic("check", right(z)-53, mid(z), 14, mint)
		}
		symbol := "play"
		if active && a.cancel != nil {
			symbol = "square"
		} else if active && a.player != nil && a.player.Playing() {
			symbol = "pause"
		}
		x := right(z) - 22
		if b.hot(key + ":play") {
			b.dot(x, mid(z), 15, c.Alpha(.19))
		}
		b.ic(symbol, x, mid(z), 15, choose(active, c, muted))
		b.hit(square(x, mid(z), 30), key+":play", "试听 · "+v.Name, func() { d.selectSinger(i); d.toggleExcerpt() })
	}
	if len(list) < len(singers.Catalog) {
		b.text(fmt.Sprintf("%d 位歌手", len(list)), left.X+24, bottom(left)-21, left.W-50, 12, faint)
	}
	rightBox := R(right(left)+25, left.Y+20, r.W-left.W-50, left.H-41)
	b.singerDetail(rightBox, a, singers.Catalog[a.index])
	b.Border(r, lineBright, 1, 14)
}

// A colour-coded spectral ribbon, drawn locally. Singer artwork, voicebanks
// and demo recordings are not copied into the distribution.
func (b *brush) singerBanner(r box, v singers.Singer, c col) {
	b.Clip(r, 10, func() {
		b.FillGradient(r, ui.LinearGradient{From: night.Mix(c, .055), To: night.Mix(c, .22), Angle: 110}, 0)
		b.FillGradient(r, ui.LinearGradient{From: night.Alpha(.24), To: night.Alpha(.0), Angle: 90}, 0)
		for j := range 19 {
			var p ui.Path
			q := float64(j) / 18
			for i := range 151 {
				u := float64(i) / 150
				x := r.X + r.W*(.27+float32(u)*.80)
				wave := math.Sin(u*7.1+q*2.8)*math.Sin(1.9*u+q*.31) + .28*math.Cos(u*17.-q*2.1)
				y := mid(r) + r.H*float32((wave*.38+(q-.5)*.58)*math.Pow(u, .71))
				if i == 0 {
					p.MoveTo(x, y)
				} else {
					p.LineTo(x, y)
				}
			}
			b.StrokePath(&p, choose(j == 9, float32(1.8), float32(.95)), c.Alpha(choose(j == 9, float32(.88), float32(.13)+float32(j%5)*.055)))
		}
		b.FillGradient(r, ui.LinearGradient{From: night.Alpha(.97), To: night.Alpha(0), Angle: 90}, 0)
		b.text(strings.ToUpper(v.Native), r.X+20, r.Y+24, r.W*.65, 12.6, c)
		b.bold(v.Name, r.X+19, mid(r)+1, r.W*.62, 28, ink)
		b.text(v.Language+"   /   "+v.Edition, r.X+20, bottom(r)-21, r.W*.87, 12.7, soft)
	})
	b.Border(r, c.Alpha(.23), 1, 10)
}

func (b *brush) singerDetail(r box, a *singerRoom, v singers.Singer) {
	d := b.d
	t := d.track()
	c := s.Hex(v.Color)
	w, x := r.W, r.X
	banner := R(x, r.Y, w, clamp(r.H-390, 113, 152))
	b.singerBanner(banner, v, c)
	y := bottom(banner) + 16
	b.bold(choose(v.Source == "KARENT", "歌曲片段", "声库试听"), x, y+10, 82, 13.5, ink)
	b.text(v.Title, x+74, y+10, w-228, 12.5, soft)
	b.end(v.Source, right(r)-21, y+10, 139, 11.7, choose(b.hot("voice-source"), ink, muted))
	b.ic("external-link", right(r)-8, y+10, 12, muted)
	b.hit(R(right(r)-146, y-3, 146, 25), "voice-source", "打开试听来源", func() { d.ctx.OpenURL(v.SourcePage) })
	b.excerpt(R(x, y+30, w, 61), a, c)
	y += 112
	b.h(x, y, w, line)
	y += 22
	b.bold("声库与编辑器", x, y, 140, 14, ink)
	b.end(v.Editor, right(r), y, w-145, 13, soft)
	msg := v.TrialText
	if msg == "" {
		msg = "需另行取得声库授权。编辑器的试用不包含此歌手。"
	}
	b.text(msg, x, y+26, w, 12.7, muted)
	btnX := x
	link := func(key, title, url string, width float32, k int) {
		if url == "" {
			return
		}
		b.pill(R(btnX, y+47, width, 32), key, "external-link", title, "浏览器打开 "+title, k, func() { d.ctx.OpenURL(url) })
		btnX += width + 9
	}
	if v.ID == "ia" {
		link("voice-trial", "IA 试唱说明", v.Trial, 126, 5)
		link("voice-editor", "下载 VoiSona", v.EditorPage, 134, 0)
		link("voice-product", "V3 声库", v.Product, 105, 0)
	} else if v.ID == "miku" {
		link("voice-trial", "NT 试用 · 含编辑器", v.Trial, 156, 5)
		link("voice-product", "NT 声库", v.Product, 108, 0)
		link("voice-v6", "V6 试用", singers.MikuV6Trial, 108, 0)
	} else {
		link("voice-trial", "声库试用", v.Trial, 114, 5)
		link("voice-product", "官方声库", v.Product, 114, 0)
		link("voice-editor", choose(strings.HasPrefix(v.Editor, "Synthesizer"), "歌声目录", "编辑器试用"), v.EditorPage, 128, 0)
	}
	demoText := choose(v.Language == "中文", "打开中文示例", "打开日语示例")
	if v.ID == "ia" {
		demoText = "打开 10 秒示例"
	}
	if pair, ok := singers.DuetFor(v.ID); ok {
		b.pill(R(right(r)-295, y+47, 135, 32), "voice-duet", "layers", "双子对唱谱", "打开"+pair.Name+"的两条独立歌谱 · 使用导唱", 2, func() { d.openDuet(pair, v.ID) })
	}
	b.pill(R(right(r)-151, y+47, 151, 32), "voice-demo", "file-music", demoText, "打开带歌词的示例工程，预设目标为"+v.Name, 2, func() { d.openSingerDemo(v) })
	y = bottom(r) - 139
	b.h(x, y, w, line)
	y += 24
	active := t.Kind == music.Voice && t.SingerID == v.ID
	status := "当前音轨"
	if active {
		status = "外部目标 · " + v.Name
	}
	b.bold(status, x, y, 145, 14, choose(active, c, ink))
	b.end(t.Name+"   /   "+fmt.Sprint(len(t.Notes))+" 个音符", right(r), y, w-160, 12.5, soft)
	txt := "先指定目标，再导出独唱谱。在外部编辑器选择声库，导出干声 WAV。"
	if active {
		txt = "工程使用「" + music.Inst(t.Kind).Modes[t.Mode] + "」导唱。回填后，干声会接替导唱参与播放与混音。"
		if ret := d.lastVocal(t.ID); ret != nil && d.shown().Audible(ret) && t.Mute {
			name, _ := actualVocal(d, t)
			txt = "当前听到「" + name + "」。外部目标和当前发声分别设置。"
		}
		if len(t.Notes) == 0 {
			txt = "先关闭此窗口，录入旋律并填写歌词，再导出独唱谱。"
		}
	} else if t.Kind == music.Audio || t.Kind == music.Drums {
		txt = "这条轨道不能直接演唱。新建人声轨后，可写入旋律和歌词。"
	}
	b.text(txt, x, y+26, w, 12.7, muted)
	y += 47
	if active {
		b.pill(R(x, y, 144, 36), "voice-export", "file-music", "导出独唱谱", "导出带歌词的 MIDI、曲谱或交接包", 1, d.singerExportSheet)
		b.pill(R(x+154, y, 126, 36), "voice-return", "audio-lines", "回填干声", "导入外部编辑器导出的干声", 5, d.pickVocal)
		b.pill(R(right(r)-104, y, 104, 36), "voice-unbind", "", "解除目标", "解除关联，不删除音频", 4, func() { d.bindSinger(v) })
	} else {
		action := "设为外部目标"
		if t.Kind != music.Voice {
			action = "转为人声并指定"
		}
		if t.Kind == music.Audio || t.Kind == music.Drums {
			action = "新建人声轨并指定"
		}
		b.pill(R(x, y, 174, 36), "voice-assign", "mic-vocal", action, "保存目标关联，保留现有干声或内置导唱", 1, func() { d.bindSinger(v) })
	}
	b.text("在线不换声。要直接唱你的谱，回到工作台选「换声 / 演唱」。", x, bottom(r)-3, w, 11.9, muted)
}

func (b *brush) excerpt(r box, a *singerRoom, c col) {
	d := b.d
	b.Fill(r, night, 8)
	play := square(r.X+31, mid(r), 36)
	b.Fill(play, choose(b.hot("voice-listen"), c.Mix(ink, .20), c), 18)
	symbol := "play"
	if a.cancel != nil {
		symbol = "square"
	} else if a.player != nil && a.player.Playing() {
		symbol = "pause"
	}
	b.ic(symbol, cx(play), mid(play), 16, night)
	b.hit(play, "voice-listen", "播放或暂停网络试听  空格", d.toggleExcerpt)
	x := r.X + 65
	if a.errorText != "" {
		b.text(a.errorText, x, mid(r), r.W-85, 12.5, coral)
		return
	}
	if a.clip == nil {
		b.text(choose(a.cancel != nil, "正在载入试听…  点击方块取消", "播放在线片段"), x, mid(r), r.W-167, 13, soft)
		b.end("最长 30 秒", right(r)-16, mid(r), 91, 11.7, muted)
		b.hit(R(x-9, r.Y, r.W-58, r.H), "voice-play-text", "播放或停止试听", d.toggleExcerpt)
		return
	}
	dur := a.clip.Sound.Duration()
	var pos time.Duration
	if a.player != nil {
		pos = a.player.Position()
	}
	w := r.W - 177
	for i, pk := range a.clip.Peaks {
		u := float32(i) / float32(len(a.clip.Peaks))
		h := max(float32(2), float32(math.Sqrt(float64(pk)))*35)
		b.Fill(R(x+w*u, mid(r)-h/2, max(1, w/float32(len(a.clip.Peaks))-.9), h), choose(u < float32(pos)/float32(dur), c, c.Alpha(.39)), 1)
	}
	z := b.hit(R(x, r.Y+6, w, r.H-12), "voice-seek", "拖动试听进度", nil)
	z.press = func(e ui.PointerEvent) {
		if a.player == nil {
			return
		}
		move := func(xx, yy float32) { a.player.Seek(time.Duration(clamp(float64((xx-x)/w), 0., 1.) * float64(dur))) }
		move(e.X, e.Y)
		d.drag = &dragging{move: move}
	}
	clock := func(t time.Duration) string { return fmt.Sprintf("%d:%02d", int(t.Minutes()), int(t.Seconds())%60) }
	b.mono(clock(pos)+" / "+clock(dur), R(x+w+8, r.Y, 89, r.H), 12, soft, 1)
}

package desk

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const titleH = 43
const controlH = 62
const footH = 27

func (d *Studio) paint(p *ui.Painter, r box) {
	d.zones = d.zones[:0]
	d.scrolls = d.scrolls[:0]
	d.bounds = r
	b := &brush{Painter: p, d: d, clip: r}
	b.flat(r, bg)
	top := float32(titleH + controlH)
	left, rightW := float32(0), float32(0)
	if d.showLibrary {
		left = ri(clamp(r.W*.143, 166, 225))
	}
	if d.showInspector {
		rightW = ri(clamp(r.W*.168, 204, 266))
	}
	y := r.Y + top
	h := r.H - top - footH
	center := R(r.X+left, y, r.W-left-rightW, h)
	if d.showLibrary {
		b.library(R(r.X, y, left, h))
		b.v(r.X+left-1, y, h, line)
	}
	if d.showInspector {
		b.inspector(R(right(r)-rightW, y, rightW, h))
		b.v(right(r)-rightW, y, h, line)
	}
	ah := ri(clamp(h*d.splitRatio, 164, h-184))
	if d.splitRatio == .47 && h < 690 {
		ah = ri(h * .50)
	}
	arr := R(center.X, y, center.W, ah)
	roll := R(center.X, bottom(arr)+5, center.W, h-ah-5)
	b.crop(arr, func() { b.arrangement(arr) })
	b.crop(roll, func() { b.editor(roll) })
	gap := R(center.X, bottom(arr), center.W, 5)
	b.flat(gap, choose(b.hot("split"), lineBright, bg))
	b.Fill(R(cx(gap)-20, gap.Y+1, 40, 2), lineBright, 1)
	z := b.hit(gap, "split", "上下拖动调整工作区 · 双击复原", nil)
	z.cursor = s.CursorResizeNS
	z.double = func() { d.splitRatio = .47 }
	z.press = func(e ui.PointerEvent) {
		d.drag = &dragging{move: func(x, my float32) { d.splitRatio = clamp((my-y)/h, 164/h, 1-184/h) }}
	}
	b.title(R(r.X, r.Y, r.W, titleH))
	bar := R(r.X, r.Y+titleH, r.W, controlH)
	if d.recording {
		d.zones = d.zones[:0]
		d.scrolls = d.scrolls[:0]
	}
	if d.draft != nil {
		// Comparison is read-only, but a listener can still find a passage
		// later in the song (including a new interlude) and loop it.
		d.zones = slices.DeleteFunc(d.zones, func(z *zone) bool {
			switch z.key {
			case "arr-ruler", "roll-ruler", "roll-in", "roll-out", "chevron-left", "chevron-right", "split":
				return false
			}
			return !strings.HasPrefix(z.key, "arrZoom") && !strings.HasPrefix(z.key, "scroll:")
		})
		b.compareBar(bar)
	} else if d.recording {
		b.recordBar(bar)
	} else {
		b.transport(bar)
	}
	b.status(R(r.X, bottom(r)-footH, r.W, footH))
	if d.room != nil {
		b.singerWindow()
	}
	if d.room == nil && d.toast != "" {
		w := min(r.W-44, min(float32(780), max(190, float32(len([]rune(d.toast)))*13.2+56)))
		note := R(cx(r)-w/2, bottom(r)-footH-56, w, 40)
		b.Shadow(note, 9, 0, 4, 15, 2, s.RGBA(0, 0, 0, .24))
		b.Fill(note, raised, 9)
		b.Border(note, lineBright, 1, 9)
		b.ic(choose(d.toastErr, "info", "check"), note.X+22, mid(note), 16, choose(d.toastErr, coral, mint))
		b.text(d.toast, note.X+39, mid(note), w-49, 12.8, ink)
		b.hit(note, "toast", d.toast, func() { d.toast = "" })
	}
	if d.menu != nil {
		b.popup()
	}
	if d.busy != "" {
		d.zones = d.zones[:0]
		b.flat(r, night.Alpha(.56))
		q := R(cx(r)-177, mid(r)-55, 354, 110)
		b.Fill(q, panelAlt, 12)
		b.Border(q, lineBright, 1, 12)
		b.bold(d.busy, q.X+22, q.Y+29, q.W-48, 15, ink)
		b.meter(R(q.X+22, q.Y+52, q.W-44, 4), float32(d.progress*d.progress))
		if d.cancelJob != nil {
			b.pill(R(right(q)-90, q.Y+68, 68, 27), "cancel-job", "", "取消", "取消当前操作  Esc", 0, d.cancelJob)
		}
		b.text(choose(d.progress > 0, fmt.Sprintf("%.0f %%", d.progress*100), "处理中…"), q.X+22, q.Y+81, 130, 12, muted)
	}
}
func (b *brush) title(r box) {
	d := b.d
	p := d.shown()
	b.flat(r, s.Hex("#191A21"))
	b.Image(logo, square(r.X+28, mid(r), 25), ui.Contain)
	b.lbl("Hum Studio", R(r.X+49, r.Y, 104, r.H), 16, ink, s.Bold, 0, false)
	for i, name := range []string{"文件", "编辑", "视图", "帮助"} {
		a := R(r.X+153+float32(i)*45, r.Y+6, 44, r.H-12)
		k := "menu-" + name
		if b.hot(k) {
			b.Fill(a, raised, 5)
		}
		b.center(name, a, 12.5, soft)
		b.hit(a, k, name, func() { d.topMenu(i, a) })
	}
	name := p.Title
	if d.dirty() {
		name += "  •"
	}
	b.lbl(name, R(cx(r)-142, r.Y, 284, r.H), 13, soft, s.Semibold, .5, false)
	x := right(r) - max(d.titleRight, 0) - 15
	b.pill(R(x-83, r.Y+7, 83, 29), "export", "arrow-up-right", "导出", "导出混音、分轨或曲谱  Ctrl+E", 1, d.exportSheet)
	b.tool(R(x-124, r.Y+6, 32, 31), "save", "save", "保存工程  Ctrl+S", false, func() { d.save(false, nil) })
	b.tool(R(x-160, r.Y+6, 32, 31), "open", "folder-open", "打开工程  Ctrl+O", false, func() { d.pick(false) })
	b.h(r.X, bottom(r)-1, r.W, line)
}
func (b *brush) transport(r box) {
	d := b.d
	p := d.project
	b.flat(r, panelAlt)
	cy := mid(r)
	b.tool(square(r.X+28, cy, 32), "lib", "panel-left", "显示或隐藏资源库", d.showLibrary, func() { d.showLibrary = !d.showLibrary })
	b.v(r.X+56, cy-11, 22, lineBright)
	b.tool(square(r.X+84, cy, 32), "undo", "undo-2", "撤销  Ctrl+Z", false, func() { d.undo(-1) })
	b.tool(square(r.X+120, cy, 32), "redo", "redo-2", "重做  Ctrl+Shift+Z", false, func() { d.undo(1) })
	if r.W >= 1150 {
		b.pill(R(r.X+156, cy-15, 76, 30), "import", "upload", "导入", "导入录音、MIDI 或 MusicXML  Ctrl+I", 0, func() { d.pick(true) })
	}
	x := cx(r) - 304
	if r.W < 1150 {
		x = cx(r) - 323
	}
	b.tool(square(x, cy, 34), "home", "skip-back", "回到开头  Home", false, func() { d.seek(0) })
	x += 38
	if b.hot("stop") {
		b.Fill(square(x, cy, 32), hoverFill, 6)
	}
	b.Fill(square(x, cy, 13), soft, 2)
	b.hit(square(x, cy, 34), "stop", "停止并回到起点", func() { d.stop(true) })
	x += 44
	b.playButton(x, cy)
	x += 50
	rc := R(x-17, cy-16, 70, 32)
	b.Fill(rc, coral.Alpha(choose(b.hot("record"), float32(.2), float32(.09))), 16)
	b.dot(x, cy, 6, coral)
	b.bold("录音", x+13, cy, 32, 12, coral)
	b.hit(rc, "record", "录制哼唱或节奏  R", d.recordSheet)
	x += 81
	b.tool(square(x, cy, 32), "cycle", "repeat", "循环播放  L · 拖动标尺选区", d.loop, d.toggleLoop)
	x += 36
	b.tool(square(x, cy, 32), "metro", "metronome", "节拍器", d.metro, func() { d.metro = !d.metro; d.refresh() })
	x += 31
	well := R(x, cy-21, 352, 42)
	b.Fill(well, night, 8)
	b.Border(well, line, 1, 8)
	pos := d.posLabel()
	b.mono(strings.ReplaceAll(pos, " ", ""), R(x+4, cy-20, 118, 23), 17, lavenderLight, .5)
	b.mono(timeLabel(p.Frames(d.tick)), R(x+4, cy+1, 118, 18), 11, muted, .5)
	b.hit(R(x, cy-21, 126, 42), "position", "定位到小节与拍点", d.gotoSheet)
	x += 126
	b.v(x, cy-13, 26, line)
	b.lbl(fmt.Sprintf("%g", p.BPM), R(x+6, cy-19, 81, 21), 15.5, ink, s.Semibold, .5, false)
	b.center("BPM", R(x+6, cy+1, 81, 17), 10.5, muted)
	b.hit(R(x, cy-20, 93, 40), "tempo", "编辑工程速度与拍号", d.projectSheet)
	x += 93
	b.v(x, cy-13, 26, line)
	b.center(fmt.Sprintf("%d/4", p.Beats), R(x, cy-19, 60, 38), 15, ink)
	b.hit(R(x, cy-20, 60, 40), "meter", "编辑工程速度与拍号", d.projectSheet)
	x += 60
	b.v(x, cy-13, 26, line)
	b.center(p.KeyName(), R(x+1, cy-19, 72, 38), 12.5, ink)
	b.hit(R(x, cy-20, 72, 40), "key", "编辑调式", d.projectSheet)
	b.pill(R(right(r)-179, cy-16, 113, 32), "assist", "sparkles", "编曲助手", "本地编曲建议与 A/B 试听  Ctrl+G", 2, d.assistant)
	b.v(right(r)-53, cy-11, 22, lineBright)
	b.tool(square(right(r)-28, cy, 32), "inspect", "panel-right", "显示或隐藏检查器", d.showInspector, func() { d.showInspector = !d.showInspector })
	b.h(r.X, bottom(r)-1, r.W, line)
}
func (b *brush) playButton(x, y float32) {
	d := b.d
	b.dot(x, y, 19, choose(b.hot("play"), lavenderLight, accent))
	if d.player == nil {
		var tri ui.Path
		tri.MoveTo(x-4.8, y-7.3).LineTo(x+7.8, y).LineTo(x-4.8, y+7.3).Close()
		b.FillPath(&tri, night)
	} else {
		b.Fill(R(x-5.5, y-6.5, 4, 13), night, 1)
		b.Fill(R(x+1.5, y-6.5, 4, 13), night, 1)
	}
	b.hit(square(x, y, 40), "play", choose(d.player == nil, "播放  Space", "暂停  Space"), d.togglePlay)
}
func (b *brush) compareBar(r box) {
	d := b.d
	cy := mid(r)
	b.flat(r, panelAlt)
	b.ic("sparkles", r.X+27, cy, 19, accent)
	b.bold(d.draftTitle, r.X+48, cy, r.W-650, 14, ink)
	b.playButton(right(r)-551, cy)
	b.pill(R(right(r)-510, cy-16, 89, 32), "a", "", "A  原版", "原工程试听", choose(!d.draftB, 1, 0), func() { d.switchDraft(false) })
	b.pill(R(right(r)-415, cy-16, 89, 32), "b", "", "B  新版", "新版本试听", choose(d.draftB, 1, 0), func() { d.switchDraft(true) })
	b.pill(R(right(r)-307, cy-16, 90, 32), "variant", "", "另存新版", "保存为独立工程，不覆盖原版", 0, d.saveDraft)
	b.pill(R(right(r)-201, cy-16, 72, 32), "reject", "", "放弃", "放弃修改  Esc", 0, d.cancelDraft)
	b.pill(R(right(r)-118, cy-16, 100, 32), "apply", "check", "应用", "应用并保留撤销  Enter", 1, d.applyDraft)
	b.h(r.X, bottom(r)-1, r.W, accent)
}
func (b *brush) recordBar(r box) {
	d := b.d
	cy := mid(r)
	b.flat(r, panelAlt)
	b.dot(r.X+26, cy, 7, coral)
	b.bold("正在录音", r.X+46, cy, 88, 14, ink)
	b.mono(timeLabel(d.recordFrames), R(r.X+139, r.Y, 130, r.H), 16, coral, 0)
	num := min(len(d.recordPeaks), int((r.W-556)/3))
	for i, v := range d.recordPeaks[len(d.recordPeaks)-num:] {
		h := max(2, float32(math.Sqrt(float64(v)))*40)
		b.Fill(R(r.X+260+3*float32(i), cy-h/2, 2, h), coral, 1)
	}
	b.pill(R(right(r)-272, cy-17, 116, 34), "discard-rec", "", "放弃录音", "本次录音不会加入工程", 0, d.discardRecording)
	b.pill(R(right(r)-145, cy-17, 125, 34), "stop-rec", "square", "停止录音", "完成录音并分析  Space", 3, d.stopRecord)
}
func (b *brush) status(r box) {
	d := b.d
	p := d.shown()
	b.flat(r, panelAlt)
	b.h(r.X, r.Y, r.W, line)
	cy := mid(r)
	b.dot(16, cy, 3.1, choose(d.recording, coral, mint))
	b.text("44.1 kHz", 27, cy, 73, 11.5, soft)
	b.v(90, cy-6, 13, lineBright)
	b.text(fmt.Sprintf("%d 轨  ·  %d 小节", len(p.Tracks), len(p.Bars)), 103, cy, 110, 11.5, muted)
	b.v(209, cy-6, 13, lineBright)
	hint := d.hint
	if hint == "" {
		hint = "空格 播放     ·     Ctrl+Shift+J 换声     ·     双击音符编辑     ·     F1 帮助"
	}
	if d.player != nil && audio.Err() != nil {
		hint = "音频输出设备不可用，请检查 Windows 播放设备。"
	}
	b.text(hint, 223, cy, r.W-555, 11.5, muted)
	b.end("v"+Version, r.W-281, cy, 49, 11.1, faint)
	b.mono(timeLabel(p.Frames(d.tick))+" / "+timeLabel(p.Duration()), R(r.W-281, r.Y, 152, r.H), 11.3, soft, 1)
	b.ic("volume-2", r.W-108, cy, 14, muted)
	b.meter(R(r.W-92, cy-4, 75, 3), d.masterL)
	b.meter(R(r.W-92, cy+1, 75, 3), d.masterR)
}
func (d *Studio) topMenu(idx int, r box) {
	var items []option
	switch idx {
	case 0:
		items = []option{
			{"新建工程", "file-plus-2", "Ctrl+N", d.newProject},
			{"打开工程", "folder-open", "Ctrl+O", func() { d.pick(false) }},
			{"导入音频或曲谱", "upload", "Ctrl+I", func() { d.pick(true) }},
			{"真人哼唱示例", "mic-vocal", "", d.openHumanVocal},
			{"日语演唱 · 夏の手紙", "mic-vocal", "", d.openLocalDemo},
			{"日语歌谱 · 夏の手紙", "file-music", "", d.openJapaneseDemo}, {},
			{"工程设置", "settings-2", "", d.projectSheet},
			{"保存", "save", "Ctrl+S", func() { d.save(false, nil) }},
			{"另存为…", "", "Ctrl+Shift+S", func() { d.save(true, nil) }},
			{"导出…", "arrow-up-right", "Ctrl+E", d.exportSheet},
		}
	case 1:
		items = []option{
			{"撤销", "undo-2", "Ctrl+Z", func() { d.undo(-1) }}, {"重做", "redo-2", "Ctrl+Y", func() { d.undo(1) }}, {},
			{"选择全部音符", "", "Ctrl+A", d.selectAll}, {"复制", "copy", "Ctrl+C", func() { d.copyNotes() }}, {"粘贴", "clipboard-paste", "Ctrl+V", func() { d.pasteNotes(d.tick) }},
			{"重复音符", "copy-plus", "Ctrl+D", d.duplicateNotes}, {"合并音符", "combine", "Ctrl+J", d.mergeNotes}, {"删除音符", "trash-2", "Del", d.deleteNotes},
			{"锁定 / 解锁选区", "lock", "Ctrl+L", d.lockNotes}, {"量化", "magnet", "Q", d.quantize}, {},
			{"编曲助手", "sparkles", "Ctrl+G", d.assistant}, {"和弦方案", "music", "", d.arrangeSheet},
		}
	case 2:
		items = []option{
			{"资源库", choose(d.showLibrary, "check", ""), "", func() { d.showLibrary = !d.showLibrary }},
			{"检查器", choose(d.showInspector, "check", ""), "", func() { d.showInspector = !d.showInspector }},
			{"在线歌姬", "globe", "Ctrl+Shift+V", d.openSingers},
			{"换声 / 演唱", "mic-vocal", "Ctrl+Shift+J", d.localSheet},
			{"原始音高曲线", choose(d.curve, "check", ""), "", func() { d.curve = !d.curve }}, {},
			{"适配全部小节", "maximize-2", "", func() { d.arrStart = 0; d.arrBars = len(d.project.Bars) }},
			{"放大卷帘", "zoom-in", "+", func() { d.zoom(false, -1) }}, {"缩小卷帘", "zoom-out", "-", func() { d.zoom(false, 1) }},
			{"复原布局", "rotate-ccw", "", func() {
				d.showLibrary = true
				d.showInspector = true
				d.splitRatio = .47
				d.rollBars = min(len(d.project.Bars), 4)
				d.arrBars = min(len(d.project.Bars), 8)
				d.focusTrack(d.trackID)
				d.follow()
			}},
		}
	case 3:
		items = []option{{"操作与快捷键", "keyboard", "F1", d.help}, {"关于 Hum Studio", "info", "", d.about}}
	}
	d.pop(r, 231, items...)
}

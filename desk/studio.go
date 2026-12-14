// Package desk implements Hum Studio as a native MyGo view.
// The canvas and file dialogs share one editor and undo history per window.
package desk

import (
	"context"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
	"math"
	"slices"
	"strings"
	"time"
)

const Version = "0.3.1"

type revision struct {
	label   string
	project *music.Project
	track   int
	when    time.Time
}
type Studio struct {
	bank                                                                         singers.JapaneseBank
	mandarin                                                                     singers.MandarinBank
	room                                                                         *singerRoom
	win                                                                          *mygo.Window
	ctx                                                                          *ui.Context
	area                                                                         ui.Element
	cursor                                                                       *ui.Signal[s.CursorShape]
	dialog                                                                       *ui.Signal[*sheet]
	project                                                                      *music.Project
	path                                                                         string
	history                                                                      []revision
	rev                                                                          int
	saved                                                                        *music.Project
	trackID                                                                      int
	selected                                                                     map[int]bool
	clipboard                                                                    []music.Note
	tick                                                                         int
	loop, metro                                                                  bool
	loopL, loopR                                                                 int
	player, preview                                                              *audio.Player
	stream                                                                       *engine.Stream
	cancelTick                                                                   func()
	meters                                                                       map[int]float32
	masterL, masterR                                                             float32
	silent                                                                       bool // used only by the headless editor tests
	recording                                                                    bool
	recordCancel                                                                 context.CancelFunc
	recordStart, recordFrames                                                    int
	recordPeaks                                                                  []float32
	recordPeak                                                                   float32
	recordPlay                                                                   bool
	discardRec                                                                   bool
	recordDevice                                                                 string
	progress                                                                     float64
	busy                                                                         string
	cancelJob                                                                    context.CancelFunc
	toast                                                                        string
	toastErr                                                                     bool
	cancelToast                                                                  func()
	showLibrary, showInspector                                                   bool
	libraryTab, editorTab                                                        int
	libraryFilter                                                                string
	libOffset, inspectOffset, trackOffset, mixOffset, historyOffset, lyricOffset float32
	arrBars, rollBars, arrStart, rollStart                                       int
	centerPitch                                                                  int
	splitRatio                                                                   float32
	tool, grid                                                                   int
	curve                                                                        bool
	lane                                                                         int
	pitchHeight                                                                  float32
	lastGrid                                                                     int
	drag                                                                         *dragging
	rectSelect                                                                   *ui.Rect
	hover                                                                        string
	hint                                                                         string
	mx, my                                                                       float32
	active                                                                       string
	zones                                                                        []*zone
	scrolls                                                                      []wheelZone
	menu                                                                         *popup
	bounds                                                                       ui.Rect
	titleRight                                                                   float32
	draft                                                                        *music.Project
	draftB                                                                       bool
	draftTitle                                                                   string
	closed                                                                       bool
	forceClose                                                                   bool
	openError                                                                    error
}

func New(p *music.Project, path string) *Studio {
	d := &Studio{showInspector: true, showLibrary: true, grid: 120, lastGrid: 120, curve: true, splitRatio: .47, mx: -1, my: -1, meters: map[int]float32{}, cursor: ui.NewSignal(s.CursorDefault), dialog: ui.NewSignal[*sheet](nil)}
	d.bank = singers.BundledBank()
	d.mandarin = singers.BundledMandarin()
	d.reset(p, path)
	return d
}
func (d *Studio) Attach(w *mygo.Window, err error) {
	d.win = w
	d.openError = err
	_ = w.SetIcon(markPNG)
	w.OnClose(func(e *mygo.CloseEvent) {
		if d.forceClose {
			return
		}
		if d.busy != "" || d.recording || d.dirty() || d.draft != nil {
			e.PreventDefault()
			if d.ctx != nil {
				d.ctx.Post(func() { d.guard(func() { d.forceClose = true; d.win.Close() }) })
			}
		}
	})
}
func (d *Studio) View() {
	d.ctx = ui.Current()
	theme := ui.DarkTheme()
	theme.Background = panel
	theme.Surface = raised
	theme.SurfaceHover = hoverFill
	theme.Border = lineBright
	theme.Text = ink
	theme.TextMuted = muted
	theme.Accent = accent
	theme.AccentHover = lavenderLight
	theme.AccentText = night
	theme.Focus = accent
	theme.Radius = 6
	d.ctx.SetTheme(theme)
	title := d.ctx.TitleBar()
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg), s.Cursor(d.cursor)).Ref(&d.area).
		Label("Hum Studio 音乐工作台").Focusable().FocusRingColor(s.Transparent).OnPointer(d.pointer).OnPointerMove(d.motion).
		OnHover(func(in bool) {
			if !in {
				d.motion(-1, -1)
			}
		}).OnScroll(d.scroll).OnKey(d.key).
		OnFileDrop(func(files []string) {
			if len(files) == 1 && d.available() {
				d.loadPath(files[0], true)
			} else if len(files) > 1 {
				d.message("每次请拖入一个工程、音频或曲谱", true)
			}
		}).
		Draw(d.paint).Children(func() {
		// Keep a generous, draggable title region clear of the menu and
		// file controls. OS caption buttons still implement window snapping.
		ui.Box().Style(s.Position(s.Absolute), s.Left(342), s.Right(356), s.Top(1), s.Height(39)).DragWindow()
	})
	ui.Effect(func() { d.titleRight = title.Get().Right; d.repaint() })
	ui.DialogFor(d.dialog, func(sh *sheet, panel ui.Element) { d.sheetView(sh, panel) })
	d.area.Focus()
	ui.OnCleanup(func() {
		d.closed = true
		d.closeSingers()
		d.halt()
		if d.recordCancel != nil {
			d.recordCancel()
		}
		if d.cancelJob != nil {
			d.cancelJob()
		}
	})
	if d.openError != nil {
		d.message(d.openError.Error(), true)
		d.openError = nil
	}
}
func (d *Studio) repaint() {
	if d.ctx != nil && !d.closed {
		d.area.Repaint()
	}
}
func (d *Studio) reset(p *music.Project, path string) {
	d.closeSingers()
	d.halt()
	d.project = p
	d.path = path
	d.trackID = p.Tracks[0].ID
	d.history = nil
	d.rev = -1
	d.draft = nil
	d.draftB = false
	d.menu = nil
	d.drag = nil
	d.tick = 0
	d.loop = false
	d.loopL = 0
	d.loopR = p.End()
	d.arrStart = 0
	d.rollStart = 0
	d.arrBars = min(len(p.Bars), 8)
	d.rollBars = min(len(p.Bars), 4)
	d.trackOffset = 0
	d.libOffset = 0
	d.inspectOffset = 0
	d.editorTab = 0
	d.mixOffset = 0
	d.lyricOffset = 0
	d.focusTrack(d.trackID)
	d.addHistory("打开工程")
	d.saved = d.history[0].project
	d.renameWindow()
	d.repaint()
}
func (d *Studio) renameWindow() {
	if d.win == nil {
		return
	}
	mark := ""
	if d.dirty() {
		mark = " *"
	}
	d.win.SetTitle("Hum Studio · " + d.project.Title + mark)
}
func (d *Studio) dirty() bool { return d.rev >= 0 && d.history[d.rev].project != d.saved }
func (d *Studio) shown() *music.Project {
	if d.draftB && d.draft != nil {
		return d.draft
	}
	return d.project
}
func (d *Studio) track() *music.Track {
	t := d.shown().Track(d.trackID)
	if t == nil {
		return d.shown().Tracks[0]
	}
	return t
}
func (d *Studio) note() *music.Note {
	if len(d.selected) == 0 {
		return nil
	}
	t := d.track()
	for i, n := range t.Notes {
		if d.selected[n.ID] {
			return &t.Notes[i]
		}
	}
	return nil
}
func (d *Studio) only(id int) {
	d.selected = map[int]bool{}
	if id != 0 {
		d.selected[id] = true
	}
	d.repaint()
}
func (d *Studio) focusTrack(id int) {
	d.trackID = id
	d.only(0)
	d.inspectOffset = 0
	d.lyricOffset = 0
	t := d.track()
	d.centerPitch = 64
	if t.Kind == music.Drums {
		d.centerPitch = 40
	}
	if len(t.Notes) > 0 {
		lo, hi := 127, 0
		for _, n := range t.Notes {
			lo = min(lo, n.Pitch)
			hi = max(hi, n.Pitch)
		}
		d.centerPitch = (lo + hi + 1) / 2
	}
	d.repaint()
}
func (d *Studio) repair() {
	p := d.shown()
	if p.Track(d.trackID) == nil {
		d.focusTrack(p.Tracks[0].ID)
	}
	for id := range d.selected {
		if d.track().Note(id) == nil {
			delete(d.selected, id)
		}
	}
	d.tick = min(max(0, d.tick), p.End()-1)
	d.loopL = clamp(d.loopL, 0, p.End()-1)
	d.loopR = clamp(d.loopR, d.loopL+1, p.End())
	d.rollBars = clamp(d.rollBars, 1, len(p.Bars))
	d.arrBars = clamp(d.arrBars, 1, len(p.Bars))
	d.rollStart = clamp(d.rollStart, 0, len(p.Bars)-d.rollBars)
	d.arrStart = clamp(d.arrStart, 0, len(p.Bars)-d.arrBars)
}
func (d *Studio) addHistory(label string) {
	d.history = append(d.history[:d.rev+1], revision{label: label, project: d.project.Clone(), track: d.trackID, when: time.Now()})
	if len(d.history) > 81 {
		d.history = slices.Clone(d.history[len(d.history)-81:])
	}
	d.rev = len(d.history) - 1
	d.historyOffset = 0
}
func (d *Studio) restore(i int) {
	if i < 0 || i >= len(d.history) {
		return
	}
	d.rev = i
	d.project = d.history[i].project.Clone()
	d.focusTrack(d.history[i].track)
	d.repair()
	d.refresh()
}
func (d *Studio) undo(delta int) {
	if d.draft != nil {
		d.cancelDraft()
		return
	}
	if !d.available() {
		return
	}
	label := d.history[d.rev].label
	if d.rev+delta < 0 || d.rev+delta >= len(d.history) {
		return
	}
	d.restore(d.rev + delta)
	if delta < 0 {
		d.message("已撤销 · "+label, false)
	} else {
		d.message("已重做 · "+d.history[d.rev].label, false)
	}
}
func (d *Studio) commit(label string) bool {
	p := d.project
	for _, t := range p.Tracks {
		t.Sort()
	}
	p.Fit()
	if err := p.Validate(); err != nil {
		d.restore(d.rev)
		d.message(err.Error(), true)
		return false
	}
	if d.rev >= 0 && d.loopR == d.history[d.rev].project.End() {
		d.loopR = p.End()
	}
	if d.rev >= 0 {
		d.followEditedScore(d.history[d.rev].project)
	}
	d.repair()
	d.addHistory(label)
	d.refresh()
	return true
}
func (d *Studio) available() bool {
	if d.busy != "" || d.recording || d.room != nil {
		return false
	}
	if d.draft != nil {
		d.message("先应用或放弃当前对比方案", true)
		return false
	}
	return true
}
func (d *Studio) editable() bool {
	if !d.available() {
		return false
	}
	if d.track().Locked {
		d.message("请先解除音轨锁定", true)
		return false
	}
	return true
}
func (d *Studio) edit(label string, fn func()) {
	if !d.available() {
		return
	}
	fn()
	d.commit(label)
}
func (d *Studio) refresh() {
	d.renameWindow()
	if d.player != nil {
		d.play()
	}
	d.repaint()
}
func (d *Studio) message(s string, bad bool) {
	d.toast = strings.ReplaceAll(s, "\n", " ")
	d.toastErr = bad
	if d.cancelToast != nil {
		d.cancelToast()
	}
	if d.ctx != nil {
		dur := 2800 * time.Millisecond
		if bad {
			dur = 6 * time.Second
		}
		d.cancelToast = d.ctx.After(dur, func() { d.toast = ""; d.repaint() })
	}
	d.repaint()
}
func (d *Studio) togglePlay() {
	if d.busy != "" {
		return
	}
	if d.recording {
		d.stopRecord()
		return
	}
	if d.player != nil {
		d.stop(false)
	} else {
		d.play()
	}
}
func (d *Studio) play() {
	d.halt()
	p := d.shown()
	if d.tick >= p.End()-1 {
		d.tick = 0
	}
	if d.loop && d.tick >= d.loopR {
		d.tick = d.loopL
	}
	d.stream = engine.NewStream(p, 0, d.metro)
	d.player = audio.NewPlayer(d.stream)
	if d.loop {
		d.player.SetLoopRange(engine.Time(p.Frames(d.loopL)), engine.Time(p.Frames(d.loopR))).SetLoop(true)
	}
	if d.tick > 0 {
		d.player.Seek(engine.Time(p.Frames(d.tick)))
	}
	d.player.Play()
	d.cancelTick = d.ctx.After(time.Second/40, d.pulse)
	d.repaint()
}
func (d *Studio) pulse() {
	if d.player == nil {
		return
	}
	p := d.shown()
	frame := engine.Frame(d.player.Position())
	d.tick = min(p.End(), p.Ticks(frame))
	d.follow()
	l, r := d.stream.Peak(frame, 0)
	d.masterL = max(l, d.masterL*.86)
	d.masterR = max(r, d.masterR*.86)
	for _, t := range p.Tracks {
		v, _ := d.stream.Peak(frame, t.ID)
		d.meters[t.ID] = max(v, d.meters[t.ID]*.83)
	}
	if !d.player.Playing() {
		if err := d.player.Err(); err != nil {
			d.message(err.Error(), true)
		}
		d.halt()
		if !d.recording {
			d.tick = 0
			d.follow()
		}
	} else {
		d.cancelTick = d.ctx.After(time.Second/40, d.pulse)
	}
	d.repaint()
}
func (d *Studio) follow() {
	p := d.shown()
	bar := min(len(p.Bars)-1, d.tick/p.BarTicks())
	if bar < d.rollStart || bar >= d.rollStart+d.rollBars {
		d.rollStart = min(bar/d.rollBars*d.rollBars, max(0, len(p.Bars)-d.rollBars))
	}
	if bar < d.arrStart || bar >= d.arrStart+d.arrBars {
		d.arrStart = min(bar/d.arrBars*d.arrBars, max(0, len(p.Bars)-d.arrBars))
	}
}
func (d *Studio) halt() {
	if d.cancelTick != nil {
		d.cancelTick()
		d.cancelTick = nil
	}
	if d.player != nil {
		d.player.Close()
		d.player = nil
	}
	if d.preview != nil {
		d.preview.Close()
		d.preview = nil
	}
	d.stream = nil
	clear(d.meters)
	d.masterL = 0
	d.masterR = 0
}
func (d *Studio) stop(home bool) {
	d.halt()
	if home {
		d.tick = 0
		if d.loop {
			d.tick = d.loopL
		}
		d.follow()
	}
	d.repaint()
}
func (d *Studio) seek(tick int) {
	p := d.shown()
	d.tick = clamp(tick, 0, p.End()-1)
	if d.player != nil {
		d.player.Seek(engine.Time(p.Frames(d.tick)))
	}
	d.follow()
	d.repaint()
}
func (d *Studio) audition(t *music.Track, n music.Note) {
	if d.silent || d.recording || t.Kind == music.Audio {
		return
	}
	if d.preview != nil {
		d.preview.Close()
	}
	d.preview = engine.NoteSound(t, n, d.shown().BPM).Play()
}
func (d *Studio) listen(a *music.Take) {
	if d.recording {
		return
	}
	d.halt()
	d.preview = audio.NewSound(music.Rate, a.Channels, a.Samples).Play()
	d.message("试听 · "+a.Name+"   按停止键结束", false)
}
func (d *Studio) bar() int { return min(len(d.shown().Bars)-1, d.tick/d.shown().BarTicks()) }
func (d *Studio) compare(q *music.Project, title string) {
	for _, t := range q.Tracks {
		t.Sort()
	}
	q.Fit()
	if err := q.Validate(); err != nil {
		d.message(err.Error(), true)
		return
	}
	d.draft = q
	d.draftB = true
	d.draftTitle = title
	d.refresh()
}
func (d *Studio) cancelDraft() {
	d.draft = nil
	d.draftB = false
	d.repair()
	d.refresh()
}
func (d *Studio) applyDraft() {
	if d.draft == nil {
		return
	}
	d.project = d.draft
	d.draft = nil
	d.draftB = false
	d.commit(d.draftTitle)
	d.message("已应用 · "+d.draftTitle, false)
}
func (d *Studio) switchDraft(b bool) {
	d.draftB = b
	d.repair()
	if !d.silent {
		d.play()
	}
	d.repaint()
}
func (d *Studio) posLabel() string {
	t := d.tick
	p := d.shown()
	return fmt.Sprintf("%02d . %02d . %03d", 1+t/p.BarTicks(), 1+t/music.PPQ%p.Beats, t%music.PPQ)
}
func timeLabel(frames int) string {
	ms := int(math.Round(float64(frames) * 1000 / music.Rate))
	return fmt.Sprintf("%02d:%02d.%03d", ms/60000, ms/1000%60, ms%1000)
}
func clamp[T int | float32 | float64](v, lo, hi T) T { return max(lo, min(hi, v)) }

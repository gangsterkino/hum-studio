package desk

import (
	"fmt"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
)

type zone struct {
	r                    box
	key, tip             string
	click, right, double func()
	press                func(ui.PointerEvent)
	cursor               s.CursorShape
}
type wheelZone struct {
	r  box
	fn func(ui.ScrollEvent)
}
type dragging struct {
	move    func(x, y float32)
	finish  func()
	changed bool
}
type option struct {
	label, icon, hotkey string
	run                 func()
}
type popup struct {
	x, y, w float32
	items   []option
	current int
}

func (d *Studio) hitAt(x, y float32) *zone {
	for i := len(d.zones) - 1; i >= 0; i-- {
		if z := d.zones[i]; inside(z.r, x, y) {
			return z
		}
	}
	return nil
}
func (d *Studio) motion(x, y float32) {
	d.mx = x
	d.my = y
	prev := d.hover
	d.hover = ""
	d.hint = ""
	shape := s.CursorDefault
	if z := d.hitAt(x, y); z != nil {
		d.hover = z.key
		d.hint = z.tip
		shape = z.cursor
	}
	d.cursor.Set(shape)
	if prev != d.hover || d.hover == "roll-bg" && d.tool == 1 {
		d.repaint()
	}
}
func (d *Studio) pointer(e ui.PointerEvent) {
	d.mx, d.my = e.X, e.Y
	switch e.Kind {
	case ui.PointerPress:
		d.area.Focus()
		z := d.hitAt(e.X, e.Y)
		d.active = ""
		if z == nil {
			d.menu = nil
			d.repaint()
			return
		}
		if e.Button == 1 {
			if z.right != nil {
				z.right()
			} else {
				d.menu = nil
			}
			d.repaint()
			return
		}
		if e.Button != 0 {
			return
		}
		d.active = z.key
		d.hover = z.key
		d.hint = z.tip
		if e.Clicks >= 2 && z.double != nil {
			d.active = ""
			z.double()
		} else if z.press != nil {
			z.press(e)
		}
	case ui.PointerMove:
		if d.drag != nil && d.drag.move != nil {
			d.drag.move(e.X, e.Y)
		}
	case ui.PointerRelease:
		if e.Button != 0 {
			return
		}
		key := d.active
		d.active = ""
		if g := d.drag; g != nil {
			d.drag = nil
			if g.finish != nil {
				g.finish()
			}
		} else if z := d.hitAt(e.X, e.Y); z != nil && key != "" && key == z.key && z.click != nil {
			z.click()
		}
	case ui.PointerCancel:
		d.cancelDrag()
	}
	d.repaint()
}
func (d *Studio) cancelDrag() {
	g := d.drag
	d.drag = nil
	d.active = ""
	d.rectSelect = nil
	if g != nil && g.changed {
		d.restore(d.rev)
	}
	d.repaint()
}
func (d *Studio) scroll(e ui.ScrollEvent) bool {
	if d.menu != nil {
		d.menu = nil
		d.repaint()
		return true
	}
	if d.drag != nil || d.busy != "" {
		return true
	}
	for i := len(d.scrolls) - 1; i >= 0; i-- {
		a := d.scrolls[i]
		if inside(a.r, e.X, e.Y) {
			a.fn(e)
			d.repaint()
			return true
		}
	}
	return false
}
func (d *Studio) pop(r box, w float32, items ...option) {
	d.menu = &popup{x: r.X, y: bottom(r) + 4, w: w, items: items, current: -1}
	d.repaint()
}
func (d *Studio) choices(r box, w float32, names []string, current int, fn func(i int)) {
	var items []option
	for i, name := range names {
		items = append(items, option{name, choose(i == current, "check", ""), "", func() { fn(i) }})
	}
	d.pop(r, w, items...)
}
func (d *Studio) selectMenu(i int) {
	if d.menu == nil {
		return
	}
	items := d.menu.items
	d.menu = nil
	if i >= 0 && i < len(items) && items[i].run != nil {
		items[i].run()
	}
	d.repaint()
}
func (b *brush) popup() {
	d := b.d
	m := d.menu
	if m == nil {
		return
	}
	h := float32(12)
	for _, it := range m.items {
		if it.label == "" {
			h += 9
		} else {
			h += 32
		}
	}
	x := clamp(m.x, 6, right(d.bounds)-m.w-6)
	y := clamp(m.y, 41, bottom(d.bounds)-h-6)
	r := R(x, y, m.w, h)
	b.overlay = true
	b.Shadow(r, 9, 0, 8, 24, 2, s.RGBA(0, 0, 0, .32))
	b.Fill(r, raised, 9)
	b.Border(r, lineBright, 1, 9)
	d.zones = d.zones[:0]
	b.hit(d.bounds, "dismiss", "", func() { d.menu = nil }).cursor = s.CursorDefault
	y += 6
	for i, it := range m.items {
		if it.label == "" {
			b.h(x+10, y+4, r.W-20, lineBright)
			y += 9
			continue
		}
		a := R(x+5, y, r.W-10, 32)
		key := fmt.Sprintf("popup:%d", i)
		if b.hot(key) || i == m.current {
			b.Fill(a, accent.Alpha(.14), 5)
		}
		color := ink
		if it.run == nil {
			color = faint
		}
		b.ic(it.icon, x+22, y+16, 15, choose(it.icon == "check", accent, muted))
		hotW := float32(len(it.hotkey) * 7)
		b.text(it.label, x+39, y+16, m.w-50-hotW, 12.5, color)
		b.end(it.hotkey, x+m.w-13, y+16, hotW+4, 11.5, muted)
		b.hit(a, key, it.label, func() { d.selectMenu(i) })
		y += 32
	}
	b.overlay = false
}
func (d *Studio) key(e ui.KeyEvent) bool {
	k := e.Key
	if d.dialog.Peek() != nil {
		return false
	}
	if d.busy != "" {
		if k == ui.KeyEscape && d.cancelJob != nil {
			d.cancelJob()
		}
		return true
	}
	if d.menu != nil {
		m := d.menu
		switch k {
		case ui.KeyEscape:
			d.menu = nil
		case ui.KeyEnter:
			if m.current >= 0 {
				d.selectMenu(m.current)
			}
		case ui.KeyDown, ui.KeyUp:
			delta := choose(k == ui.KeyDown, 1, -1)
			if m.current < 0 && delta < 0 {
				m.current = 0
			}
			for range len(m.items) {
				m.current = (m.current + len(m.items) + delta) % len(m.items)
				if m.items[m.current].run != nil {
					break
				}
			}
			d.hover = ""
		default:
			return false
		}
		d.repaint()
		return true
	}
	if d.drag != nil {
		if k == ui.KeyEscape {
			d.cancelDrag()
		}
		return true
	}
	if d.room != nil {
		return d.singerKeys(e)
	}
	cmd := e.Mods&ui.Cmd != 0
	shift := e.Mods&ui.Shift != 0
	if k == ui.KeySpace && !cmd {
		if !e.Repeat {
			d.togglePlay()
		}
		return true
	}
	if d.recording {
		if k == ui.KeyEscape || k == ui.KeyR {
			d.stopRecord()
		}
		return true
	}
	if k == ui.KeyEscape {
		if d.draft != nil {
			d.cancelDraft()
		} else {
			d.only(0)
			d.tool = 0
			d.stop(false)
		}
		return true
	}
	if k == ui.KeyHome {
		d.seek(0)
		return true
	}
	if d.draft != nil {
		switch k {
		case ui.KeyA:
			d.switchDraft(false)
		case ui.KeyB:
			d.switchDraft(true)
		case ui.KeyEnter:
			d.applyDraft()
		}
		return true
	}
	if cmd {
		switch k {
		case ui.KeyN:
			d.newProject()
		case ui.KeyO:
			d.pick(false)
		case ui.KeyI:
			d.pick(true)
		case ui.KeyS:
			d.save(shift, nil)
		case ui.KeyE:
			d.exportSheet()
		case ui.KeyZ:
			d.undo(choose(shift, 1, -1))
		case ui.KeyY:
			d.undo(1)
		case ui.KeyA:
			d.selectAll()
		case ui.KeyD:
			d.duplicateNotes()
		case ui.KeyC:
			d.copyNotes()
		case ui.KeyX:
			if d.copyNotes() {
				d.deleteNotes()
			}
		case ui.KeyV:
			if shift {
				d.openSingers()
			} else {
				d.pasteNotes(d.tick)
			}
		case ui.KeyJ:
			if shift {
				d.localSheet()
			} else {
				d.mergeNotes()
			}
		case ui.KeyL:
			d.lockNotes()
		case ui.KeyG:
			d.assistant()
		case ui.KeyK:
			d.quantize()
		default:
			return false
		}
	} else {
		switch k {
		case ui.KeyDelete, ui.KeyBackspace:
			d.deleteNotes()
		case ui.KeyR:
			if !e.Repeat {
				d.recordSheet()
			}
		case ui.KeyL:
			d.toggleLoop()
		case ui.KeyM:
			d.toggleTrack("mute", d.trackID)
		case ui.KeyS:
			d.toggleTrack("solo", d.trackID)
		case ui.KeyP:
			d.tool = 1
			d.editorTab = 0
		case ui.KeyV:
			d.tool = 0
		case ui.KeyB:
			d.tool = 4
			d.editorTab = 0
		case ui.KeyX:
			d.tool = 3
			d.editorTab = 0
		case ui.KeyE:
			d.tool = 2
			d.editorTab = 0
		case ui.KeyG:
			d.toggleGrid()
		case ui.KeyQ:
			d.quantize()
		case ui.KeyF1:
			d.help()
		case ui.KeyF2:
			d.renameTrack(d.trackID)
		case ui.KeyEnter:
			if n := d.note(); n != nil {
				d.noteSheet(n.ID)
			} else {
				d.lyricsSheet()
			}
		case ui.KeyLeft, ui.KeyRight:
			step := choose(k == ui.KeyLeft, -1, 1) * max(15, d.grid)
			if len(d.selected) == 0 {
				d.seek(d.tick + step)
			} else if shift {
				d.modify("调整音符时值", func(n *music.Note) { n.Dur = max(music.MinDuration, n.Dur+step) })
			} else {
				d.modify("移动音符", func(n *music.Note) { n.Start = max(0, n.Start+step) })
			}
		case ui.KeyUp, ui.KeyDown:
			step := choose(k == ui.KeyUp, 1, -1) * choose(shift, 12, 1)
			if len(d.selected) == 0 {
				d.centerPitch = clamp(d.centerPitch+step, 0, 127)
			} else {
				d.modify("移调", func(n *music.Note) { n.Pitch = clamp(n.Pitch+step, 0, 127) })
				if n := d.note(); n != nil {
					d.audition(d.track(), *n)
				}
			}
		case ui.KeyMinus:
			d.zoom(false, 1)
		case ui.KeyEqual:
			d.zoom(false, -1)
		default:
			return false
		}
	}
	d.repaint()
	return true
}
func (d *Studio) toggleLoop() { d.loop = !d.loop; d.refresh() }
func (d *Studio) toggleGrid() {
	if d.grid > 1 {
		d.lastGrid = d.grid
		d.grid = 1
	} else {
		d.grid = d.lastGrid
	}
	d.repaint()
}
func (d *Studio) zoom(arrange bool, delta int) {
	span, first := &d.rollBars, &d.rollStart
	if arrange {
		span, first = &d.arrBars, &d.arrStart
	}
	bars := len(d.shown().Bars)
	old := *span
	if delta > 0 {
		*span = min(bars, old*2)
	} else {
		*span = max(1, (old+1)/2)
	}
	if d.bar() >= *first && d.bar() < *first+old {
		*first = clamp(d.bar()-int(float64(d.bar()-*first)*float64(*span)/float64(old)), 0, bars-*span)
	} else {
		*first = clamp(*first, 0, bars-*span)
	}
	d.repaint()
}
func (d *Studio) selectAll() {
	d.only(0)
	for _, n := range d.track().Notes {
		d.selected[n.ID] = true
	}
	d.repaint()
}
func (d *Studio) modify(label string, change func(*music.Note)) {
	if !d.editable() {
		return
	}
	t := d.track()
	n := 0
	for i, v := range t.Notes {
		if d.selected[v.ID] && !v.Locked {
			change(&t.Notes[i])
			n++
		}
	}
	if n == 0 {
		d.message("请先选择未锁定的音符", true)
		return
	}
	d.commit(label)
}
func (d *Studio) quantize() {
	if d.grid <= 1 {
		d.message("请先打开网格吸附", true)
		return
	}
	if len(d.selected) == 0 {
		d.selectAll()
	}
	d.modify("音符量化", func(n *music.Note) {
		n.Start = music.Snap(n.Start, d.grid)
		n.Dur = max(d.grid, music.Snap(n.Dur, d.grid))
	})
}
func (d *Studio) deleteNotes() {
	if !d.editable() {
		return
	}
	t := d.track()
	if t.LyricsLocked {
		d.message("请先解除歌词锁定", true)
		return
	}
	orig := len(t.Notes)
	t.Notes = slices.DeleteFunc(t.Notes, func(n music.Note) bool { return d.selected[n.ID] && !n.Locked })
	if orig == len(t.Notes) {
		d.message("请先选择未锁定的音符", true)
		return
	}
	d.only(0)
	d.commit("删除音符")
}
func (d *Studio) copyNotes() bool {
	if len(d.selected) == 0 {
		d.message("请先选择音符", true)
		return false
	}
	d.clipboard = nil
	for _, n := range d.track().Notes {
		if d.selected[n.ID] {
			n.Bend = slices.Clone(n.Bend)
			d.clipboard = append(d.clipboard, n)
		}
	}
	d.message(fmt.Sprintf("已复制 %d 个音符", len(d.clipboard)), false)
	return len(d.clipboard) > 0
}
func (d *Studio) pasteNotes(tick int) {
	if !d.editable() || len(d.clipboard) == 0 {
		return
	}
	t := d.track()
	if t.Kind == music.Audio {
		d.message("请选择乐器或人声轨", true)
		return
	}
	off := max(0, music.Snap(tick, d.grid)) - d.clipboard[0].Start
	d.only(0)
	for _, n := range d.clipboard {
		n.Start += off
		n.ID = d.project.ID()
		n.Locked = false
		n.Bend = slices.Clone(n.Bend)
		t.Notes = append(t.Notes, n)
		d.selected[n.ID] = true
	}
	d.commit("粘贴音符")
}
func (d *Studio) duplicateNotes() {
	if !d.copyNotes() {
		return
	}
	end := 0
	for _, n := range d.clipboard {
		end = max(end, n.End())
	}
	d.pasteNotes(end)
}
func (d *Studio) lockNotes() {
	if !d.editable() {
		return
	}
	n := d.note()
	if n == nil {
		d.message("请先选择音符", true)
		return
	}
	lock := !n.Locked
	t := d.track()
	for i, n := range t.Notes {
		if d.selected[n.ID] {
			t.Notes[i].Locked = lock
		}
	}
	d.commit(choose(lock, "锁定音符", "解锁音符"))
}
func (d *Studio) splitNote(id, at int) {
	if !d.editable() {
		return
	}
	t := d.track()
	if next := t.Split(d.project, id, at); next != 0 {
		d.only(next)
		d.commit("分割音符")
	} else {
		d.message("请在未锁定音符的中间分割", true)
	}
}
func (d *Studio) mergeNotes() {
	if !d.editable() {
		return
	}
	id, err := d.track().Merge(d.selected)
	if err != nil {
		d.message(err.Error(), true)
		return
	}
	d.only(id)
	d.commit("合并音符")
}
func (d *Studio) toggleTrack(key string, id int) {
	if !d.available() {
		return
	}
	t := d.project.Track(id)
	if t == nil {
		return
	}
	switch key {
	case "mute":
		t.Mute = !t.Mute
		if t.Mute {
			t.Solo = false
		}
		d.commit(choose(t.Mute, "静音 · ", "取消静音 · ") + t.Name)
	case "solo":
		t.Solo = !t.Solo
		if t.Solo {
			t.Mute = false
		}
		d.commit(choose(t.Solo, "独奏 · ", "取消独奏 · ") + t.Name)
	case "lock":
		t.Locked = !t.Locked
		d.commit(choose(t.Locked, "锁定 · ", "解锁 · ") + t.Name)
	case "lyrics":
		t.LyricsLocked = !t.LyricsLocked
		d.commit(choose(t.LyricsLocked, "锁定歌词", "解锁歌词"))
	}
}
func (d *Studio) scrollTime(arrange bool, e ui.ScrollEvent) {
	dx, dy := e.Distance()
	if e.Mods&ui.Cmd != 0 {
		d.zoom(arrange, choose(dy > 0, 1, -1))
		return
	}
	if abs(dx) > abs(dy) {
		dy = dx
	}
	first, bars := &d.rollStart, d.rollBars
	if arrange {
		first, bars = &d.arrStart, d.arrBars
	}
	if dy != 0 {
		*first = clamp(*first+int(math.Copysign(1, float64(dy))), 0, len(d.shown().Bars)-bars)
	}
}

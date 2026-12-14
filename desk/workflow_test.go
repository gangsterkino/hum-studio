package desk

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/storage"
)

func control(t *testing.T, d *Studio, key string) box {
	t.Helper()
	for _, z := range d.zones {
		if z.key == key {
			return z.r
		}
	}
	t.Fatalf("no control %q", key)
	return box{}
}

func dialogClick(t *testing.T, v *ui.Tester, name string) {
	t.Helper()
	if err := v.Click(name); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Advance(time.Second / 3)
}

func TestNoteEditorAndLyrics(t *testing.T) {
	d, v := editor(t, 1512, 936)
	defer v.Close()
	original := len(d.track().Notes)
	grid := control(t, d, "roll-bg")
	// Above the opening E4, where there is space for a new note.
	at := ui.Point{X: grid.X + grid.W/16, Y: grid.Y + grid.H/6}
	v.ClickCount(at, 2)
	v.Frame()
	if len(d.track().Notes) != original+1 || d.note() == nil {
		t.Fatal("no new note", d.toast)
	}
	note := *d.note()
	id := fmt.Sprint("n", note.ID)
	pos := func(key string) ui.Point { r := control(t, d, key); return ui.Point{X: cx(r), Y: mid(r)} }
	a := pos(id)
	v.Drag(a, ui.Point{X: a.X + grid.W/16, Y: a.Y + grid.H/15})
	v.Frame()
	moved := *d.note()
	if moved.Pitch != note.Pitch-1 || moved.Start != note.Start+music.PPQ {
		t.Fatal("drag", note, moved)
	}
	tail := pos(id + ":size")
	v.Drag(tail, ui.Point{X: tail.X + grid.W/16, Y: tail.Y})
	v.Frame()
	if d.note().Dur != note.Dur+music.PPQ {
		t.Fatal("resize", *d.note())
	}
	v.ClickCount(pos(id), 2)
	v.Advance(time.Second / 3)
	if !v.HasText("音符与发音") {
		t.Fatal(v.Texts())
	}
	v.Type("夏")
	dialogClick(t, v, "试听")
	if d.note().Lyric != "" || !v.HasText("音符与发音") {
		t.Fatal("audition committed/dismissed the editor")
	}
	savePNG(t, v, "note-edit")
	dialogClick(t, v, "应用")
	if d.note().Lyric != "夏" {
		t.Fatal("note lyric", d.note(), v.Texts())
	}
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	if d.track().Note(note.ID).Lyric != "" {
		t.Fatal("undo lyric")
	}
	v.Key(ui.Cmd, ui.KeyY)
	v.Frame()
	if d.track().Note(note.ID).Lyric != "夏" {
		t.Fatal("redo lyric")
	}
	v.ClickAt(pos(id))
	v.Frame()
	v.Key(0, ui.KeyDelete)
	v.Frame()
	if len(d.track().Notes) != original {
		t.Fatal("delete")
	}
	click(t, d, v, "tab:1")
	click(t, d, v, "lyrics-open")
	v.Advance(time.Second / 3)
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("なつのよる うみかぜが きみの てがみを とどけたよ ほしのうた きこえる かえろう")
	dialogClick(t, v, "写入音符")
	if d.track().Notes[0].Lyric != "な" || d.track().Notes[34].Lyric != "う" {
		t.Fatal("bulk lyrics", v.Texts())
	}
}

func TestDraftNavigation(t *testing.T) {
	d, v := editor(t, 1280, 765)
	defer v.Close()
	before := d.project.Clone()
	preview := func(prompt string) {
		v.Key(ui.Cmd, ui.KeyG)
		v.Advance(time.Second / 3)
		dialogClick(t, v, prompt)
		dialogClick(t, v, "生成预览")
		if d.draft == nil || d.shown() == d.project || !reflect.DeepEqual(d.project, before) {
			t.Fatal("preview modified the project", d.toast, v.Texts())
		}
	}
	preview("让钢琴不单调")
	if len(d.draft.Role("chords").Notes) == len(before.Role("chords").Notes) {
		t.Fatal("unchanged arrangement")
	}
	if slices.ContainsFunc(d.zones, func(z *zone) bool { return z.key == "roll-bg" || z.key == "voices" }) {
		t.Fatal("editable during A/B")
	}
	click(t, d, v, "arr-ruler")
	if d.tick != d.project.BarTicks()*4 {
		t.Fatal("cannot seek", d.tick)
	}
	click(t, d, v, "a")
	if d.draftB || d.shown() != d.project {
		t.Fatal("A")
	}
	click(t, d, v, "b")
	if !d.draftB || d.shown() != d.draft {
		t.Fatal("B")
	}
	click(t, d, v, "reject")
	if d.dirty() || d.draft != nil {
		t.Fatal("reject")
	}
	preview("改成爵士风格")
	want := d.draft.Clone()
	savePNG(t, v, "compare")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if !d.dirty() || d.draft != nil || !reflect.DeepEqual(d.project, want) {
		t.Fatal("accept")
	}
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	if !reflect.DeepEqual(d.project, before) || d.dirty() {
		t.Fatal("undo arrangement")
	}
}

func TestDropHumToNotesAndSave(t *testing.T) {
	d, v := editor(t, 1280, 820)
	defer v.Close()
	dir := t.TempDir()
	file := filepath.Join(dir, "一段哼唱.wav")
	sound := audio.NewSound(music.Rate, 1, d.project.Takes[0].Samples)
	if err := storage.Atomic(file, sound.WriteWAV); err != nil {
		t.Fatal(err)
	}
	here := ui.Point{X: 547, Y: 290}
	drop := func(path string) {
		if !v.DropFiles(here, path) {
			t.Fatal("file drop not accepted")
		}
		waitFor(t, v, func() bool { return d.busy == "" })
		v.Advance(time.Second / 3)
	}
	drop(file)
	if !v.HasText("导入音频") {
		t.Fatal(v.Texts(), d.toast)
	}
	dialogClick(t, v, "导入")
	waitFor(t, v, func() bool { return d.busy == "" })
	if d.project.Title != "一段哼唱" || len(d.track().Notes) != 35 || !d.dirty() || len(d.project.Tracks) != 2 || len(d.project.Takes) != 1 || len(d.project.Takes[0].Curve) < 1990 {
		t.Fatal(d.toast, len(d.track().Notes), d.project.Title)
	}
	savePNG(t, v, "transcribed")
	// The Save command uses an existing document path just as after Save As.
	d.path = filepath.Join(dir, "曲谱.hum")
	v.Key(ui.Cmd, ui.KeyS)
	waitFor(t, v, func() bool { return d.busy == "" })
	if d.dirty() {
		t.Fatal("not saved", d.toast)
	}
	saved := d.project.Clone()
	file = d.path
	d.openDemo()
	drop(file)
	if d.path != file || !reflect.DeepEqual(saved, d.project) {
		t.Fatal("reopen failed", d.toast)
	}
}

func TestSingerExamples(t *testing.T) {
	d, v := editor(t, 1280, 820)
	defer v.Close()
	for _, id := range []string{"ia", "stardust", "rin"} {
		click(t, d, v, "voices")
		click(t, d, v, "voice:"+id)
		if id == "ia" {
			click(t, d, v, "voice-filter:可试用")
			savePNG(t, v, "ia-trial")
		}
		click(t, d, v, "voice-demo")
		if d.room != nil || !d.hasAudibleGuide() || d.track().SingerID != id || d.dirty() {
			t.Fatal("example", id)
		}
		if id == "ia" {
			if d.project.Duration() != 10*music.Rate || len(d.track().Notes) != 17 {
				t.Fatal("ten-second score")
			}
			savePNG(t, v, "ia-score")
			click(t, d, v, "track-vocal-export")
			v.Advance(time.Second / 3)
			if !v.HasText("MusicXML") || !v.HasText("试唱仅限") {
				t.Fatal(v.Texts())
			}
			savePNG(t, v, "ia-sheet")
			dialogClick(t, v, "取消")
		}
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Frame()
	v.Key(0, ui.KeyUp)
	v.Frame()
	if !d.dirty() {
		t.Fatal("missing edit")
	}
	click(t, d, v, "voices")
	click(t, d, v, "voice:luo")
	click(t, d, v, "voice-demo")
	v.Advance(time.Second / 3)
	if !v.HasText("保存对工程的修改") {
		t.Fatal("example must not discard edits", v.Texts())
	}
	dialogClick(t, v, "取消")
	if !d.dirty() || d.track().SingerID != "rin" {
		t.Fatal("cancel lost the edit")
	}
}

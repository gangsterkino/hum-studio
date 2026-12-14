package desk

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/singers"
	"humstudio/storage"
)

func fixtureBank(t *testing.T) singers.JapaneseBank {
	t.Helper()
	dir := os.Getenv("HUM_TEST_VOICE")
	if dir == "" {
		dir = filepath.Join("..", "voices", "NIT-F001")
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	bank := singers.JapaneseBank{Directory: path}
	if !bank.Available() {
		if os.Getenv("HUM_TEST_VOICE") != "" {
			t.Fatal("missing release voice bank", path)
		}
		t.Skip("local singer not built")
	}
	return bank
}

func TestOpening(t *testing.T) {
	p := OpeningDemo()
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(p.Tracks) != 5 || p.Lead().SingerID != "" || p.Duration() != music.Rate*20 || p.Tracks[1].ReturnOf != p.Lead().ID || p.Tracks[1].SingerID != singers.LocalID || !p.Audible(p.Tracks[1]) || p.Audible(p.Lead()) {
		t.Fatal("opening monitoring")
	}
	d := New(p, "")
	d.silent = true
	v := ui.NewTester(d.View, 1512, 936)
	defer v.Close()
	v.Frame()
	savePNG(t, v, "opening")
	v.Key(ui.Cmd, ui.KeyE)
	v.Advance(time.Second / 3)
	if !v.HasText("当前混音包含 NIT F001") {
		t.Fatal(v.Texts())
	}
	dialogClick(t, v, "取消")
	id := d.trackID
	v.Key(ui.Cmd, ui.KeyA)
	v.Frame()
	v.Key(0, ui.KeyUp)
	v.Frame()
	if d.hasAudibleLocal() || d.track().Mute || d.track().Notes[0].Pitch != 65 {
		t.Fatalf("stale dry vocal after edit: %s", d.toast)
	}
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	if !d.hasAudibleLocal() || d.trackID != id || d.track().Notes[0].Pitch != 64 {
		t.Fatal("undo should restore singing")
	}
	click(t, d, v, "monitor:听导唱")
	if d.hasAudibleLocal() || d.track().Mute {
		t.Fatal("guide")
	}
	click(t, d, v, "monitor:听干声")
	if !d.hasAudibleLocal() || !d.track().Mute {
		t.Fatal("vocal")
	}
	click(t, d, v, "voices")
	click(t, d, v, "voice:miku")
	click(t, d, v, "voice-assign")
	if d.track().SingerID != "miku" || !d.hasAudibleLocal() || d.hasAudibleGuide() {
		t.Fatal("assigning a target must not relabel existing audio")
	}
	savePNG(t, v, "nit-target")
	click(t, d, v, "voices-close")
	d.bank = singers.JapaneseBank{}
	click(t, d, v, "track-local")
	v.Advance(time.Second / 3)
	if !v.HasText("缺少所选声库组件") {
		t.Fatal(v.Texts())
	}
	dialogClick(t, v, "打开演唱示例")
	if !v.HasText("保存对工程的修改") {
		t.Fatal("lost save guard")
	}
	dialogClick(t, v, "取消")
	if d.track().SingerID != "miku" || !d.dirty() {
		t.Fatal("project lost")
	}
}
func TestOpeningCompact(t *testing.T) {
	d := New(OpeningDemo(), "")
	d.silent = true
	v := ui.NewTester(d.View, 1040, 670)
	defer v.Close()
	v.Frame()
	savePNG(t, v, "opening-sm")
	v.Key(0, ui.KeyF1)
	v.Advance(time.Second / 3)
	savePNG(t, v, "keys-sm")
	dialogClick(t, v, "知道了")
	click(t, d, v, "menu-文件")
	savePNG(t, v, "open-menu")
}

func TestSingInEditor(t *testing.T) {
	bank := fixtureBank(t)
	d, v := editor(t, 1280, 820)
	defer v.Close()
	d.bank = bank
	d.reset(localExample(), "")
	v.Frame()
	click(t, d, v, "local-voice")
	v.Advance(time.Second / 3)
	if d.track().SingerID != "" || !v.HasText("按日语假名演唱") || d.track().Notes[0].Lyric != "な" {
		t.Fatal(v.Texts())
	}
	savePNG(t, v, "local-jp")
	id := d.trackID
	if err := v.Click("生成干声"); err != nil {
		t.Fatal(err)
	}
	if d.busy == "" {
		t.Fatal(v.Texts())
	}
	v.Advance(time.Second / 4)
	waitFor(t, v, func() bool { return d.busy == "" })
	if !d.hasAudibleLocal() || d.track().ReturnOf != id || d.track().SingerID != singers.LocalID || !d.project.Track(id).Mute || len(d.project.Tracks) != 6 {
		t.Fatal("render", d.toast, v.Texts())
	}
	savePNG(t, v, "local-sung")
	// The embedded performance should reproduce from the same lyrics,
	// pitch envelopes and real local voice, up to 16 bit quantization.
	a := d.project.Take(d.track().Regions[0].TakeID)
	embedded := OpeningDemo()
	ref := embedded.Take(embedded.Tracks[1].Regions[0].TakeID)
	if len(a.Samples) != len(ref.Samples) || a.Frames() != 20*music.Rate {
		t.Fatal("length")
	}
	var energy, delta float64
	for i, x := range a.Samples {
		energy += float64(x * x)
		diff := float64(x - ref.Samples[i])
		delta += diff * diff
	}
	if energy < 1 || math.Sqrt(delta/float64(len(a.Samples))) > 0.0001 {
		t.Fatal("unexpected local take", energy, delta)
	}
	t.Logf("%d frames, voice RMS %.5f, difference vs embedded performance %.6f", a.Frames(), math.Sqrt(energy/float64(a.Frames())), math.Sqrt(delta/float64(a.Frames())))
	path := filepath.Join(t.TempDir(), "演唱.hum")
	if err := storage.Save(path, d.project); err != nil {
		t.Fatal(err)
	}
	q, err := storage.Load(path)
	if err != nil || q.Track(d.trackID).SingerID != singers.LocalID || q.Track(d.trackID).ReturnOf != id || !q.Track(id).Mute {
		t.Fatal("reopened voice", err)
	}
	ret := d.trackID
	click(t, d, v, "monitor:听导唱")
	click(t, d, v, "monitor:听干声")
	click(t, d, v, "back-to-guide")
	if d.trackID != id || !d.hasAudibleLocal() {
		t.Fatal("source not selected")
	}
	for range 3 {
		v.Key(ui.Cmd, ui.KeyZ)
		v.Frame()
	}
	if d.hasAudibleLocal() || d.dirty() || len(d.project.Tracks) != 5 || d.track().Mute {
		t.Fatal("undo render")
	}
	v.Key(ui.Cmd, ui.KeyY)
	v.Frame()
	if !d.hasAudibleLocal() || d.trackID != ret {
		t.Fatal("redo render")
	}
	click(t, d, v, "voices")
	click(t, d, v, "voice:miku")
	click(t, d, v, "voice-assign")
	click(t, d, v, "voices-close")
	if d.trackID != id || d.track().SingerID != "miku" {
		t.Fatal("did not use linked source")
	}
	v.Key(ui.Cmd|ui.Shift, ui.KeyJ)
	v.Advance(time.Second / 3)
	if !v.HasText("外部目标仍是「初音未来」") {
		t.Fatal("source not identified", v.Texts())
	}
	dialogClick(t, v, "生成干声")
	waitFor(t, v, func() bool { return d.busy == "" })
	if d.project.Track(id).SingerID != "miku" || d.track().SingerID != singers.LocalID || !d.project.Track(ret).Mute || !d.hasAudibleLocal() {
		t.Fatal("wrong attribution or stale vocals", d.toast)
	}
}
func TestCancelLocalRender(t *testing.T) {
	bank := fixtureBank(t)
	d, v := editor(t, 1040, 670)
	defer v.Close()
	d.bank = bank
	d.reset(localExample(), "")
	v.Frame()
	v.Key(ui.Cmd|ui.Shift, ui.KeyJ)
	v.Advance(time.Second / 3)
	if err := v.Click("生成干声"); err != nil {
		t.Fatal(err)
	}
	if d.cancelJob == nil || d.busy == "" {
		t.Fatal(v.Texts())
	}
	v.Frame()
	click(t, d, v, "cancel-job")
	waitFor(t, v, func() bool { return d.busy == "" })
	if d.dirty() || d.hasAudibleLocal() || d.toast != "已取消" || d.track().Mute {
		t.Fatal("cancel failed", d.toast)
	}
}

func TestLocalDevice(t *testing.T) {
	if os.Getenv("HUM_AUDIO") != "1" {
		t.Skip("audio output opt-in")
	}
	v0 := audio.Volume()
	audio.SetVolume(0)
	defer audio.SetVolume(v0)
	d := New(OpeningDemo(), "")
	v := ui.NewTester(d.View, 1512, 936)
	defer v.Close()
	v.Frame()
	v.Key(0, ui.KeySpace)
	v.Frame()
	if d.player == nil {
		t.Fatal("no player")
	}
	deadline := time.Now().Add(5 * time.Second)
	for d.player != nil && d.player.Position() < 380*time.Millisecond && time.Now().Before(deadline) {
		v.Advance(time.Second / 25)
		time.Sleep(12 * time.Millisecond)
	}
	if d.player == nil || d.player.Position() < 350*time.Millisecond || d.player.Err() != nil || d.meters[d.project.Tracks[1].ID] <= 0 {
		t.Fatal(d.toast, d.meters)
	}
	t.Log("actual output", audio.OutputRate(), "Hz", d.player.Position(), "NIT vocal level", d.meters[d.project.Tracks[1].ID])
	savePNG(t, v, "local-play")
	v.Key(0, ui.KeySpace)
	v.Frame()
	if d.player != nil || d.dirty() {
		t.Fatal("transport")
	}
}

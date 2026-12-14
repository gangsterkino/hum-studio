package desk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/singers"
	"humstudio/storage"
)

func fixtureMandarin(t *testing.T) singers.MandarinBank {
	t.Helper()
	dir := os.Getenv("HUM_TEST_MANDARIN")
	if dir == "" {
		dir = filepath.Join("..", "voices", "CHiAKi")
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	voice := singers.MandarinBank{Directory: path}
	if !voice.Available() {
		if os.Getenv("HUM_TEST_MANDARIN") != "" {
			t.Fatal("missing release voice bank", path)
		}
		t.Skip("Mandarin voice components are not installed")
	}
	return voice
}

func TestMandarinDevice(t *testing.T) {
	if os.Getenv("HUM_AUDIO") != "1" {
		t.Skip("audio device opt-in")
	}
	vol := audio.Volume()
	audio.SetVolume(0)
	defer audio.SetVolume(vol)
	d := New(OpeningChineseDemo(), "")
	v := ui.NewTester(d.View, 1400, 875)
	defer v.Close()
	v.Frame()
	v.Key(0, ui.KeySpace)
	v.Frame()
	if d.player == nil {
		t.Fatal("transport did not start")
	}
	id := d.project.Tracks[1].ID
	deadline := time.Now().Add(4 * time.Second)
	for d.player != nil && d.player.Position() < 390*time.Millisecond && time.Now().Before(deadline) {
		v.Advance(time.Second / 25)
		time.Sleep(time.Millisecond * 10)
	}
	if d.player == nil || d.player.Position() < 350*time.Millisecond || d.player.Err() != nil || audio.Err() != nil || d.meters[id] <= .003 {
		t.Fatal("no Windows output from the Mandarin track", d.meters, d.toast)
	}
	t.Log("Windows output", audio.OutputRate(), "Hz · CHiAKi meter", d.meters[id])
	v.Key(0, ui.KeySpace)
	v.Frame()
	if d.player != nil {
		t.Fatal("transport did not stop")
	}
}

func TestCancelMandarinJob(t *testing.T) {
	bank := fixtureMandarin(t)
	d, v := editor(t, 1040, 670)
	defer v.Close()
	d.mandarin = bank
	click(t, d, v, "local-voice")
	v.Advance(time.Second / 3)
	if err := v.Click("生成干声"); err != nil {
		t.Fatal(err)
	}
	if d.busy == "" || d.cancelJob == nil {
		t.Fatal(v.Texts())
	}
	v.Frame()
	click(t, d, v, "cancel-job")
	waitFor(t, v, func() bool { return d.busy == "" })
	if d.dirty() || d.hasAudibleLocal() || d.toast != "已取消" {
		t.Fatal("cancel changed project", d.toast)
	}
}

func TestSwitchVoiceTargets(t *testing.T) {
	d := New(OpeningChineseDemo(), "")
	d.silent = true
	v := ui.NewTester(d.View, 1410, 880)
	defer v.Close()
	v.Frame()
	score := d.track()
	p := d.project
	if p.Duration() != music.Rate*20 || p.Tracks[1].SingerID != singers.MandarinID || score.Notes[1].Lyric != "从" || score.SingerID != "" {
		t.Fatal("opening song")
	}
	if name, _ := actualVocal(d, score); name != singers.MandarinName {
		t.Fatal(name)
	}
	savePNG(t, v, "031-open")
	click(t, d, v, "voice-target")
	click(t, d, v, "voice:luo")
	click(t, d, v, "voice-assign")
	if name, _ := actualVocal(d, d.track()); name != singers.MandarinName || d.track().SingerID != "luo" {
		t.Fatal(name, d.track().SingerID)
	}
	savePNG(t, v, "031-target")
	click(t, d, v, "voices-close")
	v.Key(ui.Cmd, ui.KeyE)
	v.Advance(time.Second / 3)
	if !v.HasText(singers.MandarinCredit) {
		t.Fatal("credit absent", v.Texts())
	}
	dialogClick(t, v, "取消")
	click(t, d, v, "monitor:听导唱")
	if name, _ := actualVocal(d, score); name != "澄音" {
		t.Fatal(name)
	}
	click(t, d, v, "monitor:听干声")
	if name, _ := actualVocal(d, score); name != singers.MandarinName {
		t.Fatal(name)
	}
}

func TestMandarinInEditor(t *testing.T) {
	bank := fixtureMandarin(t)
	d, v := editor(t, 1240, 780)
	defer v.Close()
	d.mandarin = bank
	d.bank = fixtureBank(t)
	t0 := d.track()
	t0.Notes = t0.Notes[:10]
	d.project.Bars = d.project.Bars[:2]
	d.project.Tracks = d.project.Tracks[:1]
	d.project.Takes = nil
	t0.Regions = nil
	t0.SingerID = "luo"
	d.reset(d.project, "")
	v.Frame()
	click(t, d, v, "local-voice")
	v.Advance(time.Second / 3)
	if !v.HasText("按普通话歌词演唱") {
		t.Fatal(v.Texts())
	}
	savePNG(t, v, "031-voice")
	dialogClick(t, v, "千亚纪 CHiAKi · 普通话")
	dialogClick(t, v, "NIT F001 · 日语")
	if !v.HasText("用「ら」试唱旋律") {
		t.Fatal("changing language needs a clear note", v.Texts())
	}
	dialogClick(t, v, "NIT F001 · 日语")
	dialogClick(t, v, "千亚纪 CHiAKi · 普通话")
	if !v.HasText("按普通话歌词演唱") {
		t.Fatal(v.Texts())
	}
	dialogClick(t, v, "生成干声")
	waitFor(t, v, func() bool { return d.busy == "" })
	output := d.track()
	id := t0.ID
	source := d.project.Track(id)
	if output.SingerID != singers.MandarinID || !source.Mute || source.SingerID != "luo" || source.Notes[6].Lyric != "着" || output.ReturnOf != id {
		t.Fatal("render failed", d.toast, d.project.Tracks)
	}
	seen := false
	for _, z := range d.zones {
		if z.key == "vocal-dry-audition" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("solo take is not visible")
	}
	savePNG(t, v, "031-render")
	path := filepath.Join(t.TempDir(), "中文.hum")
	if err := storage.Save(path, d.project); err != nil {
		t.Fatal(err)
	}
	q, err := storage.Load(path)
	if err != nil || q.Track(d.trackID).SingerID != singers.MandarinID || q.Track(id).SingerID != "luo" {
		t.Fatal("saved routing", err)
	}
	click(t, d, v, "back-to-guide")
	d.project.Track(id).Notes[6].Phoneme = "zháo"
	d.commit("调整发音")
	if d.hasAudibleLocal() || !strings.Contains(d.toast, "歌谱已改") {
		t.Fatal("played stale take", d.toast)
	}
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	if !d.hasAudibleLocal() {
		t.Fatal("undo did not restore local vocal")
	}
}

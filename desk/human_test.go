package desk

import (
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/singers"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestHumanDemoSwitch(t *testing.T) {
	p := OpeningHumanDemo()
	src := p.Lead()
	raw := p.LinkedHum(src.ID)
	if raw == nil || !p.Audible(raw) || p.Audible(src) || len(src.Notes) != 18 || p.Duration() != 9*music.Rate+3*music.Rate/5 {
		t.Fatal("opening must use the real recording and calibrated score")
	}
	take := p.Take(raw.Regions[0].TakeID)
	if take.Name != "woman humming · PSsoundproject" || take.Channels != 1 || len(take.Curve) != 960 || len(take.Samples) != p.Duration() {
		t.Fatal("the curve and source must both be present")
	}
	d := New(p, "")
	d.silent = true
	v := ui.NewTester(d.View, 1400, 875)
	defer v.Close()
	v.Frame()
	if name, _ := actualVocal(d, src); name != "真人原哼" {
		t.Fatal(name)
	}
	savePNG(t, v, "031-human")
	click(t, d, v, "monitor:歌姬重唱")
	if name, _ := actualVocal(d, src); name != singers.MandarinName || p.Audible(raw) || p.Audible(src) {
		t.Fatal(name)
	}
	savePNG(t, v, "031-human-render")
	click(t, d, v, "monitor:真人原哼")
	if name, _ := actualVocal(d, src); name != "真人原哼" || !p.Audible(raw) {
		t.Fatal(name)
	}
	click(t, d, v, "track"+strconv.Itoa(raw.ID))
	click(t, d, v, "human-source")
	if !slices.Equal(v.OpenedURLs(), []string{humanSourcePage}) {
		t.Fatal(v.OpenedURLs())
	}
	click(t, d, v, "human-score")
	if d.trackID != src.ID {
		t.Fatal("source navigation")
	}
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	if name, _ := actualVocal(d, d.track()); name != singers.MandarinName {
		t.Fatal(name)
	}
}
func TestHumanDemoOnDevice(t *testing.T) {
	if os.Getenv("HUM_AUDIO") != "1" {
		t.Skip("audio output opt-in")
	}
	old := audio.Volume()
	audio.SetVolume(0)
	defer audio.SetVolume(old)
	d := New(OpeningHumanDemo(), "")
	v := ui.NewTester(d.View, 1040, 670)
	defer v.Close()
	v.Frame()
	savePNG(t, v, "031-human-compact")
	assertTrack := func(id int) {
		limit := time.Now().Add(3 * time.Second)
		for (d.meters[id] < .02 || d.player.Position() < 350*time.Millisecond) && time.Now().Before(limit) {
			v.Advance(time.Second / 25)
			time.Sleep(15 * time.Millisecond)
			if d.player == nil {
				t.Fatal("transport stopped before the sample played")
			}
		}
		if d.meters[id] < .02 || d.player.Err() != nil || audio.Err() != nil {
			t.Fatal(d.toast, d.meters)
		}
	}
	v.Key(0, ui.KeySpace)
	v.Frame()
	if d.player == nil {
		t.Fatal("no Windows player")
	}
	assertTrack(d.project.LinkedHum(d.trackID).ID)
	click(t, d, v, "monitor:歌姬重唱")
	if d.player == nil {
		t.Fatal("switch stopped playback")
	}
	assertTrack(d.lastVocal(d.trackID).ID)
}

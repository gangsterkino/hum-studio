package desk

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/singers"
)

func waitFor(t *testing.T, v *ui.Tester, ok func() bool) {
	t.Helper()
	end := time.Now().Add(34 * time.Second)
	for !ok() {
		if time.Now().After(end) {
			t.Fatal("timed out waiting for asynchronous completion")
		}
		if v.FrameRequested() {
			v.Frame()
		} else {
			time.Sleep(10 * time.Millisecond)
		}
	}
	v.Frame()
}
func TestSingerRoom(t *testing.T) {
	d, v := editor(t, 1040, 670)
	defer v.Close()
	click(t, d, v, "voices")
	if d.room == nil || len(d.room.matches()) != 10 {
		t.Fatal("roster")
	}
	savePNG(t, v, "online-small")
	click(t, d, v, "voice-filter:可试用")
	if len(d.room.matches()) != 5 {
		t.Fatal("trials")
	}
	click(t, d, v, "voice:rin")
	click(t, d, v, "voice-trial")
	click(t, d, v, "voice-source")
	if !slices.Equal(v.OpenedURLs(), []string{singers.Catalog[1].Trial, singers.Catalog[1].SourcePage}) {
		t.Fatal(v.OpenedURLs())
	}
	v.Key(0, ui.KeyDown)
	v.Frame()
	if singers.Catalog[d.room.index].ID != "len" {
		t.Fatal("cannot navigate")
	}
	click(t, d, v, "voice-filter:中文")
	if len(d.room.matches()) != 3 {
		t.Fatal("language")
	}
	click(t, d, v, "voice:shian")
	click(t, d, v, "voice-assign")
	if d.track().SingerID != "shian" || !d.hasAudibleGuide() {
		t.Fatal("binding does not retain guide")
	}
	savePNG(t, v, "online-active")
	click(t, d, v, "voice-export")
	v.Advance(time.Second / 2)
	if !v.HasText("导出独唱谱 · 诗岸") {
		t.Fatal(v.Texts())
	}
	savePNG(t, v, "vocal-export")
	if err := v.Click("取消"); err != nil {
		t.Fatal(err)
	}
	v.Advance(time.Second / 2)
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	if d.track().SingerID != "" {
		t.Fatal("undo")
	}
	v.Key(ui.Cmd, ui.KeyY)
	v.Frame()
	if d.track().SingerID != "shian" {
		t.Fatal("redo")
	}
	v.Key(ui.Cmd|ui.Shift, ui.KeyV)
	v.Frame()
	if d.room == nil || singers.Catalog[d.room.index].ID != "shian" {
		t.Fatal("reopen")
	}
	click(t, d, v, "voice-unbind")
	if d.track().SingerID != "" || d.hasAudibleGuide() {
		t.Fatal("unbind")
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if d.room != nil {
		t.Fatal("escape")
	}
	click(t, d, v, "search")
	v.Advance(time.Second / 3)
	v.Type("鸣花双子")
	if err := v.Click("筛选"); err != nil {
		t.Fatal(err)
	}
	v.Advance(time.Second / 3)
	if d.room == nil || len(d.room.matches()) != 2 {
		t.Fatal("singer search", v.Texts())
	}
}
func TestReturnDialog(t *testing.T) {
	d, v := editor(t, 1280, 720)
	defer v.Close()
	click(t, d, v, "voices")
	click(t, d, v, "voice:luo")
	click(t, d, v, "voice-assign")
	click(t, d, v, "voices-close")
	savePNG(t, v, "target")
	id := d.trackID
	// A locally generated input fixture, not the publisher's excerpt.
	d.vocalReturnSheet(id, singers.Catalog[7], "测试干声.wav", 1, d.project.Takes[0].Samples)
	v.Advance(time.Second / 3)
	savePNG(t, v, "vocal-return")
	if err := v.Click("回填到工程"); err != nil {
		t.Fatal(err)
	}
	v.Advance(time.Second / 3)
	if d.track().Kind != music.Audio || d.track().ReturnOf != id || !d.project.Track(id).Mute || d.hasAudibleGuide() {
		t.Fatal("vocal return failed", v.Texts())
	}
	savePNG(t, v, "return-track")
	ret := d.trackID
	click(t, d, v, "monitor:听导唱")
	if d.project.Track(id).Mute || !d.project.Track(ret).Mute {
		t.Fatal("guide switch")
	}
	click(t, d, v, "monitor:听干声")
	if !d.project.Track(id).Mute || d.project.Track(ret).Mute {
		t.Fatal("vocal switch")
	}
	click(t, d, v, "back-to-guide")
	if d.trackID != id {
		t.Fatal("wrong guide")
	}
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	v.Key(ui.Cmd, ui.KeyZ)
	v.Key(ui.Cmd, ui.KeyZ)
	v.Frame()
	if d.project.Track(id).Mute || len(d.project.Tracks) != 5 {
		t.Fatal("undo")
	}
}
func TestOnlinePlayer(t *testing.T) {
	if os.Getenv("HUM_ONLINE") != "1" {
		t.Skip("live publisher preview")
	}
	d, v := editor(t, 1512, 936)
	defer v.Close()
	click(t, d, v, "voices")
	click(t, d, v, "voice:len:play")
	click(t, d, v, "voice:miku:play")
	waitFor(t, v, func() bool { return d.room.cancel == nil })
	if d.room.clip == nil || d.room.index != 0 {
		t.Fatal(d.room.errorText)
	}
	savePNG(t, v, "online")
	click(t, d, v, "voice:stardust:play")
	waitFor(t, v, func() bool { return d.room.cancel == nil })
	if d.room.clip == nil || d.room.clip.Sound.Duration() <= 0 {
		t.Fatal(d.room.errorText)
	}
	click(t, d, v, "voice-assign")
	savePNG(t, v, "online-stardust")
	a := d.room
	click(t, d, v, "voices-close")
	if a.clip != nil || a.cancel != nil || len(d.project.Takes) != 1 {
		t.Fatal("leaked audition")
	}
}

// Go through the actual controls, network path, decoder and Windows audio
// player. Mute this process only, never change the user's device volume.
func TestPublisherPlaybackDevice(t *testing.T) {
	if os.Getenv("HUM_AUDIO") != "1" || os.Getenv("HUM_ONLINE") != "1" {
		t.Skip("opt in to audio device and live requests")
	}
	d, v := editor(t, 1280, 820)
	defer v.Close()
	volume := audio.Volume()
	audio.SetVolume(0)
	defer audio.SetVolume(volume)
	d.silent = false
	click(t, d, v, "voices")
	for _, singer := range singers.Catalog {
		click(t, d, v, "voice:"+singer.ID+":play")
		a := d.room
		waitFor(t, v, func() bool { return a.cancel == nil })
		if a.player == nil || a.clip == nil {
			t.Fatalf("%s: %s", singer.Name, a.errorText)
		}
		start := time.Now()
		for a.player.Position() < 125*time.Millisecond && time.Since(start) < 4*time.Second {
			v.Frame()
			time.Sleep(time.Millisecond * 12)
		}
		if a.player.Position() < 100*time.Millisecond || a.player.Err() != nil || audio.Err() != nil {
			t.Fatalf("no playback: %s %v %v %v", singer.Name, a.player.Position(), a.player.Err(), audio.Err())
		}
		if singer.ID == "miku" || singer.ID == "luo" {
			click(t, d, v, "voice-seek")
			v.Frame()
			savePNG(t, v, "playing-"+singer.ID)
		}
		click(t, d, v, "voice-listen")
		if a.player.Playing() {
			t.Fatal("pause", singer.ID)
		}
		t.Logf("%s · %s · %v · position %v · output %d Hz", singer.Name, singer.Source, a.clip.Sound.Duration(), a.player.Position(), audio.OutputRate())
	}
	click(t, d, v, "voices-close")
	if d.room != nil || d.dirty() {
		t.Fatal("auditions must not touch the score")
	}
}

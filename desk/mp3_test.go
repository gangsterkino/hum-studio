package desk

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"humstudio/music"
	"humstudio/storage"
)

func TestMonophonicMP3ToEditableScore(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg is needed to encode the test fixture")
	}
	d, v := editor(t, 1280, 820)
	defer v.Close()
	dir := t.TempDir()
	wave := filepath.Join(dir, "干哼唱.wav")
	file := filepath.Join(dir, "干哼唱.mp3")
	if err = storage.Atomic(wave, audio.NewSound(music.Rate, 1, d.project.Takes[0].Samples).WriteWAV); err != nil {
		t.Fatal(err)
	}
	if b, err := exec.CommandContext(t.Context(), ffmpeg, "-loglevel", "error", "-i", wave, "-c:a", "libmp3lame", "-b:a", "160k", file).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	if !v.DropFiles(ui.Point{X: 545, Y: 285}, file) {
		t.Fatal("could not drop MP3")
	}
	waitFor(t, v, func() bool { return d.busy == "" })
	v.Advance(time.Second / 3)
	if !v.HasText("导入音频") {
		t.Fatal(v.Texts(), d.toast)
	}
	dialogClick(t, v, "导入")
	waitFor(t, v, func() bool { return d.busy == "" })
	if d.project.Title != "干哼唱" || len(d.track().Notes) != 35 || len(d.project.Takes) != 1 {
		t.Fatal(d.toast, len(d.track().Notes))
	}
	// MP3 analysis recovers pitches, not words. A songwriter can fill
	// lyrics after correcting segments without changing the source audio.
	if len(d.track().Notes) == 0 || d.track().Notes[0].Lyric != "" {
		t.Fatal("unexpected lyrics")
	}
	if err := storage.Save(filepath.Join(dir, "可编辑.hum"), d.project); err != nil {
		t.Fatal(err)
	}
}

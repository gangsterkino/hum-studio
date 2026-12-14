// Command humdemo rebuilds the showcase from CC0 recording FSD50K dev 183565.
// Input: the original 44.1 kHz mono WAV from the dataset (not a synthetic hum).
package main

import (
	"context"
	"encoding/csv"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/egoist/mygo/audio"
	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
	"humstudio/storage"
)

const title = "山路上的风"
const sourceName = "woman humming · PSsoundproject"
const inputSeconds = 9.6

// After a faithful YIN pass, merge pitch slides into the nucleus of each
// voiced note. Times are measured on the first 9.6 seconds of 183565.wav.
var phrasing = []struct {
	begin, end float64
	pitch      int
	word       string
}{
	{.25, .68, 54, "风"}, {.76, 1.10, 59, "吹"}, {1.135, 1.44, 61, "过"},
	{1.54, 1.84, 66, "树"}, {1.98, 2.33, 69, "梢"}, {2.37, 2.65, 66, "又"},
	{2.76, 3.03, 62, "落"}, {3.15, 4.42, 59, "在"}, {4.46, 4.94, 56, "肩"},
	{5.33, 5.68, 53, "顺"}, {5.76, 6.035, 58, "着"}, {6.112, 6.41, 62, "小"},
	{6.49, 6.75, 65, "路"}, {6.90, 7.25, 70, "慢"}, {7.37, 7.56, 66, "慢"},
	{7.63, 7.87, 59, "走"}, {8.01, 8.95, 63, "回"}, {9.01, 9.35, 61, "家"},
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func frame(n float64) int { return int(math.Round(n * float64(music.Rate))) }
func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: go run ./cmd/humdemo <original-183565.wav> <new-directory>")
	}
	original, out := os.Args[1], os.Args[2]
	must(os.Mkdir(out, 0755))
	f := func(path string) string { return filepath.Join(out, path) }
	ch, pcm, err := engine.LoadAudio(original)
	must(err)
	if ch != 1 || math.Abs(float64(len(pcm))/music.Rate-20.10848) > .015 {
		log.Fatal("expected FSD50K 183565, mono, 20.108 s")
	}
	raw := pcm[:frame(inputSeconds)]
	p := music.New()
	p.BPM = 100
	p.Title = title
	p.Bars = p.Bars[:1]
	p.Key, p.Minor = 11, true
	curve := music.Analyze(raw)
	score, first := p.InsertTake(sourceName, ch, raw, curve, music.Faithful, music.Voice, 0)
	score.Name = "校对歌谱"
	source := p.Tracks[1]
	source.Role = "hum-source"
	source.Name = "真人原哼"
	source.Gain = 1
	source.Tone = .55
	score.Mute, source.Mute = true, false
	p.Bars[0].Section = "原哼 · PSsoundproject"
	p.Bars[2].Section = "第二句"
	read := p.Clone()
	read.Title = "真人哼唱 · 识别初稿"
	read.Lead().Name = "识别初稿"
	must(storage.Save(f("识别初稿.hum"), read))
	score.Notes = nil
	score.Gain, score.Reverb, score.Tone = .99, .055, .57
	score.Breath, score.Vibrato = 7, 10
	file, err := os.Create(f("逐音校对.csv"))
	must(err)
	tab := csv.NewWriter(file)
	must(tab.Write([]string{"序号", "录音起点 / 秒", "录音终点 / 秒", "原声核心中位 MIDI", "校对音高", "新填歌词"}))
	for i, n := range phrasing {
		start, end := p.Ticks(frame(n.begin)), p.Ticks(frame(n.end))
		sound := curve[int(math.Ceil((n.begin+.09*(n.end-n.begin))*100)):int((n.end-.16*(n.end-n.begin))*100)]
		valid := make([]float32, 0, len(sound))
		for _, v := range sound {
			if v > 0 {
				valid = append(valid, v)
			}
		}
		if len(valid) < 4 {
			log.Fatalf("note %d has no grounded source pitch", i+1)
		}
		slices.Sort(valid)
		med := float64(valid[len(valid)/2])
		if math.Abs(med-float64(n.pitch)) > 1.03 {
			log.Fatalf("note %d: observed %.2f, want %d", i+1, med, n.pitch)
		}
		item := score.NewNote(p, start, end-start, n.pitch, []int{76, 82, 78, 86, 90, 77, 79, 84, 80}[i%9])
		item.Lyric = n.word
		if i == 10 {
			item.Phoneme = "zhe"
		}
		const marks = 9
		for k := range marks {
			x := n.begin + (.12+.76*float64(k)/(marks-1))*(n.end-n.begin)
			v := float64(curve[int(math.Round(x*100))])
			// Preserve the gentle motion from the original, without
			// treating the approach glide as several new lyric syllables.
			if v <= 0 {
				v = med
			}
			item.Bend = append(item.Bend, int(math.Round(max(-57., min(57., (v-med)*67)))))
		}
		must(tab.Write([]string{strconv.Itoa(i + 1), fmt.Sprintf("%.3f", n.begin), fmt.Sprintf("%.3f", n.end), fmt.Sprintf("%.2f", med), music.PitchName(n.pitch), n.word}))
	}
	tab.Flush()
	must(tab.Error())
	must(file.Close())
	must(p.Validate())
	loc, err := filepath.Abs("voices/CHiAKi")
	must(err)
	cn := singers.MandarinBank{Directory: loc}
	ctx := context.Background()
	dry, err := cn.Sing(ctx, p, score.ID, singers.MandarinOptions{}, func(x float64) { fmt.Printf("render %.0f%%\n", x*100) })
	must(err)
	q, ret, err := p.WithLocalVoice(score.ID, singers.MandarinID, singers.MandarinTrack, dry)
	must(err)
	ret.Color = 2
	played := q.Clone()
	played.Title = title + " · 千亚纪重唱"
	must(storage.Export(ctx, f("歌姬重唱 - 千亚纪.mp3"), 3, played, nil))
	must(storage.Atomic(f("歌姬重唱 - 干声.wav"), audio.NewSound(music.Rate, 1, dry).WriteWAV))
	must(storage.Atomic(f("真人原哼 - 实际输入片段.wav"), audio.NewSound(music.Rate, 1, raw).WriteWAV))
	q.Track(ret.ID).Mute = true
	q.LinkedHum(score.ID).Mute = false
	must(storage.Save(f(title+".hum"), q))
	solo := p.Clone()
	voice := solo.Track(score.ID)
	voice.Regions = nil
	voice.Mute = false
	solo.Tracks = []*music.Track{voice}
	solo.Takes = nil
	must(storage.Export(ctx, f("可移交的独唱谱.mid"), 1, solo, nil))
	must(storage.Export(ctx, f("可移交的独唱谱.musicxml"), 8, solo, nil))
	wav, err := os.ReadFile(original)
	must(err)
	must(os.WriteFile(f("183565 - 完整真人原录音.wav"), wav, 0644))
	fmt.Printf("FSD50K 183565 | %.3f s used | %d detected segments -> %d checked notes | two 9-syllable lines\n", inputSeconds, first, len(score.Notes))
}

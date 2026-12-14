package singers

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"humstudio/music"
)

func localBank(t *testing.T) JapaneseBank {
	t.Helper()
	path, err := filepath.Abs("../voices/NIT-F001")
	if err != nil {
		t.Fatal(err)
	}
	return JapaneseBank{Directory: path}
}
func testPart(words ...string) *music.Project {
	p := music.New()
	p.BPM = 120
	t := p.Tracks[0]
	t.Kind = music.Voice
	for i, w := range words {
		t.NewNote(p, i*music.PPQ, music.PPQ, 64+i%5, 90).Lyric = w
	}
	p.Fit()
	return p
}
func TestLocalScore(t *testing.T) {
	table, err := os.ReadFile(filepath.Join(localBank(t).Directory, "dic", "japanese.utf_8.table"))
	if err != nil {
		t.Fatal(err)
	}
	part := testPart("しゅ", "ー", "コ", "ー", "ん", "")
	id := part.Lead().ID
	opt := LocalOptions{Alpha: .55}
	ns, err := localScore(part, id, opt, table)
	if err != nil || !IsKanaPart(part.Lead()) || ns[1].Lyric != "う" || ns[3].Lyric != "お" || ns[5].Lyric != "ら" || part.Lead().Notes[3].Lyric != "ー" {
		t.Fatal(err, ns)
	}
	for _, trial := range []struct {
		lyric                  string
		pitch, duration, start int
		reason                 string
	}{
		{"雪", 64, 480, 0, "无法发音"}, {"ー", 64, 480, 0, "无法发音"},
		{"あ", 64, 10, 0, "时值"}, {"き", 64, 500, 0, "重叠"}, {"か", 24, 480, 0, "范围"},
	} {
		q := part.Clone()
		n := &q.Lead().Notes[0]
		n.Lyric, n.Pitch, n.Dur, n.Start = trial.lyric, trial.pitch, trial.duration, trial.start
		_, err := localScore(q, id, opt, table)
		if err == nil || !strings.Contains(err.Error(), trial.reason) {
			t.Fatal(trial, err)
		}
	}
	q := testPart("海", "边", "来")
	if IsKanaPart(q.Lead()) {
		t.Fatal("language")
	}
	opt.Syllable = "ら"
	ns, err = localScore(q, q.Lead().ID, opt, table)
	if err != nil || ns[1].Lyric != "ら" || q.Lead().Notes[1].Lyric != "边" {
		t.Fatal(err)
	}
	// Long marks must not prevent the per-phrase memory/time bound.
	words := make([]string, 135)
	words[0] = "ら"
	for i := 1; i < len(words); i++ {
		words[i] = "ー"
	}
	long := testPart(words...)
	ns, err = localScore(long, long.Lead().ID, LocalOptions{Alpha: .55}, table)
	if err != nil {
		t.Fatal(err)
	}
	counts := []int{}
	for len(ns) > 0 {
		count := nextPhrase(long, ns)
		if count == 0 || ns[0].Lyric == "ー" || long.Frames(ns[count-1].End()-ns[0].Start) > 26*music.Rate {
			t.Fatalf("invalid chunk length: %d", count)
		}
		counts = append(counts, count)
		ns = ns[count:]
	}
	if !slices.Equal(counts, []int{52, 52, 31}) {
		t.Fatal(counts)
	}
}

func TestLocalPerformance(t *testing.T) {
	bank := localBank(t)
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || !bank.Available() {
		t.Skip("build the optional native singer for Windows x64")
	}
	q := testPart("夏", "夜", "来", "信")
	src := q.Lead()
	src.SingerID = "luo"
	// Force silence before the first note and an internal phrase split.
	for i := range src.Notes {
		src.Notes[i].Start += music.PPQ
		if i >= 2 {
			src.Notes[i].Start += music.PPQ * 3
		}
	}
	opt := LocalOptions{Alpha: .55, Syllable: "ら"}
	if err := bank.Validate(q, src.ID, opt); err != nil {
		t.Fatal(err)
	}
	var progress []float64
	pcm, err := bank.Sing(t.Context(), q, src.ID, opt, func(x float64) { progress = append(progress, x) })
	if err != nil {
		t.Fatal(err)
	}
	if len(pcm) != q.Duration() || !slices.Equal(progress, []float64{.5, 1}) {
		t.Fatal("alignment/progress", len(pcm), progress)
	}
	for _, span := range [][2]int{{0, 1}, {4, 6}, {9, 12}} {
		z := pcm[q.Frames(span[0]*music.PPQ):q.Frames(span[1]*music.PPQ)]
		if slices.Max(z) != 0 || slices.Min(z) != 0 {
			t.Fatal("missing silence", span)
		}
	}
	if slices.Max(pcm) > .861 || slices.Min(pcm) < -.861 {
		t.Fatal("clipped input")
	}
	for _, n := range src.Notes {
		chunk := pcm[q.Frames(n.Start):q.Frames(n.End())]
		var energy float64
		for _, x := range chunk {
			energy += float64(x * x)
		}
		if math.Sqrt(energy/float64(len(chunk))) < .005 {
			t.Fatal("missing vowel", n)
		}
	}
	sung, ret, err := q.WithLocalVoice(src.ID, LocalID, LocalName, pcm)
	if err != nil || !sung.Audible(ret) || sung.Audible(sung.Lead()) || src.Mute || sung.Lead().SingerID != "luo" || ret.SingerID != LocalID || ret.ReturnOf != src.ID {
		t.Fatalf("source protection: %v", err)
	}
	if _, ok := Lookup(ret.SingerID); ok {
		t.Fatal("local singer must not be a commercial target")
	}
	// Real pitch-control edits, not a demo WAV independent of the input.
	src.Notes[0].Bend = []int{0, 200, 450, 700}
	alt, err := bank.Sing(t.Context(), q, src.ID, opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := q.Frames(src.Notes[0].End())
	if slices.Equal(pcm[:first], alt[:first]) {
		t.Fatal("bend did not change audio")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pcm, err = bank.Sing(ctx, q, src.ID, opt, func(float64) { cancel() })
	if !errors.Is(err, context.Canceled) || pcm != nil {
		t.Fatal("cancel returned a partial take", err)
	}
}

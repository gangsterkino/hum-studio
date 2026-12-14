package singers

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"humstudio/engine"
	"humstudio/music"
)

func TestMandarinScoreAndTiming(t *testing.T) {
	p := engine.Demo()
	tr := p.Lead()
	raw := zhReadings(tr.Notes)
	if strings.Join(raw[:10], " ") != "feng cong hai bian lai shao zhe xia ye de" {
		t.Fatal(raw[:10])
	}
	if got := SuggestedMandarin(tr, tr.Notes[6].ID); got != "zhe" {
		t.Fatal(got)
	}
	for from, want := range map[string]string{"lüè": "lve", "LU:E4": "lve", "mā": "ma", "zhe5": "zhe", "はい": "", "L!": ""} {
		if pinyinKey(from) != want {
			t.Fatal(from, pinyinKey(from), want)
		}
	}
	tr.Notes[6].Phoneme = "zháo"
	tr.Notes[14].Lyric = "bonjour"
	if _, err := mandarinScore(p, tr.ID, MandarinOptions{}); err == nil || !strings.Contains(err.Error(), "第 15 个") {
		t.Fatal("unsupported word did not get an actionable error", err)
	}
	tr.Notes[14].Lyric = "信"
	read, e := mandarinScore(p, tr.ID, MandarinOptions{})
	if e != nil {
		t.Fatal(e)
	}
	if tr.Notes[6].Lyric != "着" || read[6].phones[1].name != "ao" {
		t.Fatal("pinyin override")
	}
	frames := 0
	total := 0
	for len(read) > 0 {
		k := phraseBoundZH(p, read)
		part := mandarinPhrase(p, tr, read[:k])
		if part.first < frames || part.last <= part.first || part.last > p.Duration() {
			t.Fatal("overlapping or out-of-range phrase", part.first, part.last)
		}
		frames = part.last
		sum := 0
		for j, d := range part.dur {
			if d < 1 || part.lang[j] != 14 && part.ids[j] != 2 {
				t.Fatal("invalid phoneme timing")
			}
			sum += int(d)
		}
		if sum != len(part.f0) || sum != part.frames || part.first+hopZH*(sum-leadingZH-trailingZH) != part.last {
			t.Fatal("phoneme frames must align to score", sum, part.first, part.last, part.frames)
		}
		total += k
		read = read[k:]
	}
	if total != 35 {
		t.Fatal(total)
	}
	tr.Notes[1].Start = 0
	if _, err := mandarinScore(p, tr.ID, MandarinOptions{}); err == nil || !strings.Contains(err.Error(), "重叠") {
		t.Fatal("overlap accepted")
	}
}

func TestMandarinAudio(t *testing.T) {
	path, err := filepath.Abs("../voices/CHiAKi")
	if err != nil {
		t.Fatal(err)
	}
	b := MandarinBank{path}
	if !b.Available() {
		t.Skip("requires the bundled Mandarin voice")
	}
	p := engine.Demo()
	s := p.Lead()
	p.Tracks = p.Tracks[:1]
	s.Regions = nil
	p.Takes = nil
	p.Bars = p.Bars[:1]
	s.Notes = s.Notes[:5]
	voice, err := b.Sing(t.Context(), p, s.ID, MandarinOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(voice) != music.Rate*5/2 {
		t.Fatal("unaligned result", len(voice))
	}
	for i, n := range s.Notes {
		var energy, pk float64
		count := p.Frames(n.End()) - p.Frames(n.Start)
		for _, x := range voice[p.Frames(n.Start):p.Frames(n.End())] {
			energy += float64(x * x)
			pk = max(pk, math.Abs(float64(x)))
		}
		rms := math.Sqrt(energy / float64(count))
		if rms < .011 || pk > .89 || math.IsNaN(rms) {
			t.Fatalf("syllable %d (%s) invalid: %.4f %.4f", i, n.Lyric, rms, pk)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if pcm, err := b.Sing(ctx, p, s.ID, MandarinOptions{}, nil); !errors.Is(err, context.Canceled) || pcm != nil {
		t.Fatal(err)
	}
}

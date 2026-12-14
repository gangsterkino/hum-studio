package engine

import (
	"context"
	mic "github.com/egoist/mygo/plugins/audiocapture"
	"humstudio/music"
	"io"
	"math"
	"testing"
	"time"
)

func TestCaptureAndPolyphonicBacking(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	// The real capture pipeline, with MyGo's deterministic hardware substitute.
	b := mic.NewToneBackend(220, .52, mic.Format{SampleRate: 48000, Channels: 2}, 48000, false)
	pcm, err := Record(ctx, CaptureOptions{Backend: b, Limit: rate})
	if err != nil {
		t.Fatal(err)
	}
	if len(pcm) < rate*.9 {
		t.Fatal(len(pcm))
	}
	p := music.New()
	lead, n := p.InsertTake("输入", 1, pcm, music.Analyze(pcm), music.Correct, music.Piano, 0)
	if n != 1 || lead.Notes[0].Pitch != 57 {
		t.Fatalf("wanted A3, got %v", lead.Notes)
	}
	if !p.Tracks[1].Mute || p.Tracks[1].Regions[0].TakeID != lead.Regions[0].TakeID {
		t.Fatal("no reference")
	}
	p.SetChords(lead, 1, 0, len(p.Bars))
	p.Arrange([]string{"chords", "bass", "kit"}, 0, len(p.Bars), 1)
	if err = p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDemo(t *testing.T) {
	tic := time.Now()
	p := Demo()
	t.Logf("guide creation + pitch detection: %s", time.Since(tic))
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	a := p.Takes[0]
	for _, mode := range []string{music.Correct, music.Faithful, music.Creative} {
		q := music.New()
		q.BPM = p.BPM
		v, count := q.InsertTake("示范哼唱", 1, a.Samples, a.Curve, mode, music.Voice, 0)
		var detected []string
		matched := 0
		tolerance := 60 // half a sixteenth
		if mode == music.Creative {
			tolerance = music.PPQ / 4
		} // half an eighth
		for _, n := range v.Notes {
			detected = append(detected, music.PitchName(n.Pitch))
			for _, want := range p.Tracks[0].Notes {
				if want.Pitch == n.Pitch && n.Start >= want.Start-tolerance && n.Start <= want.Start+tolerance {
					matched++
					break
				}
			}
		}
		if err := q.Validate(); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d notes. onset+pitch matches within %d ticks: %d/%d. %v", mode, count, tolerance, matched, len(p.Tracks[0].Notes), detected)
		if count < 30 || count > 40 || matched < 29 {
			t.Error("unexpected segmentation")
		}
	}
	tic = time.Now()
	s := NewStream(p, 0, false)
	total := 0
	var energy, peak float64
	buf := make([]float32, 4096)
	for {
		n, err := s.Read(buf)
		if n > len(buf) || n%2 != 0 {
			t.Fatal("invalid sample count")
		}
		total += n / 2
		for _, v := range buf[:n] {
			energy += float64(v * v)
			peak = max(peak, math.Abs(float64(v)))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	rms := math.Sqrt(energy / float64(total*2))
	t.Logf("rendered %f s stereo in %s. peak %.4f, rms %.4f", float64(total)/rate, time.Since(tic), peak, rms)
	if total != p.Duration() || peak > 1 || math.IsNaN(rms) || rms < .03 {
		t.Fatal("invalid mix")
	}
	if err := s.SetPosition(int64(total / 2)); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Read(buf); n == 0 || err != nil {
		t.Fatal(n, err)
	}
}
func TestSilenceAndBeats(t *testing.T) {
	samples := make([]float32, rate*2)
	for _, v := range music.Analyze(samples) {
		if v != 0 {
			t.Fatal("pitched silence")
		}
	}
	for i := range 4 {
		for j := range rate / 12 {
			x := float64(j) / rate
			samples[i*(rate/2)+j] = float32(.74 * math.Sin(2*math.Pi*80*x) * math.Exp(-34*x))
		}
	}
	p := music.New()
	p.BPM = 120
	tr, n := p.InsertTake("击打", 1, samples, nil, music.Rhythm, music.Drums, 0)
	if n != 4 || tr.Notes[1].Pitch != 36 {
		t.Fatalf("beat detection: %+v", tr.Notes)
	}
}

package engine

import (
	"io"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"
	"humstudio/music"
)

const meterWindow = 1024

type meter struct{ peaks [256]atomic.Uint64 }

func (m *meter) set(frame int, peak float32) {
	k := uint64(frame/meterWindow + 1)
	m.peaks[k%256].Store(k<<32 | uint64(math.Float32bits(peak)))
}
func (m *meter) get(frame int) float32 {
	k := uint64(max(0, frame)/meterWindow + 1)
	v := m.peaks[k%256].Load()
	if v>>32 != k {
		return 0
	}
	return math.Float32frombits(uint32(v))
}

type delay struct {
	data []float32
	at   int
	low  float32
}

func (d *delay) process(in float32) float32 {
	out := d.data[d.at]
	d.low += .61 * (out - d.low)
	d.data[d.at] = in + .59*d.low
	d.at++
	if d.at == len(d.data) {
		d.at = 0
	}
	return out
}

type part struct {
	track            *music.Track
	active           []*voice
	next             int
	started          bool
	lowL, lowR, peak float32
	delays           [4]delay
	meter            meter
	scratch          []float32
}

func (b *part) reset() {
	b.started = false
	b.next = 0
	b.active = nil
	b.lowL = 0
	b.lowR = 0
	b.peak = 0
	if b.track.Reverb > 0 {
		for i, len := range []int{1423, 1789, 2081, 2383} {
			b.delays[i] = delay{data: make([]float32, len)}
		}
	}
}
func (b *part) render(p *music.Project, buf []float32, start int) {
	n := len(buf) / 2
	end := start + n
	t := b.track
	if cap(b.scratch) < len(buf) {
		b.scratch = make([]float32, len(buf))
	}
	data := b.scratch[:len(buf)]
	clear(data)
	if t.Kind == music.Audio {
		for _, r := range t.Regions {
			pos := p.Frames(r.Start)
			lo := max(0, start-pos)
			hi := min(r.Frames, end-pos)
			if hi <= lo {
				continue
			}
			a := p.Take(r.TakeID)
			for frame := lo; frame < hi; frame++ {
				i := (pos + frame - start) * 2
				k := (frame + r.Offset) * a.Channels
				taper := smooth(float64(min(frame, r.Frames-frame)) / 68.)
				data[i] += a.Samples[k] * taper
				data[i+1] += a.Samples[k+a.Channels-1] * taper
			}
		}
	} else {
		for b.next < len(t.Notes) {
			note := t.Notes[b.next]
			if p.Frames(note.Start) >= end {
				break
			}
			b.next++
			if !b.started && p.Frames(note.End())+rate < start {
				continue
			}
			a := makeVoice(p, t, note, start)
			if a.end > start {
				b.active = append(b.active, a)
			}
		}
		b.started = true
		for _, a := range b.active {
			for i := max(start, a.begin); i < min(end, a.end); i++ {
				v := a.sample(i)
				k := (i - start) * 2
				data[k] += v
				data[k+1] += v
			}
		}
		b.active = slices.DeleteFunc(b.active, func(v *voice) bool { return v.end <= end })
	}
	g := float32(t.Gain)
	left := g * float32(math.Sqrt(1-max(t.Pan, 0)))
	right := g * float32(math.Sqrt(1+min(t.Pan, 0)))
	var peak float32
	tone := float32(2 * (t.Tone - .5))
	for i := 0; i < len(data); i += 2 {
		x, y := data[i], data[i+1]
		if tone != 0 {
			b.lowL += .14 * (x - b.lowL)
			b.lowR += .14 * (y - b.lowR)
			x += tone * (x - b.lowL)
			y += tone * (y - b.lowR)
		}
		if t.Comp > 0 {
			env := max(x, -x, y, -y)
			b.peak = max(b.peak*.9996, env)
			reduction := float32(1) / (1 + float32(t.Comp)*max(0, b.peak-.114)*4)
			x *= reduction
			y *= reduction
		}
		if t.Reverb > 0 {
			send := (x + y) * .5
			wet := float32(t.Reverb) * .42
			x += wet * (b.delays[0].process(send) + b.delays[2].process(send))
			y += wet * (b.delays[1].process(send) + b.delays[3].process(send))
		}
		x *= left
		y *= right
		buf[i] += x
		buf[i+1] += y
		peak = max(peak, x, -x, y, -y)
	}
	b.meter.set(start, peak)
}

type Stream struct {
	p              *music.Project
	parts          []*part
	pos, length    int
	meterL, meterR meter
	metro          bool
}

// NewStream snapshots the score. Passing an individual track ID renders its
// post-fader stem, including a muted reference take. 0 renders the audible mix.
func NewStream(project *music.Project, only int, metro bool) *Stream {
	p := project.Clone()
	s := &Stream{p: p, length: p.Duration(), metro: metro}
	for _, t := range p.Tracks {
		if only != 0 && only != t.ID || only == 0 && !p.Audible(t) {
			continue
		}
		t.Sort()
		b := &part{track: t}
		b.reset()
		s.parts = append(s.parts, b)
	}
	return s
}
func (s *Stream) Len() int64      { return int64(s.length) }
func (s *Stream) SampleRate() int { return rate }
func (s *Stream) Channels() int   { return 2 }
func (s *Stream) SetPosition(frame int64) error {
	s.pos = min(s.length, max(0, int(frame)))
	for _, b := range s.parts {
		b.reset()
	}
	return nil
}
func limit(x float32) float32 {
	// Transparent at normal levels; a smooth ceiling catches summed peaks.
	if x < -.88 {
		return -.88 - (-x-.88)/(1+(-x-.88)*9)
	}
	if x > .88 {
		return .88 + (x-.88)/(1+(x-.88)*9)
	}
	return x
}

// Read returns the number of interleaved samples, as required by MyGo audio.Decoder.
func (s *Stream) Read(out []float32) (int, error) {
	count := min(len(out)/2, s.length-s.pos)
	out = out[:count*2]
	clear(out)
	for len(out) > 0 {
		n := min(meterWindow-s.pos%meterWindow, len(out)/2)
		buf := out[:n*2]
		for _, b := range s.parts {
			b.render(s.p, buf, s.pos)
		}
		if s.metro {
			beat := s.p.Ticks(s.pos) / music.PPQ
			for k := max(0, beat-1); k <= beat+1; k++ {
				offset := s.p.Frames(k*music.PPQ) - s.pos
				freq := 1150.
				if k%s.p.Beats == 0 {
					freq = 1740
				}
				for i := max(0, offset); i < min(n, offset+1700); i++ {
					t := float64(i-offset) / rate
					v := sine.at(freq*t) * float32(.19*math.Exp(-118*t))
					buf[i*2] += v
					buf[i*2+1] += v
				}
			}
		}
		gain := float32(s.p.Master)
		var l, r float32
		for k := 0; k < n*2; k += 2 {
			tail := min(s.length-s.pos-k/2, 370)
			g := gain * float32(tail) / 370
			x, y := limit(buf[k]*g), limit(buf[k+1]*g)
			buf[k], buf[k+1] = x, y
			l = max(l, x, -x)
			r = max(r, y, -y)
		}
		s.meterL.set(s.pos, l)
		s.meterR.set(s.pos, r)
		out = out[n*2:]
		s.pos += n
	}
	if s.pos >= s.length {
		return count * 2, io.EOF
	}
	return count * 2, nil
}
func (s *Stream) Peak(frame, id int) (float32, float32) {
	if id == 0 {
		return s.meterL.get(frame), s.meterR.get(frame)
	}
	for _, b := range s.parts {
		if b.track.ID == id {
			v := b.meter.get(frame)
			return v, v
		}
	}
	return 0, 0
}
func Time(frames int) time.Duration { return time.Duration(frames) * time.Second / rate }
func Frame(d time.Duration) int     { return int(d * rate / time.Second) }
func NoteSound(t *music.Track, n music.Note, bpm float64) *audio.Sound {
	p := music.Empty("preview")
	p.BPM = bpm
	u := *t
	n.Start = 0
	n.Dur = min(n.Dur, music.PPQ*2)
	u.Notes = []music.Note{n}
	u.Mute = false
	u.Solo = false
	p.Tracks = []*music.Track{&u}
	stream := NewStream(p, 0, false)
	samples := make([]float32, (p.Frames(n.Dur)+rate/3)*2)
	stream.Read(samples)
	return audio.NewSound(rate, 2, samples)
}

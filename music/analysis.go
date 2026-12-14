package music

import (
	"math"
	"slices"
)

const (
	Faithful = "忠实还原"
	Correct  = "智能修正"
	Creative = "创意优化"
	Rhythm   = "节奏识别"
	Original = "仅原音"
	Hop      = Rate / 100
)

var Modes = []string{Faithful, Correct, Creative, Rhythm, Original}

func Hz(pitch float64) float64 { return 440 * math.Exp2((pitch-69)/12) }

func Mono(samples []float32, ch int) []float32 {
	if ch == 1 {
		return samples
	}
	mono := make([]float32, len(samples)/ch)
	for i := range mono {
		mono[i] = .5 * (samples[i*ch] + samples[i*ch+1])
	}
	return mono
}

type observation struct{ pitch, level float64 }

// Analyze runs a monophonic YIN detector at 11.025 kHz. The 10 ms contour
// remains separate from the score so it survives edits or requantization.
func Analyze(mono []float32) []float32 {
	const dec = 4
	data := make([]float32, len(mono)/dec)
	// Low pass before decimation. A slowly tracked DC component is removed.
	var dc float32
	for i := range data {
		v := (mono[4*i] + mono[4*i+1] + mono[4*i+2] + mono[4*i+3]) * .25
		dc += .008 * (v - dc)
		data[i] = v - dc
	}
	frames := (len(mono) + Hop - 1) / Hop
	result := make([]float32, frames)
	const lagMin = 10
	const lagMax = 201
	const window = 330
	const size = window + lagMax + 1
	var frame [size]float32
	var d [lagMax + 1]float64
	for i := range frames {
		pos := i*Hop/dec - size/2
		clear(frame[:])
		copy(frame[max(0, -pos):], data[max(0, pos):min(len(data), pos+size)])
		var energy float32
		for _, v := range frame[160:370] {
			energy += v * v
		}
		if energy < .0006 {
			continue
		}
		var total float64
		best := lagMin
		d[0] = 1
		for tau := 1; tau <= lagMax; tau++ {
			var diff float32
			x := frame[100-tau/2:][:window]
			y := frame[100-tau/2+tau:][:window]
			for j, a := range x {
				v := a - y[j]
				diff += v * v
			}
			total += float64(diff)
			d[tau] = 1
			if total > 0 {
				d[tau] = float64(tau) * float64(diff) / total
			}
			if tau <= lagMin {
				continue
			}
			if d[tau-1] < .16 && d[tau-1] <= d[tau-2] && d[tau-1] < d[tau] {
				best = tau - 1
				break
			}
			if d[tau] < d[best] {
				best = tau
			}
		}
		if best <= lagMin || best >= lagMax || d[best] > .29 {
			continue
		}
		period := float64(best)
		a, b, c := d[best-1], d[best], d[best+1]
		if div := a + c - 2*b; math.Abs(div) > 1e-10 {
			period += clamp(.5*(a-c)/div, -.5, .5)
		}
		midi := 69 + 12*math.Log2(float64(Rate/dec)/period/440)
		if midi >= 32 && midi <= 85 {
			result[i] = float32(midi)
		}
	}
	return result
}

func energy(mono []float32, i int) float64 {
	a, b := max(i*Hop-Hop/2, 0), min(i*Hop+Hop/2, len(mono))
	if b <= a {
		return 0
	}
	var sum float64
	for _, v := range mono[a:b] {
		sum += float64(v * v)
	}
	return math.Sqrt(sum / float64(b-a))
}

// Transcribe suppresses momentary octave mistakes, bridges very small gaps,
// and waits for a stable new pitch, rather than splitting every vibrato.
func (p *Project) Transcribe(t *Track, a *Take, start int, mode string) int {
	mono := Mono(a.Samples, a.Channels)
	if mode == Rhythm {
		return p.percussion(t, mono, start)
	}
	if mode == Original {
		return 0
	}
	frames := make([]observation, len(a.Curve))
	peak := .0001
	for i, v := range a.Curve {
		level := energy(mono, i)
		peak = max(peak, level)
		frames[i] = observation{float64(v), level}
	}
	for i, f := range frames {
		if f.level < max(.0018, peak*.033) {
			frames[i].pitch = 0
			continue
		}
		if i > 0 && i+1 < len(frames) {
			x, y := frames[i-1].pitch, frames[i+1].pitch
			if math.Abs(x-y) < .55 && x != 0 && math.Abs(f.pitch-x) > 1.5 {
				frames[i].pitch = (x + y) / 2
			}
		}
	}
	for i := 1; i+1 < len(frames); i++ {
		if frames[i].pitch != 0 {
			continue
		}
		end := i
		for end < len(frames) && frames[end].pitch == 0 {
			end++
		}
		if end-i <= 3 && end < len(frames) && math.Abs(frames[end].pitch-frames[i-1].pitch) < .78 {
			for j := i; j < end; j++ {
				frames[j].pitch = frames[i-1].pitch
			}
		}
		i = end - 1
	}
	initial := len(t.Notes)
	flush := func(lo, hi int) {
		if hi-lo < 6 {
			return
		}
		values := make([]float64, 0, hi-lo)
		var strength float64
		for _, f := range frames[lo:hi] {
			if f.pitch > 0 {
				values = append(values, f.pitch)
				strength += f.level
			}
		}
		if len(values) < 6 {
			return
		}
		slices.Sort(values)
		center := values[len(values)/2]
		pitch := int(math.Round(center))
		left, right := p.Ticks(lo*Hop), p.Ticks(min(hi*Hop, a.Frames()))
		if mode != Faithful {
			grid := PPQ / 4
			// Keep a short pickup on the finer grid. Moving both edges of
			// a sixteenth to the same eighth would delay the next full note.
			if mode == Creative && right-left >= PPQ*3/8 {
				grid = PPQ / 2
			}
			if len(t.Notes) > initial && Snap(left, grid)+start <= t.Notes[len(t.Notes)-1].Start {
				grid = PPQ / 4
			}
			if mode == Creative || math.Abs(center-float64(pitch)) > .22 {
				pitch = p.Nearest(center)
			}
			origin := left
			left, right = Snap(left, grid), Snap(right, grid)
			if len(t.Notes) > initial && left+start <= t.Notes[len(t.Notes)-1].Start {
				left = max(origin, t.Notes[len(t.Notes)-1].Start+MinDuration-start)
			}
			if right <= left {
				right = left + grid
			}
		}
		if len(t.Notes) > initial {
			prev := &t.Notes[len(t.Notes)-1]
			if prev.End() > left+start {
				if left+start <= prev.Start {
					left = prev.End() - start
				} else {
					prev.Dur = left + start - prev.Start
				}
			}
		}
		if right-left < MinDuration {
			return
		}
		vel := clamp(int(45+64*math.Sqrt(strength/float64(len(values))/peak)), 28, 120)
		if mode == Creative && left%PPQ == 0 {
			vel = min(122, vel+9)
		}
		n := t.NewNote(p, start+left, right-left, pitch, vel)
		if mode == Faithful {
			steps := min(2048, hi-lo)
			for j := range steps {
				k := lo + j*(hi-lo-1)/(steps-1)
				n.Bend = append(n.Bend, clamp(int(math.Round((frames[k].pitch-float64(pitch))*100)), -200, 200))
			}
		}
	}
	startFrame := -1
	var mean, amp float64
	for i := 0; i < len(frames); i++ {
		f := frames[i]
		if f.pitch == 0 {
			if startFrame >= 0 {
				flush(startFrame, i)
				startFrame = -1
			}
			continue
		}
		if startFrame < 0 {
			startFrame = i
			mean = f.pitch
			amp = f.level
			continue
		}
		changed := false
		if i-startFrame >= 6 && i+4 < len(frames) {
			var next float64
			valid := true
			for _, q := range frames[i : i+5] {
				next += q.pitch
				valid = valid && q.pitch != 0
			}
			next /= 5
			changed = valid && math.Abs(f.pitch-mean) > .56 && math.Abs(next-mean) > .76
			if valid && i-startFrame > 12 && frames[i-1].level < amp*.29 && frames[i+2].level > amp*.65 {
				changed = true
			}
		}
		if changed {
			flush(startFrame, i)
			startFrame = i
			mean = f.pitch
			amp = f.level
			continue
		}
		mean += .105 * (f.pitch - mean)
		amp = max(f.level, amp*.97)
	}
	if startFrame >= 0 {
		flush(startFrame, len(frames))
	}
	return len(t.Notes) - initial
}

// Unpitched input is segmented by transients, then classified by the share of
// low-frequency energy and the high-frequency first difference.
func (p *Project) percussion(t *Track, mono []float32, start int) int {
	count := 0
	frames := len(mono) / Hop
	levels := make([]float64, frames)
	var peak float64
	for i := range frames {
		levels[i] = energy(mono, i)
		peak = max(peak, levels[i])
	}
	var avg float64
	last := -10
	for i, v := range levels {
		if i-last >= 7 && v > max(.003, peak*.10) && v > avg*2.1 {
			lo := max(0, i*Hop-Hop/2)
			hi := min(len(mono), lo+Hop*6)
			var low, high, all, z, prev float64
			for _, x := range mono[lo:hi] {
				f := float64(x)
				z += .039 * (f - z)
				low += z * z
				all += f * f
				high += (f - prev) * (f - prev)
				prev = f
			}
			pitch := 38
			if low > all*.43 {
				pitch = 36
			} else if high > all*.7 {
				pitch = 42
			}
			local := slices.Max(levels[i:min(i+5, frames)])
			t.NewNote(p, start+Snap(p.Ticks(i*Hop), PPQ/4), PPQ/4, pitch, clamp(int(42+78*local/peak), 1, 127))
			count++
			last = i
		}
		avg = .76*avg + .24*v
	}
	return count
}

// InsertTake retains the original even if not a single note was found.
func (p *Project) InsertTake(name string, ch int, samples, curve []float32, mode, kind string, start int) (*Track, int) {
	a := p.AddTake(name, ch, samples, curve)
	r := Region{TakeID: a.ID, Start: start, Frames: a.Frames()}
	// Preserve an explicitly chosen singer and any pre-arranged bars, even
	// when this is the first recording in a project.
	empty := len(p.Tracks) == 1 && len(p.Tracks[0].Notes)+len(p.Tracks[0].Regions) == 0 && !p.Tracks[0].Locked && !p.Tracks[0].LyricsLocked
	var waiting *Track
	if empty && p.Tracks[0].SingerID == "" {
		p.Tracks = nil
	} else if empty && p.Tracks[0].Kind == Voice && kind == Voice && mode != Rhythm && mode != Original {
		waiting = p.Tracks[0]
	}
	var target *Track
	count := 0
	if mode != Original {
		if mode == Rhythm {
			kind = Drums
		}
		target = waiting
		if target == nil {
			target = p.AddTrack(kind, name)
		}
		target.Analysis = mode
		target.Regions = []Region{r}
		if p.Lead() == nil && kind != Drums {
			target.Role = "lead"
		}
		count = p.Transcribe(target, a, start, mode)
		if count == 0 {
			if waiting == nil {
				p.Tracks = p.Tracks[:len(p.Tracks)-1]
			} else {
				waiting.Regions = nil
				waiting.Analysis = ""
			}
			target = nil
		}
	}
	raw := p.AddTrack(Audio, name+" · 原音")
	raw.Color = 1
	raw.Mute = count > 0
	raw.Regions = []Region{r}
	if target == nil {
		target = raw
	}
	p.Fit()
	return target, count
}

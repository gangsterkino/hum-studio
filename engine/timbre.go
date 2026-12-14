// Package engine provides the shared streaming renderer for playback and export.
// All instrument voices are generated locally; no sample packs are required.
package engine

import (
	"github.com/mozillazg/go-pinyin"
	"humstudio/music"
	"math"
	"strings"
	"sync"
)

const rate = music.Rate
const tableLen = 2048

type wavetable [tableLen + 1]float32

var sine wavetable

func init() {
	for k := range sine {
		sine[k] = float32(math.Sin(2 * math.Pi * float64(k) / tableLen))
	}
}
func (w *wavetable) at(f float64) float32 {
	x := f * tableLen
	i := int(x)
	if x < 0 && x != float64(i) {
		i--
	}
	j := i & (tableLen - 1)
	return w[j] + (w[j+1]-w[j])*float32(x-float64(i))
}
func (w *wavetable) add(h int, amp float64) {
	for i := 0; i < tableLen; i++ {
		w[i] += float32(amp) * sine[(h*i)&(tableLen-1)]
	}
}
func (w *wavetable) normalize() {
	var peak float32
	for _, v := range w {
		peak = max(peak, v, -v)
	}
	if peak > 0 {
		for i := range w {
			w[i] /= peak
		}
	}
	w[tableLen] = w[0]
}

type waveKey struct {
	kind       string
	band, mode int
}

var banks sync.Map

func instrument(kind string, mode int, hz float64) *wavetable {
	// Band-limited per octave for register changes, with headroom for bends.
	top := max(1, int(16700/hz))
	band := 1
	for band*2 <= top && band < 32 {
		band *= 2
	}
	key := waveKey{kind, band, mode}
	if v, ok := banks.Load(key); ok {
		return v.(*wavetable)
	}
	var w wavetable
	for k := 1; k <= band; k++ {
		h := float64(k)
		amp := 0.
		switch kind {
		case music.Strings:
			amp = 1 / math.Pow(h, .89)
			if k%2 == 0 {
				amp *= .7
			}
		case music.Synth:
			if mode == 2 && k == 1 {
				amp = 1
			}
			if mode == 1 && k%2 == 1 || mode == 0 {
				amp = 1 / h
			}
		case music.Guitar:
			amp = math.Sin(.21*math.Pi*h) / math.Pow(h, 1.42)
		case music.Wind:
			amp = math.Exp(-.96 * (h - 1))
		case music.EP:
			amp = math.Exp(-1.4 * (h - 1))
			if k == 3 {
				amp = .18
			}
		case music.Bass:
			amp = 1 / math.Pow(h, 1.8)
			if k == 2 {
				amp = .6
			}
		default:
			amp = math.Exp(-.39*(h-1)) / math.Pow(h, .36)
			if k == 4 || k == 8 {
				amp *= .2
			}
		}
		if amp != 0 {
			w.add(k, amp)
		}
	}
	w.normalize()
	v, _ := banks.LoadOrStore(key, &w)
	return v.(*wavetable)
}

type articulation struct {
	head, body, tail *wavetable
	consonant        string
	noise, pluck     float32
	attack, release  float64
}

var vowels = map[byte][3]float64{
	'a': {800, 1200, 2650}, 'o': {480, 860, 2500}, 'e': {540, 1770, 2450},
	'i': {280, 2260, 2950}, 'u': {335, 765, 2350}, 'v': {315, 1740, 2280},
	'm': {280, 980, 2080}, 'n': {340, 1500, 2180}, 'r': {440, 1220, 1760},
}

func formant(v byte, mode, pitch int) *wavetable {
	if _, ok := vowels[v]; !ok {
		v = 'a'
	}
	// One spectrum per sung pitch, not a resampled recording.
	key := waveKey{"vowel:" + string(v), pitch, mode}
	if cached, ok := banks.Load(key); ok {
		return cached.(*wavetable)
	}
	hz := music.Hz(float64(pitch))
	f := vowels[v]
	var w wavetable
	for h := 1; h <= min(60, int(14000/hz)); h++ {
		freq := float64(h) * hz
		a := .095
		scale := []float64{1.12, .91, 1.}[mode]
		for j, center := range f {
			d := (freq - center*scale) / []float64{112, 145, 206}[j]
			a += []float64{1.0, .63, .32}[j] * math.Exp(-d*d/2)
		}
		if h == 1 {
			a += .26
		}
		if v == 'm' || v == 'n' {
			a *= math.Exp(-freq / 1100)
		}
		w.add(h, a/math.Pow(float64(h), .78))
	}
	w.normalize()
	result, _ := banks.LoadOrStore(key, &w)
	return result.(*wavetable)
}
func Pronounce(n music.Note) string {
	if n.Phoneme != "" {
		return strings.ToLower(n.Phoneme)
	}
	s := strings.ToLower(strings.TrimSpace(n.Lyric))
	if s == "" || s == "-" {
		return "la"
	}
	if jp := kanaPronunciation(s); jp != "" {
		return jp
	}
	py := pinyin.LazyPinyin(s, pinyin.NewArgs())
	if len(py) > 0 {
		return py[0]
	}
	return s
}
func singer(n music.Note, mode int) articulation {
	s := strings.NewReplacer("ü", "v", "yu", "v", "y", "i", "w", "u", "iu", "iou", "ui", "uei", "ong", "ung").Replace(Pronounce(n))
	onset := ""
	vs := ""
	for i := 0; i < len(s); i++ {
		if strings.ContainsRune("aeiouv", rune(s[i])) {
			vs += s[i : i+1]
		} else if vs == "" {
			onset += s[i : i+1]
		}
	}
	if vs == "" {
		vs = "a"
		if s == "n" || s == "m" {
			vs = s
			onset = ""
		}
	}
	if mode == 2 {
		vs = "m"
		onset = ""
	}
	head, body, tail := vs[0], vs[0], vs[len(vs)-1]
	if len(vs) > 1 && strings.ContainsRune("iuv", rune(head)) {
		body = vs[1]
	}
	if mode != 2 {
		if strings.HasSuffix(s, "ng") || strings.HasSuffix(s, "n") {
			tail = 'n'
		} else if strings.HasSuffix(s, "r") {
			tail = 'r'
		}
		if onset == "m" || onset == "b" || onset == "p" {
			head = 'm'
		} else if onset == "n" || onset == "l" {
			head = 'n'
		}
	}
	a := articulation{head: formant(head, mode, n.Pitch), body: formant(body, mode, n.Pitch), tail: formant(tail, mode, n.Pitch), consonant: onset, attack: .030, release: .055}
	switch onset {
	case "s", "sh", "z", "zh", "c", "ch", "x", "q", "j", "f", "h":
		a.noise = .44
		a.attack = .069
	case "p", "k", "t", "b", "d", "g":
		a.noise = .24
		a.pluck = .24
		a.attack = .022
	case "l", "n", "m", "r":
		a.attack = .038
	}
	return a
}
func frac(x float64) float64         { return x - math.Floor(x) }
func smooth(x float64) float32       { v := float32(max(0, min(1, x))); return v * v * (3 - 2*v) }
func interp(a, b, u float32) float32 { return a + u*(b-a) }

type voice struct {
	note                   music.Note
	kind                   string
	mode                   int
	begin, hold, end       int
	phase, hz, vib, breath float64
	amp                    float32
	wave                   *wavetable
	vocal                  articulation
	seed                   uint32
	filtered, last         float32
	attack, release, decay float64
}

func makeVoice(p *music.Project, t *music.Track, n music.Note, offset int) *voice {
	v := &voice{kind: t.Kind, mode: t.Mode, note: n, hz: music.Hz(float64(n.Pitch) + float64(n.Cents)/100), begin: p.Frames(n.Start), hold: max(1, p.Frames(n.Dur)), attack: .004, release: .12, seed: uint32(n.ID*92821 + 17)}
	vel := float64(n.Vel) / 127
	v.amp = float32(.30 * math.Pow(vel, 1.33))
	v.vib = float64(min(n.Vibrato+t.Vibrato, 100)) * .0042
	v.breath = float64(min(n.Breath+t.Breath, 100)) / 100
	switch t.Kind {
	case music.Piano:
		v.decay = 1.55 + v.hz*.001
		v.release = .27
		v.amp *= .98
		if t.Mode == 1 {
			v.release = .84
			v.decay *= .78
		} else if t.Mode == 2 {
			v.hold = int(.49 * float64(v.hold))
			v.release = .08
		}
	case music.EP:
		v.decay = 1.22
		v.release = .36
		v.amp *= .93
	case music.Bass:
		v.decay = .91
		v.release = .09
		v.amp *= 1.27
		if t.Mode == 2 {
			v.note.Slide = -140
		}
	case music.Strings:
		v.attack = .117
		v.release = .32
		v.amp *= .79
		v.vib += .09
		if t.Mode == 1 {
			v.attack = .004
			v.release = .14
			v.decay = 7.2
		}
		if t.Mode == 2 {
			v.attack = .38
		}
	case music.Wind:
		v.attack = .05
		v.release = .14
		v.vib += .09
		if t.Mode == 1 {
			v.attack = .014
			v.hold = v.hold * 4 / 5
		}
	case music.Guitar:
		v.decay = 2.6
		v.release = .22
		if t.Mode == 1 {
			v.begin += int(float64(n.Pitch%12) * .004 * rate)
		}
		if t.Mode == 2 {
			v.decay = 12
			v.release = .067
		}
	case music.Synth:
		v.attack = .023
		v.release = .22
		v.amp *= .79
	case music.Voice:
		v.vocal = singer(n, t.Mode)
		v.attack = v.vocal.attack
		v.release = v.vocal.release
		v.amp *= .92
	case music.Drums:
		v.hold = 0
		v.amp *= 2.22
		v.release = .36
		if n.Pitch == 42 || n.Pitch == 44 {
			v.release = .10
		}
		if n.Pitch == 46 || n.Pitch >= 49 {
			v.release = .50
		}
		if t.Mode == 2 {
			v.amp *= .63
		}
	}
	if v.kind != music.Voice && v.kind != music.Drums {
		v.wave = instrument(v.kind, v.mode, v.hz)
	}
	v.end = v.begin + v.hold + int(v.release*rate)
	v.phase = frac(float64(max(0, offset-v.begin)) * v.hz / rate)
	return v
}
func (v *voice) random() float32 {
	x := v.seed
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	v.seed = x
	return float32(int32(x)) * (1. / 2147483648)
}
func (v *voice) drum(t float64) float32 {
	z := v.random()
	v.filtered += .41 * (z - v.filtered)
	hp := z - v.filtered
	mode := v.mode
	var y float32
	switch v.note.Pitch {
	case 35, 36:
		f := 53.
		if mode == 1 {
			f = 44
		}
		y = .91*sine.at(t*f+2.1*(1-math.Exp(-76*t)))*float32(math.Exp(-12*t)) + .15*hp*float32(math.Exp(-380*t))
	case 37, 38, 39, 40:
		y = .68*hp*float32(math.Exp(-24*t)) + .50*sine.at(t*179+.46*(1-math.Exp(-44*t)))*float32(math.Exp(-27*t))
		if mode == 1 {
			y += .24 * sine.at(332*t) * float32(math.Exp(-25*t))
		}
	case 41, 43, 45, 47, 48, 50:
		y = .74 * sine.at(t*v.hz*1.15+.54*(1-math.Exp(-32*t))) * float32(math.Exp(-13*t))
	default:
		d := 55.
		if v.note.Pitch >= 46 {
			d = 13
		}
		y = (.59*hp + .22*sine.at(5921*t)*sine.at(8723*t)) * float32(math.Exp(-t*d))
	}
	return y * v.amp * smooth(t/.00095)
}
func (v *voice) sample(frame int) float32 {
	age := frame - v.begin
	t := float64(age) / rate
	if v.kind == music.Drums {
		return v.drum(t) * smooth(float64(v.end-frame)/180)
	}
	f := min(1., float64(age)/float64(v.hold))
	pitch := v.vib * float64(sine.at(t*5.23)) * float64(smooth((t-.08)/.22))
	if v.note.Slide != 0 && t < .16 {
		pitch += float64(v.note.Slide) * .01 * float64(1-smooth(t/.16))
	}
	if len(v.note.Bend) > 0 {
		pitch += v.note.BendAt(f) * .01
	}
	freq := v.hz
	if pitch != 0 {
		freq *= math.Exp2(pitch / 12)
	}
	v.phase += freq / rate
	x := v.phase
	env := smooth(t / min(v.attack, max(.001, float64(v.hold)/rate*.48)))
	if age >= v.hold {
		rel := float64(age-v.hold) / (rate * v.release)
		env *= float32((1 - rel) * (1 - rel))
	}
	if v.decay > 0 {
		env *= float32(math.Exp(-t * v.decay))
	}
	var y float32
	switch v.kind {
	case music.Piano:
		h := float32(math.Exp(-3.6 * t))
		a := v.wave.at(x)
		b := v.wave.at(x*1.0014 + .003)
		y = .51*(a+b) + .09*sine.at(x*3.009)*h + .035*v.random()*float32(math.Exp(-148*t))
		y = interp(.74*sine.at(x)+.25*sine.at(x*2.003), y, .42+.58*h)
	case music.EP:
		k := .051
		if v.mode == 1 {
			k = .132
		}
		y = v.wave.at(x + k*math.Exp(-3*t)*float64(sine.at(2.997*x)))
		if v.mode == 2 {
			y *= .88 + .12*sine.at(4.6*t)
		}
	case music.Strings:
		y = .45*v.wave.at(x) + .28*v.wave.at(x*.997+.07) + .27*v.wave.at(x*1.003-.07)
	case music.Guitar:
		y = .84*v.wave.at(x) + .16*v.wave.at(1.001*x) + .065*v.random()*float32(math.Exp(-77*t))
	case music.Bass:
		y = .77*v.wave.at(x) + .26*sine.at(x)
		if v.mode == 1 {
			y += .16 * sine.at(x*5) * float32(math.Exp(-11*t))
		}
	case music.Voice:
		a := v.vocal
		y = interp(a.head.at(x), a.body.at(x), smooth((f-.08)/.23))
		y = interp(y, a.tail.at(x), smooth((f-.61)/.37))
		noise := v.random()
		v.filtered += .27 * (noise - v.filtered)
		y += float32(v.breath) * .15 * v.filtered * (1 + .4*sine.at(x))
		if t < .09 {
			y += a.noise*(noise-v.filtered)*smooth((.09-t)/.07) + a.pluck*noise*float32(math.Exp(-138*t))
		}
		y *= .90 + .08*sine.at(f*.5)
	case music.Wind:
		b := float32(.047)
		if v.mode == 2 {
			b = .16
		}
		v.filtered += .3 * (v.random() - v.filtered)
		y = .84*v.wave.at(x) + b*v.filtered
	default:
		y = v.wave.at(x)
	}
	return y * env * v.amp
}

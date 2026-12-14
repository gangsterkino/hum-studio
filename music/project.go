// Package music owns the editable score. Time in a score is always measured in
// ticks; captured takes keep their own sample clock, independent of tempo.
package music

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	PPQ           = 480
	Rate          = 44100
	FormatVersion = 1
	MaxMinutes    = 20
	MaxBars       = 1024
	MaxTracks     = 48
	MaxNotes      = 150000
	MaxTakeFrames = MaxMinutes * 60 * Rate
	MaxTakeBytes  = 1536 << 20
	MinDuration   = 15
)

const (
	Voice   = "voice"
	Piano   = "piano"
	EP      = "ep"
	Guitar  = "guitar"
	Bass    = "bass"
	Strings = "strings"
	Drums   = "drums"
	Synth   = "synth"
	Wind    = "wind"
	Audio   = "audio"
)

type Instrument struct {
	Kind, Name, Detail, Icon string
	Program                  byte
	Modes                    []string
}

var Instruments = []Instrument{
	{Voice, "虚拟人声", "澄音 · 女声", "mic", 53, []string{"澄音", "暮声", "轻哼"}},
	{Piano, "原声钢琴", "三角钢琴", "piano", 0, []string{"自然", "踏板", "断奏"}},
	{EP, "电钢琴", "绒面电钢", "piano", 4, []string{"柔和", "明亮", "颤音"}},
	{Guitar, "木吉他", "尼龙弦", "guitar", 24, []string{"指弹", "扫弦", "闷音"}},
	{Bass, "贝斯", "指拨电贝斯", "guitar", 33, []string{"指拨", "拨片", "滑奏"}},
	{Strings, "弦乐组", "室内弦乐", "music-2", 48, []string{"连弓", "拨弦", "渐强"}},
	{Drums, "鼓组", "原声鼓机", "drum", 0, []string{"原声", "电子", "轻击"}},
	{Synth, "合成器", "模拟音色", "audio-waveform", 80, []string{"锯齿", "方波", "正弦"}},
	{Wind, "长笛", "木管乐器", "wind", 73, []string{"连奏", "吐音", "气声"}},
	{Audio, "原始录音", "音频", "audio-lines", 0, []string{"原声"}},
}

func Inst(kind string) Instrument {
	for _, i := range Instruments {
		if i.Kind == kind {
			return i
		}
	}
	return Instrument{}
}

type Note struct {
	ID         int
	Start, Dur int
	Pitch, Vel int
	Lyric      string `json:",omitempty"`
	Phoneme    string `json:",omitempty"`
	Cents      int    `json:",omitempty"`
	Vibrato    int    `json:",omitempty"`
	Slide      int    `json:",omitempty"`
	Breath     int    `json:",omitempty"`
	Locked     bool   `json:",omitempty"`
	// Bend is a per-note pitch envelope in cents, sampled uniformly.
	Bend []int `json:",omitempty"`
}

func (n Note) End() int { return n.Start + n.Dur }
func (n Note) BendAt(f float64) float64 {
	if len(n.Bend) == 0 {
		return 0
	}
	x := clamp(f, 0., 1.) * float64(len(n.Bend)-1)
	k := int(x)
	v := float64(n.Bend[k])
	if k+1 < len(n.Bend) {
		v += (x - float64(k)) * float64(n.Bend[k+1]-n.Bend[k])
	}
	return v
}

// Take data is immutable. Clones of a project share these buffers, including
// the original pitch contour (MIDI units, one frame per 10 ms, 0 if unvoiced).
type Take struct {
	ID       int
	Name     string
	Channels int
	Samples  []float32 `json:"-"`
	Curve    []float32 `json:",omitempty"`
	Peaks    []float32 `json:"-"`
}

func (a *Take) Frames() int { return len(a.Samples) / max(1, a.Channels) }
func (a *Take) Index() {
	const stride = 256
	a.Peaks = make([]float32, (a.Frames()+stride-1)/stride)
	for i, v := range a.Samples {
		if v < 0 {
			v = -v
		}
		k := i / (a.Channels * stride)
		a.Peaks[k] = max(a.Peaks[k], v)
	}
}

type Region struct {
	TakeID, Start, Offset, Frames int // Start: ticks. Offset and Frames: audio frames.
}
type Track struct {
	ID                            int
	Name, Kind                    string
	Role                          string `json:",omitempty"`
	Mode                          int
	Color                         int
	Gain, Pan, Tone, Reverb, Comp float64
	Mute, Solo, Locked            bool
	LyricsLocked                  bool `json:",omitempty"`
	Vibrato, Breath               int
	Notes                         []Note   `json:",omitempty"`
	Regions                       []Region `json:",omitempty"` // playable audio, or reference for a transcription
	Analysis                      string   `json:",omitempty"`
	// SingerID stores an external target on a score and the source voice
	// on a rendered or imported vocal. Assigning a target never renders it.
	SingerID string `json:",omitempty"`
	ReturnOf int    `json:",omitempty"` // source track of an imported vocal take, if any
}

func (t *Track) Sort() {
	slices.SortStableFunc(t.Notes, func(a, b Note) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return a.Pitch - b.Pitch
	})
}
func (t *Track) Note(id int) *Note {
	for i := range t.Notes {
		if t.Notes[i].ID == id {
			return &t.Notes[i]
		}
	}
	return nil
}
func (t *Track) NewNote(p *Project, start, dur, pitch, vel int) *Note {
	t.Notes = append(t.Notes, Note{ID: p.ID(), Start: max(0, start), Dur: max(1, dur), Pitch: clamp(pitch, 0, 127), Vel: clamp(vel, 1, 127)})
	return &t.Notes[len(t.Notes)-1]
}

type Bar struct {
	Section   string `json:",omitempty"`
	Chord     string
	Inversion int  `json:",omitempty"`
	Locked    bool `json:",omitempty"`
}
type Project struct {
	Version int
	Title   string
	BPM     float64
	Beats   int
	Key     int
	Minor   bool
	Master  float64
	NextID  int
	Bars    []Bar
	Tracks  []*Track
	Takes   []*Take `json:",omitempty"`
}

func Empty(title string) *Project {
	p := &Project{Version: FormatVersion, Title: title, BPM: 100, Beats: 4, Master: 1, NextID: 1}
	p.EnsureBars(8)
	p.Bars[0].Section = "主歌"
	return p
}
func New() *Project {
	p := Empty("未命名工程")
	p.AddTrack(Piano, "主旋律").Role = "lead"
	return p
}
func (p *Project) ID() int { v := p.NextID; p.NextID++; return v }
func (p *Project) AddTrack(kind, name string) *Track {
	if name == "" {
		name = Inst(kind).Name
	}
	t := &Track{ID: p.ID(), Name: name, Kind: kind, Gain: .82, Tone: .55, Reverb: .14, Color: len(p.Tracks) % 8}
	switch kind {
	case Bass, Drums:
		t.Reverb = .035
	case Voice:
		t.Vibrato = 20
		t.Breath = 16
		t.Reverb = .21
	case Audio:
		t.Reverb = 0
		t.Tone = .5
		t.Gain = 1
	}
	p.Tracks = append(p.Tracks, t)
	return t
}
func (p *Project) AddTake(name string, ch int, samples, curve []float32) *Take {
	a := &Take{ID: p.ID(), Name: name, Channels: ch, Samples: samples, Curve: curve}
	a.Index()
	p.Takes = append(p.Takes, a)
	return a
}
func (p *Project) Track(id int) *Track {
	for _, t := range p.Tracks {
		if t.ID == id {
			return t
		}
	}
	return nil
}
func (p *Project) Take(id int) *Take {
	for _, a := range p.Takes {
		if a.ID == id {
			return a
		}
	}
	return nil
}
func (p *Project) Audible(t *Track) bool {
	if t.Mute {
		return false
	}
	if t.Solo {
		return true
	}
	for _, x := range p.Tracks {
		if x.Solo {
			return false
		}
	}
	return true
}
func (p *Project) Clone() *Project {
	q := *p
	q.Bars = slices.Clone(p.Bars)
	q.Takes = slices.Clone(p.Takes)
	q.Tracks = make([]*Track, len(p.Tracks))
	for i, t := range p.Tracks {
		u := *t
		u.Notes = slices.Clone(t.Notes)
		u.Regions = slices.Clone(t.Regions)
		for j, n := range u.Notes {
			if n.Bend != nil {
				u.Notes[j].Bend = slices.Clone(n.Bend)
			}
		}
		q.Tracks[i] = &u
	}
	return &q
}
func (p *Project) BarTicks() int { return p.Beats * PPQ }
func (p *Project) End() int      { return len(p.Bars) * p.BarTicks() }
func (p *Project) Frames(ticks int) int {
	return int(math.Round(float64(ticks) * (Rate * 60. / PPQ) / p.BPM))
}
func (p *Project) Ticks(frames int) int {
	return int(math.Round(float64(frames) * p.BPM * PPQ / (Rate * 60.)))
}
func (p *Project) Duration() int { return p.Frames(p.End()) }
func (p *Project) EnsureBars(count int) {
	for len(p.Bars) < min(count, MaxBars) {
		p.Bars = append(p.Bars, Bar{})
	}
}
func (p *Project) Fit() {
	end := 0
	for _, t := range p.Tracks {
		for _, n := range t.Notes {
			end = max(end, n.End())
		}
		for _, r := range t.Regions {
			end = max(end, r.Start+p.Ticks(r.Frames))
		}
	}
	p.EnsureBars((end + p.BarTicks() - 1) / p.BarTicks())
}
func (p *Project) Lead() *Track {
	for _, t := range p.Tracks {
		if t.Role == "lead" && len(t.Notes) > 0 {
			return t
		}
	}
	for _, t := range p.Tracks {
		if t.Kind != Drums && t.Kind != Bass && len(t.Notes) > 0 {
			return t
		}
	}
	return nil
}
func (p *Project) SectionAt(bar int) (int, int) {
	left := clamp(bar, 0, len(p.Bars)-1)
	for left > 0 && p.Bars[left].Section == "" {
		left--
	}
	right := left + 1
	for right < len(p.Bars) && p.Bars[right].Section == "" {
		right++
	}
	return left, right
}

var Keys = []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

func PitchName(m int) string { return fmt.Sprintf("%s%d", Keys[(m+120)%12], m/12-1) }
func (p *Project) KeyName() string {
	if p.Minor {
		return Keys[p.Key] + " 小调"
	}
	return Keys[p.Key] + " 大调"
}
func Snap(tick, grid int) int {
	if grid <= 1 {
		return tick
	}
	return int(math.Round(float64(tick)/float64(grid))) * grid
}
func clamp[T int | float64 | float32](v, lo, hi T) T { return min(hi, max(lo, v)) }
func (p *Project) Validate() error {
	if p == nil || p.Version != FormatVersion {
		return errors.New("不支持的工程版本")
	}
	if p.BPM < 30 || p.BPM > 300 || math.IsNaN(p.BPM) || p.Beats < 2 || p.Beats > 7 || p.Key < 0 || p.Key >= 12 || p.Master < 0 || p.Master > 2 || len(p.Bars) < 1 || len(p.Bars) > MaxBars || len(p.Tracks) < 1 || len(p.Tracks) > MaxTracks || p.Duration() > MaxTakeFrames {
		return errors.New("工程超出范围：速度 30–300，最长 20 分钟、1024 小节、48 轨")
	}
	ids := map[int]bool{}
	check := func(id int) bool {
		if id < 1 || id >= p.NextID || ids[id] || p.NextID > 1<<40 {
			return false
		}
		ids[id] = true
		return true
	}
	var sampleBytes int
	for _, a := range p.Takes {
		if a == nil || !check(a.ID) || a.Channels < 1 || a.Channels > 2 || a.Frames() == 0 || a.Frames() > MaxTakeFrames || len(a.Samples)%a.Channels != 0 || len(a.Curve) > MaxMinutes*6000+2 {
			return errors.New("无效录音素材")
		}
		sampleBytes += len(a.Samples) * 4
		if sampleBytes > MaxTakeBytes {
			return errors.New("工程录音超过 1.5 GiB，请新建工程或减少素材")
		}
	}
	notes := 0
	for _, t := range p.Tracks {
		if t == nil || !check(t.ID) || t.Mode < 0 || t.Mode >= len(Inst(t.Kind).Modes) || t.Color < 0 || t.Color > 7 || t.Gain < 0 || t.Gain > 2 || math.Abs(t.Pan) > 1 || t.Tone < 0 || t.Tone > 1 || t.Reverb < 0 || t.Reverb > 1 || t.Comp < 0 || t.Comp > 1 || t.Vibrato < 0 || t.Vibrato > 100 || t.Breath < 0 || t.Breath > 100 {
			return errors.New("音轨参数不在有效范围内")
		}
		if len(t.SingerID) > 64 || t.ReturnOf < 0 || t.ReturnOf >= p.NextID || t.ReturnOf == t.ID || t.ReturnOf != 0 && t.Kind != Audio {
			return errors.New("歌声关联信息无效")
		}
		notes += len(t.Notes)
		if notes > MaxNotes {
			return errors.New("工程不能超过 15 万个音符")
		}
		for _, n := range t.Notes {
			if !check(n.ID) || n.Pitch < 0 || n.Pitch > 127 || n.Vel < 1 || n.Vel > 127 || n.Dur < 1 || n.Dur > p.End() || n.Start < 0 || n.Start > p.End()-n.Dur || n.Cents < -200 || n.Cents > 200 || n.Slide < -200 || n.Slide > 200 || n.Vibrato < 0 || n.Vibrato > 100 || n.Breath < 0 || n.Breath > 100 || len(n.Bend) > 8192 {
				return fmt.Errorf("轨道「%s」有无效音符", t.Name)
			}
			for _, v := range n.Bend {
				if v < -1200 || v > 1200 {
					return errors.New("音高包络超出范围")
				}
			}
		}
		for _, r := range t.Regions {
			a := p.Take(r.TakeID)
			if a == nil || r.Start < 0 || r.Start > p.End() || r.Offset < 0 || r.Frames < 1 || r.Frames > a.Frames() || r.Offset > a.Frames()-r.Frames || r.Start+p.Ticks(r.Frames) > p.End() {
				return errors.New("录音片段超出范围")
			}
		}
	}
	for _, b := range p.Bars {
		if b.Inversion < 0 || b.Inversion > 3 || len(b.Chord) > 32 || strings.ContainsAny(b.Chord, "\r\n") {
			return errors.New("无效和弦")
		}
	}
	return nil
}

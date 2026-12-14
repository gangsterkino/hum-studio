package storage

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"gitlab.com/gomidi/midi/v2"
	"gitlab.com/gomidi/midi/v2/smf"
	"humstudio/music"
)

type event struct {
	tick, priority int
	data           []byte
}

func events(list []event, end int) smf.Track {
	slices.SortStableFunc(list, func(a, b event) int {
		if a.tick == b.tick {
			return a.priority - b.priority
		}
		return a.tick - b.tick
	})
	var result smf.Track
	last := 0
	for _, e := range list {
		result.Add(uint32(e.tick-last), e.data)
		last = e.tick
	}
	result.Close(uint32(max(0, end-last)))
	return result
}
func MIDI(w io.Writer, p *music.Project) error {
	out := smf.NewSMF1()
	out.TimeFormat = smf.MetricTicks(music.PPQ)
	meta := []event{{0, 0, smf.MetaTrackSequenceName(p.Title)}, {0, 0, smf.MetaTempo(p.BPM)}, {0, 0, smf.MetaMeter(byte(p.Beats), 4)}}
	for k, b := range p.Bars {
		if b.Section != "" {
			meta = append(meta, event{k * p.BarTicks(), 1, smf.MetaMarker(b.Section)})
		}
		if b.Chord != "" {
			meta = append(meta, event{k * p.BarTicks(), 2, smf.MetaText("Chord: " + b.Chord)})
		}
	}
	if err := out.Add(events(meta, p.End())); err != nil {
		return err
	}
	voices := 0
	count := 0
	for _, t := range p.Tracks {
		if len(t.Notes) == 0 {
			continue
		}
		count++
		ch := byte(9)
		if t.Kind != music.Drums {
			ch = byte(voices % 15)
			if ch >= 9 {
				ch++
			}
			voices++
		}
		inst := music.Inst(t.Kind)
		list := []event{{0, 0, smf.MetaTrackSequenceName(t.Name)}, {0, 0, smf.MetaInstrument(inst.Name)},
			{0, 0, midi.ProgramChange(ch, inst.Program)}, {0, 0, midi.ControlChange(ch, 7, byte(min(127, math.Round(t.Gain*100))))},
			{0, 0, midi.ControlChange(ch, 10, byte(math.Round((t.Pan+1)*63.5)))}}
		for _, n := range t.Notes {
			if n.Lyric != "" {
				list = append(list, event{n.Start, 2, smf.MetaLyric(n.Lyric)})
			}
			list = append(list, event{n.Start, 3, midi.NoteOn(ch, byte(n.Pitch), byte(n.Vel))}, event{n.End(), 1, midi.NoteOff(ch, byte(n.Pitch))})
		}
		if err := out.Add(events(list, p.End())); err != nil {
			return err
		}
	}
	if count == 0 {
		return errors.New("工程还没有 MIDI 音符")
	}
	_, err := out.WriteTo(w)
	return err
}
func programKind(prog, ch byte) string {
	switch {
	case ch == 9:
		return music.Drums
	case prog >= 4 && prog <= 7:
		return music.EP
	case prog >= 24 && prog < 32:
		return music.Guitar
	case prog >= 32 && prog < 40:
		return music.Bass
	case prog >= 52 && prog <= 54:
		return music.Voice
	case prog >= 40 && prog < 56:
		return music.Strings
	case prog >= 64 && prog < 80:
		return music.Wind
	case prog >= 80:
		return music.Synth
	}
	return music.Piano
}

// ReadMIDI supports PPQ type 0 and 1 scores and splits multi-channel tracks.
// This editor has a single transport tempo, so the first tempo and meter win.
func ReadMIDI(r io.Reader, name string) (p *music.Project, err error) {
	defer func() {
		if recover() != nil {
			p = nil
			err = errors.New("损坏的 MIDI 事件")
		}
	}()
	file, err := smf.ReadFrom(io.LimitReader(r, 24<<20))
	if err != nil {
		return nil, fmt.Errorf("无法读取 MIDI：%w", err)
	}
	ppq, ok := file.TimeFormat.(smf.MetricTicks)
	if !ok || ppq == 0 {
		return nil, errors.New("仅支持以 PPQ 计时的 MIDI 文件")
	}
	p = music.Empty(name)
	p.Bars = p.Bars[:1]
	p.BPM = 120
	hasBPM, hasMeter := false, false
	sections := map[int]string{}
	chords := map[int]string{}
	endTick, notes := 0, 0
	for _, tr := range file.Tracks {
		var pos int64
		var trackName, lyric string
		lyricAt := -1
		parts := map[byte]*music.Track{}
		programs := [16]byte{}
		var volume, pan [16]float64
		for i := range volume {
			volume[i] = .82
		}
		pending := map[int][]int{}
		for _, e := range tr {
			pos += int64(e.Delta)
			tick := int(math.Round(float64(pos) * music.PPQ / float64(ppq)))
			if tick > music.MaxBars*music.PPQ*7 {
				return nil, errors.New("MIDI 时长超出上限")
			}
			endTick = max(endTick, tick)
			m := e.Message
			var ch, key, v, a, b byte
			var s string
			var bpm float64
			switch {
			case m.GetMetaTempo(&bpm):
				if !hasBPM {
					p.BPM = math.Round(bpm*100) / 100
					hasBPM = true
				}
			case m.GetMetaMeter(&a, &b):
				if !hasMeter && b == 4 && a >= 2 && a <= 7 {
					p.Beats = int(a)
					hasMeter = true
				}
			case m.GetMetaMarker(&s):
				sections[tick] = s
			case m.GetMetaText(&s):
				if strings.HasPrefix(s, "Chord: ") {
					chords[tick] = strings.TrimPrefix(s, "Chord: ")
				}
			case m.GetMetaTrackName(&trackName):
			case m.GetMetaLyric(&lyric):
				lyricAt = tick
			case m.GetProgramChange(&ch, &v):
				programs[ch] = v
			case m.GetControlChange(&ch, &key, &v):
				if key == 7 {
					volume[ch] = float64(v) / 100
				}
				if key == 10 {
					pan[ch] = float64(v)/63.5 - 1
				}
			case m.GetNoteStart(&ch, &key, &v):
				t := parts[ch]
				if t == nil {
					if len(p.Tracks) >= music.MaxTracks {
						return nil, errors.New("MIDI 包含超过 48 个声部")
					}
					t = p.AddTrack(programKind(programs[ch], ch), trackName)
					t.Gain = volume[ch]
					t.Pan = pan[ch]
					parts[ch] = t
				}
				k := int(ch)*128 + int(key)
				pending[k] = append(pending[k], len(t.Notes))
				n := t.NewNote(p, tick, music.PPQ/2, int(key), int(v))
				if lyricAt == tick {
					n.Lyric = lyric
					lyricAt = -1
				}
				notes++
				if notes > music.MaxNotes {
					return nil, errors.New("MIDI 音符数量超过 15 万")
				}
			case m.GetNoteEnd(&ch, &key):
				k := int(ch)*128 + int(key)
				if seq := pending[k]; len(seq) > 0 {
					n := &parts[ch].Notes[seq[0]]
					n.Dur = max(1, tick-n.Start)
					pending[k] = seq[1:]
				}
			}
		}
	}
	if notes == 0 {
		return nil, errors.New("MIDI 里没有可导入的音符")
	}
	p.Fit()
	p.EnsureBars((endTick + p.BarTicks() - 1) / p.BarTicks())
	for i := range p.Bars {
		if s := sections[i*p.BarTicks()]; s != "" {
			p.Bars[i].Section = s
		}
		p.Bars[i].Chord = chords[i*p.BarTicks()]
	}
	if t := p.Lead(); t != nil {
		t.Role = "lead"
	}
	for _, t := range p.Tracks {
		t.Sort()
	}
	if err = p.Validate(); err != nil {
		return nil, err
	}
	return p, nil
}

// AppendScore preserves the target transport, allocating fresh IDs and
// retaining the imported file's musical (not absolute) timing.
func AppendScore(p, q *music.Project, at int) error {
	if len(p.Tracks)+len(q.Tracks) > music.MaxTracks {
		return errors.New("合并后超过 48 轨")
	}
	for _, t := range q.Tracks {
		u := *t
		u.ID = p.ID()
		u.Color = len(p.Tracks) % 8
		u.Role = ""
		u.Notes = slices.Clone(t.Notes)
		for i := range u.Notes {
			u.Notes[i].ID = p.ID()
			u.Notes[i].Start += at
		}
		p.Tracks = append(p.Tracks, &u)
	}
	p.Fit()
	return p.Validate()
}

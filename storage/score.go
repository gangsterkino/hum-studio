package storage

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"humstudio/music"
)

func escaped(text string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(text))
	return b.String()
}

// MusicXML assigns overlapping notes to voices, splitting cross-bar notes
// into tied pieces. Positions use the same PPQ as the project.
func MusicXML(w io.Writer, p *music.Project) error {
	if !hasNotes(p) {
		return errors.New("没有可以制谱的音符")
	}
	var sb strings.Builder
	emit := func(format string, args ...any) { fmt.Fprintf(&sb, format, args...) }
	emit("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	emit(`<score-partwise version="4.0"><work><work-title>%s</work-title></work><part-list>`, escaped(p.Title))
	for i, t := range p.Tracks {
		if len(t.Notes) > 0 {
			emit(`<score-part id="P%d"><part-name>%s</part-name></score-part>`, i+1, escaped(t.Name))
		}
	}
	emit("</part-list>\n")
	barLen := p.BarTicks()
	for i, t := range p.Tracks {
		if len(t.Notes) == 0 {
			continue
		}
		emit(`<part id="P%d">`, i+1)
		type piece struct {
			n     music.Note
			voice int
		}
		byBar := make([][]piece, len(p.Bars))
		ends := []int{}
		for _, n := range t.Notes {
			v := slices.IndexFunc(ends, func(e int) bool { return e <= n.Start })
			if v < 0 {
				v = len(ends)
				ends = append(ends, 0)
			}
			ends[v] = n.End()
			for k := n.Start / barLen; k*barLen < n.End() && k < len(byBar); k++ {
				byBar[k] = append(byBar[k], piece{n, v + 1})
			}
		}
		for k, items := range byBar {
			emit(`<measure number="%d">`, k+1)
			if k == 0 {
				clef, line := "G", 2
				if t.Kind == music.Bass {
					clef = "F"
					line = 4
				}
				emit(`<attributes><divisions>%d</divisions><time><beats>%d</beats><beat-type>4</beat-type></time><clef><sign>%s</sign><line>%d</line></clef></attributes><direction><direction-type><words>♩ = %g</words></direction-type><sound tempo="%g"/></direction>`, music.PPQ, p.Beats, clef, line, p.BPM, p.BPM)
			}
			if i == 0 && p.Bars[k].Section != "" {
				emit("<direction><direction-type><rehearsal>%s</rehearsal></direction-type></direction>", escaped(p.Bars[k].Section))
			}
			slices.SortStableFunc(items, func(a, b piece) int { return a.voice - b.voice })
			voice := 1
			start, end := k*barLen, (k+1)*barLen
			at := start
			rest := func(to int) {
				if to > at {
					emit("<note><rest/><duration>%d</duration><voice>%d</voice></note>", to-at, voice)
					at = to
				}
			}
			for _, item := range items {
				n := item.n
				if item.voice != voice {
					rest(end)
					emit("<backup><duration>%d</duration></backup>", barLen)
					at = start
					voice = item.voice
				}
				rest(max(n.Start, start))
				name := music.Keys[n.Pitch%12]
				emit("<note><pitch><step>%s</step>", name[:1])
				if len(name) > 1 {
					emit("<alter>1</alter>")
				}
				emit("<octave>%d</octave></pitch><duration>%d</duration>", n.Pitch/12-1, min(n.End(), end)-at)
				tied := ""
				if n.Start < start {
					emit(`<tie type="stop"/>`)
					tied += `<tied type="stop"/>`
				}
				if n.End() > end {
					emit(`<tie type="start"/>`)
					tied += `<tied type="start"/>`
				}
				emit("<voice>%d</voice>", voice)
				if tied != "" {
					emit("<notations>%s</notations>", tied)
				}
				if n.Lyric != "" && n.Start >= start {
					emit("<lyric><text>%s</text></lyric>", escaped(n.Lyric))
				}
				emit("</note>")
				at = min(n.End(), end)
			}
			rest(end)
			emit("</measure>\n")
		}
		emit("</part>\n")
	}
	emit("</score-partwise>")
	_, err := io.WriteString(w, sb.String())
	return err
}

type xmlItem struct {
	XMLName   xml.Name
	Divisions int     `xml:"divisions"`
	Beats     int     `xml:"time>beats"`
	Unit      int     `xml:"time>beat-type"`
	Tempo     float64 `xml:"tempo,attr"`
	Sound     struct {
		Tempo float64 `xml:"tempo,attr"`
	} `xml:"sound"`
	Rehearsal string    `xml:"direction-type>rehearsal"`
	Step      string    `xml:"pitch>step"`
	Octave    int       `xml:"pitch>octave"`
	Alter     int       `xml:"pitch>alter"`
	Chord     *struct{} `xml:"chord"`
	Voice     string    `xml:"voice"`
	Duration  int       `xml:"duration"`
	Lyric     string    `xml:"lyric>text"`
	Ties      []struct {
		Type string `xml:"type,attr"`
	} `xml:"tie"`
}

func ReadXML(r io.Reader, name string) (*music.Project, error) {
	var score struct {
		XMLName xml.Name `xml:"score-partwise"`
		Title   string   `xml:"work>work-title"`
		List    []struct {
			ID   string `xml:"id,attr"`
			Name string `xml:"part-name"`
		} `xml:"part-list>score-part"`
		Parts []struct {
			ID       string `xml:"id,attr"`
			Measures []struct {
				Items []xmlItem `xml:",any"`
			} `xml:"measure"`
		} `xml:"part"`
	}
	if err := xml.NewDecoder(io.LimitReader(r, 32<<20)).Decode(&score); err != nil {
		return nil, err
	}
	if score.Title != "" {
		name = score.Title
	}
	p := music.Empty(name)
	p.Bars = p.Bars[:1]
	p.BPM = 120
	tempoSet := false
	for partIdx, part := range score.Parts {
		if len(p.Tracks) >= music.MaxTracks || len(part.Measures) > music.MaxBars {
			return nil, errors.New("曲谱小节数或音轨数超过上限")
		}
		title := ""
		for _, it := range score.List {
			if it.ID == part.ID {
				title = it.Name
				break
			}
		}
		kind := music.Piano
		for _, inst := range music.Instruments {
			if inst.Kind != music.Audio && title == inst.Name {
				kind = inst.Kind
			}
		}
		t := p.AddTrack(kind, title)
		division := 1
		tied := map[string]int{}
		for k, m := range part.Measures {
			p.EnsureBars(k + 1)
			pos, prev := 0, 0
			for _, item := range m.Items {
				if item.Divisions > 0 {
					division = item.Divisions
				}
				if item.Beats > 0 {
					if item.Unit != 4 || item.Beats < 2 || item.Beats > 7 || item.Beats != p.Beats && (k > 0 || partIdx > 0) {
						return nil, errors.New("目前只支持单一的 2/4 到 7/4 拍号")
					}
					p.Beats = item.Beats
				}
				tempo := max(item.Tempo, item.Sound.Tempo)
				if !tempoSet && tempo > 0 {
					p.BPM = tempo
					tempoSet = true
				}
				if item.Rehearsal != "" {
					p.Bars[k].Section = item.Rehearsal
				}
				dur := int(math.Round(float64(item.Duration) * music.PPQ / float64(division)))
				if dur < 0 || dur > music.MaxBars*music.PPQ*7 {
					return nil, errors.New("音符时值无效")
				}
				switch item.XMLName.Local {
				case "backup":
					pos = max(0, pos-dur)
				case "forward":
					pos += dur
				case "note":
					if dur <= 0 {
						continue
					}
					if item.Chord != nil {
						pos = prev
					}
					start := pos + k*p.BarTicks()
					prev = pos
					pos += dur
					key := slices.Index(music.Keys, item.Step)
					if key < 0 {
						continue
					}
					pitch := (item.Octave+1)*12 + key + item.Alter
					id := item.Voice + ":" + strconv.Itoa(pitch)
					begin, stop := false, false
					for _, tie := range item.Ties {
						begin = begin || tie.Type == "start"
						stop = stop || tie.Type == "stop"
					}
					idx, ok := tied[id]
					if stop && ok {
						t.Notes[idx].Dur = start + dur - t.Notes[idx].Start
					} else {
						idx = len(t.Notes)
						n := t.NewNote(p, start, dur, pitch, 86)
						n.Lyric = item.Lyric
					}
					if begin {
						tied[id] = idx
					} else {
						delete(tied, id)
					}
				}
			}
		}
		t.Sort()
	}
	if !hasNotes(p) {
		return nil, errors.New("该曲谱没有可识别的音高")
	}
	if lead := p.Lead(); lead != nil {
		lead.Role = "lead"
	}
	p.Fit()
	return p, p.Validate()
}

// USTX 0.10 is YAML. JSON strings provide valid, unambiguous YAML scalars.
func USTX(w io.Writer, p *music.Project) error {
	t := p.Lead()
	if t == nil {
		return errors.New("请先添加旋律")
	}
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	var sb strings.Builder
	fmt.Fprintf(&sb, `name: %s
comment: "Hum Studio"
ustx_version: "0.10"
key: %d
time_signatures:
- bar_position: 0
  beat_per_bar: %d
  beat_unit: 4
tempos:
- position: 0
  bpm: %g
tracks:
- track_name: %s
  singer: ""
  phonemizer: ""
  renderer_settings: {}
  volume: 0
  pan: 0
  mute: false
  solo: false
voice_parts:
- name: %s
  track_no: 0
  position: 0
  duration: %d
  notes:
`, quote(p.Title), p.Key, p.Beats, p.BPM, quote(t.Name), quote(t.Name), p.End())
	last := 0
	for _, n := range t.Notes {
		if n.Start < last {
			return errors.New("USTX 主旋律不能有重叠音符，请先整理为单声部")
		}
		last = n.End()
		lyric := n.Lyric
		if lyric == "" {
			lyric = "a"
		}
		fmt.Fprintf(&sb, `  - position: %d
    duration: %d
    tone: %d
    lyric: %s
    tuning: %d
    pitch:
      data:
      - {x: -25, y: 0, shape: io}
      - {x: 25, y: 0, shape: io}
      snap_first: true
    vibrato: {length: 30, period: 185, depth: %d, in: 10, out: 10, shift: 0, drift: 0}
    phoneme_expressions: []
    phoneme_overrides: []
`, n.Start, n.Dur, n.Pitch, quote(lyric), n.Cents, min(100, n.Vibrato+t.Vibrato)/2)
	}
	sb.WriteString("  curves: []\nwave_parts: []\n")
	_, err := io.WriteString(w, sb.String())
	return err
}

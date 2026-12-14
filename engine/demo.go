package engine

import (
	"humstudio/music"
	"math"
	"slices"
)

// Demo is an original eight-bar score. The reference take is synthesized
// separately from the editable melody, with scoops, drift and breath gaps.
func Demo() *music.Project {
	p := music.Empty("夏夜来信")
	p.BPM = 96
	p.Bars[0].Section = "主歌"
	p.Bars[4].Section = "副歌"
	for i, ch := range []string{"Cmaj7", "Am7", "Fmaj7", "G", "Em7", "Am7", "Fmaj7", "G7"} {
		p.Bars[i].Chord = ch
	}
	lead := p.AddTrack(music.Voice, "主旋律")
	lead.Role = "lead"
	lead.Color = 0
	lead.Gain = .95
	lines := []struct {
		lyric       string
		keys, times []int
	}{
		{"风从海边来", []int{64, 67, 69, 67, 64}, []int{3, 1, 4, 3, 5}},
		{"捎着夏夜的", []int{60, 64, 67, 69, 67}, []int{2, 2, 3, 5, 4}},
		{"一封信", []int{65, 69, 72}, []int{3, 3, 10}},
		{"落在窗台", []int{71, 69, 67, 62}, []int{3, 3, 4, 6}},
		{"听见了星光", []int{67, 71, 72, 71, 67}, []int{3, 1, 4, 3, 5}},
		{"轻轻唱起来", []int{69, 72, 71, 69, 64}, []int{2, 2, 4, 3, 5}},
		{"沿着风的", []int{65, 67, 69, 72}, []int{3, 3, 6, 4}},
		{"方向回家", []int{71, 67, 62, 60}, []int{2, 2, 4, 8}},
	}
	for bar, line := range lines {
		pos := bar * p.BarTicks()
		for i, ch := range []rune(line.lyric) {
			dur := line.times[i] * music.PPQ / 4
			gap := 14
			if i == len(line.keys)-1 {
				gap = 86
			}
			vel := []int{92, 74, 98, 82, 87}[i] + (bar%3)*3
			n := lead.NewNote(p, pos, dur-gap, line.keys[i], vel)
			n.Lyric = string(ch)
			if i > 0 {
				n.Slide = (line.keys[i-1] - n.Pitch) * 8
			}
			if dur >= 480 {
				n.Vibrato = 19
			}
			pos += dur
		}
	}
	addReferenceAndBand(p, lead)
	return p
}

// A distinct synthesized reference, not a microphone recording.
func addReferenceAndBand(p *music.Project, lead *music.Track) {
	mono := DemoHum(p, lead)
	raw := p.AddTrack(music.Audio, "哼唱参考")
	raw.Mute = true
	raw.Color = 1
	take := p.AddTake("夏夜 · 示范哼唱", 1, mono, music.Analyze(mono))
	region := music.Region{TakeID: take.ID, Frames: take.Frames()}
	raw.Regions = []music.Region{region}
	lead.Regions = []music.Region{region}
	p.Arrange([]string{"chords", "bass", "kit"}, 0, len(p.Bars), 1)
	p.Role("chords").Kind = music.EP
	p.Role("chords").Name = "电钢琴"
}

func DemoHum(p *music.Project, t *music.Track) []float32 {
	result := make([]float32, p.Duration())
	var phase float64
	for i, n := range t.Notes {
		start := p.Frames(n.Start)
		dur := min(p.Frames(n.Dur), len(result)-start)
		if dur <= 0 {
			continue
		}
		for j := 0; j < dur; j++ {
			sec := float64(j) / rate
			glide := -.74
			if i > 0 && t.Notes[i-1].Pitch > n.Pitch {
				glide = .68
			}
			pitch := float64(n.Pitch) + glide*math.Exp(-29*sec) + .17*math.Sin(sec*33.4+1.2)*float64(smooth(sec/.12)) + .11*math.Sin(float64(i)*2.3) + .043*math.Sin(sec*79)
			phase += music.Hz(pitch) / rate
			fraction := float64(j) / float64(dur)
			arch := .48 + .40*math.Sin(math.Pi*math.Pow(fraction, .78)) + .11*math.Sin(sec*15+float64(i)*1.21)
			accent := .87 + .13*math.Sin(float64(i)*1.7+.6)
			env := smooth(sec/.042) * smooth(float64(dur-j)/rate/.076) * float32(arch*accent)
			result[start+j] = float32(n.Vel) / 188 * env * (.78*sine.at(phase) + .16*sine.at(phase*2) + .09*sine.at(phase*3) + .03*sine.at(phase*4.004))
		}
	}
	return result
}

// JapaneseDemo fits a kana lyric to the same original melody, one mora per
// note. Rin is a score target; no third-party voice is synthesized here.
func JapaneseDemo() *music.Project {
	p := Demo()
	p.Title = "夏の手紙"
	t := p.Lead()
	t.SingerID = "rin"
	lyrics := "なつのよる うみかぜが きみの てがみを とどけたよ ほしのうた きこえる かえろう"
	if n, err := t.AssignLyrics(lyrics, nil); err != nil || n != len(t.Notes) || len(music.Syllables(lyrics)) != len(t.Notes) {
		panic("Japanese demo is out of sync")
	}
	return p
}

// DuetDemo is an arrangement for two independently editable score targets.
// Six bars of call and response lead to a two-part cadence on C. The guide
// modes help distinguish parts; neither one impersonates a named singer.
func DuetDemo(pair, firstID, secondID string) *music.Project {
	p := JapaneseDemo()
	p.Title += " · " + pair + "对唱谱"
	p.Takes = nil
	p.Tracks = slices.DeleteFunc(p.Tracks, func(t *music.Track) bool { return t.Kind == music.Audio })
	a := p.Lead()
	b := p.AddTrack(music.Voice, "B · 应答")
	p.Tracks = slices.Insert(p.Tracks[:len(p.Tracks)-1], 1, b)
	a.Regions = nil
	a.Name = "A · 领唱"
	a.SingerID, b.SingerID = firstID, secondID
	a.Pan, b.Pan = -.21, .21
	a.Gain, b.Gain = .86, .85
	b.Color, b.Mode = 1, 1
	notes := a.Notes
	a.Notes = nil
	high := []int{65, 67, 69, 72, 71, 67, 65, 64}
	low := []int{60, 64, 65, 69, 67, 64, 62, 60}
	k := 0
	for _, n := range notes {
		switch n.Start / p.BarTicks() {
		case 0, 1, 4:
			a.Notes = append(a.Notes, n)
		case 2, 3, 5:
			b.Notes = append(b.Notes, n)
		default:
			n.Pitch, n.Slide = high[k], 0
			a.Notes = append(a.Notes, n)
			n.ID, n.Pitch, n.Vel = p.ID(), low[k], n.Vel-10
			b.Notes = append(b.Notes, n)
			k++
		}
	}
	p.Bars[0].Section = "领唱"
	p.Bars[2].Section = "应答"
	p.Bars[4].Section = "副歌 · 轮唱"
	p.Bars[6].Section = "二声部"
	p.Bars[7].Chord = "Cmaj7"
	p.Arrange([]string{"chords", "bass", "kit"}, 0, len(p.Bars), 1)
	return p
}

// ShortDemo is a complete 5-7-5 phrase within VoiSona's ten-second trial.
// It is a score for IA, not an audio recording made with the IA library.
func ShortDemo() *music.Project {
	p := music.Empty("夏の夜")
	p.BPM = 96
	p.Bars = []music.Bar{
		{Section: "夏夜俳句", Chord: "Cmaj7"}, {Chord: "Fmaj7"}, {Chord: "G7"}, {Chord: "C"},
	}
	t := p.AddTrack(music.Voice, "主旋律")
	t.Role, t.SingerID, t.Gain = "lead", "ia", .95
	keys := []int{64, 67, 69, 67, 64, 65, 67, 69, 72, 69, 71, 67, 64, 67, 64, 62, 60}
	eighths := []int{1, 1, 2, 1, 3, 1, 1, 2, 2, 2, 2, 4, 2, 2, 1, 1, 4}
	pos := 0
	for i, k := range keys {
		length := eighths[i] * music.PPQ / 2
		gap := 12
		if i == 4 || i == 11 || i == 16 {
			gap = 92
		}
		n := t.NewNote(p, pos, length-gap, k, 77+eighths[i]*5)
		if length >= music.PPQ {
			n.Vibrato = 20
		}
		pos += length
	}
	if n, err := t.AssignLyrics("なつのよる うみにひびくよ きみのうた", nil); err != nil || n != len(t.Notes) || pos != p.End() {
		panic("short demo is out of sync")
	}
	addReferenceAndBand(p, t)
	return p
}

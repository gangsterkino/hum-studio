package music

import (
	"errors"
	"math"
	"slices"
	"strings"
)

var ChordTypes = []string{"", "m", "7", "maj7", "m7", "sus2", "sus4", "dim", "m7b5", "6", "add9"}
var intervals = map[string][]int{
	"": {0, 4, 7}, "m": {0, 3, 7}, "7": {0, 4, 7, 10}, "maj7": {0, 4, 7, 11}, "m7": {0, 3, 7, 10},
	"sus2": {0, 2, 7}, "sus4": {0, 5, 7}, "dim": {0, 3, 6}, "m7b5": {0, 3, 6, 10}, "6": {0, 4, 7, 9}, "add9": {0, 4, 7, 14},
}

func ChordParts(s string) (root int, quality string, ok bool) {
	if s == "" {
		return
	}
	k := 1
	if len(s) > 1 && s[1] == '#' {
		k++
	}
	root = slices.Index(Keys, s[:k])
	quality = s[k:]
	return root, quality, root >= 0 && intervals[quality] != nil
}
func Voicing(b Bar) []int {
	root, q, ok := ChordParts(b.Chord)
	if !ok {
		return nil
	}
	base := 48 + root
	if base < 53 {
		base += 12
	}
	v := slices.Clone(intervals[q])
	for i := range v {
		v[i] += base
	}
	for i := 0; i < b.Inversion; i++ {
		v = append(v[1:], v[0]+12)
	}
	return v
}
func (p *Project) Scale() []int {
	if p.Minor {
		return []int{0, 2, 3, 5, 7, 8, 10}
	}
	return []int{0, 2, 4, 5, 7, 9, 11}
}
func (p *Project) Diatonic(pitch int) bool { return slices.Contains(p.Scale(), (pitch-p.Key+120)%12) }
func (p *Project) Nearest(pitch float64) int {
	n := int(math.Round(pitch))
	if p.Diatonic(n) {
		return n
	}
	if pitch < float64(n) {
		return max(0, n-1)
	}
	return min(127, n+1)
}
func (p *Project) Third(pitch int) int {
	for i := 3; i <= 5; i++ {
		if p.Diatonic(pitch + i) {
			return min(127, pitch+i)
		}
	}
	return min(pitch+4, 127)
}
func (p *Project) DiatonicChord(degree, style int) string {
	idx := (degree + 7) % 7
	root := (p.Key + p.Scale()[idx]) % 12
	qualities := []string{"", "m", "m", "", "", "m", "dim"}
	if style == 2 {
		qualities = []string{"maj7", "m7", "m7", "maj7", "7", "m7", "m7b5"}
	}
	if p.Minor {
		idx = (idx + 5) % 7
	}
	return Keys[root] + qualities[idx]
}

var Styles = []string{"流行", "抒情", "爵士"}
var Patterns = []string{"柱式和弦", "分解和弦", "切分律动"}

// Suggest uses dynamic programming over diatonic chords. Sustained and accented
// melody notes count more; a cadence bonus and style-specific transitions
// discourage both random one-bar changes and an unbroken single chord.
func (p *Project) Suggest(lead *Track, style int) []string {
	bars := len(p.Bars)
	templates := [][]int{{0, 4, 5, 3, 0, 3, 4, 0}, {5, 3, 0, 4, 1, 5, 3, 4}, {1, 4, 0, 5, 3, 1, 4, 0}}
	if p.Minor {
		templates = [][]int{{0, 5, 2, 6, 0, 3, 4, 0}, {5, 6, 0, 2, 3, 4, 5, 6}, {3, 6, 2, 5, 1, 4, 0, 0}}
	}
	prior := templates[style]
	obs := make([][12]float64, bars)
	if lead != nil {
		for _, n := range lead.Notes {
			for k := n.Start / p.BarTicks(); k < bars && k*p.BarTicks() < n.End(); k++ {
				l := k * p.BarTicks()
				dur := min(n.End(), l+p.BarTicks()) - max(l, n.Start)
				gain := 1.
				if n.Start%p.BarTicks() < PPQ/4 {
					gain = 1.6
				}
				obs[k][n.Pitch%12] += float64(dur) / float64(PPQ) * gain
			}
		}
	}
	dp := make([][7]float64, bars)
	prev := make([][7]int, bars)
	get := func(i, d int) string {
		b := p.Bars[i]
		if b.Locked && b.Chord != "" {
			return b.Chord
		}
		return p.DiatonicChord(d, style)
	}
	for i := 0; i < bars; i++ {
		for d := range 7 {
			root, q, _ := ChordParts(get(i, d))
			score := 0.
			for key, w := range obs[i] {
				delta := (key - root + 12) % 12
				switch {
				case delta == 0:
					score += 1.5 * w
				case slices.Contains(intervals[q], delta):
					score += 1.24 * w
				case delta == 1 || delta == 6:
					score -= .9 * w
				case delta == 2 || delta == 9:
					score += .27 * w
				}
			}
			if d == prior[i%8] {
				score += 1.38
			}
			if q == "dim" || q == "m7b5" {
				score -= 1.35
			}
			if i == 0 {
				dp[i][d] = score
				continue
			}
			best := -math.MaxFloat64
			for old := range 7 {
				r, _, _ := ChordParts(get(i-1, old))
				w := dp[i-1][old]
				switch (root - r + 12) % 12 {
				case 0:
					w -= 1.8
				case 5:
					w += .82
				case 2, 7, 9:
					w += .45
				case 3, 4, 8:
					w += .2
				}
				if w > best {
					best = w
					prev[i][d] = old
				}
			}
			dp[i][d] = score + best
		}
	}
	result := make([]string, bars)
	d := slices.Index(dp[bars-1][:], slices.Max(dp[bars-1][:]))
	for i := bars - 1; i >= 0; i-- {
		result[i] = get(i, d)
		d = prev[i][d]
	}
	return result
}
func (p *Project) SetChords(lead *Track, style, from, to int) {
	progression := p.Suggest(lead, style)
	for i := from; i < to; i++ {
		if !p.Bars[i].Locked {
			p.Bars[i].Chord = progression[i]
			p.Bars[i].Inversion = 0
		}
	}
}

var RoleKinds = map[string]string{"chords": Piano, "bass": Bass, "kit": Drums, "pad": Strings, "guitar": Guitar}
var RoleNames = map[string]string{"chords": "钢琴伴奏", "bass": "电贝斯", "kit": "节奏鼓组", "pad": "弦乐铺底", "guitar": "木吉他"}

func (p *Project) Role(role string) *Track {
	for _, t := range p.Tracks {
		if t.Role == role {
			return t
		}
	}
	return nil
}

// Arrange only replaces generated parts in [from,to). A hand-written track
// with the same instrument isn't an accompaniment target.
func (p *Project) Arrange(roles []string, from, to, pattern int) int {
	changed := 0
	start, end := from*p.BarTicks(), to*p.BarTicks()
	for _, role := range roles {
		t := p.Role(role)
		if t == nil {
			if len(p.Tracks) >= MaxTracks {
				continue
			}
			t = p.AddTrack(RoleKinds[role], RoleNames[role])
			t.Role = role
			switch role {
			case "chords":
				t.Gain = .64
				t.Pan = -.18
				t.Reverb = .23
				t.Color = 2
			case "bass":
				t.Gain = .73
				t.Color = 3
			case "kit":
				t.Gain = .71
				t.Color = 4
			case "pad":
				t.Gain = .38
				t.Pan = .25
				t.Reverb = .32
				t.Color = 5
			case "guitar":
				t.Gain = .59
				t.Pan = .2
				t.Color = 6
			}
		}
		if t.Locked {
			continue
		}
		locked := map[int]bool{}
		t.Notes = slices.DeleteFunc(t.Notes, func(n Note) bool {
			if n.Locked || t.LyricsLocked && n.Lyric != "" {
				locked[n.Start/p.BarTicks()] = true
				return false
			}
			return n.Start >= start && n.Start < end
		})
		for i := from; i < to; i++ {
			bar := p.Bars[i]
			v := Voicing(bar)
			if len(v) == 0 {
				v = Voicing(Bar{Chord: p.DiatonicChord(0, 0)})
			}
			pos := i * p.BarTicks()
			add := func(offset, dur, pitch, vel int) {
				if offset >= p.BarTicks() {
					return
				}
				if locked[i] {
					for _, n := range t.Notes {
						if (n.Locked || t.LyricsLocked && n.Lyric != "") && n.Pitch == pitch && n.Start < pos+offset+dur && n.End() > pos+offset {
							return
						}
					}
				}
				t.NewNote(p, pos+offset, min(dur, p.BarTicks()-offset), pitch, vel)
			}
			boost := 0
			section, _ := p.SectionAt(i)
			if strings.Contains(p.Bars[section].Section, "副歌") {
				boost = 9
			}
			switch role {
			case "guitar", "chords", "pad":
				if role == "pad" {
					for _, key := range v {
						add(0, p.BarTicks()-14, key+12, 49+boost)
					}
					continue
				}
				switch pattern {
				case 0:
					for j, k := range v {
						add(6*j, p.BarTicks()-60, k, 76+boost-j*4)
					}
				case 1:
					arp := []int{0, 2, 1, len(v) - 1, 0, 1, 2, 1}
					for j := range p.Beats * 2 {
						key := v[arp[j%8]]
						if j%8 == 3 {
							key = v[0] + 12
						}
						add(j*PPQ/2, PPQ*3/4, key, 74+boost-(j%2)*14+(j%3)*2)
					}
				case 2:
					for j, beat := range []int{0, 3, 5, 7, 9, 11, 13} {
						for a, key := range v {
							add(beat*PPQ/2+a*8, PPQ/2-36, key, 68+boost-(j%2)*12)
						}
					}
				}
			case "bass":
				root := v[0]%12 + 36
				if root > 44 {
					root -= 12
				}
				add(0, PPQ+PPQ/3, root, 92+boost)
				if pattern != 0 {
					add(PPQ*3/2, PPQ/3, root+7, 61+boost)
				}
				add(2*PPQ, PPQ*3/4, root, 81+boost)
				if pattern == 2 || i%2 == 1 || boost > 0 {
					add(p.BarTicks()-PPQ/2, PPQ/3, root+12, 64+boost)
				}
			case "kit":
				for step := range 2 * p.Beats {
					tick := step * PPQ / 2
					if step%4 == 0 || step == 3 && i%2 == 1 || step == 5 && boost > 0 {
						add(tick, PPQ/3, 36, 95+boost)
					}
					if step%4 == 2 {
						add(tick, PPQ/3, 38, 79+boost)
					}
					hat := 42
					if step == 2*p.Beats-1 && i%2 == 1 {
						hat = 46
					}
					if step%2 == 0 || pattern != 0 {
						add(tick, PPQ/4, hat, 53+boost-(step%2)*16)
					}
					if pattern == 2 && step%4 == 2 {
						add(tick+PPQ/4, PPQ/5, 42, 31)
					}
				}
			}
		}
		t.Sort()
		changed++
	}
	return changed
}
func (p *Project) Harmony(source *Track, interval int, from, to int) (*Track, error) {
	if source.Kind == Audio || source.Kind == Drums || len(source.Notes) == 0 {
		return nil, errors.New("先选一条有旋律的音轨")
	}
	if len(p.Tracks) >= MaxTracks {
		return nil, errors.New("当前已达到 48 轨")
	}
	notes := []Note{}
	for _, n := range source.Notes {
		if n.Start < from || n.Start >= to {
			continue
		}
		n.ID = p.ID()
		n.Locked = false
		n.Bend = slices.Clone(n.Bend)
		if interval == 3 {
			n.Pitch = p.Third(n.Pitch)
		} else {
			n.Pitch = clamp(n.Pitch+interval, 0, 127)
		}
		notes = append(notes, n)
	}
	if len(notes) == 0 {
		return nil, errors.New("范围里没有音符")
	}
	t := p.AddTrack(source.Kind, map[int]string{12: "高八度和声", -12: "低八度和声", 3: "三度和声"}[interval])
	t.Mode = source.Mode
	t.SingerID = source.SingerID
	t.Gain = source.Gain * .58
	t.Pan = .3
	t.Reverb = .27
	t.Notes = notes
	return t, nil
}

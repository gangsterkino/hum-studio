package music

import (
	"errors"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Split preserves the pitch contour on each side of the cut.
func (t *Track) Split(p *Project, id, at int) int {
	n := t.Note(id)
	if n == nil || n.Locked || t.Locked || at < n.Start+MinDuration || at > n.End()-MinDuration {
		return 0
	}
	b := *n
	b.ID = p.ID()
	b.Start = at
	b.Dur = n.End() - at
	b.Lyric = ""
	b.Phoneme = ""
	b.Slide = 0
	if len(n.Bend) > 0 {
		k := int(math.Round(float64(len(n.Bend)-1) * float64(at-n.Start) / float64(n.Dur)))
		b.Bend = slices.Clone(n.Bend[k:])
		n.Bend = slices.Clone(n.Bend[:k+1])
	}
	n.Dur = at - n.Start
	t.Notes = append(t.Notes, b)
	t.Sort()
	return b.ID
}
func (t *Track) Merge(selected map[int]bool) (int, error) {
	if t.Locked || t.LyricsLocked {
		return 0, errors.New("请先解除轨道或歌词锁定")
	}
	t.Sort()
	var first *Note
	end := 0
	count := 0
	for i, n := range t.Notes {
		if !selected[n.ID] {
			continue
		}
		if n.Locked {
			return 0, errors.New("选区里有锁定的音符")
		}
		if first == nil {
			first = &t.Notes[i]
		}
		count++
		end = max(end, n.End())
	}
	if count < 2 {
		return 0, errors.New("按住 Shift 选择两个或更多音符")
	}
	id := first.ID
	first.Dur = end - first.Start
	first.Bend = nil
	t.Notes = slices.DeleteFunc(t.Notes, func(n Note) bool { return n.ID != id && selected[n.ID] })
	return id, nil
}

// Split Han by character, kana by mora (small vowels/yōon stay attached)
// and Romanized or English text by whitespace.
func Syllables(text string) []string {
	var out []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || r == 'ー':
			flush()
			if strings.ContainsRune("ゃゅょぁぃぅぇぉゎャュョァィゥェォヮ", r) && len(out) > 0 {
				prev := []rune(out[len(out)-1])
				if len(prev) > 0 && (unicode.Is(unicode.Hiragana, prev[0]) || unicode.Is(unicode.Katakana, prev[0])) {
					out[len(out)-1] += string(r)
					continue
				}
			}
			out = append(out, string(r))
		case unicode.Is(unicode.Han, r) || r == '-' || r == '~':
			flush()
			out = append(out, string(r))
		case unicode.IsSpace(r) || unicode.IsPunct(r):
			flush()
		default:
			word.WriteRune(r)
		}
	}
	flush()
	return out
}
func (t *Track) AssignLyrics(text string, selected map[int]bool) (int, error) {
	if t.Locked || t.LyricsLocked {
		return 0, errors.New("此轨或歌词已锁定")
	}
	t.Sort()
	words := Syllables(text)
	targets := []int{}
	for i, n := range t.Notes {
		if !n.Locked && (len(selected) == 0 || selected[n.ID]) {
			targets = append(targets, i)
		}
	}
	if len(targets) == 0 {
		return 0, errors.New("还没有可填词的音符")
	}
	if len(words) > len(targets) {
		return 0, errors.New("歌词比可用音符多，请缩短歌词或扩大选区")
	}
	for k, i := range targets {
		lyric := ""
		if k < len(words) && words[k] != "-" && words[k] != "~" {
			lyric = words[k]
		}
		if t.Notes[i].Lyric != lyric {
			t.Notes[i].Phoneme = ""
		}
		t.Notes[i].Lyric = lyric
	}
	return len(words), nil
}

// ChangeSection remaps complete time spans instead of moving only MIDI notes.
// Audio excerpts stay in the project as references to the same take.
func (p *Project) ChangeSection(at int, op string) error {
	a, b := p.SectionAt(at)
	type span struct{ l, r int }
	n := len(p.Bars)
	var spans []span
	switch op {
	case "copy":
		spans = []span{{0, b}, {a, b}, {b, n}}
	case "remove":
		if a == 0 && b == n {
			return errors.New("至少保留一个段落")
		}
		spans = []span{{0, a}, {b, n}}
	case "left":
		if a == 0 {
			return errors.New("已经是第一段")
		}
		c, _ := p.SectionAt(a - 1)
		spans = []span{{0, c}, {a, b}, {c, a}, {b, n}}
	case "right":
		if b == n {
			return errors.New("已经是最后一段")
		}
		_, d := p.SectionAt(b)
		spans = []span{{0, a}, {b, d}, {a, b}, {d, n}}
	case "extend":
		spans = []span{{0, b}, {-1, 0}, {b, n}}
	default:
		return errors.New("未知段落操作")
	}
	var bars []Bar
	for _, g := range spans {
		if g.l < 0 {
			bars = append(bars, Bar{Chord: p.Bars[b-1].Chord})
		} else {
			bars = append(bars, p.Bars[g.l:g.r]...)
		}
	}
	if len(bars) > MaxBars || p.Frames(len(bars)*p.BarTicks()) > MaxTakeFrames {
		return errors.New("工程长度达到上限")
	}
	for _, t := range p.Tracks {
		if t.Locked || t.LyricsLocked || slices.ContainsFunc(t.Notes, func(n Note) bool { return n.Locked }) {
			return errors.New("移动整段需要先解除音轨、歌词和音符锁定")
		}
	}
	for _, t := range p.Tracks {
		var notes []Note
		var regs []Region
		pos := 0
		for _, g := range spans {
			if g.l < 0 {
				pos += p.BarTicks()
				continue
			}
			lo, hi := g.l*p.BarTicks(), g.r*p.BarTicks()
			for _, v := range t.Notes {
				if v.Start < lo || v.Start >= hi {
					continue
				}
				v.ID = p.ID()
				v.Dur = min(v.Dur, hi-v.Start)
				v.Start += pos - lo
				v.Bend = slices.Clone(v.Bend)
				notes = append(notes, v)
			}
			for _, r := range t.Regions {
				off := max(0, p.Frames(lo-r.Start))
				end := min(r.Frames, p.Frames(hi-r.Start))
				if end <= off {
					continue
				}
				r.Offset += off
				r.Frames = end - off
				r.Start = pos + max(0, r.Start-lo)
				regs = append(regs, r)
			}
			pos += hi - lo
		}
		t.Notes = notes
		t.Regions = regs
		t.Sort()
	}
	p.Bars = bars
	return nil
}

// Assist interprets a deliberately small set of local musical intents.
// It edits a draft, never the active project. A caller decides whether to commit.
func (p *Project) Assist(text string, current int, selected map[int]bool, lo, hi int) (string, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	t := p.Track(current)
	if t == nil {
		return "", errors.New("请选择音轨")
	}
	has := func(keys ...string) bool {
		for _, k := range keys {
			if strings.Contains(text, k) {
				return true
			}
		}
		return false
	}
	if has("副歌") {
		found := false
		for i, b := range p.Bars {
			if strings.Contains(b.Section, "副歌") {
				lo, hi = p.SectionAt(i)
				found = true
				break
			}
		}
		if !found {
			return "", errors.New("先在段落轨标记副歌")
		}
	}
	lead := p.Lead()
	if t.Role == "" && t.Kind != Drums && len(t.Notes) > 0 {
		lead = t
	}
	if has("保留鼓组", "保留鼓", "鼓组不变", "锁定鼓") {
		p.SetChords(lead, 1, lo, hi)
		if p.Arrange([]string{"chords", "bass", "pad"}, lo, hi, 1) == 0 {
			return "", errors.New("伴奏轨已锁定或已达到轨道上限")
		}
		return "保留鼓组与旋律，重配钢琴、贝斯及弦乐", nil
	}
	if has("八小节", "8小节", "间奏") {
		if len(p.Bars)+8 > MaxBars {
			return "", errors.New("无法追加 8 小节")
		}
		lo = len(p.Bars)
		hi = lo + 8
		p.EnsureBars(hi)
		p.Bars[lo].Section = "间奏"
		p.SetChords(lead, 1, lo, hi)
		p.Arrange([]string{"chords", "bass", "kit", "pad"}, lo, hi, 1)
		return "在末尾写入 8 小节间奏", nil
	}
	if has("和声", "八度") {
		interval := 3
		if has("低八度") {
			interval = -12
		} else if has("高八度") {
			interval = 12
		}
		h, err := p.Harmony(t, interval, lo*p.BarTicks(), hi*p.BarTicks())
		if err != nil {
			return "", err
		}
		if len(selected) > 0 {
			times := map[int]bool{}
			for _, n := range t.Notes {
				if selected[n.ID] {
					times[n.Start] = true
				}
			}
			h.Notes = slices.DeleteFunc(h.Notes, func(n Note) bool { return !times[n.Start] })
			if len(h.Notes) == 0 {
				return "", errors.New("选区没有旋律")
			}
		}
		return "新增" + h.Name + "，保留原轨", nil
	}
	if has("爵士", "jazz", "流行", "抒情", "伴奏", "编曲", "配器") {
		style := 0
		pattern := 0
		if has("抒情") {
			style = 1
			pattern = 1
		}
		if has("爵士", "jazz") {
			style = 2
			pattern = 2
		}
		if has("分解") {
			pattern = 1
		}
		p.SetChords(lead, style, lo, hi)
		if p.Arrange([]string{"chords", "bass", "kit"}, lo, hi, pattern) == 0 {
			return "", errors.New("没有可编辑的伴奏轨")
		}
		return Styles[style] + "和弦 · " + Patterns[pattern] + "、贝斯和鼓组", nil
	}
	role := ""
	switch {
	case has("弦乐", "小提琴"):
		role = "pad"
	case has("吉他"):
		role = "guitar"
	case has("钢琴", "分解", "单调"):
		role = "chords"
	case has("贝斯", "bass"):
		role = "bass"
	case has("鼓点", "鼓组", "鼓机"):
		role = "kit"
	}
	if role != "" {
		if p.Bars[lo].Chord == "" {
			p.SetChords(lead, 0, lo, hi)
		}
		pattern := 1
		if has("切分", "律动", "不要跟", "单调") {
			pattern = 2
		}
		if p.Arrange([]string{role}, lo, hi, pattern) == 0 {
			return "", errors.New("目标轨已锁定或已达到轨道上限")
		}
		return "写入" + RoleNames[role] + "，其他声部不变", nil
	}
	if has("爆发", "有力", "更强", "力度", "轻柔", "轻点", "柔和", "生硬", "自然", "气声", "颤音") {
		explosive := has("爆发", "有力", "更强")
		count := 0
		for _, u := range p.Tracks {
			if u.Locked || u.Kind == Audio || u.ID != current && (!explosive || len(selected) > 0) {
				continue
			}
			for i, n := range u.Notes {
				if n.Locked || n.Start < lo*p.BarTicks() || n.Start >= hi*p.BarTicks() || len(selected) > 0 && !selected[n.ID] {
					continue
				}
				switch {
				case has("生硬", "气声", "自然", "颤音"):
					n.Vibrato = 26
					n.Slide = -37
					n.Breath = 22
					n.Vel = max(25, n.Vel-6)
				case has("轻柔", "轻点", "柔和"):
					n.Vel = max(1, n.Vel-17)
				default:
					n.Vel = min(127, n.Vel+17)
				}
				u.Notes[i] = n
				count++
			}
		}
		if count == 0 {
			return "", errors.New("范围内没有可修改的音符")
		}
		if explosive && len(selected) == 0 {
			p.Arrange([]string{"pad", "kit"}, lo, hi, 2)
		}
		return "调整选区的力度与演奏表现", nil
	}
	return "", errors.New("暂不支持这个指令。试试「加一段小提琴」「改成爵士」「唱得自然些」")
}

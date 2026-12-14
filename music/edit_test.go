package music

import (
	"reflect"
	"slices"
	"testing"
)

func TestSyllablesAndLocks(t *testing.T) {
	got := Syllables("風のきょく キャット・コーヒー，阿雲 xiang yang -")
	want := []string{"風", "の", "きょ", "く", "キャ", "ッ", "ト", "コ", "ー", "ヒ", "ー", "阿", "雲", "xiang", "yang", "-"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	p := New()
	lead := p.Tracks[0]
	for i := range 4 {
		n := lead.NewNote(p, i*PPQ, PPQ, 60+i, 90)
		n.Lyric = "旧"
		n.Phoneme = "jiu"
		n.Locked = i == 1
	}
	sel := map[int]bool{lead.Notes[0].ID: true, lead.Notes[1].ID: true, lead.Notes[2].ID: true}
	if _, err := lead.AssignLyrics("新的词", sel); err == nil {
		t.Fatal("should reject too many words before changing anything")
	}
	if lead.Notes[0].Lyric != "旧" {
		t.Fatal("partial edit")
	}
	if n, err := lead.AssignLyrics("夏きょ", sel); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	for i, word := range []string{"夏", "旧", "きょ", "旧"} {
		if lead.Notes[i].Lyric != word || (lead.Notes[i].Phoneme == "jiu") != (word == "旧") {
			t.Fatal(lead.Notes)
		}
	}
	lead.LyricsLocked = true
	if _, err := lead.AssignLyrics("改", nil); err == nil {
		t.Fatal("ignored locked lyrics")
	}
}

func TestArrangeProtectedMaterial(t *testing.T) {
	p := New()
	lead := p.Tracks[0]
	for i := range 8 {
		lead.NewNote(p, i*p.BarTicks(), PPQ, 60+i, 90)
	}
	p.Bars[4].Section = "副歌"
	p.Bars[5] = Bar{Chord: "Fmaj7", Inversion: 2, Locked: true}
	p.SetChords(lead, 0, 0, len(p.Bars))
	p.Arrange([]string{"chords", "kit", "bass"}, 0, len(p.Bars), 1)
	c := p.Role("chords")
	c.Notes[len(c.Notes)-2].Locked = true
	protected := c.Notes[len(c.Notes)-2]
	p.Role("kit").Locked = true
	before := p.Clone()
	if _, err := p.Assist("旋律不变，副歌改成爵士", lead.ID, nil, 0, 8); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Role("kit"), before.Role("kit")) || !reflect.DeepEqual(lead, before.Lead()) || p.Bars[5] != before.Bars[5] {
		t.Fatal("lock/scope")
	}
	if !reflect.DeepEqual(*c.Note(protected.ID), protected) {
		t.Fatal("lost note")
	}
	if !reflect.DeepEqual(c.Notes[:32], before.Role("chords").Notes[:32]) || len(c.Notes) <= len(before.Role("chords").Notes) {
		t.Fatal("bad section")
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := p.ChangeSection(4, "remove"); err == nil {
		t.Fatal("destructive edit bypassed lock")
	}
}

func TestCopyMoveSectionWithRecording(t *testing.T) {
	p := New()
	p.BPM = 96
	p.Bars[4].Section = "副歌"
	lead := p.Tracks[0]
	lead.NewNote(p, 0, 2*PPQ, 60, 87).Lyric = "词"
	lead.NewNote(p, p.End()/2, PPQ, 69, 87)
	take := p.AddTake("单声道", 1, make([]float32, p.Duration()), nil)
	lead.Regions = []Region{{TakeID: take.ID, Frames: take.Frames()}}
	for _, op := range []string{"right", "copy", "extend", "remove"} {
		q := p.Clone()
		if err := q.ChangeSection(0, op); err != nil {
			t.Fatal(err)
		}
		if err := q.Validate(); err != nil {
			t.Fatalf("%s %v", op, err)
		}
		if len(q.Takes) != 1 || q.Takes[0] != take {
			t.Fatal("duplicated recorded audio")
		}
		v := q.Lead()
		if op == "right" && (v.Notes[0].Pitch != 69 || v.Notes[1].Lyric != "词" || v.Regions[0].Offset != p.Duration()/2) {
			t.Fatal("move")
		}
		if op == "copy" && (len(q.Bars) != 12 || len(v.Notes) != 3 || v.Notes[1].Lyric != "词" || v.Regions[1].Offset != 0) {
			t.Fatal("copy")
		}
		if op == "extend" && (len(q.Bars) != 9 || v.Notes[1].Start != 5*p.BarTicks() || v.Regions[1].Start != 5*p.BarTicks()) {
			t.Fatal("extend")
		}
		if op == "remove" && (len(q.Bars) != 4 || v.Notes[0].Pitch != 69 || v.Regions[0].Offset != p.Duration()/2) {
			t.Fatal("remove")
		}
	}
}

func TestMinorHarmonies(t *testing.T) {
	p := New()
	p.Minor = true
	p.Key = 9
	for degree, want := range []string{"Am", "Bdim", "C", "Dm", "Em", "F", "G"} {
		if ch := p.DiatonicChord(degree, 0); ch != want {
			t.Fatal(degree, ch)
		}
	}
	if p.Third(69) != 72 || p.Third(72) != 76 {
		t.Fatal("third")
	}
	lead := p.Tracks[0]
	lead.Kind = Voice
	lead.SingerID = "len"
	n := lead.NewNote(p, PPQ, PPQ, 69, 92)
	n.Bend = []int{-8, 0, 8}
	next, err := p.Harmony(lead, 3, 0, p.End())
	if err != nil || next.Notes[0].Pitch != 72 || next.SingerID != "len" {
		t.Fatal(next, err)
	}
	next.Notes[0].Bend[0] = 9
	if n.Bend[0] != -8 {
		t.Fatal("shared bend")
	}
}

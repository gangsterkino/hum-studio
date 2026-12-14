package desk

import (
	"testing"
	"time"

	"humstudio/singers"
	"humstudio/storage"
)

func TestDuetTargets(t *testing.T) {
	d, v := editor(t, 1340, 850)
	defer v.Close()
	click(t, d, v, "voices")
	click(t, d, v, "voice:miku")
	click(t, d, v, "voice-trial")
	click(t, d, v, "voice-v6")
	if urls := v.OpenedURLs(); len(urls) != 2 || urls[0] != "https://sonicwire.com/product/C7313" || urls[1] != "https://sonicwire.com/product/C9520" {
		t.Fatal(urls)
	}
	savePNG(t, v, "nt-options")
	for j, pair := range singers.Duets {
		if j != 0 {
			click(t, d, v, "voices")
		}
		click(t, d, v, "voice:"+pair.Second)
		savePNG(t, v, "pair-"+pair.First)
		click(t, d, v, "voice-duet")
		v.Advance(time.Second * 3)
		if d.room != nil || d.track().SingerID != pair.Second || !d.hasAudibleGuide() || d.hasAudibleLocal() || d.dirty() {
			t.Fatal("duet selected")
		}
		p := d.project
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		if p.Tracks[0].SingerID != pair.First || p.Tracks[1].SingerID != pair.Second || len(p.Takes) != 0 {
			t.Fatal("must have two distinct score targets without any external recording")
		}
		for i, tgt := range []string{pair.First, pair.Second} {
			lead := p.Tracks[i]
			only, singer, err := storage.SoloScore(p, lead.ID, false)
			if err != nil || singer.ID != tgt || len(only.Tracks) != 1 || len(only.Tracks[0].Notes) != []int{23, 20}[i] {
				t.Fatal("solo", tgt, err)
			}
		}
		for k := range 8 {
			left := p.Tracks[0].Notes[15+k]
			right := p.Tracks[1].Notes[12+k]
			if left.Lyric != right.Lyric || left.Start != right.Start || left.End() != right.End() || left.Pitch <= right.Pitch {
				t.Fatal("duet cadence")
			}
		}
		savePNG(t, v, "duet-"+pair.First)
	}
}

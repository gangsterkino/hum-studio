package storage

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
)

func TestSoloForEachSinger(t *testing.T) {
	p := engine.Demo()
	jp := engine.JapaneseDemo()
	for _, v := range singers.Catalog {
		project := p
		if v.Language != "中文" {
			project = jp
		}
		lead := project.Lead()
		lead.SingerID = v.ID
		unmodified := project.Clone()
		score, target, err := SoloScore(project, lead.ID, false)
		if err != nil || v.ID != target.ID {
			t.Fatal(v.Name, err)
		}
		if len(score.Tracks) != 1 || len(score.Takes) != 0 || len(score.Tracks[0].Regions) != 0 {
			t.Fatal("not isolated")
		}
		if !reflect.DeepEqual(project, unmodified) {
			t.Fatal("edited source")
		}
		var b bytes.Buffer
		if err := MIDI(&b, score); err != nil {
			t.Fatal(err)
		}
		q, err := ReadMIDI(&b, "sing")
		if err != nil || len(q.Tracks) != 1 || q.BPM != project.BPM || q.Beats != project.Beats || len(q.Lead().Notes) != len(lead.Notes) {
			t.Fatal(v.Name, err)
		}
		for i, n := range q.Lead().Notes {
			src := lead.Notes[i]
			if n.Lyric != src.Lyric || n.Start != src.Start || n.Pitch != src.Pitch || n.Dur != src.Dur || n.Vel != src.Vel {
				t.Fatal(v.Name, n, src)
			}
		}
		t.Log(v.Name, len(q.Lead().Notes), q.Lead().Notes[0].Lyric)
	}
}
func TestSingerKitAndReturn(t *testing.T) {
	p := engine.Demo()
	src := p.Lead()
	src.SingerID = "stardust"
	src.Notes[0].Bend = []int{-13, 0, 13}
	id := src.ID
	src.Solo = true
	kit := filepath.Join(t.TempDir(), "星尘.zip")
	var progress float64
	err := ExportVocal(t.Context(), kit, "zip", p, id, false, func(x float64) { progress = x })
	if err != nil || progress != 1 {
		t.Fatal(err, progress)
	}
	z, err := zip.OpenReader(kit)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var pcm []float32
	for _, file := range []string{"Vocal.mid", "Vocal.svp", "Vocal.musicxml", "Lyrics.lrc", "Lyrics.txt", "Backing.wav", "使用说明.txt"} {
		f, err := z.Open(file)
		if err != nil {
			t.Fatal(file, err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil || len(data) < 32 {
			t.Fatal(file, err)
		}
		switch file {
		case "Vocal.svp":
			var doc struct {
				Version int
				Tracks  []struct {
					MainGroup struct {
						UUID  string
						Notes []struct {
							Onset, Duration int
							Lyrics          string
						}
					}
					MainRef struct{ GroupID string }
				}
			}
			if data[len(data)-1] != 0 {
				t.Fatal("SVP 1.x expects a final NUL")
			}
			if err := json.Unmarshal(data[:len(data)-1], &doc); err != nil {
				t.Fatal(err)
			}
			if doc.Version != 126 || len(doc.Tracks) != 1 || doc.Tracks[0].MainRef.GroupID == "" || doc.Tracks[0].MainRef.GroupID != doc.Tracks[0].MainGroup.UUID {
				t.Fatal("reference")
			}
			for i, n := range doc.Tracks[0].MainGroup.Notes {
				ref := src.Notes[i]
				if n.Lyrics != ref.Lyric || n.Onset != ref.Start*1470000 || n.Duration != ref.Dur*1470000 {
					t.Fatal(n)
				}
			}
		case "Lyrics.txt":
			if len(strings.Fields(string(data))) != 35 {
				t.Fatal("lyric count")
			}
		case "Backing.wav":
			if len(data) != 44+p.Duration()*4 {
				t.Fatal("length")
			}
			path := filepath.Join(t.TempDir(), "back.wav")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			ch, decoded, err := engine.LoadAudio(path)
			if err != nil || ch != 2 {
				t.Fatal(err)
			}
			pcm = decoded
			// The existing lead was set to solo; a backing-only render must still
			// contain the other instruments and must not contain the guide.
			ref := p.Clone()
			ref.Track(id).Solo = false
			ref.Track(id).Mute = true
			stream := engine.NewStream(ref, 0, false)
			check := make([]float32, len(pcm))
			n, _ := stream.Read(check)
			if n != len(check) {
				t.Fatal("short backing")
			}
			var energy float64
			for i, x := range check {
				if y := pcm[i] - x; y < -.0001 || y > .0001 {
					t.Fatalf("backing contaminated at frame %d: %v", i/2, y)
				}
				energy += float64(x * x)
			}
			if energy < 1 {
				t.Fatal("silent backing")
			}
		}
	}
	q, ret, err := p.WithVocal(id, "回填测试", 2, pcm, 0, p.Frames(p.BarTicks()))
	if err != nil {
		t.Fatal(err)
	}
	if !q.Track(id).Mute || q.Track(id).Solo || !ret.Solo || !q.Audible(ret) || ret.ReturnOf != id || ret.SingerID != "stardust" || p.Track(id).Mute {
		t.Fatal("routing")
	}
	if ret.Regions[0].Offset+ret.Regions[0].Frames != p.Duration() {
		t.Fatal("alignment")
	}
	next, ret2, err := q.WithVocal(id, "第二次回填", 1, p.Takes[0].Samples, 0, 0)
	if err != nil || !next.Track(ret.ID).Mute || !ret2.Solo || ret.Mute {
		t.Fatal("retake")
	}
	path := filepath.Join(t.TempDir(), "回填.hum")
	if err := Save(path, next); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil || !reflect.DeepEqual(reloaded, next) {
		t.Fatal("vocal project did not round trip", err)
	}
}
func TestSoloErrorsAndCancel(t *testing.T) {
	p := engine.JapaneseDemo()
	src := p.Lead()
	q, _, err := SoloScore(p, src.ID, true)
	if err != nil || q.Lead().Notes[0].Lyric != "ら" || src.Notes[0].Lyric != "な" {
		t.Fatal("vocalise")
	}
	if _, _, err = p.WithVocal(src.ID, "bad", 2, []float32{.1, .1}, 0, 1); err == nil {
		t.Fatal("skip")
	}
	path := filepath.Join(t.TempDir(), "keep.mid")
	if err = os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = ExportVocal(ctx, path, "mid", p, src.ID, false, nil); err == nil {
		t.Fatal("cancel")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "first" {
		t.Fatal("overwritten")
	}
	src.NewNote(p, 0, music.PPQ, 68, 92)
	if _, _, err = SoloScore(p, src.ID, false); err == nil {
		t.Fatal("overlap")
	}
}

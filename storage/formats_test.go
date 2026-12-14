package storage

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"humstudio/engine"
	"humstudio/music"
)

func TestPortable(t *testing.T) {
	p := engine.Demo()
	path := filepath.Join(t.TempDir(), "测试.hum")
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	q, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, q) {
		t.Fatal("project did not round trip")
	}
	p.BPM = 0
	if err = Save(path, p); err == nil {
		t.Fatal("invalid save replaced project")
	}
	prev, err := Load(path)
	if err != nil || prev.BPM != 96 {
		t.Fatal("lost previous file")
	}
}
func TestInterchange(t *testing.T) {
	p := engine.Demo()
	for _, idx := range []int{1, 8} {
		var data bytes.Buffer
		var q *music.Project
		var err error
		if idx == 1 {
			if err = MIDI(&data, p); err == nil {
				q, err = ReadMIDI(&data, "Midi")
			}
		} else {
			if err = MusicXML(&data, p); err == nil {
				q, err = ReadXML(&data, "XML")
			}
		}
		if err != nil {
			t.Fatalf("format %d: %v", idx, err)
		}
		if len(q.Tracks) != 4 || q.BPM != p.BPM || q.Beats != 4 || len(q.Bars) != 8 {
			t.Fatalf("format %d: %d tracks, %g bpm, %d/4 %d bars", idx, len(q.Tracks), q.BPM, q.Beats, len(q.Bars))
		}
		for i, tr := range q.Tracks {
			pt := p.Tracks[slices.IndexFunc(p.Tracks, func(t *music.Track) bool { return t.Name == tr.Name })]
			if len(tr.Notes) != len(pt.Notes) {
				t.Fatalf("%d: track %d mismatch", idx, i)
			}
			for j, n := range tr.Notes {
				want := pt.Notes[j]
				if n.Pitch != want.Pitch || n.Start != want.Start || n.Dur != want.Dur || n.Lyric != want.Lyric {
					t.Fatalf("format %d: %v vs %v", idx, n, want)
				}
			}
		}
	}
}
func TestAudioExchange(t *testing.T) {
	p := engine.Demo()
	dir := t.TempDir()
	for i, f := range Formats {
		if i == 3 {
			if _, err := exec.LookPath("ffmpeg"); err != nil {
				t.Log("FFmpeg unavailable")
				continue
			}
		}
		file := filepath.Join(dir, "试听."+f.Ext)
		if err := Export(context.Background(), file, i, p, nil); err != nil {
			t.Fatalf("%s: %s", f.Label, err)
		}
		switch i {
		case 0, 3:
			ch, data, err := engine.LoadAudio(file)
			if err != nil {
				t.Fatal(err)
			}
			if ch != 2 || len(data) < p.Duration()*2-200 || len(data) > p.Duration()*2+8192 {
				t.Fatalf("%s incorrect length %d, want %d", f.Label, len(data), p.Duration()*2)
			}
		case 2, 4:
			z, err := zip.OpenReader(file)
			if err != nil {
				t.Fatal(err)
			}
			stems := 0
			for _, entry := range z.File {
				if filepath.Ext(entry.Name) == ".wav" {
					if entry.UncompressedSize64 != uint64(44+4*p.Duration()) {
						t.Fatal("unaligned stem")
					}
					stems++
				}
				r, _ := entry.Open()
				if _, err = io.Copy(io.Discard, r); err != nil {
					t.Fatal(err)
				}
				r.Close()
			}
			z.Close()
			if stems != 5 && i == 2 || stems != 6 && i == 4 {
				t.Fatal(stems)
			}
		case 7:
			data, _ := os.ReadFile(file)
			if !json.Valid(data) {
				t.Fatal("invalid JSON")
			}
		}
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Export(c, filepath.Join(dir, "cancel.wav"), 0, p, nil); err != context.Canceled {
		t.Fatal(err)
	}
}

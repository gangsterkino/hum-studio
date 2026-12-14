package storage

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
)

func TestMandarinAttributionWAV(t *testing.T) {
	p := engine.Demo()
	q, track, err := p.WithLocalVoice(p.Lead().ID, singers.MandarinID, singers.MandarinTrack, p.Takes[0].Samples)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "credited.wav")
	if err = Export(t.Context(), path, 0, q, nil); err != nil {
		t.Fatal(err)
	}
	wav, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if int(binary.LittleEndian.Uint32(wav[4:8])) != len(wav)-8 || !bytes.Contains(wav, []byte("IART")) ||
		!bytes.Contains(wav, []byte(singers.MandarinCredit)) || !bytes.Contains(wav, []byte(singers.MandarinTerms)) {
		t.Fatal("invalid WAV credit chunk")
	}
	ch, data, err := engine.LoadAudio(path)
	if ch != 2 || len(data) != 2*p.Duration() || err != nil {
		t.Fatal("attribution shifted audio", ch, len(data), err)
	}
	track.Mute = true
	if err = Export(t.Context(), path, 0, q, nil); err != nil {
		t.Fatal(err)
	}
	muted, err := os.ReadFile(path)
	if err != nil || bytes.Contains(muted, []byte(singers.MandarinCredit)) || len(muted) != 44+4*p.Duration() {
		t.Fatal("muted voice affected export", err)
	}
	if _, ok := singers.Lookup(singers.MandarinID); ok {
		t.Fatal("voice attribution must not name a commercial target")
	}
	if _, ref, err := q.WithVocal(p.Lead().ID, "invalid", 1, make([]float32, music.Rate), 0, 0); ref != nil || err == nil {
		t.Fatal("vocal sources must have a licensed target before return")
	}
}

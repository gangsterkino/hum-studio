package desk

import (
	"bytes"
	_ "embed"

	"humstudio/music"
	"humstudio/storage"
)

// The project starts on the actual CC0 recording. The recording and the
// offline render use separate takes, so neither audition changes the score.
// Full credits and the original WAV are included with the example.
//
//go:embed assets/human-hum.hum
var humanHum []byte

const humanDemoTitle = "山路上的风"
const humanSourcePage = "https://freesound.org/people/PSsoundproject/sounds/183565/"

func OpeningHumanDemo() *music.Project {
	p, err := storage.ReadProject(bytes.NewReader(humanHum), int64(len(humanHum)))
	if err != nil {
		panic(err)
	}
	return p
}

func (d *Studio) openHumanVocal() {
	d.guard(func() {
		d.reset(OpeningHumanDemo(), "")
		d.showInspector = true
		d.message("真人原哼 · PSsoundproject　空格播放，右侧可切换歌姬重唱", false)
	})
}

func (d *Studio) linkedScore(raw *music.Track) *music.Track {
	p := d.shown()
	if raw.Role != "hum-source" {
		return nil
	}
	for _, t := range p.Tracks {
		if p.LinkedHum(t.ID) == raw {
			return t
		}
	}
	return nil
}

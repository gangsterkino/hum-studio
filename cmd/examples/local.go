package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/egoist/mygo/audio"
	"humstudio/music"
	"humstudio/singers"
	"humstudio/storage"
)

func sing(ctx context.Context, dir string, songs ...*music.Project) {
	base, err := filepath.Abs("voices/NIT-F001")
	check(err)
	bank := singers.JapaneseBank{Directory: base}
	check(os.Mkdir(dir, 0755))
	ffmpeg, fferr := exec.LookPath("ffmpeg")
	for _, song := range songs {
		p := song.Clone()
		lead := p.Lead()
		lead.SingerID = ""
		pcm, err := bank.Sing(ctx, p, lead.ID, singers.LocalOptions{Alpha: .55}, nil)
		check(err)
		q, ret, err := p.WithLocalVoice(lead.ID, singers.LocalID, singers.LocalName, pcm)
		check(err)
		ret.Color = 1
		q.Title = song.Title + " - " + singers.LocalName
		name := filepath.Join(dir, q.Title)
		check(storage.Atomic(name+" 干声.wav", audio.NewSound(music.Rate, 1, pcm).WriteWAV))
		check(storage.Save(name+".hum", q))
		if fferr == nil {
			// Use the shared mix renderer and attach voice attribution
			// to the two sample recordings without another lossy encoding.
			tmp := name + ".temp.mp3"
			check(storage.Export(ctx, tmp, 3, q, nil))
			cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-n", "-i", tmp,
				"-map", "0:a:0", "-c:a", "copy", "-id3v2_version", "3",
				"-metadata", "title="+song.Title,
				"-metadata", "artist=Hum Studio feat. NIT SONG070 F001",
				"-metadata", "album=Hum Studio · 本地演唱",
				"-metadata", "comment=Voice: NIT SONG070 F001 (c) 2004-2015 Nagoya Institute of Technology, Department of Computer Science / HTS Working Group. CC BY 3.0 "+singers.VoiceLicense+" — rendered with Sinsy, HTS and Hum Studio.",
				name+".mp3")
			cmd.Stderr = os.Stderr
			check(cmd.Run())
			check(os.Remove(tmp))
		} else {
			check(storage.Export(ctx, name+".wav", 0, q, nil))
		}
		fmt.Printf("%s: %d dry frames @ %d Hz\n", q.Title, len(pcm), music.Rate)
	}
}

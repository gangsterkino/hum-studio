// Command examples prepares the original score exchange kits. It contains
// no commercial audio and does not make network requests.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/audio"
	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
	"humstudio/storage"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func part(ctx context.Context, dir string, p *music.Project, id int) {
	v, ok := singers.Lookup(p.Track(id).SingerID)
	if !ok {
		log.Fatal("invalid score target")
	}
	formats := []string{"mid", "musicxml"}
	if strings.HasPrefix(v.Editor, "Synthesizer V") {
		formats = append(formats, "svp")
	}
	for _, ext := range formats {
		check(storage.ExportVocal(ctx, filepath.Join(dir, v.Name+"."+ext), ext, p, id, false, nil))
	}
	q, _, err := storage.SoloScore(p, id, false)
	check(err)
	syllables := []string{}
	for _, n := range q.Tracks[0].Notes {
		syllables = append(syllables, n.Lyric)
	}
	check(storage.Atomic(filepath.Join(dir, v.Name+" · 逐音歌词.txt"), func(w io.Writer) error {
		_, err := io.WriteString(w, strings.Join(syllables, " ")+"\r\n")
		return err
	}))
	check(storage.Export(ctx, filepath.Join(dir, v.Name+".lrc"), 5, q, nil))
	fmt.Printf("%s %s %d notes: %s\n", p.Title, v.Name, len(syllables), strings.Join(syllables, ""))
}

func backing(ctx context.Context, dir string, p *music.Project) {
	q := p.Clone()
	for _, t := range q.Tracks {
		if t.Kind == music.Voice || t.Kind == music.Audio {
			t.Mute = true
		}
	}
	check(storage.Export(ctx, filepath.Join(dir, "伴奏.wav"), 0, q, nil))
}

func main() {
	render := flag.Bool("sing", false, "also render NIT F001 examples using the local Windows helper")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: go run ./cmd/examples [-sing] <new-output-directory>")
	}
	ctx := context.Background()
	root := flag.Arg(0)
	if err := os.Mkdir(root, 0755); err != nil {
		log.Fatal("choose a new directory: ", err)
	}
	zh, jp, ia := engine.Demo(), engine.JapaneseDemo(), engine.ShortDemo()
	check(storage.Atomic(filepath.Join(root, "示范哼唱.wav"), audio.NewSound(music.Rate, 1, zh.Takes[0].Samples).WriteWAV))
	check(storage.Save(filepath.Join(root, "夏夜来信 · 含哼唱参考.hum"), zh))
	for _, item := range []struct {
		name  string
		score *music.Project
	}{
		{"日语独唱", jp}, {"中文独唱", zh}, {"IA 试唱 10 秒", ia},
	} {
		p := item.score.Clone()
		p.Tracks = slices.DeleteFunc(p.Tracks, func(t *music.Track) bool { return t.Kind == music.Audio })
		p.Takes, p.Lead().Regions = nil, nil
		dir := filepath.Join(root, item.name)
		check(os.Mkdir(dir, 0755))
		for _, v := range singers.Catalog {
			if (v.ID == "ia") != (item.score == ia) || (v.Language == "中文") != (item.score == zh) {
				continue
			}
			p.Lead().SingerID = v.ID
			p.Title = item.score.Title + " · 目标 " + v.Name
			check(storage.Save(filepath.Join(dir, v.Name+".hum"), p))
			part(ctx, dir, p, p.Lead().ID)
		}
		p.Title = item.score.Title
		p.Lead().SingerID = ""
		check(storage.Export(ctx, filepath.Join(dir, p.Title+".ustx"), 9, p, nil))
		backing(ctx, dir, p)
	}
	for _, pair := range singers.Duets {
		p := engine.DuetDemo(pair.Name, pair.First, pair.Second)
		dir := filepath.Join(root, pair.Name+"对唱")
		check(os.Mkdir(dir, 0755))
		check(storage.Save(filepath.Join(dir, pair.Name+".hum"), p))
		for _, t := range p.Tracks[:2] {
			part(ctx, dir, p, t.ID)
		}
		both := p.Clone()
		both.Tracks = both.Tracks[:2]
		for _, t := range both.Tracks {
			v, _ := singers.Lookup(t.SingerID)
			t.Name = v.Name + " · " + t.Name
		}
		check(storage.Export(ctx, filepath.Join(dir, pair.Name+" · 双声部.mid"), 1, both, nil))
		backing(ctx, dir, p)
	}
	if *render {
		sing(ctx, filepath.Join(root, "本地演唱"), jp, ia)
	}
}

package storage

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"humstudio/music"
	"humstudio/singers"
)

// SoloScore makes a self-contained vocal part on the original time axis.
// Never flatten a chord to an arbitrary pitch or change the user's own lyrics.
func SoloScore(p *music.Project, id int, vocalise bool) (*music.Project, singers.Singer, error) {
	src := p.Track(id)
	if src == nil || src.Kind != music.Voice || len(src.Notes) == 0 {
		return nil, singers.Singer{}, errors.New("请先在人声轨写入或录入旋律")
	}
	v, ok := singers.Lookup(src.SingerID)
	if !ok {
		return nil, v, errors.New("请先在歌姬库指定目标歌手")
	}
	q := p.Clone()
	t := q.Track(id)
	q.Tracks = []*music.Track{t}
	q.Takes = nil
	t.Regions = nil
	t.Analysis = ""
	t.Mute, t.Solo = false, false
	t.Gain, t.Pan = 1, 0
	t.Name = v.Name + " · " + t.Name
	t.Sort()
	syllable := "ら"
	if v.Language == "中文" {
		syllable = "啦"
	}
	for i := range t.Notes {
		n := &t.Notes[i]
		if i > 0 && n.Start < t.Notes[i-1].End() {
			return nil, v, fmt.Errorf("第 %d 小节存在重叠音符，请先拆成单声部", n.Start/q.BarTicks()+1)
		}
		if vocalise || strings.TrimSpace(n.Lyric) == "" {
			n.Lyric = syllable
			n.Phoneme = ""
		}
	}
	return q, v, q.Validate()
}

// ExportVocal writes score data only, plus optional accompaniment in a ZIP.
// The singer's own editor is responsible for rendering the vocal performance.
func ExportVocal(ctx context.Context, path, format string, p *music.Project, id int, vocalise bool, progress Progress) error {
	q, v, err := SoloScore(p, id, vocalise)
	if err != nil {
		return err
	}
	sv := strings.HasPrefix(v.Editor, "Synthesizer V")
	if progress == nil {
		progress = func(float64) {}
	}
	return Atomic(path, func(w io.Writer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch format {
		case "mid":
			return MIDI(w, q)
		case "musicxml":
			return MusicXML(w, q)
		case "svp":
			if !sv {
				return errors.New("请为 Synthesizer V 声库选择 SVP")
			}
			return svProject(w, q, v)
		case "zip":
		default:
			return errors.New("未知歌谱格式")
		}
		z := zip.NewWriter(w)
		add := func(name string, fn func(io.Writer) error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			out, err := z.Create(name)
			if err != nil {
				return err
			}
			return fn(out)
		}
		if err := add("Vocal.mid", func(out io.Writer) error { return MIDI(out, q) }); err != nil {
			return err
		}
		if err := add("Vocal.musicxml", func(out io.Writer) error { return MusicXML(out, q) }); err != nil {
			return err
		}
		if sv {
			if err := add("Vocal.svp", func(out io.Writer) error { return svProject(out, q, v) }); err != nil {
				return err
			}
		}
		if err := add("Lyrics.lrc", func(out io.Writer) error { return Lyrics(out, q, true) }); err != nil {
			return err
		}
		if err := add("Lyrics.txt", func(out io.Writer) error {
			words := make([]string, 0, len(q.Tracks[0].Notes))
			for _, n := range q.Tracks[0].Notes {
				words = append(words, n.Lyric)
			}
			_, err := io.WriteString(out, strings.Join(words, " ")+"\r\n")
			return err
		}); err != nil {
			return err
		}
		back := p.Clone()
		audible := false
		for _, t := range back.Tracks {
			// Drop monitor solos, but preserve deliberate mutes.
			t.Solo = false
			if t.ID == id || t.ReturnOf == id {
				t.Mute = true
			}
			if !t.Mute && (len(t.Notes) > 0 || t.Kind == music.Audio && len(t.Regions) > 0) {
				audible = true
			}
		}
		if audible {
			f, err := z.CreateHeader(&zip.FileHeader{Name: "Backing.wav", Method: zip.Store})
			if err != nil {
				return err
			}
			job := &exportJob{ctx: ctx, p: back, steps: 1, progress: progress}
			if err = job.wave(f, 0); err != nil {
				return err
			}
		}
		if err := add("使用说明.txt", func(out io.Writer) error {
			instructions := "在 " + v.Editor + " 中导入 Vocal.mid，选择「" + v.Edition + "」。"
			switch {
			case v.ID == "ia":
				instructions = "在 VoiSona 的 Select Voice → Trial 中下载并选择 IA，用 File → Import 导入 Vocal.musicxml。\r\n" +
					"   试唱只播放开头 10 秒，不能导出干声；以下导出及回填步骤仅适用于正式授权。\r\n" +
					"   如果持有 IA 的 VOCALOID3 声库，可改用兼容的 VOCALOID 编辑器导入 Vocal.mid。"
			case v.Editor == "Piapro Studio NT2":
				instructions = "启动 Piapro Studio NT2 独立版，导入 Vocal.mid，选择「" + v.Edition + "」。"
			case sv:
				instructions = "在 " + v.Editor + " 中导入 Vocal.mid，或打开 Vocal.svp（实验）。手动选择「" + v.Edition + "」。"
			}
			links := "声库产品：" + v.Product + "\r\n"
			if v.Trial != "" {
				links = v.TrialText + "\r\n试用入口：" + v.Trial + "\r\n" + links
			}
			if v.EditorPage != "" {
				links += "编辑器或歌声目录：" + v.EditorPage + "\r\n"
			}
			if v.ID == "miku" {
				links += "如需 VOCALOID 版：初音 V6 试用 " + singers.MikuV6Trial + "\r\nVOCALOID7 编辑器试用 " + singers.VocaloidTrial + "\r\n"
			}
			extra := ""
			if audible {
				extra = "Backing.wav 是等长伴奏，排除了当前导唱及其回填轨；保留其他轨的静音，不含节拍器。\r\n"
			}
			_, err := fmt.Fprintf(out, "《%s》 · %s  /  %g BPM · %d/4 · %d 小节\r\n\r\n"+
				"1. %s\r\n"+
				"2. 检查发音和节奏。如未读入歌词，用 Lyrics.txt 逐音填词。还可尝试 Vocal.musicxml。\r\n"+
				"3. 从第 1 小节起只导出人声 WAV，不要混入伴奏、节拍器或预备拍。\r\n"+
				"4. 在 Hum Studio 选回原人声轨，打开「在线歌姬 → 回填干声」，按工程起点对齐。\r\n\r\n"+
				"%s声库与编辑器请从官方获取，使用范围由其许可决定。\r\n%s", q.Title, p.Track(id).Name, q.BPM, q.Beats, len(q.Bars), instructions, extra, links)
			return err
		}); err != nil {
			return err
		}
		return z.Close()
	})
}

// SVP 1.x: 705,600,000 blicks per quarter note. Keep the database unbound;
// a database name on one system is not an installed license on another.
func svProject(w io.Writer, p *music.Project, v singers.Singer) error {
	type obj = map[string]any
	const scale = 705600000 / music.PPQ
	var u [16]byte
	if _, err := rand.Read(u[:]); err != nil {
		return err
	}
	u[6] = u[6]&15 | 64
	u[8] = u[8]&63 | 128
	uuid := fmt.Sprintf("%x-%x-%x-%x-%x", u[:4], u[4:6], u[6:8], u[8:10], u[10:])
	t := p.Tracks[0]
	notes := make([]obj, 0, len(t.Notes))
	points := []int{}
	for _, n := range t.Notes {
		notes = append(notes, obj{"onset": n.Start * scale, "duration": n.Dur * scale, "lyrics": n.Lyric, "phonemes": "", "pitch": n.Pitch, "detune": n.Cents, "attributes": obj{}})
		if len(n.Bend) > 0 {
			for i, x := range n.Bend {
				points = append(points, n.Start*scale+(n.Dur*scale-1)*i/max(1, len(n.Bend)-1), x)
			}
			if len(n.Bend) == 1 {
				points = append(points, n.End()*scale-1, n.Bend[0])
			}
		} else {
			points = append(points, n.Start*scale, 0, n.End()*scale-1, 0)
		}
	}
	empty := obj{"mode": "cubic", "points": []int{}}
	params := obj{"pitchDelta": obj{"mode": "linear", "points": points}}
	for _, s := range []string{"vibratoEnv", "loudness", "tension", "breathiness", "voicing", "gender", "toneShift"} {
		params[s] = empty
	}
	group := obj{"name": "", "uuid": uuid, "parameters": params, "notes": notes}
	ref := obj{"groupID": uuid, "blickOffset": 0, "pitchOffset": 0, "isInstrumental": false, "systemPitchDelta": empty,
		"database": obj{"name": "", "language": "mandarin", "phoneset": "xsampa", "languageOverride": "", "phonesetOverride": ""}, "dictionary": "", "voice": obj{}}
	track := obj{"name": t.Name, "dispColor": "ff" + strings.ToLower(strings.TrimPrefix(v.Color, "#")), "dispOrder": 0, "renderEnabled": true,
		"mixer": obj{"gainDecibel": 0, "pan": 0, "mute": false, "solo": false, "display": true}, "mainGroup": group, "mainRef": ref, "groups": []obj{}}
	doc := obj{"version": 126, "time": obj{"meter": []obj{{"index": 0, "numerator": p.Beats, "denominator": 4}}, "tempo": []obj{{"position": 0, "bpm": p.BPM}}},
		"library": []obj{}, "tracks": []obj{track}, "renderConfig": obj{"destination": "", "filename": FileName(p.Title + " - " + v.Name), "numChannels": 1, "aspirationFormat": "noAspiration", "bitDepth": 16, "sampleRate": music.Rate, "exportMixDown": false}, "instantModeEnabled": false}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	// Readers for SVP 1.x strip exactly one final NUL before parsing JSON.
	_, err = w.Write(append(raw, 0))
	return err
}

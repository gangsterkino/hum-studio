package desk

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
	"humstudio/storage"
)

func (d *Studio) hasAudibleGuide() bool {
	for _, t := range d.project.Tracks {
		if t.SingerID != "" && t.Kind == music.Voice && len(t.Notes) > 0 && d.project.Audible(t) {
			return true
		}
	}
	return false
}

func (d *Studio) singerExportSheet() {
	t := d.track()
	v, ok := singers.Lookup(t.SingerID)
	if !ok || t.Kind != music.Voice {
		return
	}
	if _, _, err := storage.SoloScore(d.project, t.ID, false); err != nil {
		if d.room != nil {
			d.room.errorText = err.Error()
			d.repaint()
		} else {
			d.message(err.Error(), true)
		}
		return
	}
	d.closeSingers()
	if !d.available() {
		return
	}
	info := fmt.Sprintf("在 %s 中打开歌谱，选择已授权的「%s」。从起点导出独唱 WAV，再回到原轨回填干声。", v.Editor, v.Edition)
	if v.ID == "ia" {
		info = "在 VoiSona 的 Select Voice → Trial 选择 IA，再用 File → Import 导入 MusicXML。试唱仅限开头 10 秒，不能导出干声。"
	}
	d.show("导出独唱谱 · "+v.Name, "file-music", info, "选择保存位置", func(f *form) {
		f.readOnly("当前声部", fmt.Sprintf("%s · %d 个音符", t.Name, len(t.Notes)))
		fmtNames := []string{"独唱 MIDI · .mid", "交接包 · .zip", "MusicXML · .musicxml"}
		exts := []string{"mid", "zip", "musicxml"}
		if strings.HasPrefix(v.Editor, "Synthesizer V") {
			fmtNames = append(fmtNames, "Synthesizer V · .svp（实验）")
			exts = append(exts, "svp")
		}
		kind := f.selectOne("格式", fmtNames, choose(v.ID == "ia", 2, 0))
		word := choose(v.Language == "中文", "啦", "ら")
		mode := f.selectOne("歌词", []string{"保留原词，空音填「" + word + "」", "统一用「" + word + "」试旋律"}, 0)
		if v.Language != "中文" {
			explain("日语声库建议填写假名。中文歌词可以先用「ら」试听旋律，原工程不改词。")
		}
		ui.Text(func() string {
			return []string{
				"单声部 MIDI，保留速度、拍号、音高、时值和逐音歌词。",
				"MIDI、MusicXML、歌词、操作说明及可用的伴奏 WAV。Synthesizer V 歌手另含实验性 SVP。",
				"单声部 MusicXML，含休止、跨小节连音与歌词。",
				"包含歌谱与音高偏移。在 Synthesizer V 中手动选择声库；无法打开时请用 MIDI。",
			}[kind()]
		}).Style(s.Width(s.Fill), s.FontSize(12.7), s.TextColor(accent))
		f.submit = func() error {
			d.exportVocal(t.ID, v, exts[kind()], mode() == 1)
			return nil
		}
	})
}

func (d *Studio) exportVocal(id int, v singers.Singer, ext string, vo bool) {
	p := d.project.Clone()
	base := p.Title + " - " + v.Name + " - " + p.Track(id).Name
	token, cancel := context.WithCancel(context.Background())
	d.cancelJob = cancel
	ctx := d.ctx
	d.worker("导出独唱谱 · "+v.Name, func() (func(), error) {
		defer cancel()
		path, err := d.chooseSave("导出独唱谱", base, ext)
		if err != nil || path == "" {
			return nil, err
		}
		var last atomic.Int32
		err = storage.ExportVocal(token, path, ext, p, id, vo, func(f float64) {
			if n := int32(f * 100); n != last.Swap(n) {
				ctx.Post(func() { d.progress = f; d.repaint() })
			}
		})
		return func() { d.message("已导出 "+filepath.Base(path)+" · 请在 "+v.Editor+" 中选择歌手", false) }, err
	})
}

func (d *Studio) pickVocal() {
	t := d.track()
	v, ok := singers.Lookup(t.SingerID)
	if !ok || t.Kind != music.Voice {
		return
	}
	d.closeSingers()
	if !d.editable() {
		return
	}
	d.halt()
	d.worker("读取干声 · "+v.Name, func() (func(), error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.win, Title: "选择由 " + v.Name + " 演唱的干声文件", Filters: []mygo.FileFilter{{Name: "干声录音", Extensions: engine.AudioExts}}})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		ch, pcm, err := engine.LoadAudio(paths[0])
		if err != nil {
			return nil, err
		}
		return func() { d.vocalReturnSheet(t.ID, v, filepath.Base(paths[0]), ch, pcm) }, nil
	})
}
func (d *Studio) vocalReturnSheet(source int, v singers.Singer, file string, ch int, pcm []float32) {
	d.show("回填干声 · "+v.Name, "audio-lines", "新建音频轨并静音对应导唱和旧干声，保留原始歌谱。可以撤销，或在混音器切换版本。", "回填到工程", func(f *form) {
		f.readOnly("来源文件", file)
		f.readOnly("长度", timeLabel(len(pcm)/ch))
		pos := f.selectOne("起点", []string{"工程起点", "当前播放头", "首个音符", "跳过 1 小节预备拍", "跳过 2 小节预备拍"}, 0)
		offset := f.field("微调 / 毫秒", "0")
		explain("正数延后，负数提前。裁掉的开头仍保留在素材库。")
		f.submit = func() error {
			ms, err := intValue(offset, -30000, 30000, "偏移")
			if err != nil {
				return err
			}
			p := d.project
			at, skip := 0, 0
			switch pos() {
			case 1:
				at = d.tick
			case 2:
				if t := p.Track(source); t != nil && len(t.Notes) > 0 {
					at = t.Notes[0].Start
				}
			case 3, 4:
				skip = p.Frames((pos() - 2) * p.BarTicks())
			}
			frame := p.Frames(at) + ms*music.Rate/1000 - skip
			at = p.Ticks(max(0, frame))
			skip = max(0, -frame)
			q, ret, err := p.WithVocal(source, v.Name+" · 干声", ch, pcm, at, skip)
			if err != nil {
				return err
			}
			d.project = q
			d.focusTrack(ret.ID)
			d.trackOffset = 1e6
			d.editorTab = 0
			if d.commit("回填干声 · " + v.Name) {
				d.seek(at)
				d.message("干声已对齐，导唱已静音 · 空格试听", false)
			}
			return nil
		}
	})
}
func (d *Studio) lastVocal(guide int) *music.Track {
	var last *music.Track
	for _, t := range d.shown().Tracks {
		if t.ReturnOf == guide {
			if !t.Mute {
				return t
			}
			last = t
		}
	}
	return last
}
func (d *Studio) monitorVocal(guide, chosen int) {
	if !d.available() {
		return
	}
	target := d.project.Track(chosen)
	hum := d.project.LinkedHum(guide)
	if target == nil || target.ID != guide && target.ReturnOf != guide && target != hum {
		return
	}
	for _, t := range d.project.Tracks {
		if (t.ID == guide || t.ReturnOf == guide || t == hum) && t.Locked && (t.Mute != (t.ID != chosen) || t.Solo) {
			d.message("请先解锁「"+t.Name+"」再切换", true)
			return
		}
	}
	solo := false
	for _, t := range d.project.Tracks {
		if t.ID == guide || t.ReturnOf == guide || t == hum {
			solo = solo || t.Solo
			t.Solo = false
			t.Mute = t.ID != chosen
		}
	}
	target.Solo = solo
	d.commit("切换到" + target.Name)
}

func (b *brush) vocalMonitor(x, y, w float32, guide, ret *music.Track) {
	d := b.d
	src := guide
	labels := []string{choose(guide.Kind == music.Voice, "听导唱", "听原轨"), "听干声"}
	if hum := d.shown().LinkedHum(guide.ID); hum != nil {
		src = hum
		labels = []string{"真人原哼", "歌姬重唱"}
	}
	for i, label := range labels {
		target := choose(i == 0, src, ret)
		b.pill(R(x+float32(i)*(w+6)/2, y, (w-6)/2, 29), "monitor:"+label, "", label, "只启用「"+target.Name+"」，保留其余伴奏", choose(target.Mute, 0, 5), func() { d.monitorVocal(guide.ID, target.ID) })
	}
}

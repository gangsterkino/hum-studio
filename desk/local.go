package desk

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"humstudio/music"
	"humstudio/singers"
)

// Our own dry vocal, rendered by JapaneseBank from the editable opening
// score. Voice: NIT SONG070 F001, Nagoya Institute of Technology, CC BY 3.0.
// No network, subprocess, device or file dialog is needed to open the demo.
//
//go:embed assets/letter-nit-f001.wav
var letterVocal []byte

//go:embed assets/summer-chiaki.wav
var summerVocal []byte

func localExample() *music.Project {
	p := engine.JapaneseDemo()
	p.Lead().SingerID = ""
	return p
}

func OpeningDemo() *music.Project {
	return voicedDemo(localExample(), singers.LocalID, letterVocal)
}

func OpeningChineseDemo() *music.Project {
	return voicedDemo(engine.Demo(), singers.MandarinID, summerVocal)
}

func voicedDemo(p *music.Project, id string, pcm []byte) *music.Project {
	ch, dry, err := engine.ReadAudio(bytes.NewReader(pcm))
	if err != nil || ch != 1 || len(dry) != p.Duration() {
		panic("invalid embedded vocal demo")
	}
	q, ret, err := p.WithLocalVoice(p.Lead().ID, id, localName(id), dry)
	if err != nil {
		panic(err)
	}
	// Put the vocal next to its score. The reference hum remains attached
	// to the melody and in the takes library, rather than a second muted row.
	ret.Color = 1
	if id == singers.MandarinID {
		ret.Name = singers.MandarinTrack
		ret.Gain = 1.08
		ret.Reverb = .065
		ret.Tone = .68
		// A restrained backing leaves the consonants audible at low
		// playback levels. User projects keep their own mixer settings.
		for _, role := range []string{"chords", "bass", "kit"} {
			if tr := q.Role(role); tr != nil {
				tr.Gain *= .72
			}
		}
	}
	q.Tracks[1] = ret
	q.Tracks = q.Tracks[:len(q.Tracks)-1]
	return q
}

func (d *Studio) openChineseVocal() {
	d.guard(func() {
		d.reset(OpeningChineseDemo(), "")
		d.showInspector = true
		d.message("中文演唱 · 千亚纪　按空格试听，改词后可重新演唱", false)
	})
}

func (d *Studio) openLocalDemo() {
	d.guard(func() {
		d.reset(OpeningDemo(), "")
		d.showInspector = true
		d.message("日语演唱 · NIT F001　空格播放，改谱后点「换声 / 演唱」重唱", false)
	})
}

// A bounce does not follow score edits automatically. Let edits sound
// immediately on the source, with one undo step covering the monitor switch.
// Never touch an imported performance, a locked track or an inactive take.
func (d *Studio) followEditedScore(old *music.Project) {
	modified := false
	for _, ret := range d.project.Tracks {
		if localName(ret.SingerID) == "" || ret.ReturnOf == 0 || ret.Locked || ret.Mute {
			continue
		}
		prev := old.Track(ret.ReturnOf)
		src := d.project.Track(ret.ReturnOf)
		if prev == nil || src == nil || !src.Mute || src.Locked || src.Kind == music.Audio || old.Track(ret.ID) == nil {
			continue
		}
		sameNote := func(a, b music.Note) bool {
			return a.Start == b.Start && a.Dur == b.Dur && a.Pitch == b.Pitch &&
				a.Lyric == b.Lyric && a.Cents == b.Cents && a.Slide == b.Slide &&
				(ret.SingerID != singers.MandarinID || a.Phoneme == b.Phoneme && a.Breath == b.Breath) &&
				a.Vel == b.Vel && a.Vibrato == b.Vibrato && slices.Equal(a.Bend, b.Bend)
		}
		if old.BPM == d.project.BPM && old.Beats == d.project.Beats && prev.Vibrato == src.Vibrato &&
			(ret.SingerID != singers.MandarinID || prev.Breath == src.Breath) &&
			slices.EqualFunc(prev.Notes, src.Notes, sameNote) {
			continue
		}
		src.Mute, ret.Mute = false, true
		src.Solo, ret.Solo = src.Solo || ret.Solo, false
		modified = true
	}
	if modified {
		d.message("歌谱已改，暂听原轨 · 点「换声 / 演唱」更新干声", false)
	}
}

func (d *Studio) hasAudibleLocal() bool {
	return len(d.localMixVoices()) > 0
}

func (d *Studio) localMixVoices() []string {
	var voices []string
	for _, t := range d.project.Tracks {
		if name := localName(t.SingerID); name != "" && t.Kind == music.Audio && d.project.Audible(t) && !slices.Contains(voices, name) {
			voices = append(voices, name)
		}
	}
	return voices
}

func localName(id string) string {
	switch id {
	case singers.LocalID:
		return singers.LocalName
	case singers.MandarinID:
		return singers.MandarinName
	default:
		return ""
	}
}

func actualVocal(d *Studio, t *music.Track) (string, string) {
	p := d.shown()
	var names []string
	var subtitle string
	if len(t.Notes) > 0 && p.Audible(t) {
		names = append(names, music.Inst(t.Kind).Modes[t.Mode])
		subtitle = "内置导唱 · 供核对旋律"
	}
	if h := p.LinkedHum(t.ID); h != nil && p.Audible(h) {
		names = append(names, "真人原哼")
		subtitle = "Freesound · PSsoundproject"
	}
	for _, r := range p.Tracks {
		if r.ReturnOf != t.ID || !p.Audible(r) || len(r.Regions) == 0 {
			continue
		}
		name := localName(r.SingerID)
		subtitle = "本地演唱 · 普通话"
		switch r.SingerID {
		case singers.LocalID:
			subtitle = "本地演唱 · 日语"
		case singers.MandarinID:
		default:
			subtitle = "外部回填 · 独唱干声"
			if v, ok := singers.Lookup(r.SingerID); ok {
				name = v.Name
			} else {
				name = r.Name
			}
		}
		names = append(names, name)
	}
	if len(names) > 1 {
		return "多轨发声", fmt.Sprintf("%d 条人声轨同时播放", len(names))
	}
	if len(names) == 1 {
		return names[0], subtitle
	}
	return "当前未发声", "写入旋律，或检查静音和独奏"
}

// Return tracks are attached to the score, not independent vocal parts.
func (d *Studio) vocalSource() *music.Track {
	t := d.track()
	if src := d.linkedScore(t); src != nil {
		return src
	}
	if t.ReturnOf != 0 {
		if src := d.project.Track(t.ReturnOf); src != nil && src.Kind != music.Audio {
			return src
		}
	}
	return t
}

func (d *Studio) localSheet() {
	if !d.available() || d.drag != nil {
		return
	}
	t := d.vocalSource()
	help := "选择实际演唱的声音。生成独立干声，原谱、歌词和旧版本都保留。"
	if v, ok := singers.Lookup(t.SingerID); ok {
		help = "外部目标仍是「" + v.Name + "」。确认后由所选本地声库演唱，生成独立干声。"
	}
	d.show("换声 / 本地演唱", "mic-vocal", help, "生成干声", func(f *form) {
		f.readOnly("声部", fmt.Sprintf("%s · %d 个音符", t.Name, len(t.Notes)))
		japanese := singers.IsKanaPart(t)
		bank := f.selectOne("发声声库", []string{"千亚纪 CHiAKi · 普通话", "NIT F001 · 日语"}, choose(japanese, 1, 0))
		sel := func() int { return 0 }
		jpTone := func() int { return 0 }
		ui.Show(func() bool { return bank() == 0 }, func() {
			sel = f.selectOne("歌词", []string{"按普通话歌词演唱", "用「啦」试唱旋律"}, 0)
		})
		ui.Show(func() bool { return bank() == 1 }, func() {
			sel = f.selectOne("歌词", []string{"按日语假名演唱", "用「ら」试唱旋律", "用「あ」试唱旋律"}, choose(japanese, 0, 1))
			jpTone = f.selectOne("声线", []string{"自然", "明亮", "柔厚"}, 0)
		})
		zhReady, jpReady := d.mandarin.Available(), d.bank.Available()
		ui.Text(func() string {
			if bank() == 0 && !zhReady || bank() == 1 && !jpReady {
				return "缺少所选声库组件，请完整解压新版便携包并保留 voices 目录。"
			}
			if t.Kind == music.Audio || t.Kind == music.Drums || len(t.Notes) == 0 {
				return "当前轨没有可唱的旋律。请先选择一条单声部旋律轨，或打开示例。"
			}
			if bank() == 0 {
				if sel() != 0 {
					return "用「啦」唱旋律，不会替换原词。要唱中文歌词，切回「按普通话歌词演唱」。"
				}
				return "每音一字。多音字或咬字不对时，双击音符，在「发音」填对应拼音（如 zhe）。"
			}
			if sel() == 0 {
				return "每音一个日语假名，例如「きゃ」占一个音。空音用「ら」。"
			}
			return "只试唱旋律，每音使用所选日语音节，不演唱中文歌词。"
		}).Style(s.TextColor(lavenderLight), s.Width(s.Fill), s.FontSize(12.7))
		ui.Text(func() string {
			return choose(bank() == 0, "Vocal: CHiAKi (DiffSinger)  ·  v"+singers.MandarinVersion, "NIT SONG070 F001  ·  名古屋工业大学  ·  CC BY 3.0")
		}).Style(s.Width(s.Fill), s.FontSize(12.8), s.TextColor(muted))
		f.extraName = "打开演唱示例"
		f.extra = func() {
			if bank() == 0 {
				d.openHumanVocal()
			} else {
				d.openLocalDemo()
			}
		}
		f.submit = func() error {
			if t.Locked {
				return errors.New("请先解锁原轨")
			}
			if len(d.project.Tracks) >= music.MaxTracks {
				return errors.New("已达到 48 轨，无法添加干声")
			}
			if bank() == 0 {
				opt := singers.MandarinOptions{Vocalise: sel() == 1}
				if err := d.mandarin.Validate(d.project, t.ID, opt); err != nil {
					return err
				}
				voice := d.mandarin
				d.renderLocal(t.ID, singers.MandarinID, func(ctx context.Context, p *music.Project, progress func(float64)) ([]float32, error) {
					return voice.Sing(ctx, p, t.ID, opt, progress)
				})
			} else {
				opt := singers.LocalOptions{Syllable: []string{"", "ら", "あ"}[sel()], Alpha: []float64{.55, .515, .58}[jpTone()]}
				if err := d.bank.Validate(d.project, t.ID, opt); err != nil {
					return err
				}
				voice := d.bank
				d.renderLocal(t.ID, singers.LocalID, func(ctx context.Context, p *music.Project, progress func(float64)) ([]float32, error) {
					return voice.Sing(ctx, p, t.ID, opt, progress)
				})
			}
			return nil
		}
	})
}

func (d *Studio) renderLocal(id int, bank string, sing func(context.Context, *music.Project, func(float64)) ([]float32, error)) {
	d.halt()
	p, view := d.project.Clone(), d.ctx
	name := localName(bank)
	ctx, cancel := context.WithCancel(context.Background())
	d.cancelJob = cancel
	d.worker("正在演唱 · "+name, func() (func(), error) {
		dry, err := sing(ctx, p, func(f float64) {
			view.Post(func() {
				if !d.closed && ctx.Err() == nil {
					d.progress = f
					d.repaint()
				}
			})
		})
		if err != nil {
			cancel()
			return nil, err
		}
		q, ret, err := p.WithLocalVoice(id, bank, name, dry)
		if err != nil {
			cancel()
			return nil, err
		}
		ret.Color = 1
		if bank == singers.MandarinID {
			ret.Name = singers.MandarinTrack
		}
		return func() {
			defer cancel()
			if ctx.Err() != nil {
				d.message("已取消", false)
				return
			}
			d.project = q
			d.focusTrack(ret.ID)
			d.showInspector = true
			d.trackOffset = 1e6
			d.editorTab = 0
			if d.commit("本地演唱 · " + name) {
				d.seek(0)
				d.message("已生成 "+name+" 干声 · 空格试听", false)
			}
		}, nil
	})
}

func (b *brush) localPortal(r box) {
	const key = "local-voice"
	b.Fill(r, choose(b.hot(key), accent.Alpha(.20), accent.Alpha(.095)), 6)
	b.ic("mic-vocal", r.X+19, mid(r), 16, accent)
	b.bold("换声 / 演唱", r.X+35, mid(r), r.W-39, 12.8, ink)
	b.ic("chevron-right", right(r)-13, mid(r), 13, lavenderLight)
	b.hit(r, key, "选择实际发声的中文或日语声库  Ctrl+Shift+J", b.d.localSheet)
}

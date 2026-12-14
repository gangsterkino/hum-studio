package desk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

// Worker callbacks run after the blocking native dialog or disk operation.
// Only UI-thread completions update the editor.
func (d *Studio) worker(label string, do func() (func(), error)) {
	if d.busy != "" || d.recording {
		return
	}
	d.busy = label
	d.progress = 0
	d.menu = nil
	d.repaint()
	ctx := d.ctx
	go func() {
		finish, err := do()
		ctx.Post(func() {
			if d.closed {
				return
			}
			d.busy = ""
			d.progress = 0
			d.cancelJob = nil
			if err != nil {
				if errors.Is(err, context.Canceled) {
					d.message("已取消", false)
				} else {
					d.message(err.Error(), true)
				}
			} else if finish != nil {
				finish()
			}
			d.repaint()
		})
	}()
}
func (d *Studio) guard(next func()) {
	d.closeSingers()
	if d.recording {
		d.message("请先停止录音，保留或放弃这次录制", true)
		return
	}
	if d.busy != "" {
		d.message("请等待当前操作完成", true)
		return
	}
	if d.draft != nil {
		d.show("有未应用的试听版本", "layers", "保存当前新方案，还是继续编辑原版？", "应用并继续", func(f *form) {
			f.extraName = "放弃新版"
			f.extra = func() { d.cancelDraft(); d.guard(next) }
			f.submit = func() error { d.applyDraft(); d.guard(next); return nil }
		})
		return
	}
	if !d.dirty() {
		next()
		return
	}
	d.show("保存对工程的修改？", "save", "《"+d.project.Title+"》有未保存的修改。选择“不保存”会丢失上次保存之后的修改。", "保存并继续", func(f *form) {
		f.extraName = "不保存"
		f.extra = next
		f.submit = func() error { d.save(false, next); return nil }
	})
}
func (d *Studio) newProject() {
	d.guard(func() {
		d.show("新建工程", "file-plus-2", "先设定录音与网格的速度，之后可以在顶部调整。", "创建工程", func(f *form) {
			name := f.field("名称", "未命名工程")
			bpm := f.field("速度 / BPM", "100")
			bars := f.field("小节", "8")
			kind := f.selectOne("第一条音轨", []string{"虚拟人声", "原声钢琴", "电钢琴", "木吉他", "贝斯", "弦乐组", "鼓组", "合成器", "长笛"}, 1)
			f.submit = func() error {
				v, err := intValue(bpm, 30, 300, "速度")
				if err != nil {
					return err
				}
				n, err := intValue(bars, 1, music.MaxBars, "小节数")
				if err != nil {
					return err
				}
				p := music.New()
				p.Title = strings.TrimSpace(name.Peek())
				if p.Title == "" {
					return errors.New("请填写工程名称")
				}
				p.BPM = float64(v)
				p.Bars = p.Bars[:1]
				p.EnsureBars(n)
				t := p.Tracks[0]
				t.Kind = music.Instruments[kind()].Kind
				if t.Kind == music.Drums {
					t.Role = ""
					t.Name = "鼓组"
				}
				if err = p.Validate(); err != nil {
					return err
				}
				d.reset(p, "")
				return nil
			}
		})
	})
}
func (d *Studio) openDemo() { d.guard(func() { d.reset(engine.Demo(), "") }) }
func (d *Studio) openJapaneseDemo() {
	v, _ := singers.Lookup("rin")
	d.openSingerDemo(v)
}
func (d *Studio) pick(importing bool) {
	if !d.available() {
		return
	}
	filter := []mygo.FileFilter{{Name: "Hum Studio 工程", Extensions: []string{"hum"}}}
	title := "打开工程"
	if importing {
		title = "导入音频或曲谱"
		filter = []mygo.FileFilter{
			{Name: "音频与曲谱", Extensions: append(slices.Clone(engine.AudioExts), "mid", "midi", "xml", "musicxml")},
			{Name: "音频", Extensions: engine.AudioExts}, {Name: "MIDI", Extensions: []string{"mid", "midi"}}, {Name: "MusicXML", Extensions: []string{"xml", "musicxml"}},
		}
	}
	d.worker(title, func() (func(), error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title, Parent: d.win, Filters: filter})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		return func() { d.loadPath(paths[0], importing) }, nil
	})
}
func (d *Studio) defaultNew() bool {
	return d.path == "" && !d.dirty() && (d.project.Title == humanDemoTitle || d.project.Title == "夏夜来信" || d.project.Title == "夏の手紙" || d.project.Title == "夏の夜")
}
func (d *Studio) loadPath(path string, importing bool) {
	ext := strings.ToLower(filepath.Ext(path))
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	switch ext {
	case ".hum":
		d.guard(func() {
			d.worker("打开工程", func() (func(), error) {
				p, err := storage.Load(path)
				return func() { d.reset(p, path) }, err
			})
		})
	case ".mid", ".midi", ".musicxml", ".xml":
		d.worker("读取音符", func() (func(), error) {
			file, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			defer file.Close()
			read := storage.ReadMIDI
			if ext == ".xml" || ext == ".musicxml" {
				read = storage.ReadXML
			}
			p, err := read(file, name)
			if err != nil {
				return nil, err
			}
			return func() { d.importScoreSheet(p) }, nil
		})
	default:
		if slices.Contains(engine.AudioExts, strings.TrimPrefix(ext, ".")) {
			d.worker("解码音频", func() (func(), error) {
				ch, samples, err := engine.LoadAudio(path)
				return func() { d.takeSheet(name, ch, samples, false, nil) }, err
			})
		} else {
			d.message("支持 .hum 工程、MIDI、MusicXML 与常用音频格式", true)
		}
	}
}
func (d *Studio) importScoreSheet(p *music.Project) {
	d.show("导入曲谱", "file-music", fmt.Sprintf("%s · %d 轨 · %g BPM · %d 小节。新建时采用文件首个支持的速度和拍号，合并时跟随当前工程。", p.Title, len(p.Tracks), p.BPM, len(p.Bars)), "导入", func(f *form) {
		dest := f.selectOne("导入到", []string{"新建工程", "当前工程 · 播放头", "当前工程 · 起点"}, choose(d.defaultNew(), 0, 1))
		f.submit = func() error {
			if dest() == 0 {
				d.guard(func() { d.reset(p, ""); d.saved = nil; d.renameWindow() })
				return nil
			}
			q := d.project.Clone()
			first := len(q.Tracks)
			if err := storage.AppendScore(q, p, choose(dest() == 1, d.tick, 0)); err != nil {
				return err
			}
			d.project = q
			d.focusTrack(q.Tracks[first].ID)
			d.trackOffset = 1e6
			d.commit("导入曲谱")
			return nil
		}
	})
}
func (d *Studio) chooseSave(title, base, ext string) (string, error) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: d.win, Title: title, DefaultPath: storage.FileName(base) + "." + ext, Filters: []mygo.FileFilter{{Name: title, Extensions: []string{ext}}}})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), "."+ext) {
		path += "." + ext
		if _, err := os.Stat(path); err == nil {
			return "", errors.New("文件已存在，请选择完整文件名确认覆盖")
		}
	}
	return path, nil
}
func (d *Studio) save(other bool, next func()) {
	if !d.available() {
		return
	}
	snapshot := d.history[d.rev].project
	previous := d.path
	d.worker("保存工程", func() (func(), error) {
		path := previous
		if path == "" || other {
			target, err := d.chooseSave("保存 Hum 工程", snapshot.Title, "hum")
			if err != nil || target == "" {
				return nil, err
			}
			path = target
		}
		if err := storage.Save(path, snapshot); err != nil {
			return nil, err
		}
		return func() {
			d.path = path
			d.saved = snapshot
			d.renameWindow()
			d.message("已保存 · "+filepath.Base(path), false)
			if next != nil {
				next()
			}
		}, nil
	})
}
func (d *Studio) saveDraft() {
	if d.draft == nil {
		return
	}
	q := d.draft.Clone()
	q.Title += " · 新版"
	original := d.path
	d.worker("另存试听版本", func() (func(), error) {
		path, err := d.chooseSave("另存新版本", q.Title, "hum")
		if err != nil || path == "" {
			return nil, err
		}
		if strings.EqualFold(filepath.Clean(path), filepath.Clean(original)) {
			return nil, errors.New("请选择与原工程不同的文件名")
		}
		if err = storage.Save(path, q); err != nil {
			return nil, err
		}
		return func() { d.message("新版已另存 · "+filepath.Base(path), false) }, nil
	})
}
func (d *Studio) exportSheet() {
	if !d.available() {
		return
	}
	p := d.project
	d.show("导出作品", "arrow-up-right", fmt.Sprintf("《%s》  ·  %s  ·  %d 轨", p.Title, timeLabel(p.Duration()), len(p.Tracks)), "选择保存位置", func(f *form) {
		if names := d.localMixVoices(); len(names) > 0 {
			explain("当前混音包含 " + strings.Join(names, "、") + " 的本地演唱。")
			if slices.Contains(names, singers.MandarinName) {
				explain("发布使用千亚纪演唱的作品时，请保留署名：" + singers.MandarinCredit)
			}
		}
		if d.hasAudibleGuide() {
			explain("当前有目标歌手尚在使用内置导唱。混音将采用实际可听声音；要使用指定声库，请先回填干声。")
		}
		names := []string{}
		for _, fmt := range storage.Formats {
			names = append(names, fmt.Label+"  (."+fmt.Ext+")")
		}
		sel := f.selectOne("导出格式", names, 0)
		ui.Text(func() string { return storage.Formats[sel()].Detail }).Style(s.TextColor(accent), s.Width(s.Fill), s.FontSize(13))
		ui.Text(func() string {
			switch sel() {
			case 0, 3:
				return "渲染当前可听的音轨，包含混响、声像及主音量，不含节拍器。"
			case 1:
				return "保留所有音符轨。音频、音高包络和音色参数请另存为 .hum 工程。"
			case 2, 4:
				return "每条分轨从第 1 拍开始，长度相同。原音轨即便静音也会单独导出。"
			case 5, 6:
				return "按起唱顺序导出首条含歌词的音轨。"
			case 7:
				return "不含录音采样。要保留全部内容，请保存为 .hum 工程。"
			case 9:
				return "实验性单声部交换，要求主旋律无音符重叠。"
			default:
				return "输出未压缩 MusicXML，适用于乐谱编辑。"
			}
		}).Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(muted))
		f.submit = func() error { d.export(sel()); return nil }
	})
}
func (d *Studio) export(idx int) {
	p := d.project.Clone()
	format := storage.Formats[idx]
	base := p.Title
	if idx == 2 {
		base += " - 分轨"
	} else if idx == 4 {
		base += " - 工程包"
	}
	token, cancel := context.WithCancel(context.Background())
	d.cancelJob = cancel
	ctx := d.ctx
	d.worker("导出"+format.Label, func() (func(), error) {
		defer cancel()
		path, err := d.chooseSave(format.Label, base, format.Ext)
		if err != nil || path == "" {
			return nil, err
		}
		var last atomic.Int32
		err = storage.Export(token, path, idx, p, func(f float64) {
			v := int32(f * 100)
			if v != last.Swap(v) {
				ctx.Post(func() { d.progress = f; d.repaint() })
			}
		})
		return func() { d.message("已导出 · "+filepath.Base(path), false) }, err
	})
}

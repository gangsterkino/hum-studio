package desk

import (
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo/audio"
	mic "github.com/egoist/mygo/plugins/audiocapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"humstudio/music"
	"slices"
	"strings"
	"time"
)

func (d *Studio) recordSheet() {
	if !d.available() {
		return
	}
	d.worker("查找录音设备", func() (func(), error) {
		devs, err := mic.Devices()
		var mics []mic.Device
		for _, v := range devs {
			if v.Kind == mic.KindMicrophone {
				mics = append(mics, v)
			}
		}
		if err != nil || len(mics) == 0 {
			return func() {
				d.show("未找到麦克风", "mic", "请在 Windows 中连接输入设备，确认桌面应用可以使用麦克风。也可以直接导入现有录音。", "知道了", func(f *form) {
					f.extraName = "导入录音"
					f.extra = func() { d.pick(true) }
				})
			}, nil
		}
		return func() { d.takeSheet("哼唱 "+time.Now().Format("15-04"), 1, nil, true, mics) }, nil
	})
}
func (d *Studio) takeSheet(name string, ch int, samples []float32, record bool, mics []mic.Device) {
	info := "单声部哼唱适合识别旋律。鼓点使用节奏识别；成品伴奏请选择仅原音。"
	if record {
		info = "按下开始后才会使用麦克风。叠录时建议戴耳机，空格停止。"
	}
	d.show(choose(record, "录制哼唱", "导入音频"), choose(record, "mic", "audio-waveform"), info, choose(record, "开始录音", "导入"), func(f *form) {
		var device func() int
		if record {
			names := []string{}
			idx := 0
			for i, m := range mics {
				names = append(names, fmt.Sprintf("%d · %s", i+1, m.Name))
				if m.IsDefault && d.recordDevice == "" || m.ID == d.recordDevice {
					idx = i
				}
			}
			device = f.selectOne("输入设备", names, idx)
		} else {
			f.readOnly("素材长度", timeLabel(len(samples)/ch)+"  ·  "+choose(ch == 1, "单声道", "立体声"))
		}
		title := f.field("素材名", name)
		where := f.selectOne("放置位置", []string{"新建工程", "当前工程 · 播放头", "当前工程 · 起点"}, choose(d.defaultNew(), 0, 1))
		mode := f.selectOne("识别方式", music.Modes, 1)
		names := []string{}
		kinds := []string{}
		for _, inst := range music.Instruments {
			if inst.Kind != music.Drums && inst.Kind != music.Audio {
				names = append(names, inst.Name)
				kinds = append(kinds, inst.Kind)
			}
		}
		instrument := f.selectOne("旋律音色", names, choose(d.track().Kind == music.Voice && !d.defaultNew(), 0, 1))
		var play *ui.Signal[bool]
		if record {
			play = f.check("边录边播放当前工程（仅叠录）", !d.defaultNew())
		}
		ui.Text(func() string {
			return []string{"保留原始时值，并把音高偏差写入弯音。", "纠正偏音，并将起止点对齐到十六分音符。", "贴合当前调式，按八分音符修整节奏与重音。", "根据瞬态与频谱分为底鼓、军鼓和镲片。", "作为独立音频轨加入，不做音高分析。"}[mode()]
		}).Style(s.Width(s.Fill), s.FontSize(12.2), s.TextColor(accent))
		f.submit = func() error {
			titleText := strings.TrimSpace(title.Peek())
			if titleText == "" {
				return errors.New("请输入素材名")
			}
			fresh := where() == 0
			start := choose(where() == 1, d.tick, 0)
			selectedMode := music.Modes[mode()]
			kind := kinds[instrument()]
			backing := record && play.Peek() && !fresh
			if !fresh && len(d.project.Tracks)+choose(selectedMode == music.Original, 1, 2) > music.MaxTracks {
				return errors.New("音轨数量将超过 48")
			}
			if record {
				d.recordDevice = mics[device()].ID
			}
			action := func() {
				if record {
					d.startRecording(titleText, selectedMode, kind, start, fresh, backing)
				} else {
					d.processTake(titleText, ch, samples, selectedMode, kind, start, fresh)
				}
			}
			if fresh {
				d.guard(action)
			} else {
				action()
			}
			return nil
		}
	})
}
func (d *Studio) startRecording(name, mode, kind string, start int, fresh, backing bool) {
	d.halt()
	d.recording = true
	d.recordStart = start
	d.recordFrames = 0
	d.recordPeak = 0
	d.recordPeaks = nil
	d.recordPlay = backing
	d.discardRec = false
	uiCtx := d.ctx
	ctx, cancel := context.WithCancel(context.Background())
	d.recordCancel = cancel
	device := d.recordDevice
	limit := min(music.MaxTakeFrames, d.project.Frames(music.MaxBars*d.project.BarTicks())) - d.project.Frames(start) - d.project.Frames(d.project.BarTicks())
	if limit <= 0 {
		d.recording = false
		d.recordCancel = nil
		cancel()
		d.message("播放头已到工程长度上限", true)
		return
	}
	go func() {
		samples, err := engine.Record(ctx, engine.CaptureOptions{DeviceID: device, Limit: limit,
			Ready: func() {
				uiCtx.Post(func() {
					if !d.recording || ctx.Err() != nil {
						return
					}
					d.tick = start
					if backing {
						d.loop = false
						d.play()
					}
					d.repaint()
				})
			},
			Meter: func(frames int, peak float32) {
				uiCtx.Post(func() {
					if !d.recording {
						return
					}
					d.recordFrames = frames
					d.recordPeak = peak
					d.recordPeaks = append(d.recordPeaks, peak)
					if len(d.recordPeaks) > 1200 {
						d.recordPeaks = d.recordPeaks[len(d.recordPeaks)-1000:]
					}
					d.repaint()
				})
			},
		})
		uiCtx.Post(func() {
			if d.closed {
				return
			}
			d.halt()
			d.recording = false
			d.recordCancel = nil
			cancel()
			d.tick = start
			d.repaint()
			if d.discardRec {
				d.message("已放弃本次录音", false)
				return
			}
			if err != nil && len(samples) == 0 {
				d.message("录音失败 · "+err.Error(), true)
				return
			}
			if err != nil {
				d.message("录音中断 · "+err.Error(), true)
			}
			d.processTake(name, 1, samples, mode, kind, start, fresh)
		})
	}()
	d.repaint()
}
func (d *Studio) stopRecord() {
	if d.recordCancel != nil {
		d.recordCancel()
		d.halt()
	}
}
func (d *Studio) discardRecording() { d.discardRec = true; d.stopRecord() }
func (d *Studio) processTake(name string, ch int, samples []float32, mode, kind string, at int, fresh bool) {
	d.halt()
	q := d.project.Clone()
	if fresh {
		q = music.New()
		q.BPM = d.project.BPM
		q.Beats = d.project.Beats
		q.Key = d.project.Key
		q.Minor = d.project.Minor
		q.Title = name
		q.Bars = q.Bars[:1]
	}
	d.worker(choose(mode == music.Original, "导入原始录音", "分析录音 · "+mode), func() (func(), error) {
		var curve []float32
		if mode != music.Original && mode != music.Rhythm {
			curve = music.Analyze(music.Mono(samples, ch))
		}
		t, count := q.InsertTake(name, ch, samples, curve, mode, kind, at)
		if err := q.Validate(); err != nil {
			return nil, err
		}
		return func() {
			if fresh {
				d.reset(q, "")
				d.saved = nil
				d.renameWindow()
			} else {
				d.project = q
				d.trackID = t.ID
				d.commit("导入 · " + name)
			}
			d.editorTab = 0
			d.libraryTab = 1
			d.libOffset = 0
			d.trackOffset = 1e6
			d.curve = true
			d.focusTrack(t.ID)
			d.seek(at)
			if mode == music.Original {
				d.message("已导入原音轨", false)
			} else if count == 0 {
				d.message("没有检测到稳定音符，已保留原音供重新识别", true)
			} else {
				d.message(fmt.Sprintf("识别出 %d 个音符 · 已保留原音轨", count), false)
			}
		}, nil
	})
}
func (d *Studio) useTake(take *music.Take) {
	if !d.available() {
		return
	}
	d.show("使用录音素材", "audio-waveform", "从播放头插入。工程会引用现有录音，不重复存储采样。", "插入", func(f *form) {
		sel := f.selectOne("方式", music.Modes, 4)
		f.submit = func() error {
			mode := music.Modes[sel()]
			q := d.project.Clone()
			kind := choose(mode == music.Original, music.Audio, choose(mode == music.Rhythm, music.Drums, music.Piano))
			t := q.AddTrack(kind, take.Name)
			t.Regions = []music.Region{{TakeID: take.ID, Start: d.tick, Frames: take.Frames()}}
			if mode == music.Original {
				d.project = q
				d.focusTrack(t.ID)
				d.trackOffset = 1e6
				d.commit("插入原始录音")
			} else {
				d.transcribe(q, t, mode, true)
			}
			return nil
		}
	})
}
func (d *Studio) reanalyze() {
	if !d.editable() {
		return
	}
	t := d.track()
	if len(t.Regions) == 0 {
		return
	}
	if t.LyricsLocked || slices.ContainsFunc(t.Notes, func(n music.Note) bool { return n.Locked }) {
		d.message("请先解除音符和歌词锁定，或在录音库另建音轨", true)
		return
	}
	d.show("重新识别", "scan-line", "原始录音始终保留。识别后可在新旧版本间切换，应用后仍可撤销。", "识别并预览", func(f *form) {
		sel := f.selectOne("方式", music.Modes[:4], max(0, slices.Index(music.Modes, t.Analysis)))
		f.submit = func() error {
			mode := music.Modes[sel()]
			q := d.project.Clone()
			target := q.Track(t.ID)
			if t.Kind == music.Audio {
				target.Mute = true
				target.Solo = false
				target = q.AddTrack(music.Piano, t.Name+" · 识别")
				target.Regions = slices.Clone(t.Regions)
			}
			d.transcribe(q, target, mode, false)
			return nil
		}
	})
}
func (d *Studio) transcribe(q *music.Project, target *music.Track, mode string, direct bool) {
	d.worker("识别音符 · "+mode, func() (func(), error) {
		old := target.Notes
		target.Notes = nil
		if mode == music.Rhythm {
			target.Kind = music.Drums
			target.SingerID = ""
			target.Mode = 0
		} else if target.Kind == music.Drums {
			target.Kind = music.Piano
			target.Mode = 0
		}
		target.Analysis = mode
		count := 0
		for _, reg := range target.Regions {
			take := q.Take(reg.TakeID)
			if len(take.Curve) == 0 && mode != music.Rhythm {
				dup := *take
				dup.Curve = music.Analyze(music.Mono(take.Samples, take.Channels))
				q.Takes[slices.Index(q.Takes, take)] = &dup
				take = &dup
			}
			excerpt := *take
			excerpt.Samples = take.Samples[reg.Offset*take.Channels : (reg.Offset+reg.Frames)*take.Channels]
			if mode != music.Rhythm {
				excerpt.Curve = take.Curve[min(len(take.Curve), reg.Offset/music.Hop):min(len(take.Curve), (reg.Offset+reg.Frames+music.Hop-1)/music.Hop)]
			}
			count += q.Transcribe(target, &excerpt, reg.Start, mode)
		}
		if count == 0 {
			return nil, errors.New("没有识别到稳定音符，请换一种方式或检查录音音量")
		}
		if len(old) == len(target.Notes) {
			for i, n := range old {
				target.Notes[i].Lyric = n.Lyric
				target.Notes[i].Phoneme = n.Phoneme
			}
		}
		return func() {
			if direct {
				d.project = q
				d.focusTrack(target.ID)
				d.trackOffset = 1e6
				d.commit("从素材生成音符")
			} else {
				d.compare(q, fmt.Sprintf("%s · %d 个音符", mode, count))
				if d.draft != nil {
					d.only(0)
					d.focusTrack(target.ID)
					d.trackOffset = 1e6
					d.editorTab = 0
				}
			}
		}, nil
	})
}
func (d *Studio) previewChord(i int) {
	q := music.Empty("试听")
	q.BPM = d.project.BPM
	q.Beats = d.project.Beats
	q.Bars[0] = d.project.Bars[i]
	q.Arrange([]string{"chords"}, 0, 1, 0)
	s := engine.NewStream(q, 0, false)
	data := make([]float32, music.Rate*3)
	s.Read(data)
	if d.preview != nil {
		d.preview.Close()
	}
	d.preview = audio.NewSound(music.Rate, 2, data).Play()
}

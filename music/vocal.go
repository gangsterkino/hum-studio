package music

import (
	"errors"
	"fmt"
)

// LinkedHum is the recording used as the auditionable original in a
// curated hum-to-vocal project. Match the take, not merely a track name.
func (p *Project) LinkedHum(source int) *Track {
	src, raw := p.Track(source), p.Role("hum-source")
	if src == nil || raw == nil || raw.Kind != Audio || raw.ReturnOf != 0 || raw.ID == source || len(raw.Regions) != 1 {
		return nil
	}
	for _, r := range src.Regions {
		if r == raw.Regions[0] {
			return raw
		}
	}
	return nil
}

// WithVocal returns a new revision, retaining both the guide and the complete
// returned recording. Only the region is trimmed, not the take. Retakes silence
// earlier returns of this guide; the user can unmute or undo to compare them.
func (p *Project) WithVocal(source int, name string, channels int, pcm []float32, at, skip int) (*Project, *Track, error) {
	t := p.Track(source)
	if t == nil || t.Kind != Voice || t.SingerID == "" {
		return nil, nil, errors.New("请先指定人声轨的目标歌手")
	}
	return p.withVoiceTake(t, t.SingerID, name, channels, pcm, at, skip)
}

// WithLocalVoice attaches a bounce to its source without changing the
// user's target. A local render must never be credited to an online singer.
func (p *Project) WithLocalVoice(source int, bank, name string, pcm []float32) (*Project, *Track, error) {
	t := p.Track(source)
	if t == nil || t.Kind == Drums || t.Kind == Audio || len(t.Notes) == 0 || bank == "" {
		return nil, nil, errors.New("请选择有旋律的歌谱")
	}
	return p.withVoiceTake(t, bank, name, 1, pcm, 0, 0)
}

func (p *Project) withVoiceTake(t *Track, bank, name string, channels int, pcm []float32, at, skip int) (*Project, *Track, error) {
	source := t.ID
	if t.Locked {
		return nil, nil, errors.New("请先解锁导唱轨")
	}
	if len(p.Tracks) >= MaxTracks {
		return nil, nil, errors.New("已达到 48 轨，无法添加干声")
	}
	if channels < 1 || channels > 2 || len(pcm)%channels != 0 || skip < 0 || skip >= len(pcm)/channels || at < 0 || at >= p.End() {
		return nil, nil, errors.New("对齐后没有可用的干声，请检查起点和预备拍")
	}
	q := p.Clone()
	guide := q.Track(source)
	hum := q.LinkedHum(source)
	solo := guide.Solo
	for _, a := range q.Tracks {
		if a.ReturnOf == source || a == hum {
			if a.Locked && (!a.Mute || a.Solo) {
				return nil, nil, fmt.Errorf("请先静音或解锁「%s」", a.Name)
			}
			solo = solo || a.Solo
			a.Mute = true
			a.Solo = false
		}
	}
	guide.Mute = true
	guide.Solo = false
	a := q.AddTake(name, channels, pcm, nil)
	voice := q.AddTrack(Audio, name)
	voice.SingerID = bank
	voice.ReturnOf = guide.ID
	voice.Solo = solo
	voice.Color = guide.Color
	voice.Gain, voice.Pan, voice.Tone, voice.Comp, voice.Reverb = guide.Gain, guide.Pan, guide.Tone, guide.Comp, guide.Reverb
	voice.Regions = []Region{{TakeID: a.ID, Start: at, Offset: skip, Frames: a.Frames() - skip}}
	q.Fit()
	if err := q.Validate(); err != nil {
		return nil, nil, err
	}
	return q, voice, nil
}

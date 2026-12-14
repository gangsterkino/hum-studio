package singers

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	mic "github.com/egoist/mygo/plugins/audiocapture"
	"humstudio/internal/child"
	"humstudio/music"
)

// NIT SONG070 F001 is a separate, openly licensed Japanese HTS voice.
// It is never selected by assigning a commercial singer.
const LocalID = "nitech-jp-song070-f001"
const LocalName = "NIT F001"
const VoiceLicense = "https://creativecommons.org/licenses/by/3.0/"

type JapaneseBank struct{ Directory string }
type LocalOptions struct {
	// "" preserves kana, "ら" and "あ" sing an entire part on a vowel.
	Syllable string
	// HTS spectral warping. The published neutral value is 0.55.
	Alpha float64
}

func BundledBank() JapaneseBank {
	exe, err := os.Executable()
	if err != nil {
		return JapaneseBank{}
	}
	return JapaneseBank{Directory: filepath.Join(filepath.Dir(exe), "voices", "NIT-F001")}
}
func (v JapaneseBank) check() error {
	const msg = "缺少本地歌声组件，请完整解压便携包，保留程序旁的 voices 目录"
	if !filepath.IsAbs(v.Directory) {
		return errors.New(msg)
	}
	for _, name := range []string{"hs-sinsy.exe", "dic/japanese.utf_8.conf", "dic/japanese.utf_8.table", "dic/japanese.macron", "nitech_jp_song070_f001.htsvoice"} {
		info, err := os.Stat(filepath.Join(v.Directory, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 && name != "dic/japanese.macron" {
			return errors.New(msg)
		}
	}
	return nil
}
func (v JapaneseBank) Available() bool { return v.check() == nil }

func IsKanaPart(t *music.Track) bool {
	found := false
	for _, n := range t.Notes {
		for _, r := range strings.TrimSpace(n.Lyric) {
			if !unicode.Is(unicode.Hiragana, r) && !unicode.Is(unicode.Katakana, r) && r != 'ー' {
				return false
			}
			found = true
		}
	}
	return found
}

func localScore(p *music.Project, id int, o LocalOptions, dictionary []byte) ([]music.Note, error) {
	t := p.Track(id)
	if t == nil || t.Kind == music.Audio || t.Kind == music.Drums || len(t.Notes) == 0 {
		return nil, errors.New("请选择一条有音符的旋律轨")
	}
	if o.Syllable != "" && o.Syllable != "あ" && o.Syllable != "ら" {
		return nil, errors.New("请选择日语假名或试唱音节")
	}
	if o.Alpha < .4 || o.Alpha > .65 || math.IsNaN(o.Alpha) {
		return nil, errors.New("本地声库音色参数无效")
	}
	// Resolve long-vowel marks before splitting phrases, so that any note
	// can safely begin a new phrase, even after a chain of long vowels.
	kana := map[string]string{}
	vowels := map[string]string{"a": "あ", "i": "い", "u": "う", "e": "え", "o": "お", "N": "ん"}
	for line := range strings.Lines(string(dictionary)) {
		if fields := strings.Fields(line); len(fields) > 1 {
			kana[fields[0]] = vowels[fields[len(fields)-1]]
		}
	}
	notes := append([]music.Note(nil), t.Notes...)
	for i := range notes {
		n := &notes[i]
		if i > 0 && n.Start < notes[i-1].End() {
			return nil, fmt.Errorf("第 %d 小节有重叠音符，请先拆成单声部", n.Start/p.BarTicks()+1)
		}
		if n.Pitch < 36 || n.Pitch > 96 {
			return nil, fmt.Errorf("第 %d 个音符超出本地声库范围 C2–C7", i+1)
		}
		if p.Frames(n.Dur) < music.Rate*65/1000 || p.Frames(n.Dur) > music.Rate*26 {
			return nil, fmt.Errorf("请将第 %d 个音符的时值调到 65 毫秒至 26 秒之间", i+1)
		}
		syllable := strings.TrimSpace(n.Lyric)
		if o.Syllable != "" {
			syllable = o.Syllable
		}
		if syllable == "" {
			syllable = "ら"
		}
		if syllable == "ー" && i > 0 {
			syllable = kana[notes[i-1].Lyric]
		}
		if _, ok := kana[syllable]; !ok {
			return nil, fmt.Errorf("第 %d 个音符「%s」无法发音，请改写或选择「ら」试唱", i+1, n.Lyric)
		}
		n.Lyric = syllable
		// Bridge tiny articulation gaps so they do not each become a full
		// silence phoneme. Keep longer rests at their original positions.
		if i > 0 && p.Frames(n.Start-notes[i-1].End()) < music.Rate*55/1000 {
			notes[i-1].Dur = n.Start - notes[i-1].Start
		}
	}
	return notes, nil
}

func (v JapaneseBank) Validate(p *music.Project, id int, o LocalOptions) error {
	_, err := v.notes(p, id, o)
	return err
}
func (v JapaneseBank) notes(p *music.Project, id int, o LocalOptions) ([]music.Note, error) {
	if err := v.check(); err != nil {
		return nil, err
	}
	table, err := os.ReadFile(filepath.Join(v.Directory, "dic", "japanese.utf_8.table"))
	if err != nil {
		return nil, err
	}
	return localScore(p, id, o, table)
}

// Limit parameter generation to one short phrase at a time. Prefer natural
// breathing gaps over forced splits. Keep all absolute placements in Go.
func nextPhrase(p *music.Project, notes []music.Note) int {
	for i := 1; i < len(notes); i++ {
		gap := p.Frames(notes[i].Start - notes[i-1].End())
		if gap > music.Rate || p.Frames(notes[i].End()-notes[0].Start) > 26*music.Rate || (gap >= music.Rate/4 && p.Frames(notes[i].Start-notes[0].Start) >= 8*music.Rate) {
			return i
		}
	}
	return len(notes)
}

func localEnvelope(n music.Note, t *music.Track, frac, sec float64) float64 {
	delta := float64(n.Cents) + n.BendAt(frac)
	if sec < .16 {
		u := sec / .16
		delta += float64(n.Slide) * (1 - u*u*(3-2*u))
	}
	vibrato := float64(min(100, n.Vibrato+t.Vibrato)) * .42
	delta += vibrato * math.Sin(2*math.Pi*5.45*sec) * min(1, max(0, (sec-.075)/.17))
	return float64(n.Pitch) + delta*.01
}

// The stock Sinsy front end inserts a whole measure when the first event
// is voiced. Supply exactly one beat of padding, then discard that beat.
func phraseInput(p *music.Project, t *music.Track, notes []music.Note, alpha float64) []byte {
	const pre = music.PPQ
	first := notes[0].Start
	var score, control bytes.Buffer
	fmt.Fprintf(&score, "%d -1 0 -\n", pre)
	count, pos := 1, first
	for _, n := range notes {
		if n.Start > pos {
			fmt.Fprintf(&score, "%d -1 0 -\n", n.Start-pos)
			count++
		}
		fmt.Fprintf(&score, "%d %d %d %s\n", n.Dur, n.Pitch, n.Vel, n.Lyric)
		count++
		pos = n.End()
	}
	tail := p.BarTicks() - (pre+pos-first)%p.BarTicks()
	if p.Frames(tail) < music.Rate/10 {
		tail += p.BarTicks()
	}
	fmt.Fprintf(&score, "%d -1 0 -\n", tail)
	fmt.Fprintf(&control, "%g %d %g %d\n", p.BPM, p.Beats, alpha, count+1)
	control.Write(score.Bytes())
	// LF0 is an MSD stream. A zero request keeps rests untouched; a voiced
	// frame follows the editable pitch curve with a short portamento.
	perSecond := p.BPM * music.PPQ / 60
	frameCount := int(math.Ceil(float64(pre+pos-first+tail) * 200 / perSecond))
	current := 0
	for i := range frameCount {
		tick := float64(i)*perSecond/200 + float64(first-pre)
		for current+1 < len(notes) && tick >= float64(notes[current+1].Start) {
			current++
		}
		n := notes[current]
		dt := tick - float64(n.Start)
		if dt < 0 || dt >= float64(n.Dur) {
			control.WriteString("0\n")
			continue
		}
		pitch := localEnvelope(n, t, dt/float64(n.Dur), dt/perSecond)
		if current > 0 && notes[current-1].End() == n.Start && dt/perSecond < .032 {
			prev := notes[current-1]
			u := dt / (perSecond * .032)
			prevPitch := localEnvelope(prev, t, 1, float64(prev.Dur)/perSecond)
			pitch = prevPitch + (pitch-prevPitch)*u*u*(3-2*u)
		}
		fmt.Fprintf(&control, "%.3f\n", music.Hz(pitch))
	}
	return control.Bytes()
}

func (v JapaneseBank) phrase(ctx context.Context, input []byte) ([]float32, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(v.Directory, "hs-sinsy.exe"))
	child.HideConsole(cmd)
	cmd.Dir = v.Directory
	cmd.Stdin = bytes.NewReader(input)
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("本地歌声合成失败，请检查声库组件和假名：%w", err)
	}
	if len(data) < 480 || len(data)%4 != 0 || len(data) > 48000*4*66 {
		return nil, errors.New("本地歌声返回的采样长度异常")
	}
	inputPCM := make([]float32, len(data)/4)
	for i := range inputPCM {
		x := math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
		if math.IsNaN(float64(x)) || x > 8 || x < -8 {
			return nil, errors.New("合成采样超出范围，请检查歌词和时值")
		}
		inputPCM[i] = x
	}
	rs := mic.NewResampler(mic.Format{SampleRate: 48000, Channels: 1}, mic.Format{SampleRate: music.Rate, Channels: 1})
	out := make([]float32, rs.MaxOutputSamples(len(inputPCM))+256)
	k := rs.Process(out, inputPCM)
	k += rs.Flush(out[k:])
	return out[:k], nil
}

// Sing renders dry 44.1 kHz mono. It works without a network connection,
// does not change the score, and never reads an online excerpt.
func (v JapaneseBank) Sing(ctx context.Context, p *music.Project, id int, o LocalOptions, progress func(float64)) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	t := p.Track(id)
	notes, err := v.notes(p, id, o)
	if err != nil {
		return nil, err
	}
	out := make([]float32, p.Duration())
	total := len(notes)
	for len(notes) > 0 {
		chunk := notes[:nextPhrase(p, notes)]
		first, end := chunk[0].Start, chunk[len(chunk)-1].End()
		pcm, err := v.phrase(ctx, phraseInput(p, t, chunk, o.Alpha))
		if err != nil {
			return nil, err
		}
		left := p.Frames(first)
		right := min(p.Frames(end)+music.Rate/16, len(out))
		notes = notes[len(chunk):]
		if len(notes) > 0 {
			right = min(right, p.Frames(notes[0].Start))
		}
		pre := p.Frames(music.PPQ)
		if len(pcm) < pre+right-left-music.Rate/20 {
			return nil, errors.New("未能对齐本地歌声，请检查音符时值")
		}
		k := 0
		for i := left; i < right && i-left+pre < len(pcm); i++ {
			for k+1 < len(chunk) && i >= p.Frames(chunk[k+1].Start) {
				k++
			}
			amp := .20 + .80*float64(chunk[k].Vel)/92
			fade := min(1., float64(i-left)/128, float64(right-i)/256)
			out[i] = pcm[i-left+pre] * float32(amp*fade)
		}
		if progress != nil {
			progress(float64(total-len(notes)) / float64(total))
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	var peak float32
	for _, x := range out {
		peak = max(peak, x, -x)
	}
	if peak < .0001 {
		return nil, errors.New("没有合成出有效的歌声，请检查假名")
	}
	gain := min(float32(5.5), .86/peak)
	for i := range out {
		out[i] *= gain
	}
	return out, nil
}

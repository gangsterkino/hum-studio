package storage

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strings"

	"github.com/egoist/mygo/plugins/audiocapture"
	"humstudio/engine"
	"humstudio/internal/child"
	"humstudio/music"
	"humstudio/singers"
)

type Format struct{ Label, Ext, Detail string }

var Formats = []Format{
	{"混音 WAV", "wav", "44.1 kHz · 立体声 · 16 位"},
	{"多轨 MIDI", "mid", "SMF 1 · 含速度、歌词和段落"},
	{"WAV 分轨", "zip", "每轨独立渲染，含静音参考轨"},
	{"成品 MP3", "mp3", "192 kbps · 需本机 FFmpeg"},
	{"完整工程包", "zip", "工程、混音、分轨、MIDI 和歌词"},
	{"带时间歌词", "lrc", "每个音符对应的起唱时间"},
	{"纯文本歌词", "txt", "按小节分行"},
	{"参数 JSON", "json", "曲谱、包络与混音参数"},
	{"MusicXML 曲谱", "musicxml", "音符、歌词与节拍"},
	{"OpenUtau 乐句", "ustx", "主旋律与歌词 · 需在外部选择歌手"},
}

type Progress func(float64)
type exportJob struct {
	ctx            context.Context
	p              *music.Project
	current, steps int
	progress       Progress
}

func Export(ctx context.Context, path string, idx int, p *music.Project, progress Progress) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if progress == nil {
		progress = func(float64) {}
	}
	j := &exportJob{ctx: ctx, p: p, progress: progress, steps: 1}
	return Atomic(path, func(w io.Writer) error {
		switch idx {
		case 0:
			return j.wave(w, 0)
		case 1:
			return MIDI(w, p)
		case 2:
			return j.bundle(w, false)
		case 3:
			return j.mp3(w)
		case 4:
			return j.bundle(w, true)
		case 5, 6:
			return Lyrics(w, p, idx == 5)
		case 7:
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			return enc.Encode(p)
		case 8:
			return MusicXML(w, p)
		case 9:
			return USTX(w, p)
		}
		return errors.New("未知格式")
	})
}
func (j *exportJob) pcm(w io.Writer, only int) error {
	stream := engine.NewStream(j.p, only, false)
	buf := make([]float32, 16384*2)
	raw := make([]byte, len(buf)*2)
	written := 0
	for {
		if err := j.ctx.Err(); err != nil {
			return err
		}
		n, err := stream.Read(buf)
		if n > 0 {
			k := audiocapture.Float32ToPCM16(raw, buf[:n])
			if _, e := w.Write(raw[:k]); e != nil {
				return e
			}
			written += n / 2
			j.progress((float64(j.current) + float64(written)/float64(stream.Len())) / float64(j.steps))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	j.current++
	return nil
}
func (j *exportJob) wave(w io.Writer, only int) error {
	buf := [44]byte{}
	copy(buf[:], "RIFF")
	length := uint32(j.p.Duration() * 4)
	le := binary.LittleEndian
	var credit []byte
	if j.creditMandarin(only) {
		var info bytes.Buffer
		info.WriteString("INFO")
		for _, attr := range [][2]string{{"IART", singers.MandarinCredit}, {"ICMT", "CHiAKi voicebank " + singers.MandarinVersion + " | " + singers.MandarinTerms}} {
			info.WriteString(attr[0])
			data := []byte(attr[1] + "\x00")
			_ = binary.Write(&info, le, uint32(len(data)))
			info.Write(data)
			if len(data)%2 != 0 {
				info.WriteByte(0)
			}
		}
		var chunk bytes.Buffer
		chunk.WriteString("LIST")
		_ = binary.Write(&chunk, le, uint32(info.Len()))
		chunk.Write(info.Bytes())
		credit = chunk.Bytes()
	}
	le.PutUint32(buf[4:], length+36+uint32(len(credit)))
	copy(buf[8:], "WAVEfmt ")
	le.PutUint32(buf[16:], 16)
	le.PutUint16(buf[20:], 1)
	le.PutUint16(buf[22:], 2)
	le.PutUint32(buf[24:], music.Rate)
	le.PutUint32(buf[28:], music.Rate*4)
	le.PutUint16(buf[32:], 4)
	le.PutUint16(buf[34:], 16)
	copy(buf[36:], "data")
	le.PutUint32(buf[40:], length)
	if _, err := w.Write(buf[:]); err != nil {
		return err
	}
	if err := j.pcm(w, only); err != nil {
		return err
	}
	if len(credit) > 0 {
		_, err := w.Write(credit)
		return err
	}
	return nil
}

func (j *exportJob) creditMandarin(only int) bool {
	for _, t := range j.p.Tracks {
		if t.Kind == music.Audio && t.SingerID == singers.MandarinID && len(t.Regions) > 0 &&
			(t.ID == only || only == 0 && j.p.Audible(t)) {
			return true
		}
	}
	return false
}
func (j *exportJob) mp3(w io.Writer) error {
	exe, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("没有找到 FFmpeg。可先导出 WAV，或把 ffmpeg.exe 加入 PATH 后重启软件")
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-f", "s16le", "-ar", "44100", "-ac", "2", "-i", "pipe:0", "-c:a", "libmp3lame", "-b:a", "192k"}
	if j.creditMandarin(0) {
		args = append(args, "-metadata", "artist="+singers.MandarinCredit, "-metadata", "title="+j.p.Title,
			"-metadata", "comment=Voicebank "+singers.MandarinVersion+" | "+singers.MandarinTerms)
	}
	cmd := exec.CommandContext(j.ctx, exe, append(args, "-f", "mp3", "pipe:1")...)
	child.HideConsole(cmd)
	var msg bytes.Buffer
	cmd.Stdout = w
	cmd.Stderr = &msg
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	writeErr := j.pcm(in, 0)
	in.Close()
	if err = cmd.Wait(); err != nil {
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		return fmt.Errorf("MP3 编码失败：%w %s", err, strings.TrimSpace(msg.String()))
	}
	return writeErr
}
func (j *exportJob) bundle(w io.Writer, full bool) error {
	p := j.p
	z := zip.NewWriter(w)
	add := func(name string, method uint16, fn func(io.Writer) error) error {
		if err := j.ctx.Err(); err != nil {
			return err
		}
		part, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			return err
		}
		return fn(part)
	}
	j.steps = len(p.Tracks)
	if full {
		j.steps++
		base := FileName(p.Title)
		if err := add(base+".hum", zip.Store, func(w io.Writer) error { return WriteProject(w, p) }); err != nil {
			return err
		}
		if err := add(base+".wav", zip.Store, func(w io.Writer) error { return j.wave(w, 0) }); err != nil {
			return err
		}
		if hasNotes(p) {
			if err := add(base+".mid", zip.Deflate, func(w io.Writer) error { return MIDI(w, p) }); err != nil {
				return err
			}
			if err := add(base+".musicxml", zip.Deflate, func(w io.Writer) error { return MusicXML(w, p) }); err != nil {
				return err
			}
		}
		if lyricTrack(p) != nil {
			for _, ext := range []string{".lrc", ".txt"} {
				if err := add(base+ext, zip.Deflate, func(w io.Writer) error { return Lyrics(w, p, ext == ".lrc") }); err != nil {
					return err
				}
			}
		}
	}
	for i, t := range p.Tracks {
		name := fmt.Sprintf("%02d %s.wav", i+1, FileName(t.Name))
		if full {
			name = "Stems/" + name
		}
		if err := add(name, zip.Store, func(w io.Writer) error { return j.wave(w, t.ID) }); err != nil {
			return err
		}
	}
	return z.Close()
}
func hasNotes(p *music.Project) bool {
	for _, t := range p.Tracks {
		if len(t.Notes) > 0 {
			return true
		}
	}
	return false
}
func lyricTrack(p *music.Project) *music.Track {
	for _, t := range p.Tracks {
		for _, n := range t.Notes {
			if n.Lyric != "" {
				return t
			}
		}
	}
	return nil
}
func Lyrics(w io.Writer, p *music.Project, lrc bool) error {
	t := lyricTrack(p)
	if t == nil {
		return errors.New("请先在音符上填写歌词")
	}
	var b strings.Builder
	last := -1
	if lrc {
		fmt.Fprintf(&b, "[ti:%s]\n", p.Title)
	}
	for _, n := range t.Notes {
		if n.Lyric == "" {
			continue
		}
		if lrc {
			cs := int(math.Round(float64(p.Frames(n.Start)) * 100 / music.Rate))
			fmt.Fprintf(&b, "[%02d:%02d.%02d]%s\n", cs/6000, cs/100%60, cs%100, n.Lyric)
		} else {
			bar := n.Start / p.BarTicks()
			if last != -1 && last != bar {
				b.WriteByte('\n')
			}
			b.WriteString(n.Lyric)
			last = bar
		}
	}
	if !lrc {
		b.WriteByte('\n')
	}
	_, err := io.WriteString(w, b.String())
	return err
}

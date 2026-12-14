package singers

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mozillazg/go-pinyin"
	"golang.org/x/text/unicode/norm"
	"humstudio/internal/child"
	"humstudio/music"
)

const MandarinID = "chiaki-diffsinger-zh"
const MandarinName = "千亚纪 CHiAKi"
const MandarinVersion = "1.8.1"
const MandarinTerms = "https://chiaki.ch/character/chiaki#chiaki-terms"
const MandarinCredit = "Vocal: CHiAKi (DiffSinger)"
const MandarinTrack = "千亚纪"
const hopZH = 512
const leadingZH = 11
const trailingZH = 13

type MandarinBank struct{ Directory string }
type MandarinOptions struct {
	// Vocalise sings the melody on “啦”; original lyrics remain editable.
	Vocalise bool
}

func BundledMandarin() MandarinBank {
	exe, err := os.Executable()
	if err != nil {
		return MandarinBank{}
	}
	return MandarinBank{filepath.Join(filepath.Dir(exe), "voices", "CHiAKi")}
}

func (b MandarinBank) check() error {
	const msg = "缺少千亚纪中文声库组件。请完整解压新版便携包，保留程序旁的 voices/CHiAKi"
	if !filepath.IsAbs(b.Directory) {
		return errors.New(msg)
	}
	for _, name := range []string{"hs-chiaki.exe", "onnxruntime.dll", "acoustic.onnx", "chiaki_vocoder_2026.12.1.onnx", "chiaki.emb"} {
		st, e := os.Stat(filepath.Join(b.Directory, name))
		if e != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return errors.New(msg)
		}
	}
	return nil
}

func (b MandarinBank) Available() bool { return b.check() == nil }

//go:embed chiaki_pinyin.tsv
var pinyinTable string

type mandarinPhone struct {
	id   int64
	name string
	kind byte // c: consonant, v: vowel, n: nasal coda
}

var zhTable = func() map[string][]mandarinPhone {
	out := map[string][]mandarinPhone{}
	for line := range strings.Lines(pinyinTable) {
		a := strings.Fields(line)
		if len(a) < 2 || strings.HasPrefix(a[0], "#") {
			continue
		}
		for _, s := range a[1:] {
			fields := strings.Split(s, ":")
			n, e := strconv.ParseInt(fields[0], 10, 64)
			if len(fields) != 3 || len(fields[2]) != 1 || e != nil || n <= 0 {
				panic("bad CHiAKi phoneme table")
			}
			out[a[0]] = append(out[a[0]], mandarinPhone{n, fields[1], fields[2][0]})
		}
	}
	return out
}()

func pinyinKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "u:", "v")
	var result []rune
	for _, r := range norm.NFD.String(s) {
		if r == '\u0308' && len(result) > 0 && result[len(result)-1] == 'u' {
			result[len(result)-1] = 'v'
		}
		if r >= 'a' && r <= 'z' {
			result = append(result, r)
		}
		if !unicode.IsMark(r) && !(r >= 'a' && r <= 'z') && !(r >= '1' && r <= '5') {
			return ""
		}
	}
	return string(result)
}

// The project keeps the original lyrics. An explicit pinyin override wins;
// a small phrase table handles common ambiguous words before the character lookup.
var zhPhrases = []struct {
	word string
	read string
}{
	{"捎着", "shao zhe"}, {"看着", "kan zhe"}, {"听着", "ting zhe"}, {"沿着", "yan zhe"}, {"跟着", "gen zhe"}, {"笑着", "xiao zhe"}, {"想着", "xiang zhe"}, {"唱着", "chang zhe"},
	{"音乐", "yin yue"}, {"乐器", "yue qi"}, {"快乐", "kuai le"}, {"长大", "zhang da"}, {"长高", "zhang gao"}, {"长夜", "chang ye"}, {"长路", "chang lu"}, {"成长", "cheng zhang"},
	{"重来", "chong lai"}, {"重新", "chong xin"}, {"重复", "chong fu"}, {"重要", "zhong yao"}, {"行走", "xing zou"}, {"银行", "yin hang"}, {"一行", "yi hang"},
	{"朝阳", "chao yang"}, {"朝着", "chao zhe"}, {"归还", "gui huan"}, {"还有", "hai you"}, {"还是", "hai shi"}, {"还给", "huan gei"},
	{"觉得", "jue de"}, {"懂得", "dong de"}, {"得到", "de dao"}, {"得要", "dei yao"}, {"只要", "zhi yao"}, {"一只", "yi zhi"},
	{"的时候", "de shi hou"}, {"地上", "di shang"}, {"慢慢地", "man man de"}, {"轻轻地", "qing qing de"}, {"漂泊", "piao bo"},
}

func zhReadings(notes []music.Note) []string {
	read := make([]string, len(notes))
	for i := range notes {
		if read[i] != "" {
			continue
		}
		for _, phrase := range zhPhrases {
			a := []rune(phrase.word)
			if i+len(a) > len(notes) {
				continue
			}
			ok := true
			for j, r := range a {
				if strings.TrimSpace(notes[i+j].Lyric) != string(r) {
					ok = false
					break
				}
			}
			if ok {
				copy(read[i:], strings.Fields(phrase.read))
				break
			}
		}
	}
	for i, n := range notes {
		if p := strings.TrimSpace(n.Phoneme); p != "" {
			read[i] = pinyinKey(p)
			continue
		}
		if read[i] != "" {
			continue
		}
		s := strings.TrimSpace(n.Lyric)
		if s == "" || s == "-" {
			read[i] = "la"
			continue
		}
		r := []rune(s)
		if len(r) == 1 && unicode.Is(unicode.Han, r[0]) {
			y := pinyin.LazyPinyin(s, pinyin.NewArgs())
			if len(y) == 1 {
				read[i] = pinyinKey(y[0])
			}
		} else {
			read[i] = pinyinKey(s)
		}
	}
	return read
}

// SuggestedMandarin returns the automatic reading used by the Mandarin
// voice, ignoring only this note's explicit override.
func SuggestedMandarin(t *music.Track, id int) string {
	for i, n := range t.Notes {
		if n.ID == id {
			notes := append([]music.Note(nil), t.Notes...)
			notes[i].Phoneme = ""
			p := zhReadings(notes)[i]
			if _, ok := zhTable[p]; ok {
				return p
			}
			return ""
		}
	}
	return ""
}

type mandarinNote struct {
	music.Note
	phones []mandarinPhone
}

func mandarinScore(p *music.Project, source int, opt MandarinOptions) ([]mandarinNote, error) {
	t := p.Track(source)
	if t == nil || t.Kind == music.Drums || t.Kind == music.Audio || len(t.Notes) == 0 {
		return nil, errors.New("请选择一条有音符的单声部旋律")
	}
	words := zhReadings(t.Notes)
	out := make([]mandarinNote, len(t.Notes))
	for i, n := range t.Notes {
		if i > 0 && n.Start < t.Notes[i-1].End() {
			return nil, fmt.Errorf("第 %d 小节有重叠音符，请先拆成单声部", n.Start/p.BarTicks()+1)
		}
		if n.Pitch < 43 || n.Pitch > 80 {
			return nil, fmt.Errorf("第 %d 个音符超出千亚纪的可用音域 G2–G♯5，推荐 C3–G5", i+1)
		}
		if p.Frames(n.Dur) < music.Rate*78/1000 || p.Frames(n.Dur) > 20*music.Rate {
			return nil, fmt.Errorf("第 %d 个音符的时值需在 78 毫秒至 20 秒之间", i+1)
		}
		read := words[i]
		if opt.Vocalise {
			read = "la"
		}
		ph := zhTable[read]
		if len(ph) == 0 {
			text := n.Lyric
			if n.Phoneme != "" {
				text = n.Phoneme
			}
			return nil, fmt.Errorf("第 %d 个音符「%s」不是可唱的普通话音节；每音填一个字，或在“发音”填对应拼音", i+1, text)
		}
		out[i] = mandarinNote{n, ph}
	}
	return out, nil
}

func (b MandarinBank) Validate(p *music.Project, id int, opt MandarinOptions) error {
	if err := b.check(); err != nil {
		return err
	}
	_, err := mandarinScore(p, id, opt)
	return err
}
func phraseBoundZH(p *music.Project, notes []mandarinNote) int {
	for i := 1; i < len(notes); i++ {
		gap := p.Frames(notes[i].Start - notes[i-1].End())
		if gap >= music.Rate*36/100 || p.Frames(notes[i].End()-notes[0].Start) > 12*music.Rate ||
			(gap >= music.Rate*95/1000 && p.Frames(notes[i].Start-notes[0].Start) >= music.Rate*45/10) {
			return i
		}
	}
	return len(notes)
}
func frameZH(p *music.Project, tick int) int { return (p.Frames(tick) + hopZH/2) / hopZH }
func attackZH(phone string) int {
	switch phone {
	case "s", "sh", "x", "f", "h":
		return 8
	case "ch", "q", "c", "p", "t", "k":
		return 7
	case "zh", "j", "z":
		return 6
	case "m", "n", "l", "r":
		return 4
	case "y", "w":
		return 3
	default:
		return 4
	}
}

type mandarinPart struct {
	first, last      int // Absolute audio frames, not PPQ. Each network frame uses hopZH samples.
	frames           int
	ids, dur, lang   []int64
	f0, air, tension []float32
}

func mandarinPhrase(p *music.Project, t *music.Track, notes []mandarinNote) mandarinPart {
	type span struct{ left, at, end, onset, coda int }
	spans := make([]span, len(notes))
	for i, n := range notes {
		a, e := frameZH(p, n.Start), frameZH(p, n.End())
		length := max(5, e-a)
		if len(n.phones) > 1 && n.phones[0].kind == 'c' {
			k := min(attackZH(n.phones[0].name), max(2, length/3))
			left := max(0, a-k)
			if i > 0 {
				prev := spans[i-1]
				// Consonants start before the vowel beat whenever there
				// is room, but may not steal another note's entire vowel.
				left = max(left, prev.at+max(3, (prev.end-prev.at)/2))
			}
			spans[i].left = min(max(0, e-3), left)
			spans[i].onset = k
			if a-left < k {
				a = min(max(a, left+k), e-3)
			}
			spans[i].onset = max(1, a-left)
		} else {
			spans[i].left = a
		}
		spans[i].at, spans[i].end = a, e
	}
	// Each nucleus starts on a musical frame; short articulation gaps
	// sustain until the next consonant rather than injecting silence.
	for i, s := range spans {
		end := s.end
		if i+1 < len(spans) {
			nx := spans[i+1].left
			if nx-end <= 3 {
				end = nx
			}
		}
		spans[i].end = max(s.at+1, end)
		n := notes[i]
		if n.phones[len(n.phones)-1].kind == 'n' && len(n.phones) > 1 {
			spans[i].coda = min(7, max(1, (spans[i].end-s.at)/5))
		}
	}
	first := spans[0].left
	part := mandarinPart{first: first * hopZH, last: spans[len(spans)-1].end * hopZH}
	add := func(id int64, width int, lang int64) {
		if width < 1 {
			return
		}
		part.ids = append(part.ids, id)
		part.dur = append(part.dur, int64(width))
		part.lang = append(part.lang, lang)
		part.frames += width
	}
	add(2, leadingZH, 0)
	for i, s := range spans {
		if i > 0 {
			add(2, s.left-spans[i-1].end, 0)
		}
		n := notes[i]
		start, end := 0, len(n.phones)
		if s.onset > 0 {
			add(n.phones[0].id, s.onset, 14)
			start++
		}
		body := s.end - s.at - s.coda
		if s.coda > 0 {
			end--
		}
		// Rare spellings with several vowel phones share the nucleus.
		// Ordinary Chinese entries use one vowel and an optional nasal.
		mainPhones := n.phones[start:end]
		if len(mainPhones) == 0 {
			add(n.phones[len(n.phones)-1].id, s.end-s.at, 14)
		} else {
			for j, ph := range mainPhones {
				add(ph.id, (body*(j+1))/len(mainPhones)-(body*j)/len(mainPhones), 14)
			}
			if s.coda > 0 {
				add(n.phones[len(n.phones)-1].id, s.coda, 14)
			}
		}
	}
	add(2, trailingZH, 0)
	part.f0 = make([]float32, part.frames)
	part.air = make([]float32, part.frames)
	part.tension = make([]float32, part.frames)
	ix := 0
	for i := range part.f0 {
		at := first + i - leadingZH
		for ix+1 < len(notes) && at >= spans[ix+1].left {
			ix++
		}
		n := notes[ix]
		lenSec := float64(p.Frames(n.Dur)) / music.Rate
		off := max(0, min(lenSec, float64(at*hopZH-p.Frames(n.Start))/music.Rate))
		notePitch := localEnvelope(n.Note, t, off/max(.001, lenSec), off)
		if ix > 0 && at-spans[ix].left <= 3 && spans[ix].left-spans[ix-1].end <= 4 {
			prev := notes[ix-1]
			gap := float64(at-spans[ix].left+1) / 4
			prevLast := float64(p.Frames(prev.Dur)) / music.Rate
			notePitch = localEnvelope(prev.Note, t, 1, prevLast)*(1-gap) + notePitch*gap
		}
		part.f0[i] = float32(music.Hz(notePitch))
		part.air[i] = -17 + float32(min(100, t.Breath+n.Breath))*.08
		part.tension[i] = float32(n.Vel-80) * .018
	}
	return part
}

func (part mandarinPart) write(w io.Writer) error {
	for _, v := range []any{[]uint32{uint32(len(part.ids)), uint32(part.frames), 20}, part.ids, part.dur, part.lang, part.f0, part.air, part.tension} {
		if err := binary.Write(w, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	return nil
}

func (b MandarinBank) Sing(token context.Context, p *music.Project, id int, o MandarinOptions, progress func(float64)) ([]float32, error) {
	if token.Err() != nil {
		return nil, token.Err()
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if err := b.check(); err != nil {
		return nil, err
	}
	notes, err := mandarinScore(p, id, o)
	if err != nil {
		return nil, err
	}
	total := len(notes)
	ctx, cancel := context.WithTimeout(token, 90*time.Second+time.Duration(p.Duration()/music.Rate)*8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(b.Directory, "hs-chiaki.exe"))
	child.HideConsole(cmd)
	cmd.Dir = b.Directory
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var log bytes.Buffer
	cmd.Stderr = &log
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	closed := false
	defer func() {
		if !closed {
			cancel()
			_ = in.Close()
			_ = cmd.Wait()
		}
	}()
	fail := func(err error) error {
		timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
		_ = in.Close()
		cancel()
		_ = cmd.Wait()
		closed = true
		if token.Err() != nil {
			return token.Err()
		}
		if timedOut {
			return errors.New("这段中文人声生成超时，请将长人声拆成几条较短的乐句后重试")
		}
		if msg := log.String(); strings.Contains(msg, "VC++") {
			return errors.New("千亚纪无法启动，请安装 Microsoft Visual C++ x64 Redistributable，或重新解压声库组件")
		} else if msg != "" {
			line := strings.TrimSpace(strings.Split(msg, "\n")[0])
			return fmt.Errorf("千亚纪合成失败：%s", line)
		}
		return fmt.Errorf("千亚纪合成未完成：%w", err)
	}
	pcm := make([]float32, p.Duration())
	reader := bufio.NewReaderSize(out, 32768)
	writer := bufio.NewWriterSize(in, 32768)
	for len(notes) > 0 {
		n := phraseBoundZH(p, notes)
		part := mandarinPhrase(p, p.Track(id), notes[:n])
		if err = part.write(writer); err == nil {
			err = writer.Flush()
		}
		if err != nil {
			return nil, fail(err)
		}
		var count uint32
		if err = binary.Read(reader, binary.LittleEndian, &count); err != nil {
			return nil, fail(err)
		}
		if int(count) != part.frames*hopZH {
			return nil, fail(errors.New("歌声采样长度异常"))
		}
		chunk := make([]float32, int(count))
		if err = binary.Read(reader, binary.LittleEndian, chunk); err != nil {
			return nil, fail(err)
		}
		left := part.first
		// Retain a short decay into rests. Near a boundary avoid joining
		// residual voicing underneath the following phrase's onset.
		right := min(len(pcm), part.last+3*hopZH)
		if n < len(notes) {
			right = min(right, max(part.last, (frameZH(p, notes[n].Start)-10)*hopZH))
		}
		for k := left; k < right; k++ {
			x := chunk[k-left+leadingZH*hopZH]
			if math.IsNaN(float64(x)) || x > 2 || x < -2 {
				return nil, fail(errors.New("合成采样超出范围"))
			}
			fade := min(1., float32(k-left)/105, float32(right-k)/350)
			pcm[k] = x * fade
		}
		notes = notes[n:]
		if progress != nil {
			progress(float64(total-len(notes)) / float64(total))
		}
		if token.Err() != nil {
			return nil, fail(token.Err())
		}
	}
	_ = in.Close()
	err = cmd.Wait()
	closed = true
	if err != nil {
		if token.Err() != nil {
			return nil, token.Err()
		}
		return nil, fmt.Errorf("千亚纪渲染中断：%w", err)
	}
	var peak float32
	for _, x := range pcm {
		peak = max(peak, x, -x)
	}
	if peak < .0001 {
		return nil, errors.New("千亚纪没有生成有效歌声")
	}
	gain := min(3., .84/peak)
	for i := range pcm {
		pcm[i] *= gain
	}
	return pcm, nil
}

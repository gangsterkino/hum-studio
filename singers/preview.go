package singers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/mp4"
)

// Clip is an audition buffer. Nothing in the project or export path refers
// to these buffers. Only the publisher's original excerpt is auditioned.
type Clip struct {
	Sound *audio.Sound
	Peaks [120]float32
}

const maxBytes = 10 << 20

var client = &http.Client{
	Timeout: 25 * time.Second,
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || r.URL.Host != via[0].URL.Host || len(via) > 3 {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// Preview contacts a fixed, public HTTPS source on explicit request. No
// title, lyrics, recorded audio or project metadata leave the computer.
func Preview(ctx context.Context, id string) (*Clip, error) {
	v, ok := Lookup(id)
	if !ok {
		return nil, errors.New("没有这位歌手的试听源")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.media, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "HumStudio/0.2 (Windows; public preview)")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s 连接失败，请重试或打开来源页：%w", v.Source, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s 返回 %d，请打开来源页试听", v.Source, resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, errors.New("试听片段过大，请打开来源页")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("试听片段过大，请打开来源页")
	}
	clip, err := decode(ctx, data)
	if err != nil {
		return nil, fmt.Errorf("无法播放此片段：%w", err)
	}
	return clip, nil
}

func decode(ctx context.Context, data []byte) (*Clip, error) {
	d, _, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if x, ok := d.(io.Closer); ok {
		defer x.Close()
	}
	rate, ch := d.SampleRate(), d.Channels()
	if rate < 8000 || rate > 96000 || ch < 1 || ch > 2 {
		return nil, errors.New("音频参数不受支持")
	}
	maxSamples := rate * ch * 30
	buf := make([]float32, 8192)
	pcm := make([]float32, 0, min(maxSamples, rate*ch*8))
	for len(pcm) < maxSamples {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		n, e := d.Read(buf)
		pcm = append(pcm, buf[:min(n, maxSamples-len(pcm))]...)
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		if n == 0 {
			return nil, io.ErrNoProgress
		}
	}
	if len(pcm) < rate*ch/4 {
		return nil, errors.New("没有可播放的声音")
	}
	c := new(Clip)
	var peak float32
	var counts [120]int
	for i, x := range pcm {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return nil, errors.New("无效采样")
		}
		k := i * len(c.Peaks) / len(pcm)
		c.Peaks[k] += x * x
		counts[k]++
		peak = max(peak, x, -x)
	}
	if peak < .0001 {
		return nil, errors.New("试听片段为静音")
	}
	// Fade the audition boundary, not the source. Keep relative dynamics.
	fade := rate / 32
	for i, x := range pcm {
		f := min(1, float32((len(pcm)-1-i)/ch)/float32(fade))
		pcm[i] = x * f / max(peak, 1)
	}
	var maxRMS float32
	for i, x := range c.Peaks {
		c.Peaks[i] = float32(math.Sqrt(float64(x) / float64(max(counts[i], 1))))
		maxRMS = max(maxRMS, c.Peaks[i])
	}
	for i, x := range c.Peaks {
		c.Peaks[i] = x / maxRMS
	}
	c.Sound = audio.NewSound(rate, ch, pcm)
	return c, nil
}

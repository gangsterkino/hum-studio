package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/aiff"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/mp4"
	_ "github.com/egoist/mygo/audio/vorbis"
	mic "github.com/egoist/mygo/plugins/audiocapture"
	"humstudio/music"
)

var AudioExts = []string{"wav", "mp3", "flac", "ogg", "aif", "aiff", "m4a", "aac"}

func LoadAudio(path string) (ch int, samples []float32, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()
	return ReadAudio(f)
}

// ReadAudio decodes a seekable audio stream to the project sample rate.
func ReadAudio(f io.ReadSeeker) (ch int, samples []float32, err error) {
	d, _, err := audio.NewDecoder(f)
	if err != nil {
		return 0, nil, fmt.Errorf("无法解码此音频：%w", err)
	}
	if closer, ok := d.(io.Closer); ok {
		defer closer.Close()
	}
	src := mic.Format{SampleRate: d.SampleRate(), Channels: d.Channels()}
	ch = src.Channels
	if ch < 1 || ch > 2 || src.SampleRate < 8000 || src.SampleRate > 192000 {
		return 0, nil, errors.New("请选择 8–192 kHz 的单声道或立体声音频")
	}
	if d.Len() > int64(music.MaxMinutes*60*src.SampleRate) {
		return 0, nil, errors.New("音频超过 20 分钟")
	}
	resampler := mic.NewResampler(src, mic.Format{SampleRate: rate, Channels: ch})
	input := make([]float32, ch*4096)
	output := make([]float32, resampler.MaxOutputSamples(len(input))+ch*256)
	for {
		n, e := d.Read(input)
		if n > 0 {
			count := resampler.Process(output, input[:n])
			samples = append(samples, output[:count]...)
			if len(samples) > music.MaxTakeFrames*ch {
				return 0, nil, errors.New("音频超过 20 分钟")
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, nil, e
		}
		if n == 0 {
			return 0, nil, io.ErrNoProgress
		}
	}
	n := resampler.Flush(output)
	samples = append(samples, output[:n]...)
	if len(samples) == 0 {
		return 0, nil, errors.New("没有可用的音频采样")
	}
	for i, v := range samples {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return 0, nil, errors.New("音频包含无效采样")
		}
		samples[i] = min(1, max(-1, v))
	}
	return ch, samples, nil
}

// Record is invoked only by the user's explicit record command. No loopback,
// background recording or microphone initialization happens on launch.
type CaptureOptions struct {
	DeviceID string
	Backend  mic.Backend
	Limit    int
	Ready    func()
	Meter    func(frames int, peak float32)
}

func Record(ctx context.Context, o CaptureOptions) ([]float32, error) {
	if o.Limit <= 0 {
		o.Limit = music.MaxTakeFrames
	}
	r, err := mic.Open(mic.Options{DeviceID: o.DeviceID, Backend: o.Backend, Format: mic.Format{Channels: 1, SampleRate: rate}, FrameDuration: 20 * time.Millisecond})
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err = r.Start(); err != nil {
		return nil, err
	}
	if o.Ready != nil {
		o.Ready()
	}
	buf := make([]float32, rate/40)
	var result []float32
	var peak float32
	prev := 0
	for len(result) < o.Limit {
		n, e := r.ReadFloat32(ctx, buf)
		if n > 0 {
			n = min(n, o.Limit-len(result))
			result = append(result, buf[:n]...)
			for _, v := range buf[:n] {
				peak = max(peak, v, -v)
			}
			if len(result)-prev >= rate/25 && o.Meter != nil {
				o.Meter(len(result), peak)
				peak = 0
				prev = len(result)
			}
		}
		if e != nil {
			if errors.Is(e, context.Canceled) || e == io.EOF {
				break
			}
			return result, e
		}
	}
	r.RequestStop()
	if len(result) < rate/10 {
		return nil, errors.New("录音不足 0.1 秒，请再试一次")
	}
	if dropped := r.DroppedFrames(); dropped > 0 {
		return result, fmt.Errorf("设备丢失了 %d 帧，已保留其余录音", dropped)
	}
	return result, nil
}

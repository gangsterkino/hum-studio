// Package storage handles portable projects and exchange formats. A .hum
// archive stores lossless float32 takes once and indexes them by stable ID.
package storage

import (
	"archive/zip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"humstudio/music"
)

// Atomic writes a complete new file next to the target before replacing it.
func Atomic(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".hum-write-*.tmp")
	if err != nil {
		return err
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	if err = write(f); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func FileName(s string) string {
	n := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`\/:*?"<>|`, r) {
			return '_'
		}
		return r
	}, s)
	r := []rune(n)
	r = r[:min(64, len(r))]
	n = strings.TrimRight(string(r), " .")
	if n == "" {
		n = "Hum Studio"
	}
	return n
}
func Save(path string, p *music.Project) error {
	return Atomic(path, func(w io.Writer) error { return WriteProject(w, p) })
}
func WriteProject(w io.Writer, p *music.Project) error {
	if err := p.Validate(); err != nil {
		return err
	}
	z := zip.NewWriter(w)
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if len(data) > 64<<20 {
		return errors.New("工程清单超过 64 MiB，请减少音高包络或拆分工程")
	}
	manifest, err := z.Create("project.json")
	if err != nil {
		return err
	}
	if _, err = manifest.Write(data); err != nil {
		return err
	}
	for _, a := range p.Takes {
		f, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("audio/%d.f32le", a.ID), Method: zip.Store})
		if err != nil {
			return err
		}
		for k := 0; k < len(a.Samples); k += 16384 {
			if err = binary.Write(f, binary.LittleEndian, a.Samples[k:min(k+16384, len(a.Samples))]); err != nil {
				return err
			}
		}
	}
	return z.Close()
}
func Load(path string) (*music.Project, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("无法打开 Hum 工程：%w", err)
	}
	defer z.Close()
	return readArchive(&z.Reader)
}

// ReadProject opens an in-memory portable .hum with the same validation as Load.
func ReadProject(r io.ReaderAt, size int64) (*music.Project, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	return readArchive(z)
}
func readArchive(z *zip.Reader) (*music.Project, error) {
	files := map[string]*zip.File{}
	for _, f := range z.File {
		files[f.Name] = f
	}
	manifest := files["project.json"]
	if manifest == nil || manifest.UncompressedSize64 > 64<<20 {
		return nil, errors.New("缺少有效的工程清单")
	}
	f, err := manifest.Open()
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(f)
	f.Close()
	if err != nil {
		return nil, err
	}
	p := new(music.Project)
	if err = json.Unmarshal(b, p); err != nil {
		return nil, fmt.Errorf("无法读取工程清单：%w", err)
	}
	var total uint64
	for _, a := range p.Takes {
		if a == nil || a.Channels < 1 || a.Channels > 2 {
			return nil, errors.New("录音通道无效")
		}
		file := files[fmt.Sprintf("audio/%d.f32le", a.ID)]
		if file == nil || file.UncompressedSize64%uint64(4*a.Channels) != 0 || file.UncompressedSize64 > uint64(4*a.Channels*music.MaxTakeFrames) {
			return nil, errors.New("录音素材缺失或大小无效")
		}
		total += file.UncompressedSize64
		if total > music.MaxTakeBytes {
			return nil, errors.New("工程录音超过 1.5 GiB")
		}
		if err = readTake(file, a); err != nil {
			return nil, err
		}
	}
	if err = p.Validate(); err != nil {
		return nil, err
	}
	for _, t := range p.Tracks {
		t.Sort()
	}
	return p, nil
}
func readTake(file *zip.File, a *music.Take) error {
	f, err := file.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	a.Samples = make([]float32, int(file.UncompressedSize64/4))
	for i := 0; i < len(a.Samples); i += 16384 {
		view := a.Samples[i:min(i+16384, len(a.Samples))]
		if err = binary.Read(f, binary.LittleEndian, view); err != nil {
			return err
		}
		for _, v := range view {
			if v > 1 || v < -1 || math.IsNaN(float64(v)) {
				return errors.New("工程包含无效采样")
			}
		}
	}
	if _, err = io.Copy(io.Discard, f); err != nil {
		return err
	}
	a.Index()
	return nil
}

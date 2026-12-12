package native

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/ebitengine/oto/v3"
)

type AudioSettings struct {
	Format     string
	SampleRate int
	Bitrate    int
	Bits       int
	Channels   int
}

func (s AudioSettings) Validate() error {
	if s.Format != "wav" && s.Format != "mp3" {
		return fmt.Errorf("unsupported output format")
	}
	if s.SampleRate != 24000 && s.SampleRate != 32000 && s.SampleRate != 44100 && s.SampleRate != 48000 {
		return fmt.Errorf("unsupported sample rate")
	}
	if s.Channels != 1 && s.Channels != 2 {
		return fmt.Errorf("unsupported channel count")
	}
	if s.Bits != 16 && s.Bits != 24 && s.Bits != 32 {
		return fmt.Errorf("unsupported PCM depth")
	}
	valid := map[int]bool{48: true, 64: true, 96: true, 128: true, 160: true, 192: true, 256: true, 320: true}
	if s.Format == "mp3" && (!valid[s.Bitrate] || (s.SampleRate == 24000 && s.Bitrate > 160)) {
		return fmt.Errorf("unsupported MP3 bitrate for selected sample rate")
	}
	return nil
}
func WriteAudio(output string, samples []float32, s AudioSettings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if len(samples) == 0 {
		return fmt.Errorf("empty audio")
	}
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(output), ".kokoro-*.wav")
	if err != nil {
		return err
	}
	src := f.Name()
	defer os.Remove(src)
	size := len(samples) * 4
	if size > int(^uint32(0))-36 {
		f.Close()
		return fmt.Errorf("audio too long")
	}
	b := new(bytes.Buffer)
	b.WriteString("RIFF")
	binary.Write(b, binary.LittleEndian, uint32(36+size))
	b.WriteString("WAVEfmt ")
	binary.Write(b, binary.LittleEndian, uint32(16))
	binary.Write(b, binary.LittleEndian, uint16(3))
	binary.Write(b, binary.LittleEndian, uint16(1))
	binary.Write(b, binary.LittleEndian, uint32(24000))
	binary.Write(b, binary.LittleEndian, uint32(96000))
	binary.Write(b, binary.LittleEndian, uint16(4))
	binary.Write(b, binary.LittleEndian, uint16(32))
	b.WriteString("data")
	binary.Write(b, binary.LittleEndian, uint32(size))
	if _, err = f.Write(b.Bytes()); err == nil {
		for _, sample := range samples {
			if math.IsNaN(float64(sample)) || math.IsInf(float64(sample), 0) {
				sample = 0
			}
			if err = binary.Write(f, binary.LittleEndian, sample); err != nil {
				break
			}
		}
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	ext := "." + s.Format
	tmp, err := os.CreateTemp(filepath.Dir(output), ".kokoro-out-*"+ext)
	if err != nil {
		return err
	}
	dst := tmp.Name()
	tmp.Close()
	defer os.Remove(dst)
	args := []string{"-v", "error", "-nostdin", "-y", "-i", src, "-ar", strconv.Itoa(s.SampleRate), "-ac", strconv.Itoa(s.Channels)}
	if s.Format == "mp3" {
		args = append(args, "-codec:a", "libmp3lame", "-b:a", strconv.Itoa(s.Bitrate)+"k", "-abr", "0")
	} else {
		args = append(args, "-codec:a", fmt.Sprintf("pcm_s%dle", s.Bits))
	}
	args = append(args, dst)
	cmd := exec.Command("ffmpeg", args...)
	hideProcess(cmd)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("audio encoding failed: %w: %s", err, output)
	}
	return os.Rename(dst, output)
}

var audioOnce sync.Once
var audioCtx *oto.Context
var audioErr error

func Play(path string) (*oto.Player, error) {
	// Decode to a fixed PCM format, then hand playback and device management to Go/oto.
	cmd := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-i", path, "-f", "s16le", "-acodec", "pcm_s16le", "-ar", "48000", "-ac", "2", "-")
	hideProcess(cmd)
	pcm, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot decode audio: %w", err)
	}
	audioOnce.Do(func() {
		var ready chan struct{}
		audioCtx, ready, audioErr = oto.NewContext(&oto.NewContextOptions{SampleRate: 48000, ChannelCount: 2, Format: oto.FormatSignedInt16LE})
		if audioErr == nil {
			<-ready
		}
	})
	if audioErr != nil {
		return nil, audioErr
	}
	player := audioCtx.NewPlayer(bytes.NewReader(pcm))
	player.Play()
	return player, nil
}

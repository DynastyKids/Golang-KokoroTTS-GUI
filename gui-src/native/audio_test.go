package native

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestAudioSettings(t *testing.T) {
	for _, s := range []AudioSettings{{"mp3", 24000, 48, 16, 1}, {"mp3", 48000, 320, 16, 2}, {"wav", 44100, 48, 24, 1}} {
		if err := s.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if err := (AudioSettings{"mp3", 24000, 320, 16, 1}).Validate(); err == nil {
		t.Fatal("unsupported MP3 rate and bitrate accepted")
	}
}

func TestPlaybackIntegration(t *testing.T) {
	path := os.Getenv("KOKORO_TEST_PLAY")
	if path == "" {
		t.Skip("playback test not configured")
	}
	p, err := Play(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if !p.IsPlaying() {
		t.Fatal("player did not start")
	}
	time.Sleep(100 * time.Millisecond)
}

func TestAudioEncodings(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe unavailable")
	}
	samples := make([]float32, 24000)
	for i := range samples {
		samples[i] = float32(0.2 * math.Sin(2*math.Pi*440*float64(i)/24000))
	}
	for _, s := range []AudioSettings{{"mp3", 24000, 48, 16, 1}, {"mp3", 48000, 192, 16, 2}, {"wav", 44100, 48, 24, 2}} {
		path := filepath.Join(t.TempDir(), "audio."+s.Format)
		if err := WriteAudio(path, samples, s); err != nil {
			t.Fatal(err)
		}
		b, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name,sample_rate,channels,bits_per_sample,bit_rate", "-of", "json", path).Output()
		if err != nil {
			t.Fatal(err)
		}
		var data struct {
			Streams []struct {
				Codec    string `json:"codec_name"`
				Rate     string `json:"sample_rate"`
				Channels int    `json:"channels"`
				Bits     int    `json:"bits_per_sample"`
				Bitrate  string `json:"bit_rate"`
			} `json:"streams"`
		}
		if err = json.Unmarshal(b, &data); err != nil || len(data.Streams) != 1 {
			t.Fatalf("invalid probe: %s %v", b, err)
		}
		v := data.Streams[0]
		if v.Channels != s.Channels || v.Rate != fmt.Sprint(s.SampleRate) {
			t.Fatalf("bad audio format: %+v", v)
		}
		if s.Format == "mp3" && v.Bitrate != fmt.Sprint(s.Bitrate*1000) {
			t.Fatalf("bad MP3 bitrate: %+v", v)
		}
		if s.Format == "wav" && v.Bits != s.Bits {
			t.Fatalf("bad WAV depth: %+v", v)
		}
	}
}

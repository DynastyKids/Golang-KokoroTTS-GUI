package native

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIntegration(t *testing.T) {
	root := os.Getenv("KOKORO_TEST_ROOT")
	if root == "" {
		t.Skip("native integration assets not configured")
	}
	e, err := Open(root, os.Getenv("KOKORO_TEST_MODELS"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, v := range []struct{ voice, lang string }{{"af_heart", "en-us"}, {"am_adam", "en-us"}, {"bf_emma", "en-gb"}, {"bm_george", "en-gb"}} {
		a, err := e.Synthesize("Hello, this is an offline speech synthesis test.", v.voice, v.lang, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(a) < 24000 {
			t.Fatalf("short audio: %d", len(a))
		}
		if err = WriteAudio(filepath.Join(t.TempDir(), v.voice+".mp3"), a, AudioSettings{Format: "mp3", SampleRate: 24000, Bitrate: 48, Bits: 16, Channels: 1}); err != nil {
			t.Fatal(err)
		}
	}
	pause, err := e.Synthesize("Hello. [[pause:2s]] Goodbye.", "af_heart", "en-us", 1)
	if err != nil {
		t.Fatal(err)
	}
	run, best := 0, 0
	for _, v := range pause {
		if v == 0 {
			run++
			if run > best {
				best = run
			}
		} else {
			run = 0
		}
	}
	if best < 48000 {
		t.Fatalf("explicit pause too short: %d samples", best)
	}
}

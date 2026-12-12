package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kokorotts/gui/native"
)

func TestValidModelsRequiresBothFiles(t *testing.T) {
	dir := t.TempDir()
	if validModels(dir) {
		t.Fatal("empty folder accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "kokoro-v1.0.onnx"), []byte("model"), 0600); err != nil {
		t.Fatal(err)
	}
	if validModels(dir) {
		t.Fatal("folder without voice file accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "voices-v1.0.bin"), []byte("voices"), 0600); err != nil {
		t.Fatal(err)
	}
	if !validModels(dir) {
		t.Fatal("folder with both files rejected")
	}
}

func TestGenerateNativeIntegration(t *testing.T) {
	root := os.Getenv("KOKORO_TEST_ROOT")
	if root == "" {
		t.Skip("native integration assets not configured")
	}
	out := filepath.Join(t.TempDir(), "speech.mp3")
	req := request{Action: "generate", Text: "This is an offline Go synthesis test.", Voices: []string{"af_heart"}, Outputs: []string{out}, Speeds: []float64{1}, Langs: []string{"en-us"}, ModelDir: os.Getenv("KOKORO_TEST_MODELS")}
	results, err := generate(root, req, native.AudioSettings{Format: "mp3", SampleRate: 24000, Bitrate: 48, Bits: 16, Channels: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Seconds <= 0 {
		t.Fatalf("unexpected result: %+v", results)
	}
	if info, err := os.Stat(out); err != nil || info.Size() == 0 {
		t.Fatalf("output missing: %v", err)
	}
}

func TestVoiceCategories(t *testing.T) {
	for _, tc := range []struct{ id, language, part string }{
		{"af_heart", "en-us", "US Female"}, {"am_adam", "en-us", "US Male"},
		{"bf_emma", "en-gb", "UK Female"}, {"bm_george", "en-gb", "UK Male"},
	} {
		if got := voiceLanguage(tc.id); got != tc.language {
			t.Errorf("%s language = %s", tc.id, got)
		}
		if label := voiceLabel(tc.id); !strings.Contains(label, tc.part) || !strings.Contains(label, tc.id) {
			t.Errorf("unexpected label %q", label)
		}
	}
}

func TestSpeedInput(t *testing.T) {
	for _, s := range []string{"0.5", "1", "1.25", "2.0"} {
		if _, err := parseSpeed(s); err != nil {
			t.Errorf("valid speed %q rejected", s)
		}
	}
	for _, s := range []string{"", "0.4", "2.1", "NaN", "Inf", "abc"} {
		if _, err := parseSpeed(s); err == nil {
			t.Errorf("invalid speed %q accepted", s)
		}
	}
}

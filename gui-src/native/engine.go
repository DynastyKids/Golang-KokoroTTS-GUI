package native

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

//go:embed vocab.json
var vocabData []byte

type Engine struct {
	session *ort.DynamicAdvancedSession
	ph      *phonemizer
	voices  map[string][]float32
	vocab   map[string]int64
}

var ortMu sync.Mutex

func Open(root, modelDir string) (*Engine, error) {
	ortMu.Lock()
	fail := func(err error) (*Engine, error) { ortMu.Unlock(); return nil, err }
	library := "libonnxruntime.so"
	if runtime.GOOS == "windows" {
		library = "onnxruntime.dll"
	}
	if runtime.GOOS == "darwin" {
		library = "libonnxruntime.dylib"
	}
	ort.SetSharedLibraryPath(filepath.Join(root, "runtime", library))
	if err := ort.InitializeEnvironment(); err != nil {
		return fail(err)
	}
	e := &Engine{voices: map[string][]float32{}}
	var err error
	e.session, err = ort.NewDynamicAdvancedSession(filepath.Join(modelDir, "kokoro-v1.0.onnx"), []string{"input_ids", "style", "speed"}, []string{"waveform"}, nil)
	if err != nil {
		ort.DestroyEnvironment()
		return fail(err)
	}
	e.ph, err = newPhonemizer(filepath.Join(root, "runtime"))
	if err != nil {
		e.session.Destroy()
		ort.DestroyEnvironment()
		return fail(err)
	}
	err = json.Unmarshal(bytes.TrimPrefix(vocabData, []byte{0xef, 0xbb, 0xbf}), &e.vocab)
	if err != nil {
		e.Close()
		return nil, err
	}
	r, err := zip.OpenReader(filepath.Join(modelDir, "voices-v1.0.bin"))
	if err != nil {
		e.Close()
		return nil, err
	}
	defer r.Close()
	for _, f := range r.File {
		if !strings.HasSuffix(f.Name, ".npy") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			e.Close()
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 4<<20))
		rc.Close()
		if err != nil {
			e.Close()
			return nil, err
		}
		voice, err := decodeNPY(data)
		if err != nil {
			e.Close()
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		e.voices[strings.TrimSuffix(filepath.Base(f.Name), ".npy")] = voice
	}
	if len(e.voices) == 0 {
		e.Close()
		return nil, fmt.Errorf("no voice profiles found")
	}
	return e, nil
}
func (e *Engine) Close() {
	if e.ph != nil {
		e.ph.close()
	}
	if e.session != nil {
		e.session.Destroy()
	}
	ort.DestroyEnvironment()
	ortMu.Unlock()
}
func decodeNPY(b []byte) ([]float32, error) {
	if len(b) < 12 || !bytes.Equal(b[:6], []byte("\x93NUMPY")) {
		return nil, fmt.Errorf("invalid numpy header")
	}
	off := 10
	n := int(binary.LittleEndian.Uint16(b[8:10]))
	if b[6] >= 2 {
		off = 12
		n = int(binary.LittleEndian.Uint32(b[8:12]))
	}
	if n < 0 || off+n > len(b) {
		return nil, fmt.Errorf("invalid numpy header length")
	}
	h := string(b[off : off+n])
	if !strings.Contains(h, "<f4") || strings.Contains(h, "True") {
		return nil, fmt.Errorf("unsupported profile format")
	}
	b = b[off+n:]
	if len(b)%4 != 0 || len(b) < 256*4 {
		return nil, fmt.Errorf("invalid profile data")
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out, nil
}

var pausePattern = regexp.MustCompile(`\[\[pause:([1-5])s\]\]`)
var sentencePattern = regexp.MustCompile(`[^.!?\n]+[.!?\n]*`)

func (e *Engine) Synthesize(text, voice, lang string, speed float32) ([]float32, error) {
	style, ok := e.voices[voice]
	if !ok {
		return nil, fmt.Errorf("unknown voice %s", voice)
	}
	var audio []float32
	indices := pausePattern.FindAllStringSubmatchIndex(text, -1)
	start := 0
	for _, m := range indices {
		part, err := e.speech(text[start:m[0]], style, lang, speed)
		if err != nil {
			return nil, err
		}
		audio = append(audio, part...)
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		audio = append(audio, make([]float32, n*24000)...)
		start = m[1]
	}
	part, err := e.speech(text[start:], style, lang, speed)
	if err != nil {
		return nil, err
	}
	audio = append(audio, part...)
	if len(audio) == 0 {
		return nil, fmt.Errorf("no speech to synthesize")
	}
	return audio, nil
}
func (e *Engine) speech(text string, style []float32, lang string, speed float32) ([]float32, error) {
	var all []float32
	for _, sentence := range sentencePattern.FindAllString(text, -1) {
		sentence = strings.TrimSpace(sentence)
		if sentence == "" {
			continue
		}
		words := strings.Fields(sentence)
		for len(words) > 0 {
			n := len(words)
			if n > 30 {
				n = 30
			}
			piece := strings.Join(words[:n], " ")
			words = words[n:]
			phon, err := e.ph.phonemize(piece, lang)
			if err != nil {
				return nil, err
			}
			var tokens []int64
			for _, r := range phon {
				if v, ok := e.vocab[string(r)]; ok {
					tokens = append(tokens, v)
				}
			}
			if len(tokens) == 0 {
				continue
			}
			for len(tokens) > 0 {
				end := len(tokens)
				if end > 450 {
					end = 450
					for i := end; i > 300; i-- {
						if tokens[i-1] == e.vocab[" "] {
							end = i
							break
						}
					}
				}
				samples, err := e.infer(tokens[:end], style, speed)
				if err != nil {
					return nil, err
				}
				all = append(all, samples...)
				tokens = tokens[end:]
				if len(tokens) > 0 {
					all = append(all, make([]float32, 2400)...)
				}
			}
			if len(words) > 0 {
				all = append(all, make([]float32, 2400)...)
			}
		}
		all = append(all, make([]float32, 6000)...)
	}
	return all, nil
}
func (e *Engine) infer(tokens []int64, voice []float32, speed float32) ([]float32, error) {
	index := len(tokens) - 1
	if index >= len(voice)/256 {
		index = len(voice)/256 - 1
	}
	if index < 0 {
		return nil, fmt.Errorf("empty phonemes")
	}
	style := voice[index*256 : (index+1)*256]
	padded := append([]int64{0}, tokens...)
	padded = append(padded, 0)
	a, err := ort.NewTensor(ort.NewShape(1, int64(len(padded))), padded)
	if err != nil {
		return nil, err
	}
	defer a.Destroy()
	b, err := ort.NewTensor(ort.NewShape(1, 256), style)
	if err != nil {
		return nil, err
	}
	defer b.Destroy()
	c, err := ort.NewTensor(ort.NewShape(1), []float32{speed})
	if err != nil {
		return nil, err
	}
	defer c.Destroy()
	out := make([]ort.Value, 1)
	if err = e.session.Run([]ort.Value{a, b, c}, out); err != nil {
		return nil, err
	}
	defer out[0].Destroy()
	tensor, ok := out[0].(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("unexpected model output")
	}
	return append([]float32(nil), tensor.GetData()...), nil
}

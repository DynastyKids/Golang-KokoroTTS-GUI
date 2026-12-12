package main

import (
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ebitengine/oto/v3"
	"kokorotts/gui/native"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

type request struct {
	Action   string    `json:"action"`
	Text     string    `json:"text,omitempty"`
	Voices   []string  `json:"voices,omitempty"`
	Outputs  []string  `json:"outputs,omitempty"`
	Speeds   []float64 `json:"speeds,omitempty"`
	Langs    []string  `json:"langs,omitempty"`
	Path     string    `json:"path,omitempty"`
	ModelDir string    `json:"model_dir,omitempty"`
}

func validModels(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	for _, name := range []string{"kokoro-v1.0.onnx", "voices-v1.0.bin"} {
		file, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return false
		}
		info, err := file.Stat()
		var first [1]byte
		_, readErr := file.Read(first[:])
		_ = file.Close()
		if err != nil || !info.Mode().IsRegular() || readErr != nil {
			return false
		}
	}
	return true
}

func validateModel(root, dir string) error {
	if !validModels(dir) {
		return fmt.Errorf("model or voice file is missing or unreadable")
	}
	engine, err := native.Open(root, dir)
	if err != nil {
		return err
	}
	engine.Close()
	return nil
}

type result struct {
	Voice   string  `json:"voice"`
	Seconds float64 `json:"seconds"`
	Path    string  `json:"path"`
}

func voiceLabel(id string) string {
	var prefix string
	switch {
	case strings.HasPrefix(id, "af_"):
		prefix = "🇺🇸 🚺 US Female"
	case strings.HasPrefix(id, "am_"):
		prefix = "🇺🇸 🚹 US Male"
	case strings.HasPrefix(id, "bf_"):
		prefix = "🇬🇧 🚺 UK Female"
	case strings.HasPrefix(id, "bm_"):
		prefix = "🇬🇧 🚹 UK Male"
	default:
		return id
	}
	return prefix + " · " + id
}

func voiceLanguage(id string) string {
	if strings.HasPrefix(id, "bf_") || strings.HasPrefix(id, "bm_") {
		return "en-gb"
	}
	return "en-us"
}

func home() string {
	if d := os.Getenv("KOKORO_HOME"); d != "" {
		return d
	}
	p, e := os.Executable()
	if e != nil {
		return "."
	}
	return filepath.Dir(p)
}
func generate(root string, req request, settings native.AudioSettings) ([]result, error) {
	engine, err := native.Open(root, req.ModelDir)
	if err != nil {
		return nil, err
	}
	defer engine.Close()
	results := make([]result, 0, len(req.Voices))
	for i, voice := range req.Voices {
		samples, err := engine.Synthesize(req.Text, voice, req.Langs[i], float32(req.Speeds[i]))
		if err != nil {
			return nil, err
		}
		if err = native.WriteAudio(req.Outputs[i], samples, settings); err != nil {
			return nil, err
		}
		results = append(results, result{Voice: voice, Seconds: float64(len(samples)) / 24000, Path: req.Outputs[i]})
	}
	return results, nil
}
func setupFont() {
	if os.Getenv("FYNE_FONT") != "" {
		return
	}
	var paths []string
	switch runtime.GOOS {
	case "windows":
		paths = []string{filepath.Join(os.Getenv("WINDIR"), "Fonts", "Deng.ttf")}
	}
	for _, p := range paths {
		if _, e := os.Stat(p); e == nil {
			_ = os.Setenv("FYNE_FONT", p)
			return
		}
	}
}

type player struct {
	card             *widget.Card
	label            *widget.Label
	play, stop, save *widget.Button
	speed            *widget.Slider
	speedEntry       *widget.Entry
	audio            *oto.Player
	playGeneration   int
	path             string
}

func newPlayer(root string, w fyne.Window, number int) *player {
	p := &player{}
	p.label = widget.NewLabel("No audio generated")
	p.play = widget.NewButton("▶ Play", func() {
		if p.path == "" {
			return
		}
		p.playGeneration++
		generation := p.playGeneration
		path := p.path
		p.play.Disable()
		p.stop.Enable()
		go func() {
			audio, err := native.Play(path)
			fyne.Do(func() {
				if generation != p.playGeneration {
					if audio != nil {
						_ = audio.Close()
					}
					return
				}
				if err != nil {
					p.play.Enable()
					p.stop.Disable()
					dialog.ShowError(err, w)
					return
				}
				p.audio = audio
				go func() {
					for audio.IsPlaying() {
						time.Sleep(100 * time.Millisecond)
					}
					fyne.Do(func() {
						if generation != p.playGeneration {
							return
						}
						_ = audio.Close()
						p.audio = nil
						p.play.Enable()
						p.stop.Disable()
					})
				}()
			})
		}()
	})
	p.play.Disable()
	p.stop = widget.NewButton("■ Stop", func() {
		p.playGeneration++
		if p.audio != nil {
			_ = p.audio.Close()
			p.audio = nil
		}
		p.play.Enable()
		p.stop.Disable()
	})
	p.stop.Disable()
	p.speed = widget.NewSlider(0.5, 2.0)
	p.speed.Step = 0.1
	p.speed.SetValue(1.0)
	p.speedEntry = widget.NewEntry()
	p.speedEntry.SetText("1.0")
	p.speed.OnChanged = func(v float64) { p.speedEntry.SetText(strconv.FormatFloat(v, 'f', -1, 64)) }
	p.speedEntry.OnChanged = func(s string) {
		if v, err := parseSpeed(s); err == nil && v != p.speed.Value {
			p.speed.SetValue(v)
		}
	}
	p.save = widget.NewButton("Save As…", func() {
		if p.path == "" {
			return
		}
		source := p.path
		data, err := os.ReadFile(source)
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			if writer == nil {
				return
			}
			if _, err = writer.Write(data); err != nil {
				_ = writer.Close()
				dialog.ShowError(err, w)
				return
			}
			if err = writer.Close(); err != nil {
				dialog.ShowError(err, w)
				return
			}
		}, w)
		ext := strings.ToLower(filepath.Ext(source))
		d.SetFileName(fmt.Sprintf("kokoro-preview-%d%s", number, ext))
		d.SetFilter(storage.NewExtensionFileFilter([]string{ext}))
		d.Show()
	})
	p.save.Disable()
	entryBox := container.NewGridWrap(fyne.NewSize(55, 36), p.speedEntry)
	controls := container.NewBorder(nil, nil, widget.NewLabel("Speed"), container.NewHBox(entryBox, p.play, p.stop, p.save), p.speed)
	p.card = widget.NewCard(fmt.Sprintf("Audio Preview %d", number), "", container.NewVBox(p.label, controls))
	return p
}

func parseSpeed(text string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || v < 0.5 || v > 2.0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("speed must be between 0.5 and 2.0")
	}
	return v, nil
}
func (p *player) clear() {
	p.playGeneration++
	if p.audio != nil {
		_ = p.audio.Close()
		p.audio = nil
	}
	p.path = ""
	p.label.SetText("No audio generated")
	p.play.Disable()
	p.stop.Disable()
	p.save.Disable()
}
func (p *player) set(r result) {
	p.path = r.Path
	p.label.SetText(fmt.Sprintf("%s · %.1f seconds", r.Voice, r.Seconds))
	p.play.Enable()
	p.save.Enable()
}

func main() {
	setupFont()
	root := home()
	a := app.NewWithID("local.kokorotts.gui")
	w := a.NewWindow("Kokoro TTS")
	w.Resize(fyne.NewSize(1080, 720))
	status := widget.NewLabel("Ready · offline")
	status.Wrapping = fyne.TextWrapWord
	var gen *widget.Button
	defaultModels := filepath.Join(root, "models")
	if !validModels(defaultModels) && validModels(root) {
		defaultModels = root
	}
	modelDir := a.Preferences().StringWithFallback("model_directory", defaultModels)
	settings := native.AudioSettings{Format: a.Preferences().StringWithFallback("audio_format", "mp3"), SampleRate: a.Preferences().IntWithFallback("audio_rate", 24000), Bitrate: a.Preferences().IntWithFallback("audio_bitrate", 48), Bits: a.Preferences().IntWithFallback("audio_bits", 16), Channels: a.Preferences().IntWithFallback("audio_channels", 1)}
	if settings.Validate() != nil {
		settings = native.AudioSettings{Format: "mp3", SampleRate: 24000, Bitrate: 48, Bits: 16, Channels: 1}
	}
	configureAudio := func() {
		format := widget.NewSelect([]string{"mp3", "wav"}, nil)
		format.SetSelected(settings.Format)
		rate := widget.NewSelect([]string{"24000", "32000", "44100", "48000"}, nil)
		rate.SetSelected(strconv.Itoa(settings.SampleRate))
		bitrate := widget.NewSelect([]string{"48", "64", "96", "128", "160", "192", "256", "320"}, nil)
		bitrate.SetSelected(strconv.Itoa(settings.Bitrate))
		depth := widget.NewSelect([]string{"16", "24", "32"}, nil)
		depth.SetSelected(strconv.Itoa(settings.Bits))
		channels := widget.NewSelect([]string{"1", "2"}, nil)
		channels.SetSelected(strconv.Itoa(settings.Channels))
		update := func(s string) {
			if s == "mp3" {
				bitrate.Enable()
				depth.Disable()
			} else {
				bitrate.Disable()
				depth.Enable()
			}
		}
		format.OnChanged = update
		update(format.Selected)
		info := widget.NewLabel("MP3 uses constant bitrate (CBR). Bit depth applies to WAV PCM only. Higher sample rates resample the 24 kHz model output.")
		info.Wrapping = fyne.TextWrapWord
		fields := container.NewVBox(widget.NewForm(widget.NewFormItem("Format", format), widget.NewFormItem("Sample rate (Hz)", rate), widget.NewFormItem("MP3 bitrate (kbps)", bitrate), widget.NewFormItem("WAV bit depth", depth), widget.NewFormItem("Channels", channels)), info)
		dialog.ShowCustomConfirm("Audio Output", "Apply", "Cancel", fields, func(ok bool) {
			if !ok {
				return
			}
			sampleRate, _ := strconv.Atoi(rate.Selected)
			br, _ := strconv.Atoi(bitrate.Selected)
			bits, _ := strconv.Atoi(depth.Selected)
			ch, _ := strconv.Atoi(channels.Selected)
			next := native.AudioSettings{Format: format.Selected, SampleRate: sampleRate, Bitrate: br, Bits: bits, Channels: ch}
			if err := next.Validate(); err != nil {
				dialog.ShowError(err, w)
				return
			}
			settings = next
			a.Preferences().SetString("audio_format", next.Format)
			a.Preferences().SetInt("audio_rate", next.SampleRate)
			a.Preferences().SetInt("audio_bitrate", next.Bitrate)
			a.Preferences().SetInt("audio_bits", next.Bits)
			a.Preferences().SetInt("audio_channels", next.Channels)
			status.SetText(fmt.Sprintf("Output: %s · %d Hz · %d channel(s)", strings.ToUpper(next.Format), next.SampleRate, next.Channels))
		}, w)
	}
	historyPath := filepath.Join(root, "history.json")
	historyItems, historyErr := loadHistory(historyPath)
	var rebuildMenu func()
	busy := false
	download := func() {
		u, _ := url.Parse("https://github.com/thewh1teagle/kokoro-onnx/releases/tag/model-files-v1.1")
		if err := a.OpenURL(u); err != nil {
			dialog.ShowError(err, w)
		}
	}
	// A required picker cannot be dismissed until a model loads or the app exits.
	var modelPicker func(required bool)
	modelPicker = func(required bool) {
		entry := widget.NewEntry()
		entry.SetText(modelDir)
		entry.SetPlaceHolder("Local folder or network share (UNC path)")
		message := widget.NewLabel("Select a folder containing kokoro-v1.0.onnx and voices-v1.0.bin.")
		message.Wrapping = fyne.TextWrapWord
		var modal *dialog.CustomDialog
		browse := widget.NewButton("Browse…", func() {
			dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
				if err != nil {
					message.SetText(err.Error())
					return
				}
				if uri != nil {
					entry.SetText(uri.Path())
				}
			}, w)
		})
		use := widget.NewButton("Use this folder", nil)
		use.OnTapped = func() {
			candidate := strings.TrimSpace(entry.Text)
			use.Disable()
			browse.Disable()
			message.SetText("Checking model and voice files…")
			go func() {
				err := validateModel(root, candidate)
				fyne.Do(func() {
					use.Enable()
					browse.Enable()
					if err != nil {
						message.SetText("Unable to load this model. Check both files and try another folder.")
						return
					}
					modelDir = candidate
					a.Preferences().SetString("model_directory", candidate)
					status.SetText("Ready · offline")
					gen.Enable()
					modal.Hide()
				})
			}()
		}
		buttons := []fyne.CanvasObject{browse, widget.NewButton("Download models…", download), use}
		if required {
			buttons = append(buttons, widget.NewButton("Exit", func() { w.Close() }))
		} else {
			buttons = append(buttons, widget.NewButton("Cancel", func() { modal.Hide() }))
		}
		content := container.NewVBox(message, entry, container.NewGridWithColumns(2, buttons...))
		modal = dialog.NewCustomWithoutButtons("Model folder", content, w)
		modal.Resize(fyne.NewSize(620, 240))
		modal.Show()
	}
	text := widget.NewMultiLineEntry()
	text.SetPlaceHolder("Enter speech text here…")
	text.Wrapping = fyne.TextWrapWord
	players := make([]*player, 4)
	for i := range players {
		players[i] = newPlayer(root, w, i+1)
	}
	left := container.NewBorder(widget.NewLabelWithStyle("Speech Text", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), nil, nil, nil, text)
	voices := []string{"af_heart", "af_sarah", "af_bella", "af_nicole", "af_sky", "af_alloy", "af_aoede", "af_jessica", "af_kore", "af_nova", "af_river", "am_adam", "am_echo", "am_eric", "am_fenrir", "am_liam", "am_michael", "am_onyx", "am_puck", "am_santa", "bf_alice", "bf_emma", "bf_isabella", "bf_lily", "bm_daniel", "bm_fable", "bm_george", "bm_lewis"}
	labels := make([]string, 0, len(voices))
	voiceIDs := make(map[string]string, len(voices))
	for _, id := range voices {
		label := voiceLabel(id)
		labels = append(labels, label)
		voiceIDs[label] = id
	}
	voiceSelects := make([]*widget.Select, 4)
	for i := range voiceSelects {
		voiceSelects[i] = widget.NewSelect(labels, nil)
		voiceSelects[i].SetSelected(labels[i])
	}
	count := 2
	voiceRows := container.NewVBox()
	previewArea := container.NewVBox()
	var plus, minus *widget.Button
	refreshVoices := func() {
		rows := make([]fyne.CanvasObject, 0, count*2)
		cards := make([]fyne.CanvasObject, 0, count)
		for i := 0; i < count; i++ {
			rows = append(rows, widget.NewLabel(fmt.Sprintf("Voice %d", i+1)), voiceSelects[i])
			cards = append(cards, players[i].card)
		}
		voiceRows.Objects = rows
		voiceRows.Refresh()
		columns := 2
		if count == 1 {
			columns = 1
		}
		previewArea.Objects = []fyne.CanvasObject{container.NewGridWithColumns(columns, cards...)}
		previewArea.Refresh()
		if count == 1 {
			minus.Disable()
		} else {
			minus.Enable()
		}
		if count == 4 {
			plus.Disable()
		} else {
			plus.Enable()
		}
	}
	plus = widget.NewButton("+", func() {
		if count < 4 {
			count++
			refreshVoices()
		}
	})
	minus = widget.NewButton("−", func() {
		if count > 1 {
			players[count-1].clear()
			count--
			refreshVoices()
		}
	})
	refreshVoices()
	pauses := []fyne.CanvasObject{}
	for i := 1; i <= 5; i++ {
		seconds := i
		pauses = append(pauses, widget.NewButton(fmt.Sprintf("%ds", seconds), func() {
			for _, r := range fmt.Sprintf(" [[pause:%ds]] ", seconds) {
				text.TypedRune(r)
			}
			w.Canvas().Focus(text)
		}))
	}
	progress := widget.NewProgressBarInfinite()
	progress.Hide()
	gen = widget.NewButton("Generate Voice", func() {
		dir := strings.TrimSpace(modelDir)
		if !validModels(dir) {
			dialog.ShowInformation("Model files missing", "The configured model files cannot be read. Choose a different folder from Settings > Model Folder.", w)
			return
		}
		a.Preferences().SetString("model_directory", dir)
		content := strings.TrimSpace(text.Text)
		if content == "" {
			dialog.ShowInformation("Speech Text", "Enter text before generating.", w)
			return
		}
		vs := make([]string, 0, count)
		outputSettings := settings
		speeds := make([]float64, 0, count)
		seen := make(map[string]bool)
		for i := 0; i < count; i++ {
			id := voiceIDs[voiceSelects[i].Selected]
			if id == "" || seen[id] {
				dialog.ShowInformation("Voice Selection", "Choose a different voice for each preview.", w)
				return
			}
			v, err := parseSpeed(players[i].speedEntry.Text)
			if err != nil {
				dialog.ShowInformation("Speech Speed", fmt.Sprintf("Preview %d: enter a speed between 0.5 and 2.0.", i+1), w)
				return
			}
			seen[id] = true
			vs = append(vs, id)
			speeds = append(speeds, v)
		}
		stamp := time.Now().Format("20060102-150405.000000000")
		outputs := []string{}
		for i := range vs {
			outputs = append(outputs, filepath.Join(root, "output", fmt.Sprintf("preview-%s-%d.%s", stamp, i+1, outputSettings.Format)))
		}
		langs := make([]string, 0, len(vs))
		for _, id := range vs {
			langs = append(langs, voiceLanguage(id))
		}
		req := request{Action: "generate", Text: content, Voices: vs, Outputs: outputs, Speeds: speeds, Langs: langs, ModelDir: dir}
		for _, p := range players {
			p.clear()
		}
		gen.Disable()
		plus.Disable()
		minus.Disable()
		busy = true
		rebuildMenu()
		progress.Show()
		status.SetText("Generating locally…")
		go func() {
			r, err := generate(root, req, outputSettings)
			fyne.Do(func() {
				busy = false
				gen.Enable()
				refreshVoices()
				progress.Hide()
				if err != nil {
					rebuildMenu()
					status.SetText("Generation failed")
					dialog.ShowError(err, w)
					return
				}
				for i := range r {
					if i < len(players) {
						players[i].set(r[i])
					}
				}
				status.SetText("Ready · select a preview to save")
				if historyErr == nil {
					historyItems = append([]historyItem{{When: time.Now(), Text: content, Voices: slices.Clone(vs), Speeds: slices.Clone(speeds), ModelDir: dir, Results: slices.Clone(r), Audio: &outputSettings}}, historyItems...)
					if len(historyItems) > historyLimit {
						historyItems = historyItems[:historyLimit]
					}
					if err := saveHistory(historyPath, historyItems); err != nil {
						status.SetText("Audio generated; history save failed: " + err.Error())
					}
				} else {
					status.SetText("Audio generated; existing history could not be read and was not overwritten.")
				}
				rebuildMenu()
			})
		}()
	})
	gen.Importance = widget.HighImportance
	voiceHeader := container.NewBorder(nil, nil, widget.NewLabelWithStyle("Voice Selection", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), container.NewHBox(minus, plus))
	choices := container.NewVScroll(container.NewVBox(voiceHeader, voiceRows, widget.NewSeparator(), widget.NewLabelWithStyle("Shortcut · add pause", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), container.NewGridWithColumns(5, pauses...), widget.NewLabel("Insert a pause at the cursor.")))
	right := container.NewBorder(nil, gen, nil, nil, choices)
	split := container.NewHSplit(left, right)
	split.Offset = 0.67
	w.SetContent(container.NewBorder(nil, container.NewVBox(progress, status), nil, nil, container.NewBorder(nil, previewArea, nil, nil, split)))
	saveMenu := make([]*fyne.MenuItem, 0, 6)
	for i := range players {
		index := i
		saveMenu = append(saveMenu, fyne.NewMenuItem(fmt.Sprintf("Save Preview %d As…", i+1), func() {
			if players[index].path != "" {
				players[index].save.OnTapped()
			}
		}))
	}
	saveMenu = append(saveMenu, fyne.NewMenuItemSeparator(), fyne.NewMenuItem("Exit", func() { w.Close() }))
	restoreHistory := func(item historyItem) {
		if busy || len(item.Voices) == 0 || len(item.Voices) > len(players) || len(item.Speeds) != len(item.Voices) {
			return
		}
		for _, id := range item.Voices {
			if _, ok := voiceIDs[voiceLabel(id)]; !ok {
				dialog.ShowInformation("History", "A voice in this record is not available.", w)
				return
			}
		}
		text.SetText(item.Text)
		if item.Audio != nil && item.Audio.Validate() == nil {
			settings = *item.Audio
		}
		count = len(item.Voices)
		for _, p := range players {
			p.clear()
		}
		for i, id := range item.Voices {
			voiceSelects[i].SetSelected(voiceLabel(id))
			players[i].speedEntry.SetText(strconv.FormatFloat(item.Speeds[i], 'f', -1, 64))
		}
		refreshVoices()
		missing := 0
		for i, r := range item.Results {
			if i >= count {
				break
			}
			if info, err := os.Stat(r.Path); err == nil && info.Mode().IsRegular() {
				players[i].set(r)
			} else {
				missing++
			}
		}
		status.SetText(fmt.Sprintf("History restored · %d missing audio file(s)", missing))
	}
	rebuildMenu = func() {
		historyMenu := make([]*fyne.MenuItem, 0, len(historyItems))
		for _, entry := range historyItems {
			item := entry
			menuItem := fyne.NewMenuItem(historyLabel(item), func() { restoreHistory(item) })
			menuItem.Disabled = busy
			historyMenu = append(historyMenu, menuItem)
		}
		if len(historyMenu) == 0 {
			empty := fyne.NewMenuItem("No recent generations", nil)
			empty.Disabled = true
			historyMenu = append(historyMenu, empty)
		}
		w.SetMainMenu(fyne.NewMainMenu(
			fyne.NewMenu("File", saveMenu...),
			fyne.NewMenu("Edit", fyne.NewMenuItem("Clear Speech Text", func() { text.SetText("") })),
			fyne.NewMenu("History", historyMenu...),
			fyne.NewMenu("Settings", fyne.NewMenuItem("Audio Output…", configureAudio), fyne.NewMenuItem("Model Folder…", func() { modelPicker(false) }), fyne.NewMenuItem("Download Models…", download)),
			fyne.NewMenu("Help", fyne.NewMenuItem("About", func() { dialog.ShowInformation("About Kokoro TTS", "Offline text-to-speech using Kokoro ONNX.", w) })),
		))
	}
	rebuildMenu()
	w.Show()
	gen.Disable()
	status.SetText("Checking model…")
	go func() {
		err := validateModel(root, modelDir)
		fyne.Do(func() {
			if err != nil {
				status.SetText("Model unavailable")
				modelPicker(true)
			} else {
				gen.Enable()
				status.SetText("Ready · offline")
			}
		})
	}()
	a.Run()
}

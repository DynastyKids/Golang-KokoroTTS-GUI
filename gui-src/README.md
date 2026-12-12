# Kokoro TTS desktop

Go/Fyne offline desktop interface. Go controls Kokoro ONNX inference, eSpeak NG phonemization and Oto audio playback; Python is not required at runtime. ONNX Runtime and eSpeak NG are native dependencies; FFmpeg must be installed and on PATH for WAV/MP3 encoding and decoding for playback. On Windows the ONNX and eSpeak libraries and espeak-ng-data live under runtime/ next to the application. Keep models/kokoro-v1.0.onnx and models/voices-v1.0.bin, or choose a different model folder in Settings.

Enter text, use + and − to select 1–4 different voices, set each preview's speed, then generate. US/UK pronunciation follows the selected voice. The pause buttons insert explicit silence tags. Long text is split into sentence/word groups; pronunciation and pauses can differ from the previous Python frontend. Generation is sequential with one model load.

Settings > Audio Output chooses WAV PCM or MP3 CBR. The default is MP3, 24 kHz, 48 kbps, mono. WAV exposes 16, 24 or 32-bit PCM; MP3 has a bitrate instead of PCM bit depth. 24 kHz MP3 permits up to 160 kbps; higher bitrates require 32 kHz or above. Kokoro produces 24 kHz audio; higher sample rates resample it rather than adding model detail. Stereo duplicates the mono model output.

History retains up to 50 successful generations in history.json. Selecting an item restores text, voices, speeds, audio settings and any preview files still present in output/. Existing history from the previous version remains readable.

## Build

Use Go, a C compiler, and the Fyne platform development requirements: https://docs.fyne.io/started/quick/. Run CGO_ENABLED=1 go build -o KokoroTTS .; use KokoroTTS.exe on Windows. Go dependencies include onnxruntime_go and Oto. The packaged runtime/ directory is specific to Windows x64. For Linux/macOS supply a compatible runtime/libonnxruntime.so or runtime/libonnxruntime.dylib, install espeak-ng and FFmpeg, and install the platform audio and graphics development libraries. Linux/macOS builds have not been tested. eSpeak NG and ONNX Runtime have their own licenses; preserve applicable notices when redistributing.

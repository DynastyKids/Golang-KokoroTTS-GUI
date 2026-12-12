//go:build windows

package native

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

type phonemizer struct {
	lib                              *syscall.DLL
	init, voice, phonemes, terminate *syscall.Proc
}

func newPhonemizer(dir string) (*phonemizer, error) {
	lib, err := syscall.LoadDLL(filepath.Join(dir, "espeak-ng.dll"))
	if err != nil {
		return nil, err
	}
	p := &phonemizer{lib: lib}
	for name, slot := range map[string]**syscall.Proc{"espeak_Initialize": &p.init, "espeak_SetVoiceByName": &p.voice, "espeak_TextToPhonemes": &p.phonemes, "espeak_Terminate": &p.terminate} {
		*slot, err = lib.FindProc(name)
		if err != nil {
			lib.Release()
			return nil, err
		}
	}
	path, err := syscall.BytePtrFromString(dir)
	if err != nil {
		return nil, err
	}
	sr, _, _ := p.init.Call(2, 0, uintptr(unsafe.Pointer(path)), 0)
	runtime.KeepAlive(path)
	if int32(sr) <= 0 {
		lib.Release()
		return nil, fmt.Errorf("espeak initialization failed: %d", int32(sr))
	}
	return p, nil
}
func (p *phonemizer) close() { p.terminate.Call(); p.lib.Release() }
func (p *phonemizer) phonemize(text, lang string) (string, error) {
	if lang == "en-gb" {
		lang = "en"
	}
	voice, err := syscall.BytePtrFromString(lang)
	if err != nil {
		return "", err
	}
	code, _, _ := p.voice.Call(uintptr(unsafe.Pointer(voice)))
	runtime.KeepAlive(voice)
	if code != 0 {
		return "", fmt.Errorf("espeak voice %s unavailable", lang)
	}
	bytes, err := syscall.ByteSliceFromString(text)
	if err != nil {
		return "", err
	}
	ptr := uintptr(unsafe.Pointer(&bytes[0]))
	var chunks []string
	for ptr != 0 {
		result, _, _ := p.phonemes.Call(uintptr(unsafe.Pointer(&ptr)), 1, 2)
		if result != 0 {
			var b []byte
			for i := uintptr(0); i < 1<<20; i++ {
				c := *(*byte)(unsafe.Pointer(result + i))
				if c == 0 {
					break
				}
				b = append(b, c)
			}
			chunks = append(chunks, string(b))
		}
	}
	runtime.KeepAlive(bytes)
	return strings.Join(chunks, " "), nil
}

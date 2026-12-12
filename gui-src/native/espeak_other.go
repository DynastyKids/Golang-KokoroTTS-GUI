//go:build !windows

package native

import (
	"os/exec"
	"strings"
)

type phonemizer struct{}

func newPhonemizer(dir string) (*phonemizer, error) {
	_, err := exec.LookPath("espeak-ng")
	return &phonemizer{}, err
}
func (p *phonemizer) close() {}
func (p *phonemizer) phonemize(text, lang string) (string, error) {
	b, e := exec.Command("espeak-ng", "-q", "--ipa=3", "-v", lang, text).Output()
	return strings.TrimSpace(string(b)), e
}

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kokorotts/gui/native"
)

const historyLimit = 50

type historyItem struct {
	When     time.Time             `json:"when"`
	Text     string                `json:"text"`
	Voices   []string              `json:"voices"`
	Speeds   []float64             `json:"speeds"`
	ModelDir string                `json:"model_dir"`
	Audio    *native.AudioSettings `json:"audio,omitempty"`
	Results  []result              `json:"results"`
}

func loadHistory(path string) ([]historyItem, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []historyItem
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	if len(items) > historyLimit {
		items = items[:historyLimit]
	}
	return items, nil
}

func saveHistory(path string, items []historyItem) error {
	if len(items) > historyLimit {
		items = items[:historyLimit]
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".history-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func historyLabel(item historyItem) string {
	txt := strings.Join(strings.Fields(item.Text), " ")
	r := []rune(txt)
	if len(r) > 38 {
		txt = string(r[:38]) + "…"
	}
	return fmt.Sprintf("%s · %s", item.When.Local().Format("2006-01-02 15:04"), txt)
}

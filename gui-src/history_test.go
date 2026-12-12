package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryRoundTripAndLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	items := make([]historyItem, 55)
	for i := range items {
		items[i] = historyItem{Text: fmt.Sprint(i), Voices: []string{"af_heart"}, Speeds: []float64{1}}
	}
	if err := saveHistory(path, items); err != nil {
		t.Fatal(err)
	}
	got, err := loadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 50 || got[0].Text != "0" || got[49].Text != "49" {
		t.Fatalf("unexpected history: %v", got)
	}
	if err := saveHistory(path, got[:1]); err != nil {
		t.Fatal(err)
	}
	got, err = loadHistory(path)
	if err != nil || len(got) != 1 {
		t.Fatalf("replace failed: %v %v", got, err)
	}
}

func TestHistoryRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadHistory(path); err == nil {
		t.Fatal("corrupt history accepted")
	}
}

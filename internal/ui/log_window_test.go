package ui

import (
	"encoding/json"
	"testing"

	mygoui "github.com/egoist/mygo/ui"
)

func TestLogCopyJSON(t *testing.T) {
	e := logEntry{seq: 1, time: "12:34:56", level: "WARN", message: "hello feed=x"}
	got := logCopyJSON(e)
	want := `{"time":"12:34:56","level":"WARN","message":"hello feed=x"}`
	if got != want {
		t.Fatalf("logCopyJSON() = %q, want %q", got, want)
	}

	raw := parseLogLine("panic: boom", 2)
	got = logCopyJSON(raw)
	want = `{"time":"","level":"","message":"panic: boom"}`
	if got != want {
		t.Fatalf("logCopyJSON(non-JSON) = %q, want %q", got, want)
	}

	escaped := logEntry{time: "12:34:56", level: "INFO", message: "say \"hi\"\nline"}
	var decoded map[string]string
	if err := json.Unmarshal([]byte(logCopyJSON(escaped)), &decoded); err != nil {
		t.Fatalf("logCopyJSON() produced invalid JSON: %v", err)
	}
	if decoded["message"] != escaped.message {
		t.Errorf("decoded message = %q, want %q", decoded["message"], escaped.message)
	}
}

func TestLogCopyTextGroupsRowParts(t *testing.T) {
	rowOf := map[uint64]int64{0: 7}
	parts := []mygoui.SelectedText{
		{Text: "12:34:56", Start: 0, End: 8},
		{Text: "WARN", Start: 0, End: 4},
		{Text: "消息 failure", Start: 0, End: 2},
	}
	got := logCopyText(parts, rowOf)
	want := "12:34:56 WARN 消息"
	if got != want {
		t.Fatalf("logCopyText() = %q, want %q", got, want)
	}

	parts = []mygoui.SelectedText{
		{Text: "first", Start: 0, End: 5},
		{Text: "second", Start: 0, End: 6},
	}
	got = logCopyText(parts, map[uint64]int64{})
	want = "first\nsecond"
	if got != want {
		t.Fatalf("logCopyText(unknown rows) = %q, want %q", got, want)
	}
}

func TestJoinLogSelectionKeepsRowsOnOneLine(t *testing.T) {
	parts := []logCopyPart{
		{text: "12:34:56", row: 1, ok: true},
		{text: "INFO", row: 1, ok: true},
		{text: "first", row: 1, ok: true},
		{text: "", row: 2, ok: true},
		{text: "12:34:57", row: 2, ok: true},
		{text: "ERROR", row: 2, ok: true},
		{text: "second", row: 2, ok: true},
	}
	got := joinLogSelection(parts)
	want := "12:34:56 INFO first\n12:34:57 ERROR second"
	if got != want {
		t.Fatalf("joinLogSelection() = %q, want %q", got, want)
	}
}

func TestLogSelectionSliceClampsRunes(t *testing.T) {
	if got := logSelectionSlice("消息abc", 0, 2); got != "消息" {
		t.Errorf("logSelectionSlice() = %q, want %q", got, "消息")
	}
	if got := logSelectionSlice("abc", 3, 0); got != "abc" {
		t.Errorf("logSelectionSlice(reversed) = %q, want %q", got, "abc")
	}
	if got := logSelectionSlice("abc", -2, 99); got != "abc" {
		t.Errorf("logSelectionSlice(clamped) = %q, want %q", got, "abc")
	}
}

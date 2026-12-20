package ui

import "testing"

func TestIntervalName(t *testing.T) {
	cases := map[string]string{
		"5m":      "5分钟",
		"5m0s":    "5分钟",
		"2h":      "2小时",
		"2h0m0s":  "2小时",
		"30m":     "30分钟",
		"7m":      "7m",
		"invalid": "invalid",
	}
	for in, want := range cases {
		if got := intervalName(in); got != want {
			t.Errorf("intervalName(%q) = %q, want %q", in, got, want)
		}
	}
}

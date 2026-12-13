package main

import "testing"

func TestStreamOf(t *testing.T) {
	cases := map[string]string{
		"rtmp://127.0.0.1:1935/live/e7":       "e7",
		"rtmp://localhost/live/drone/":        "drone",
		" rtmp://192.168.1.11:1935/live/cel ": "cel",
		"rtmps://x/live/a?token=1":            "a",
		"C:\\videos\\a.mp4":                   "",
		"srt://127.0.0.1:9000":                "",
		"":                                    "",
	}
	for in, want := range cases {
		if got := streamOf(in); got != want {
			t.Errorf("streamOf(%q) = %q, esperado %q", in, got, want)
		}
	}
	if matchesStream("rtmp://127.0.0.1/live/e7", "") {
		t.Error("nome vazio não deveria casar")
	}
}

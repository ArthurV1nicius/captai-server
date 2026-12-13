package main

import "testing"

func TestMatchScore(t *testing.T) {
	cases := []struct {
		name, query string
		want        int
	}{
		{"Cena 2", "cena 2", 0},
		{"Câmera Drone", "camera", 1},
		{"Abertura do Show", "show", 2},
		{"Palco", "alc", 3},
		{"Palco", "xyz", -1},
		{"Qualquer", "", 3},
		{"TRANSMISSÃO", "transmissao", 0},
	}
	for _, c := range cases {
		if got := matchScore(c.name, c.query); got != c.want {
			t.Errorf("matchScore(%q, %q) = %d, esperado %d", c.name, c.query, got, c.want)
		}
	}
}

package main

import (
	"slices"
	"testing"
)

func TestOptionsOfTheNextStart(t *testing.T) {
	for _, c := range []struct{ in, want []string }{
		{nil, nil},
		{[]string{"--background"}, nil},
		{[]string{"--after", "12", "--port", "80"}, []string{"--port", "80"}},
		{[]string{"-after=12", "--background=true", "--port=80"}, []string{"--port=80"}},
	} {
		if got := keptArgs(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%v became %v, want %v", c.in, got, c.want)
		}
	}
}

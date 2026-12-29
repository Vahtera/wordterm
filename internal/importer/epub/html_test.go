package epub

import (
	"strings"
	"testing"
)

func TestSloppyHTML(t *testing.T) {
	var got []string
	page := `<html><head><meta charset="utf-8"><link href="x"></head><body><p>a<br>b<img src="i"></p><hr><p>c<br></br>d<br/>e</p></body></html>`
	if err := paragraphs([]byte(page), false, func(string) {}, func(s string, _ bool) { got = append(got, s) }); err != nil {
		t.Fatal(err)
	}
	if want := "a|b|* * *|c|d|e"; strings.Join(got, "|") != want {
		t.Errorf("got %q, want %q", strings.Join(got, "|"), want)
	}
}

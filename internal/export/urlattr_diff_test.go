package export

import (
	"bufio"
	"bytes"
	"html/template"
	"math/rand"
	"testing"
)

func TestEscURLAttrMatchesTemplateRandomized(t *testing.T) {
	tmpl := template.Must(template.New("url").Parse(`<a href="{{.}}">`))
	rng := rand.New(rand.NewSource(2))
	alphabet := []byte("abcXYZ019 -_/!+&'\"<>%:,;=?@[](){}美味\x00\xff")
	for n := 0; n < 20000; n++ {
		l := rng.Intn(80)
		input := make([]byte, l)
		for i := range input {
			input[i] = alphabet[rng.Intn(len(alphabet))]
		}
		s := string(input)
		var want bytes.Buffer
		if err := tmpl.Execute(&want, s); err != nil {
			t.Fatal(err)
		}
		var raw bytes.Buffer
		bw := bufio.NewWriter(&raw)
		w := &helperHTMLWriter{bw: bw}
		w.writeString(`<a href="`)
		escURLAttr(w, s)
		w.writeString(`">`)
		if w.err != nil {
			t.Fatal(w.err)
		}
		if err := bw.Flush(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(raw.Bytes(), want.Bytes()) {
			t.Fatalf("escURLAttr(%q) = %q, template %q", s, raw.Bytes(), want.Bytes())
		}
	}
}

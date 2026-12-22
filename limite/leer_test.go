package limite

import (
	"os"
	"strings"
	"testing"
)

func TestLeerReglas(t *testing.T) {
	f, err := os.Open("../reglas.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := Leer(f)
	if err != nil || len(r) != 3 || r[0].Rafaga() != 200 || r[1].Rafaga() != 5 || r[1].SiFalla != Negar {
		t.Fatalf("%+v %v", r, err)
	}
	for _, malo := range []string{``, `{}`, `{"reglas":[{"nombre":"a","limite":1,"periodo":"un rato"}]}`,
		`{"reglas":[{"nombre":"a","limite":1,"periodo":"1s","rafga":3}]}`} {
		if _, err := Leer(strings.NewReader(malo)); err == nil {
			t.Errorf("aceptó %s", malo)
		}
	}
}

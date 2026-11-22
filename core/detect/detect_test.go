package detect_test

import (
	"math"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/detect"
)

const table = `item,tool,detected
1,x,true
2,x,true
3,x,true
4,x,false
1,y,true
2,y,false
3,y,false
4,y,false
`

func TestAnalyzeComputesRecallWilsonAndMcNemar(t *testing.T) {
	rep, err := detect.Analyze(strings.NewReader(table))
	if err != nil {
		t.Fatal(err)
	}
	x, y := rep.Tools[0], rep.Tools[1]
	if x.Tool != "x" || x.Detected != 3 || x.Items != 4 || x.Recall != 0.75 || y.Recall != 0.25 {
		t.Fatalf("%+v %+v", x, y)
	}
	if math.Abs(x.Lo-0.3006) > 1e-3 || math.Abs(x.Hi-0.9544) > 1e-3 {
		t.Fatalf("Wilson [%v, %v], want [0.3006, 0.9544]", x.Lo, x.Hi)
	}
	p := rep.Pairs[0]
	if p.OnlyA != 2 || p.OnlyB != 0 || !p.McNemar.Exact || math.Abs(p.McNemar.P-0.5) > 1e-12 {
		t.Fatalf("%+v", p)
	}
}

func TestAnalyzeRejectsBadInput(t *testing.T) {
	for name, in := range map[string]string{
		"empty":     "",
		"duplicate": "1,x,true\n1,x,false\n",
		"boolean":   "1,x,true\n2,x,maybe\n",
		"fields":    "1,x\n",
		"blank":     "1,,true\n",
	} {
		if _, err := detect.Analyze(strings.NewReader(in)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

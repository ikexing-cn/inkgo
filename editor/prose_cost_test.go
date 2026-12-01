package editor

import (
	"strings"
	"testing"
)

// Each 50-rune paragraph has three patterns and two nonoverlapping hits.
func decoCostEditor() *Editor {
	text := strings.Repeat("Mara rain Mara rain Mara "+strings.Repeat("x", 24)+"\n", 100)
	e := benchEditor(text, false)
	e.SetPatternDecorations([]PatternDecoration{{Pattern: "Mara", Style: DecoUnderlineDashed, HoverOnly: true}})
	var hits []Decoration
	for i := 0; i < 100; i++ {
		hits = append(hits,
			Decoration{Start: i*50 + 5, End: i*50 + 9, Style: DecoHighlight, Layer: 10, Exclusive: true},
			Decoration{Start: i*50 + 15, End: i*50 + 19, Style: DecoHighlight, Layer: 10, Exclusive: true},
		)
	}
	e.SetDecorations("find", hits)
	e.SetDecorations("marks", []Decoration{{Start: 30, End: 34, Style: DecoUnderlineSolid, Exclusive: true}})
	return e
}

func BenchmarkProsePatternsAndFind(b *testing.B) {
	for _, changing := range []bool{false, true} {
		name := "steady"
		if changing {
			name = "selection-change"
		}
		b.Run(name, func(b *testing.B) {
			e := decoCostEditor()
			e.rebuildPatterns()
			if e.Doc.Len() != 5000 || len(e.patternSpans) != 300 || len(e.exclusiveLayers["find"]) != 200 {
				b.Fatal(e.Doc.Len(), len(e.patternSpans), len(e.exclusiveLayers["find"]))
			}
			frame := func() {
				e.decoLayers()
				e.resolvedDecorations()
				e.visiblePatterns(0, e.lay.height, func(patternBox) {})
			}
			frame()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if changing {
					e.Select(i%2, i%2+1)
				}
				frame()
			}
		})
	}
}

//go:build darwin || (windows && (amd64 || arm64))

package text

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

var pieceStyles = []Style{
	{Size: 13},
	{Size: 13, Features: "tnum"},
	{Size: 13, Italic: true},
	{Size: 13, Weight: 600},
	{Size: 11, Features: "tnum"},
	{Size: 13, Family: "monospace", Features: "tnum"},
	{Size: 19.5, Features: "tnum"},
	{Size: 13, Lang: "zh-Hans", Features: "tnum"},
	{Size: 13, Family: "Arial"},
}

// pieceTexts are texts as a table's cells hold.
func pieceTexts(n int) []string {
	out := []string{
		"0", "a", "中", "1,234,567.89", "-42.5%", "2024-03-01 12:30:45", "9:05", "12:3x", "a:b", "::", "1:2:3",
		"订单已发货", "订单2024号", "第 12 行", "VIP客户A级", "AVATAR To We", "姓名，电话；地址。", "（测试）「引号」", "全角ＡＢＣ１２３", "{\"a\": 1, \"b\": \"中文\"}",
		"第一行⏎第二行", "SELECT * FROM t WHERE id = 1", " 前面有空格", "a  b", "100％", "x", "fi ffl", "->", "!=",
	}
	r := rand.New(rand.NewSource(1))
	han := []rune("的一是在不了有和人这中大为上个国我以要他时来用们生到作地于出就分对成会可主发年动同工也能下过子说产种面而方后多定行学法所民得经订单客户状态完成取消")
	punct := []rune("，。：；（）、《》")
	for range n {
		var b strings.Builder
		for range 1 + r.Intn(24) {
			switch r.Intn(8) {
			case 0, 1, 2:
				b.WriteRune(han[r.Intn(len(han))])
			case 3:
				b.WriteRune(punct[r.Intn(len(punct))])
			default:
				b.WriteRune(rune(asciiFirst + 1 + r.Intn(asciiCount-1)))
			}
		}
		out = append(out, b.String())
	}
	return out
}

// pieceSystems returns a System putting texts together and one that has the
// system shape them all.
func pieceSystems() (s, plain *System) {
	s, plain = newSystem(), newSystem()
	plain.noPieces = true
	return s, plain
}

func fontName(f *Font) string {
	if f == nil {
		return ""
	}
	return fmt.Sprint(f.Size, f.Ascent, f.Descent)
}

// samePieces reports how l differs from want by more than off DIPs.
func samePieces(l, want *Layout, off float64) string {
	if len(l.Lines) != 1 || len(want.Lines) != 1 {
		return fmt.Sprintf("%d lines, want %d", len(l.Lines), len(want.Lines))
	}
	a, b := &l.Lines[0], &want.Lines[0]
	switch {
	case l.Truncated != want.Truncated || a.End != b.End || a.Start != b.Start:
		return fmt.Sprintf("cut %v at %d, want %v at %d", l.Truncated, a.End, want.Truncated, b.End)
	case len(a.Glyphs) != len(b.Glyphs):
		return fmt.Sprintf("%d glyphs, want %d", len(a.Glyphs), len(b.Glyphs))
	case math.Abs(float64(a.Width-b.Width)) > off:
		return fmt.Sprintf("%v wide, want %v", a.Width, b.Width)
	case a.Height != b.Height || a.Baseline != b.Baseline:
		return fmt.Sprintf("%v high at %v, want %v at %v", a.Height, a.Baseline, b.Height, b.Baseline)
	}
	for i := range a.Glyphs {
		g, h := &a.Glyphs[i], &b.Glyphs[i]
		if g.ID != h.ID || g.Cluster != h.Cluster || g.Runes != h.Runes || g.Size != h.Size || fontName(g.Font) != fontName(h.Font) ||
			math.Abs(float64(g.X-h.X)) > off || g.Y != h.Y {
			return fmt.Sprintf("glyph %d is %+v, want %+v", i, *g, *h)
		}
	}
	return ""
}

// A text put together is what the system shapes: its glyphs within a quarter
// of a DIP, a pixel at a scale of 4, whole and cut short.
func TestPiecesMatchSystem(t *testing.T) {
	for _, style := range pieceStyles {
		t.Run(fmt.Sprintf("%v%v%v%v%v", style.Family, style.Size, style.Weight, style.Italic, style.Features), func(t *testing.T) {
			s, plain := pieceSystems()
			var worst float64
			for _, text := range pieceTexts(600) {
				for _, width := range []float32{0, 40, 90.5} {
					p := Params{Text: text, Style: style, Width: width, MaxLines: 1}
					got, want := s.Layout(p), plain.Layout(p)
					if diff := samePieces(got, want, 0.25); diff != "" {
						t.Errorf("%q in %v: %s", text, width, diff)
					}
					if len(got.Lines) == 1 && len(want.Lines) == 1 {
						worst = max(worst, math.Abs(float64(got.Lines[0].Width-want.Lines[0].Width)))
					}
				}
			}
			t.Logf("widths within %.4f DIP", worst)
			f := s.eng.(piecer).piecesOf(style)
			if f.disagreed || len(f.bad) > maxPieceBad/8 {
				t.Errorf("the style was left to the system (%d pairs differ)", len(f.bad))
			}
		})
	}
}

// pieced reports whether s put text together itself.
func pieced(s *System, p Params) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.engine().resetScratch()
	_, _, ok := s.pieceLine([]rune(p.Text), p, p.Width, p.MaxLines)
	return ok
}

// What is not Han, ASCII or their punctuation, and styles that need more than
// neighbours, are the system's.
func TestPiecesLeaveOut(t *testing.T) {
	s := newSystem()
	style := Style{Size: 13, Features: "tnum"}
	for _, text := range []string{"订单123", "12:30:45", "a b", "plain text", "第一行⏎第二行"} {
		if !pieced(s, Params{Text: text, Style: style, MaxLines: 1}) {
			t.Errorf("%q was not put together", text)
		}
	}
	for _, text := range []string{"😀", "订单😀", "e\u0301", "café", "שלום", "한국어", "かな", "ends ", "\t1", "\U00020000", "1\u200d2", "\ue000"} {
		if pieced(s, Params{Text: text, Style: style, MaxLines: 1}) {
			t.Errorf("%q was put together", text)
		}
	}
	for _, p := range []Params{
		{Text: "a1", MaxLines: 1, Style: Style{Size: 13, LetterSpacing: 1}},
		{Text: "a1", MaxLines: 1, Style: Style{Size: 13, Features: "frac"}},
		{Text: "a1", MaxLines: 1, Style: Style{Size: 13, Lang: "tr"}},
		{Text: "a1", MaxLines: 1, Style: Style{Size: 13}, TruncateMiddle: true},
		{Text: "a1", MaxLines: 1, Style: Style{Size: 13}, Ellipsis: "..."},
		{Text: "wraps over lines", Style: Style{Size: 13}, Width: 40},
	} {
		if pieced(s, p) {
			t.Errorf("%+v was put together", p)
		}
	}
}

// Pairs that turn out to differ from what the system shapes in a longer text
// go to it, and the others do not.
func TestPiecesLeaveBadPairs(t *testing.T) {
	s, plain := pieceSystems()
	style := Style{Size: 13, Features: "tnum"}
	p := Params{Text: "xAVy", Style: style, MaxLines: 1}
	if !pieced(s, p) {
		t.Fatal("the text was not put together")
	}
	f := s.eng.(piecer).piecesOf(style)
	f.asciiPairs['A'-asciiFirst]['V'-asciiFirst].advance += 3
	if diff := samePieces(s.Layout(p), plain.Layout(p), 1e-2); diff != "" {
		t.Errorf("a pair wrong by 3 was drawn: %s", diff)
	}
	if _, ok := f.bad[runePair{'A', 'V'}]; !ok || len(f.bad) != 1 || f.disagreed {
		t.Errorf("left out %v, disagreed %v; want the pair AV alone", f.bad, f.disagreed)
	}
	if pieced(s, Params{Text: "AV", Style: style, MaxLines: 1}) {
		t.Error("a pair that differs is still put together")
	}
	if !pieced(s, Params{Text: "AB", Style: style, MaxLines: 1}) {
		t.Error("a pair beside one that differs is not put together")
	}
}

// What is kept is bounded, and goes with the fonts it was measured in.
func TestPiecesCacheBoundsAndForgets(t *testing.T) {
	s := newSystem()
	style := Style{Size: 13}
	var b strings.Builder
	for i := range maxPieceGlyphs + 100 {
		b.WriteRune(rune(0x3400 + i))
		if b.Len() > 300 {
			s.Layout(Params{Text: b.String(), Style: style, MaxLines: 1})
			b.Reset()
		}
	}
	f := s.eng.(piecer).piecesOf(style)
	if n := len(f.glyphs); n == 0 || n > maxPieceGlyphs {
		t.Errorf("%d characters kept, at most %d", n, maxPieceGlyphs)
	}
	for i := range maxPieceFonts + 8 {
		s.Layout(Params{Text: "12", Style: Style{Size: 8 + float32(i)/4}, MaxLines: 1})
	}
	s.mu.Lock()
	n := pieceFontsKept(s.eng)
	s.forgetAll(s.eng.(fontForgetter))
	left := pieceFontsKept(s.eng)
	s.mu.Unlock()
	if n == 0 || n > maxPieceFonts || left != 0 {
		t.Errorf("%d styles kept, at most %d, and %d after the fonts went", n, maxPieceFonts, left)
	}
}

// A size, a language or a family of its own does not take another's glyphs.
func TestPiecesFollowStyle(t *testing.T) {
	s, plain := pieceSystems()
	for range 2 {
		for _, lang := range []string{"", "zh-Hans", "ja", "en"} {
			s.SetLanguage(lang)
			plain.SetLanguage(lang)
			for _, size := range []float32{11, 13, 16.25} {
				for _, family := range []string{"", "monospace"} {
					p := Params{Text: "订单12号 直", Style: Style{Size: size, Family: family}, MaxLines: 1}
					if diff := samePieces(s.Layout(p), plain.Layout(p), 0.05); diff != "" {
						t.Errorf("%v %q in %q: %s", size, family, lang, diff)
					}
				}
			}
		}
		s.Forget()
		plain.Forget()
	}
}

var pieceSink *Layout

func benchmarkPieces(b *testing.B, plain bool, width float32) {
	s := newSystem()
	s.noPieces = plain
	style := Style{Size: 13, Features: "tnum"}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		i++
		pieceSink = s.Layout(Params{Text: fmt.Sprint("订单", i, "已完成 A", i%97), Style: style, Width: width, MaxLines: 1})
		if i%1000 == 0 {
			s.EndFrame()
		}
	}
}

func BenchmarkPieces(b *testing.B) {
	for _, c := range []struct {
		name  string
		plain bool
		width float32
	}{{"whole", false, 400}, {"whole-system", true, 400}, {"cut", false, 60}, {"cut-system", true, 60}} {
		b.Run(c.name, func(b *testing.B) { benchmarkPieces(b, c.plain, c.width) })
	}
}

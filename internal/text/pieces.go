package text

import "math"

// Single-line text of printable ASCII and Han characters, put together from
// its characters (pieceFont), so that a table scrolling through thousands of
// short texts that were not laid out before does not have the system shape
// each. The system shapes every character and every pair of neighbours once
// for a style, and an ellipsis ends what does not fit without shaping the
// text again.
//
// asciiFont (ascii.go) does so for ASCII in one font without features. This
// goes further: Han characters in the font the system falls back to, the
// spacing the system adds between them and Latin text, figures of one width
// (tnum) and ellipses. Everything else (emoji, combining characters,
// right-to-left text, other scripts, characters no font has, and pairs that
// join, as a ligature) is left to the system.
//
// Two Han characters side by side are taken not to move each other, as there
// are too many pairs to measure. The first texts of a style, and one in every
// few hundred after them, are shaped by the system too, and the pairs where
// the two differ are left to it from then on.

const (
	// maxPieces is the longest text put together, in runes; a text ending
	// with an ellipsis may be longer, as only what shows of it is.
	maxPieces = 4096
	// maxPieceGlyphs and maxPiecePairs bound the characters and the pairs
	// kept for a style beyond ASCII, and maxPieceFonts the styles.
	maxPieceGlyphs = 8192
	maxPiecePairs  = 16384
	maxPieceFonts  = 64
	// maxPieceBad is how many pairs may differ from the system's before the
	// style is left to it.
	maxPieceBad = 256
	// pieceTolerance is how far a glyph may be from where the system puts
	// it, in DIPs, along the whole text: a quarter of a pixel at a scale
	// of 4.
	pieceTolerance = 1.0 / 16
)

// piecer is an engine whose text is put together from pieces: piecesOf
// returns what it keeps for a style, or nil to shape its text itself.
type piecer interface {
	engine
	piecesOf(style Style) *pieceFont
	// shapeOne has the system itself shape text into one line.
	shapeOne(text []rune, style Style) []shapedLine
}

type runePair [2]rune

// pieceFont is what is known of the characters of a style.
type pieceFont struct {
	ascii      [asciiCount]numberGlyph
	asciiPairs [asciiCount]*[asciiCount]numberPair
	glyphs     map[rune]numberGlyph
	pairs      map[runePair]numberPair
	// colons are a colon between two digits or letters, which some fonts
	// raise: the advance of what is before it, and the colon.
	colons map[[3]rune]colonPiece
	// bad are the pairs found to differ from what the system shapes in a
	// longer text.
	bad            map[runePair]struct{}
	lines, checked uint64
	disagreed      bool
	// spaceApart is asciiFont's.
	spaceApart bool
}

type colonPiece struct {
	before float32
	colon  numberGlyph
}

// keptPieces is the pieceFonts of an engine by its key of a style.
type keptPieces[K comparable] map[K]*pieceFont

func (k *keptPieces[K]) of(key K, spaceApart bool) *pieceFont {
	f := (*k)[key]
	if f == nil {
		if *k == nil {
			*k = keptPieces[K]{}
		} else if len(*k) >= maxPieceFonts {
			clear(*k)
		}
		f = &pieceFont{spaceApart: spaceApart}
		(*k)[key] = f
	}
	return f
}

// isIdeograph reports whether r is a Han character of the blocks fonts draw
// on one em square.
func isIdeograph(r rune) bool { return r >= 0x3400 && r <= 0x9fff }

// pieceRune reports whether r may be put together: printable ASCII, Han
// characters, their punctuation and fullwidth forms, and the return symbol
// texts on one line show their line breaks as.
func pieceRune(r rune) bool {
	switch {
	case r <= asciiLast:
		return r >= asciiFirst
	case r < 0x3000:
		return r == 0x23ce
	case r <= 0x3029:
		return r != 0x3004
	}
	return isIdeograph(r) || r >= 0xff01 && r <= 0xff5e
}

// pieceStyle reports whether text of a style may be put together.
func pieceStyle(st *Style) bool {
	switch st.Features {
	case "", "tnum", "lnum", "tnum, lnum", "lnum, tnum":
	default:
		return false
	}
	return st.LetterSpacing == 0 && st.tabStop == 0 && (st.Lang == "" || !languageShapes(pieceLetter, st.Lang))
}

// pieceLetter is a text only the languages with letters of their own shapes
// shape otherwise (languageShapes).
var pieceLetter = []rune{'a'}

// pieceLine lays out text, a paragraph without newlines, on one line from
// its characters: whole, or, with cut, as much of it as fits width with an
// ellipsis. ok is false where the system is to lay it out. The line's glyphs
// are the System's, until the next text.
func (s *System) pieceLine(text []rune, p Params, width float32, maxLines int) (l shapedLine, cut, ok bool) {
	e, can := s.engine().(piecer)
	if !can || s.noPieces || p.TruncateMiddle || p.TruncateStart || p.Ellipsis != "" || p.Indent != 0 || !pieceStyle(&p.Style) {
		return l, false, false
	}
	n := len(text)
	if n > maxPieces && (width <= 0 || maxLines != 1) || !pieceRune(text[n-1]) || text[n-1] == ' ' {
		return l, false, false
	}
	// Texts that are out are most often so from their start.
	if !pieceRune(text[0]) {
		return l, false, false
	}
	f := e.piecesOf(p.Style)
	if f == nil || f.disagreed {
		return l, false, false
	}
	glyphs := s.pieceGlyphs[:0]
	defer func() { s.pieceGlyphs = glyphs[:0] }()
	x := 0.0
	limit := math.Inf(1)
	if width > 0 {
		limit = float64(width) + 1e-3
	}
	for i := range n {
		g, advance, usable := f.piece(text, i, p.Style, e)
		if !usable {
			return l, false, false
		}
		if x+float64(advance) > limit {
			cut = true
			break
		}
		glyphs = append(glyphs, Glyph{Font: g.font, ID: g.id, X: float32(x), Advance: advance, Cluster: i})
		x += float64(advance)
	}
	end := n
	if cut {
		if maxLines != 1 {
			return l, true, false // it wraps
		}
		if glyphs, end, ok = f.ellipsize(glyphs, text, p.Style, limit, e); !ok {
			return l, true, false
		}
	}
	if !f.trusts(s, e, text[:end], cut, p.Style, glyphs) {
		return l, cut, false
	}
	l = shapedLine{end: end, mark: end, runs: s.pieceRuns[:0]}
	for from := 0; from < len(glyphs); {
		to := from + 1
		for to < len(glyphs) && glyphs[to].Font == glyphs[from].Font {
			to++
		}
		l.runs = append(l.runs, shapedRun{font: glyphs[from].Font, start: min(from, end), end: min(to, end), glyphs: glyphs[from:to]})
		from = to
	}
	s.pieceRuns = l.runs[:0]
	return l, cut, true
}

// ellipsize ends the glyphs of the start of text with an ellipsis, taking
// off as many as it needs to fit limit, and the spaces before it, as
// System.ellipsize does: each with the room it takes before the character
// after it, too. It returns the runes kept.
func (f *pieceFont) ellipsize(glyphs []Glyph, text []rune, st Style, limit float64, e piecer) ([]Glyph, int, bool) {
	dots := f.glyph(ellipsis[0], st, e)
	if !dots.usable {
		return glyphs, 0, false
	}
	if float64(dots.advance) > limit {
		return glyphs[:0], 0, true // no room for the ellipsis itself
	}
	n := len(glyphs)
	for n > 0 {
		last := &glyphs[n-1]
		if text[n-1] == ' ' {
			n--
			continue
		}
		// The advance before the ellipsis, in place of that before the
		// character it hides.
		p := f.pair(text[n-1], ellipsis[0], st, e)
		if !p.usable {
			return glyphs, 0, false
		}
		room := max(last.Advance, p.advance)
		if float64(last.X)+float64(room)+float64(dots.advance) <= limit {
			last.Advance = p.advance
			break
		}
		n--
	}
	x := float32(0)
	if n > 0 {
		x = glyphs[n-1].X + glyphs[n-1].Advance
	}
	return append(glyphs[:n], Glyph{Font: dots.font, ID: dots.id, X: x, Advance: dots.advance, Cluster: -1}), n, true
}

// piece returns the glyph of the character text[i] and its advance before
// the next.
func (f *pieceFont) piece(text []rune, i int, st Style, e piecer) (numberGlyph, float32, bool) {
	r := text[i]
	if !pieceRune(r) {
		return numberGlyph{}, 0, false
	}
	g := f.glyph(r, st, e)
	if !g.usable {
		return numberGlyph{}, 0, false
	}
	if i+1 == len(text) {
		return g, g.advance, true
	}
	next := text[i+1]
	if next == ':' && i+2 < len(text) && raises(r) && raises(text[i+2]) {
		c := f.colon([3]rune{r, ':', text[i+2]}, st, e)
		return g, c.before, c.colon.usable
	}
	if r == ':' && i > 0 && raises(next) && raises(text[i-1]) {
		c := f.colon([3]rune{text[i-1], ':', next}, st, e)
		return c.colon, c.colon.advance, c.colon.usable
	}
	if !pieceRune(next) {
		return numberGlyph{}, 0, false
	}
	p := f.pair(r, next, st, e)
	return g, p.advance, p.usable
}

// raises reports whether a colon beside r may be raised.
func raises(r rune) bool { return r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' }

// glyph returns the glyph of r alone.
func (f *pieceFont) glyph(r rune, st Style, e piecer) numberGlyph {
	ascii := r >= asciiFirst && r <= asciiLast
	if ascii {
		if g := f.ascii[r-asciiFirst]; g.known {
			return g
		}
	} else if g, ok := f.glyphs[r]; ok {
		return g
	}
	g := numberGlyph{known: true}
	if one := flatGlyphs(e.shapeOne([]rune{r}, st), nil); len(one) == 1 {
		if s := one[0]; s.X == 0 && s.Y == 0 && s.Cluster == 0 && !s.RTL && s.Font != nil && s.ID != 0 && !s.Font.color {
			g = numberGlyph{font: s.Font, id: s.ID, advance: s.Advance, known: true, usable: true}
		}
	}
	if ascii {
		f.ascii[r-asciiFirst] = g
		return g
	}
	if f.glyphs == nil {
		f.glyphs = map[rune]numberGlyph{}
	} else if len(f.glyphs) >= maxPieceGlyphs {
		clear(f.glyphs)
	}
	f.glyphs[r] = g
	return g
}

// pair returns the advance of a before b.
func (f *pieceFont) pair(a, b rune, st Style, e piecer) numberPair {
	if len(f.bad) > 0 {
		if _, ok := f.bad[runePair{a, b}]; ok {
			return numberPair{known: true}
		}
	}
	if isIdeograph(a) && isIdeograph(b) {
		first, second := f.glyph(a, st, e), f.glyph(b, st, e)
		return numberPair{advance: first.advance, known: true, usable: first.usable && second.usable}
	}
	ha, hb := isIdeograph(a), isIdeograph(b)
	if ha && !f.glyph(a, st, e).usable || hb && !f.glyph(b, st, e).usable {
		return numberPair{known: true}
	}
	// A Han character next to another kind of character is spaced as the
	// others are, unless it is not next to a letter either, as some are in
	// PingFang: one of them stands for all.
	switch {
	case ha && a != pieceHan && f.spacedAs(a, st, e):
		p := f.measured(pieceHan, b, st, e)
		if p.usable {
			p.advance += f.glyph(a, st, e).advance - f.glyph(pieceHan, st, e).advance
		}
		return p
	case hb && b != pieceHan && f.spacedAs(b, st, e):
		return f.measured(a, pieceHan, st, e)
	}
	return f.measured(a, b, st, e)
}

// pieceHan stands for the Han characters beside others.
const pieceHan = '中'

// spacedAs reports whether r is spaced from a letter before and after it as
// pieceHan is, in the same font.
func (f *pieceFont) spacedAs(r rune, st Style, e piecer) bool {
	const letter = 'n'
	han, g := f.glyph(pieceHan, st, e), f.glyph(r, st, e)
	if !han.usable || han.font != g.font {
		return false
	}
	before, beforeHan := f.measured(r, letter, st, e), f.measured(pieceHan, letter, st, e)
	after, afterHan := f.measured(letter, r, st, e), f.measured(letter, pieceHan, st, e)
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= numberTolerance }
	return before.usable && beforeHan.usable && after.usable && afterHan.usable &&
		near(before.advance-g.advance, beforeHan.advance-han.advance) && near(after.advance, afterHan.advance)
}

// measured returns the advance of a before b as the system shapes the two.
func (f *pieceFont) measured(a, b rune, st Style, e piecer) numberPair {
	var row *[asciiCount]numberPair
	if a >= asciiFirst && a <= asciiLast && b >= asciiFirst && b <= asciiLast {
		if row = f.asciiPairs[a-asciiFirst]; row == nil {
			row = new([asciiCount]numberPair)
			f.asciiPairs[a-asciiFirst] = row
		}
		if p := row[b-asciiFirst]; p.known {
			return p
		}
	} else if p, ok := f.pairs[runePair{a, b}]; ok {
		return p
	}
	p := numberPair{known: true}
	first, second := f.glyph(a, st, e), f.glyph(b, st, e)
	if first.usable && second.usable {
		text := []rune{a, b}
		if b == ' ' && f.spaceApart {
			// A space ending a text is drawn apart: see asciiFont.pair.
			text = []rune{a, b, '0'}
		}
		if g := flatGlyphs(e.shapeOne(text, st), nil); len(g) == len(text) {
			x, y := g[0], g[1]
			if x.ID == first.id && y.ID == second.id && x.Font == first.font && y.Font == second.font && x.X == 0 && x.Y == 0 && y.Y == 0 &&
				x.Cluster == 0 && y.Cluster == 1 {
				// The room up to the second glyph, whichever way the system
				// gives it.
				p = numberPair{advance: y.X, known: true, usable: y.X >= 0}
			}
		}
	}
	if row != nil {
		row[b-asciiFirst] = p
		return p
	}
	if f.pairs == nil {
		f.pairs = map[runePair]numberPair{}
	} else if len(f.pairs) >= maxPiecePairs {
		clear(f.pairs)
	}
	f.pairs[runePair{a, b}] = p
	return p
}

// colon returns a colon between two digits, as in a time, or two letters:
// San Francisco raises it between figures and capitals.
func (f *pieceFont) colon(k [3]rune, st Style, e piecer) colonPiece {
	if c, ok := f.colons[k]; ok {
		return c
	}
	var c colonPiece
	first, last := f.glyph(k[0], st, e), f.glyph(k[2], st, e)
	if g := flatGlyphs(e.shapeOne(k[:], st), nil); len(g) == 3 && first.usable && last.usable {
		x, y, z := g[0], g[1], g[2]
		if x.ID == first.id && z.ID == last.id && x.Font == first.font && y.Font == first.font && z.Font == first.font && y.ID != 0 &&
			x.X == 0 && x.Y == 0 && y.Y == 0 && z.Y == 0 && x.Cluster == 0 && y.Cluster == 1 && z.Cluster == 2 {
			c = colonPiece{before: y.X, colon: numberGlyph{font: y.Font, id: y.ID, advance: z.X - y.X, known: true, usable: true}}
		}
	}
	if f.colons == nil {
		f.colons = map[[3]rune]colonPiece{} // at most 62²
	}
	f.colons[k] = c
	return c
}

// trusts reports whether the glyphs put together for text, ending with an
// ellipsis if cut, are to be drawn: it has the system shape some of the texts
// too, and leaves to it the pairs that differ.
func (f *pieceFont) trusts(s *System, e piecer, text []rune, cut bool, st Style, glyphs []Glyph) bool {
	f.lines++
	if len(glyphs) == 0 || f.checked >= numbersCheckedFirst && f.lines%numbersCheckedEvery != 0 {
		return true
	}
	f.checked++
	if cut {
		s.ellipsized = append(append(s.ellipsized[:0], text...), ellipsis...)
		text = s.ellipsized
	}
	shaped := flatGlyphs(e.shapeOne(text, st), nil)
	same := true
	blame := func(i int) {
		same = false
		if f.bad == nil {
			f.bad = map[runePair]struct{}{}
		}
		if i >= 0 && i+1 < len(text) {
			f.bad[runePair{text[i], text[i+1]}] = struct{}{}
		}
		if len(f.bad) > maxPieceBad {
			f.disagreed = true
		}
	}
	if len(shaped) != len(glyphs) {
		// Characters joined: which is not told.
		f.disagreed = true
		return false
	}
	for i := range glyphs {
		g, h := &glyphs[i], &shaped[i]
		if g.ID != h.ID || g.Font != h.Font || h.RTL || h.Y != 0 || h.Cluster != i {
			blame(i - 1)
			blame(i)
			if len(text) == 1 {
				f.disagreed = true
			}
			continue
		}
		if i+1 < len(glyphs) && math.Abs(float64(glyphs[i+1].X-g.X-shaped[i+1].X+h.X)) > numberTolerance*4 {
			blame(i)
		} else if same && math.Abs(float64(g.X-h.X)) > pieceTolerance {
			// Differences too small to tell a pair by add up.
			f.disagreed, same = true, false
		}
	}
	return same
}

// flatGlyphs appends the glyphs of lines that are one line to out, or
// returns nil.
func flatGlyphs(lines []shapedLine, out []Glyph) []Glyph {
	if len(lines) != 1 {
		return nil
	}
	for _, r := range lines[0].runs {
		for _, g := range r.glyphs {
			if g.Font == nil {
				g.Font = r.font
			}
			out = append(out, g)
		}
	}
	return out
}

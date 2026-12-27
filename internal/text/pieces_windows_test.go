//go:build windows && (amd64 || arm64)

package text

func pieceFontsKept(e engine) int { return len(e.(*dwrite).pieces) }

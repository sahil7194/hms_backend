// Package pdf writes simple one-page A4 text documents without a dependency.
// It uses the built-in Helvetica fonts, which only cover Latin-1: other characters print as "?".
package pdf

import (
	"bytes"
	"fmt"
	"strings"
)

// A4 in points. y grows downwards from the top, as on screen.
const (
	Width  = 595.0
	Height = 842.0
)

type Page struct {
	ops bytes.Buffer
}

// Text writes s with its left edge at x and its baseline at y.
func (p *Page) Text(x, y, size float64, bold bool, s string) {
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(&p.ops, "BT /%s %.2f Tf %.2f %.2f Td (%s) Tj ET\n", font, size, x, Height-y, escape(s))
}

// TextRight writes s so that it ends at x.
func (p *Page) TextRight(x, y, size float64, bold bool, s string) {
	p.Text(x-textWidth(s, size, bold), y, size, bold, s)
}

// Line draws a thin horizontal line.
func (p *Page) Line(x1, x2, y float64) {
	fmt.Fprintf(&p.ops, "0.5 w %.2f %.2f m %.2f %.2f l S\n", x1, Height-y, x2, Height-y)
}

// Bytes renders the document.
func (p *Page) Bytes() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Contents 6 0 R /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> >>", Width, Height),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", p.ops.Len(), p.ops.String()),
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}

// escape converts to Latin-1 and escapes the characters special in a PDF string.
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteByte(byte(r))
		case r >= 32 && r < 127:
			b.WriteByte(byte(r))
		case r >= 160 && r <= 255:
			fmt.Fprintf(&b, "\\%03o", r)
		case r < 32 || (r >= 127 && r < 160):
			b.WriteByte(' ')
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// textWidth is exact for digits and money punctuation, which is what gets right-aligned,
// and close enough for words.
func textWidth(s string, size float64, bold bool) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			w += 556
		case r == '.' || r == ',' || r == ' ':
			w += 278
		case r == '-':
			w += 333
		case r >= 'A' && r <= 'Z':
			w += 690
		case bold:
			w += 560
		default:
			w += 510
		}
	}
	return w * size / 1000
}

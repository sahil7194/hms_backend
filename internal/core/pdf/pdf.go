// Package pdf writes simple A4 text documents without a dependency.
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

// Bytes renders a one-page document.
func (p *Page) Bytes() []byte { return Render(p) }

// Render puts the pages into one document.
func Render(pages ...*Page) []byte {
	// 1 catalog, 2 page tree, 3 and 4 fonts, then a page and its content for each page.
	kids := make([]string, len(pages))
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 5+2*i)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>",
	}
	for i, p := range pages {
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Contents %d 0 R /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> >>", Width, Height, 6+2*i),
			fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", p.ops.Len(), p.ops.String()))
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

// Wrap breaks s into lines that fit width. Line breaks in s stay.
func Wrap(s string, size float64, bold bool, width float64) []string {
	var lines []string
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			if line != "" && textWidth(line+" "+word, size, bold) > width {
				lines, line = append(lines, line), ""
			}
			for textWidth(word, size, bold) > width { // one word longer than a line
				r := []rune(word)
				n := len(r)
				for n > 1 && textWidth(string(r[:n]), size, bold) > width {
					n--
				}
				if n == len(r) {
					break
				}
				lines, word = append(lines, string(r[:n])), string(r[n:])
			}
			line = strings.TrimSpace(line + " " + word)
		}
		lines = append(lines, line)
	}
	return lines
}

// punctuation is what WinAnsi has outside Latin-1 and people type or paste.
var punctuation = map[rune]string{
	'–': `\226`, '—': `\227`, '‘': `\221`, '’': `\222`, '“': `\223`, '”': `\224`, '•': `\225`, '…': `\205`, '₹': "Rs ",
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
		case punctuation[r] != "":
			b.WriteString(punctuation[r])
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

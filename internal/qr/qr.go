package qr

import (
	"fmt"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// SVG returns a black-on-white QR code. The bitmap already carries the
// four-module quiet zone scanners need.
func SVG(content string) (string, error) {
	code, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return "", err
	}
	bitmap := code.Bitmap()
	n := len(bitmap)
	if n == 0 {
		return "", fmt.Errorf("empty qr")
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img" aria-label="Share QR code">`, n, n)
	b.WriteString(`<rect width="100%" height="100%" fill="#fff"/><path fill="#000" d="`)
	for y, row := range bitmap {
		writeRuns(&b, y, row)
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// Text returns a QR code for a terminal.
func Text(content string) (string, error) {
	code, err := qrcode.New(content, qrcode.Low)
	if err != nil {
		return "", err
	}
	return code.ToSmallString(false), nil
}

// writeRuns emits one rectangle per run of dark modules in a row.
func writeRuns(b *strings.Builder, y int, row []bool) {
	for x := 0; x < len(row); x++ {
		if !row[x] {
			continue
		}
		start := x
		for x < len(row) && row[x] {
			x++
		}
		fmt.Fprintf(b, "M%d %dh%dv1h-%dz", start, y, x-start, x-start)
	}
}

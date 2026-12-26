package qr

import (
	"strings"
	"testing"
)

func TestSVGEncodesJoinURL(t *testing.T) {
	links := []string{
		"https://example.trycloudflare.com/#cedar-quilt-meadow-harbor-silver-lantern",
		"https://long-named-host.example.trycloudflare.com/#bulla1-" + strings.Repeat("A", 120),
	}
	for _, link := range links {
		svg, err := SVG(link)
		if err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		if !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg"`) || !strings.Contains(svg, `viewBox="`) {
			t.Fatalf("not an inline svg: %s", svg[:min(80, len(svg))])
		}
		if strings.Contains(svg, "<script") {
			t.Fatal("script in qr svg")
		}
	}
}

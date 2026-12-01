package main

import (
	"encoding/base64"
	"encoding/xml"
	"strings"
	"testing"
)

func TestPageWatermarkEscapesOperatorName(t *testing.T) {
	for _, name := range []string{"", "A<&运营"} {
		style := string(pageWatermark(name))
		const prefix = "--page-watermark:url(data:image/svg+xml;base64,"
		if !strings.HasPrefix(style, prefix) || !strings.HasSuffix(style, ")") {
			t.Fatal("缺少水印图案")
		}

		raw, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(style, prefix), ")"))
		if err != nil {
			t.Fatal(err)
		}

		var tile struct {
			Labels []string `xml:"g>text"`
		}
		if err := xml.Unmarshal(raw, &tile); err != nil {
			t.Fatal(err)
		}

		if len(tile.Labels) != 2 || tile.Labels[0] != "白兔严选" || tile.Labels[1] != name {
			t.Fatalf("水印文字错误 %q", tile.Labels)
		}
	}
}

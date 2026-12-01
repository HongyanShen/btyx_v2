package main

import (
	"encoding/base64"
	"html"
	"html/template"
)

// pageWatermark creates a repeating image for CSS without exposing the operator in a request URL.
func pageWatermark(username string) template.CSS {
	const start = `<svg xmlns="http://www.w3.org/2000/svg" width="226" height="134" viewBox="0 0 226 134"><g transform="rotate(-22 113 67)" text-anchor="middle" font-family="sans-serif" font-size="12" fill="#43385e" fill-opacity=".12"><text x="113" y="64">白兔严选</text><text x="113" y="83">`
	const end = `</text></g></svg>`
	tile := base64.StdEncoding.EncodeToString([]byte(start + html.EscapeString(username) + end))
	return template.CSS("--page-watermark:url(data:image/svg+xml;base64," + tile + ")")
}

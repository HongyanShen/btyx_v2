package main

type businessLinkView struct {
	URL       string
	Text      string
	CopyLabel string
}

func businessLink(url, text, copyLabel string) businessLinkView {
	return businessLinkView{
		URL:       url,
		Text:      text,
		CopyLabel: copyLabel,
	}
}

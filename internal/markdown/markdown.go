package markdown

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	md "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/PuerkitoBio/goquery"
)

var blankLines = regexp.MustCompile(`\n{3,}`)

type Result struct {
	Markdown string
	Title    string
}

var removalSelectors = []string{
	"script", "style", "noscript", "form", "button",
	".page-rate-widget-box", ".rate-box-with-credit-button", ".rate-box-with-credit-button",
	".rating-box", ".rateup", ".ratedown", ".cancel", ".rate-points",
	".page-options-bottom", ".page-tags", ".footer-wikiwalk-nav",
	".social-buttons", ".license-area", "#footer", "#license-area",
	"[aria-hidden='true']", "[hidden]", ".hidden", ".printuser",
}

func Convert(input []byte, sourceURL *url.URL) (Result, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(input))
	if err != nil {
		return Result{}, fmt.Errorf("HTML DOM olarak ayrıştırılamadı: %w", err)
	}
	content := doc.Find("#page-content").First()
	if content.Length() == 0 {
		return Result{}, errors.New("sayfada #page-content ana içerik alanı bulunamadı")
	}
	for _, selector := range removalSelectors {
		content.Find(selector).Remove()
	}
	cleanAttributesAndURLs(content, sourceURL)
	removeInterfaceArtifacts(content)
	removeEmptyContainers(content)

	title := strings.TrimSpace(doc.Find("#page-title").First().Text())
	html, err := content.Html()
	if err != nil {
		return Result{}, fmt.Errorf("temizlenmiş HTML alınamadı: %w", err)
	}
	converter := md.NewConverter("", true, nil)
	out, err := converter.ConvertString(html)
	if err != nil {
		return Result{}, fmt.Errorf("HTML Markdown'a dönüştürülemedi: %w", err)
	}
	out = normalize(out)
	if out == "" {
		return Result{}, errors.New("temizleme sonrasında makale içeriği boş kaldı")
	}
	return Result{Markdown: out, Title: title}, nil
}

func cleanAttributesAndURLs(content *goquery.Selection, base *url.URL) {
	content.Find("*").Each(func(_ int, s *goquery.Selection) {
		s.RemoveAttr("onclick")
		s.RemoveAttr("onmouseover")
		s.RemoveAttr("style")
		if href, ok := s.Attr("href"); ok {
			if safe, ok := absoluteURL(href, base, false); ok {
				s.SetAttr("href", safe)
			} else {
				s.RemoveAttr("href")
				if goquery.NodeName(s) == "a" {
					s.ReplaceWithNodes(s.Contents().Nodes...)
				}
			}
		}
		if src, ok := s.Attr("src"); ok {
			if safe, ok := absoluteURL(src, base, true); ok {
				s.SetAttr("src", safe)
			} else {
				s.Remove()
			}
		}
	})
}

func absoluteURL(raw string, base *url.URL, image bool) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(strings.ToLower(raw), "javascript:") ||
		strings.HasPrefix(strings.ToLower(raw), "data:") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	u = base.ResolveReference(u)
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", false
	}
	if image && u.Scheme != "https" {
		return "", false
	}
	return u.String(), true
}

func removeInterfaceArtifacts(content *goquery.Selection) {
	content.Find("*").Each(func(_ int, s *goquery.Selection) {
		text := strings.ToLower(strings.TrimSpace(s.Text()))
		class, _ := s.Attr("class")
		id, _ := s.Attr("id")
		marker := strings.ToLower(class + " " + id)
		if strings.Contains(marker, "rating") || strings.Contains(marker, "rate-widget") ||
			strings.Contains(marker, "social") || strings.Contains(marker, "wikiwalk") {
			s.Remove()
			return
		}
		switch text {
		case "beğendim", "beğenmedim", "oyu iptal et", "javascript:;":
			s.Remove()
		}
	})
}

func removeEmptyContainers(content *goquery.Selection) {
	for i := 0; i < 3; i++ {
		content.Find("div, span, p, section").Each(func(_ int, s *goquery.Selection) {
			if strings.TrimSpace(s.Text()) == "" && s.Find("img, hr, br").Length() == 0 {
				s.Remove()
			}
		})
	}
}

func normalize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	s = strings.TrimSpace(strings.Join(lines, "\n"))
	s = blankLines.ReplaceAllString(s, "\n\n")
	if s == "" {
		return ""
	}
	return s + "\n"
}

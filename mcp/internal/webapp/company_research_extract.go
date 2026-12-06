package webapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	maxCompanyResearchDecodedBytes = 6 * 1024 * 1024
	maxCompanyResearchTokens       = 50000
	maxCompanyResearchNodes        = 50000
	maxCompanyResearchDepth        = 128
	maxCompanyResearchTextBytes    = 100000
)

type companyResearchHTMLReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r companyResearchHTMLReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func decodeCompanyResearchHTML(page companyResearchPage) ([]byte, error) {
	if len(page.Body) == 0 {
		return nil, errors.New("Website page is empty")
	}
	if len(page.Body) > maxCompanyResearchPageBytes {
		return nil, errors.New("Website page must not exceed 2 MiB")
	}
	reader, err := charset.NewReader(bytes.NewReader(page.Body), page.ContentType)
	if err != nil {
		return nil, errors.New("Could not decode the website page")
	}
	decoded, err := io.ReadAll(io.LimitReader(reader, maxCompanyResearchDecodedBytes+1))
	if err != nil {
		return nil, errors.New("Could not decode the website page")
	}
	if len(decoded) > maxCompanyResearchDecodedBytes {
		return nil, errors.New("Decoded website page must not exceed 6 MiB")
	}
	if !utf8.Valid(decoded) {
		return nil, errors.New("Website page contains invalid text")
	}
	return decoded, nil
}

func extractCompanyResearchText(ctx context.Context, page companyResearchPage) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	decoded, err := decodeCompanyResearchHTML(page)
	if err != nil {
		return "", err
	}
	tokenizer := html.NewTokenizer(companyResearchHTMLReader{ctx: ctx, reader: bytes.NewReader(decoded)})
	tokenizer.SetMaxBuf(maxCompanyResearchDecodedBytes + 1)
	for tokens := 0; ; tokens++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if tokenizer.Next() == html.ErrorToken {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if tokenizer.Err() != io.EOF {
				return "", errors.New("Could not parse the website page")
			}
			break
		}
		if tokens >= maxCompanyResearchTokens {
			return "", errors.New("Website page is too complex")
		}
	}
	document, err := html.Parse(companyResearchHTMLReader{ctx: ctx, reader: bytes.NewReader(decoded)})
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", errors.New("Could not parse the website page")
	}
	var text strings.Builder
	pendingSpace := false
	appendText := func(value string) error {
		for _, character := range value {
			if err := ctx.Err(); err != nil {
				return err
			}
			if unicode.IsSpace(character) {
				pendingSpace = text.Len() > 0
				continue
			}
			length := text.Len() + utf8.RuneLen(character)
			if pendingSpace {
				length++
			}
			if length > maxCompanyResearchTextBytes {
				return errors.New("Website text must not exceed 100,000 bytes")
			}
			if pendingSpace {
				text.WriteByte(' ')
			}
			text.WriteRune(character)
			pendingSpace = false
		}
		return nil
	}
	visited := 0
	var visit func(*html.Node, int) error
	visit = func(node *html.Node, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		visited++
		if visited > maxCompanyResearchNodes {
			return errors.New("Website page is too complex")
		}
		if node.Type == html.CommentNode {
			return nil
		}
		if node.Type == html.TextNode {
			return appendText(node.Data)
		}
		block := false
		if node.Type == html.ElementNode {
			depth++
			if depth > maxCompanyResearchDepth {
				return errors.New("Website page is nested too deeply")
			}
			if skipCompanyResearchElement(node) {
				return nil
			}
			block = isCompanyResearchBlockElement(node.Data)
			if block {
				pendingSpace = text.Len() > 0
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child, depth); err != nil {
				return err
			}
		}
		if block {
			pendingSpace = text.Len() > 0
		}
		return nil
	}
	if err := visit(document, 0); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if text.Len() == 0 {
		return "", errors.New("Website page contains no readable text")
	}
	return text.String(), nil
}

func skipCompanyResearchElement(node *html.Node) bool {
	switch node.Data {
	case "head", "script", "style", "noscript", "template", "svg", "math", "canvas", "iframe", "object", "embed":
		return true
	}
	for _, attribute := range node.Attr {
		if attribute.Namespace != "" {
			continue
		}
		if attribute.Key == "hidden" ||
			(attribute.Key == "aria-hidden" && strings.EqualFold(strings.TrimSpace(attribute.Val), "true")) {
			return true
		}
	}
	return false
}

func isCompanyResearchBlockElement(name string) bool {
	switch name {
	case "address", "article", "aside", "blockquote", "body", "br", "caption", "center",
		"dd", "details", "dialog", "dir", "div", "dl", "dt", "fieldset", "figcaption", "figure",
		"footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup", "hr",
		"li", "main", "menu", "nav", "ol", "p", "pre", "section", "summary", "table",
		"tbody", "td", "tfoot", "th", "thead", "tr", "ul":
		return true
	}
	return false
}

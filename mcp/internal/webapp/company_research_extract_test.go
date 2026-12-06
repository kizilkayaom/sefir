package webapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDecodeCompanyResearchHTML(t *testing.T) {
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		want        string
	}{
		{
			name:        "ASCII HTML",
			contentType: "text/html",
			body:        "<p>Company information &amp; products</p>",
			want:        "<p>Company information &amp; products</p>",
		},
		{
			name:        "declared UTF-8",
			contentType: "text/html; charset=utf-8",
			body:        "<p>İstanbul café — 東京</p>",
			want:        "<p>İstanbul café — 東京</p>",
		},
		{
			name:        "detected UTF-8",
			contentType: "text/html",
			body:        "<p>İstanbul café — 東京</p>",
			want:        "<p>İstanbul café — 東京</p>",
		},
		{
			name:        "malformed declared UTF-8 uses replacement characters",
			contentType: "text/html; charset=utf-8",
			body:        "<p>Caf\xff</p>",
			want:        "<p>Caf\ufffd</p>",
		},
		{
			name:        "declared Windows-1252",
			contentType: "text/html; charset=windows-1252",
			body:        "<p>Caf\xe9 \x97 \x8010</p>",
			want:        "<p>Café — €10</p>",
		},
		{
			name:        "charset from HTML metadata",
			contentType: "text/html",
			body:        "<meta charset=windows-1252><p>Caf\xe9 \x97 \x8010</p>",
			want:        "<meta charset=windows-1252><p>Café — €10</p>",
		},
		{
			name:        "header charset overrides metadata",
			contentType: "text/html; charset=windows-1252",
			body:        "<meta charset=utf-8><p>Caf\xe9</p>",
			want:        "<meta charset=utf-8><p>Café</p>",
		},
		{
			name:        "XHTML",
			contentType: "application/xhtml+xml; charset=utf-8",
			body:        `<html xmlns="http://www.w3.org/1999/xhtml"><body>Café</body></html>`,
			want:        `<html xmlns="http://www.w3.org/1999/xhtml"><body>Café</body></html>`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			page := companyResearchPage{
				URL:         "https://company.example/about",
				ContentType: test.contentType,
				Body:        []byte(test.body),
			}
			decoded, err := decodeCompanyResearchHTML(page)
			if err != nil {
				t.Fatal(err)
			}
			if string(decoded) != test.want {
				t.Fatalf("unexpected decoded HTML: got %q, want %q", decoded, test.want)
			}
			if string(page.Body) != test.body {
				t.Fatal("decoding changed the original page body")
			}
		})
	}
}

func TestDecodeCompanyResearchHTMLRejectsInvalidInput(t *testing.T) {
	for _, test := range []struct {
		name    string
		body    []byte
		message string
	}{
		{
			name:    "nil body",
			message: "Website page is empty",
		},
		{
			name:    "empty body",
			body:    []byte{},
			message: "Website page is empty",
		},
		{
			name:    "oversized body",
			body:    bytes.Repeat([]byte("a"), maxCompanyResearchPageBytes+1),
			message: "Website page must not exceed 2 MiB",
		},
		{
			name:    "invalid UTF-8 after encoding preview",
			body:    []byte("<p>Café" + strings.Repeat("a", 2048) + "private page details\xff</p>"),
			message: "Website page contains invalid text",
		},
		{
			name:    "truncated UTF-8 after encoding preview",
			body:    []byte("<p>Café" + strings.Repeat("a", 2048) + "\xe2\x82"),
			message: "Website page contains invalid text",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			decoded, err := decodeCompanyResearchHTML(companyResearchPage{
				ContentType: "text/html",
				Body:        test.body,
			})
			if err == nil || err.Error() != test.message {
				t.Fatalf("unexpected decoding error: got %v, want %q", err, test.message)
			}
			if decoded != nil {
				t.Fatalf("invalid input returned %d decoded bytes", len(decoded))
			}
		})
	}
}

func TestDecodeCompanyResearchHTMLSizeLimits(t *testing.T) {
	for _, test := range []struct {
		name        string
		contentType string
		body        []byte
		want        []byte
	}{
		{
			name:        "exactly at input limit",
			contentType: "text/html; charset=utf-8",
			body:        bytes.Repeat([]byte("a"), maxCompanyResearchPageBytes),
			want:        bytes.Repeat([]byte("a"), maxCompanyResearchPageBytes),
		},
		{
			name:        "expands to exactly decoded limit",
			contentType: "text/html; charset=windows-1252",
			body:        bytes.Repeat([]byte{0x80}, maxCompanyResearchPageBytes),
			want:        bytes.Repeat([]byte("€"), maxCompanyResearchPageBytes),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			decoded, err := decodeCompanyResearchHTML(companyResearchPage{
				ContentType: test.contentType,
				Body:        test.body,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(decoded, test.want) {
				t.Fatalf("decoded HTML differs: got %d bytes, want %d bytes", len(decoded), len(test.want))
			}
		})
	}
}

func TestExtractCompanyResearchText(t *testing.T) {
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		want        string
	}{
		{
			name: "paragraphs and inline formatting",
			body: "<p>We build <strong>tools</strong>.</p><script>trackingCode()</script><p>Contact us.</p>",
			want: "We build tools. Contact us.",
		},
		{
			name: "words split across inline elements",
			body: `<p>co<strong>op</strong>erate with <a href="https://company.example/private">Acme</a>.</p>`,
			want: "cooperate with Acme.",
		},
		{
			name: "block and line boundaries",
			body: "<h1>Acme</h1><div>Tools<br>Support<hr>Team</div><ul><li>One</li><li>Two</li></ul><table><tr><td>Sales</td><td>Help</td></tr></table>",
			want: "Acme Tools Support Team One Two Sales Help",
		},
		{
			name: "entities and Unicode whitespace",
			body: "<p>\tCaf&eacute;&nbsp; &amp; \u2003tools\r\n</p>",
			want: "Café & tools",
		},
		{
			name: "omitted closing tags",
			body: "<title>Private title</title><p>First<p>Second<ul><li>One<li>Two",
			want: "First Second One Two",
		},
		{
			name: "comments and document metadata",
			body: `<!doctype html><html><head><title>Private title</title><meta name="description" content="private metadata"></head><body><p>co<!--private comment-->operate</p></body></html>`,
			want: "cooperate",
		},
		{
			name: "footer contact details",
			body: `<main>Company products</main><footer><address>İstanbul</address><a href="mailto:sales@company.example">sales@company.example</a></footer>`,
			want: "Company products İstanbul sales@company.example",
		},
		{
			name:        "legacy encoding",
			contentType: "text/html; charset=windows-1252",
			body:        "<p>Caf\xe9 \x97 \x8010</p>",
			want:        "Café — €10",
		},
		{
			name: "hidden elements and descendants",
			body: `<p>Public<span hidden>private child</span> text</p><div hidden="false"><p>private subtree</p></div><div aria-hidden=" TrUe ">private accessible content</div><p aria-hidden="false">Visible</p>`,
			want: "Public text Visible",
		},
		{
			name: "embedded resource attributes",
			body: `<p>Public</p><embed src="https://company.example/private" title="private title"><p>Information</p>`,
			want: "Public Information",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			contentType := test.contentType
			if contentType == "" {
				contentType = "text/html; charset=utf-8"
			}
			text, err := extractCompanyResearchText(context.Background(), companyResearchPage{
				ContentType: contentType,
				Body:        []byte(test.body),
			})
			if err != nil {
				t.Fatal(err)
			}
			if text != test.want {
				t.Fatalf("unexpected extracted text: got %q, want %q", text, test.want)
			}
		})
	}
}

func TestExtractCompanyResearchTextSkipsSubtrees(t *testing.T) {
	for _, tag := range []string{"script", "style", "noscript", "template", "svg", "math", "canvas", "iframe", "object"} {
		t.Run(tag, func(t *testing.T) {
			childTag := "span"
			if tag == "svg" {
				childTag = "text"
			}
			if tag == "math" {
				childTag = "mtext"
			}
			body := "<p>Public</p><" + tag + ">private subtree<" + childTag + ">private child</" + childTag + "></" + tag + "><p>Information</p>"
			text, err := extractCompanyResearchText(context.Background(), companyResearchPage{
				ContentType: "text/html; charset=utf-8",
				Body:        []byte(body),
			})
			if err != nil {
				t.Fatal(err)
			}
			if text != "Public Information" {
				t.Fatalf("unexpected extracted text: %q", text)
			}
		})
	}
}

func TestExtractCompanyResearchTextRejectsInvalidPages(t *testing.T) {
	for _, test := range []struct {
		name    string
		body    string
		message string
	}{
		{
			name:    "empty page",
			message: "Website page is empty",
		},
		{
			name:    "whitespace only",
			body:    "<p> \t &nbsp; \n</p>",
			message: "Website page contains no readable text",
		},
		{
			name:    "excluded content only",
			body:    "<script>private script</script><div hidden>private content</div>",
			message: "Website page contains no readable text",
		},
		{
			name:    "parser nesting limit",
			body:    strings.Repeat("<div>", 600) + "private page details" + strings.Repeat("</div>", 600),
			message: "Could not parse the website page",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			text, err := extractCompanyResearchText(context.Background(), companyResearchPage{
				ContentType: "text/html; charset=utf-8",
				Body:        []byte(test.body),
			})
			if err == nil || err.Error() != test.message {
				t.Fatalf("unexpected extraction error: got %v, want %q", err, test.message)
			}
			if text != "" {
				t.Fatalf("rejected page returned %d bytes of text", len(text))
			}
		})
	}
}

func TestExtractCompanyResearchTextLimits(t *testing.T) {
	for _, test := range []struct {
		name    string
		body    string
		want    string
		message string
	}{
		{
			name: "exactly at text limit",
			body: strings.Repeat("a", maxCompanyResearchTextBytes),
			want: strings.Repeat("a", maxCompanyResearchTextBytes),
		},
		{
			name:    "over text limit",
			body:    strings.Repeat("a", maxCompanyResearchTextBytes+1),
			message: "Website text must not exceed 100,000 bytes",
		},
		{
			name: "UTF-8 exactly at byte limit",
			body: strings.Repeat("é", maxCompanyResearchTextBytes/2),
			want: strings.Repeat("é", maxCompanyResearchTextBytes/2),
		},
		{
			name:    "UTF-8 over byte limit",
			body:    strings.Repeat("é", maxCompanyResearchTextBytes/2+1),
			message: "Website text must not exceed 100,000 bytes",
		},
		{
			name: "separator exactly at byte limit",
			body: "<p>" + strings.Repeat("a", maxCompanyResearchTextBytes-2) + "</p><p>b</p>",
			want: strings.Repeat("a", maxCompanyResearchTextBytes-2) + " b",
		},
		{
			name:    "separator exceeds byte limit",
			body:    "<p>" + strings.Repeat("a", maxCompanyResearchTextBytes-1) + "</p><p>b</p>",
			message: "Website text must not exceed 100,000 bytes",
		},
		{
			name: "whitespace is normalized before counting text bytes",
			body: "<p>Company" + strings.Repeat(" \n\t", 100000) + "information</p>",
			want: "Company information",
		},
		{
			name: "exactly at token limit",
			body: "<head>" + strings.Repeat("<!--x-->", maxCompanyResearchTokens-5) + "</head><body>Company</body>",
			want: "Company",
		},
		{
			name:    "over token limit in excluded subtree",
			body:    "<head>" + strings.Repeat("<!--x-->", maxCompanyResearchTokens-4) + "</head><body>Company</body>",
			message: "Website page is too complex",
		},
		{
			name: "exactly at node limit",
			body: "Company" + strings.Repeat("<br>", maxCompanyResearchNodes-5),
			want: "Company",
		},
		{
			name:    "implicit nodes exceed node limit",
			body:    "Company" + strings.Repeat("<br>", maxCompanyResearchNodes-4),
			message: "Website page is too complex",
		},
		{
			name: "exactly at element depth limit",
			body: strings.Repeat("<div>", maxCompanyResearchDepth-2) + "Company" + strings.Repeat("</div>", maxCompanyResearchDepth-2),
			want: "Company",
		},
		{
			name:    "over element depth limit",
			body:    strings.Repeat("<div>", maxCompanyResearchDepth-1) + "Company" + strings.Repeat("</div>", maxCompanyResearchDepth-1),
			message: "Website page is nested too deeply",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			text, err := extractCompanyResearchText(context.Background(), companyResearchPage{
				ContentType: "text/html; charset=utf-8",
				Body:        []byte(test.body),
			})
			if test.message != "" {
				if err == nil || err.Error() != test.message {
					t.Fatalf("unexpected extraction error: got %v, want %q", err, test.message)
				}
				if text != "" {
					t.Fatalf("rejected page returned %d bytes of text", len(text))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if text != test.want {
				t.Fatalf("extracted text differs: got %d bytes, want %d bytes", len(text), len(test.want))
			}
		})
	}
}

type companyResearchCancelContext struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

func (c *companyResearchCancelContext) Err() error {
	if c.remaining > 0 {
		c.remaining--
		if c.remaining == 0 {
			c.cancel()
		}
	}
	return c.Context.Err()
}

func TestExtractCompanyResearchTextCancellation(t *testing.T) {
	for _, test := range []struct {
		name  string
		setup func(*testing.T) context.Context
		want  error
	}{
		{
			name: "already cancelled",
			setup: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			want: context.Canceled,
		},
		{
			name: "already expired",
			setup: func(t *testing.T) context.Context {
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				t.Cleanup(cancel)
				return ctx
			},
			want: context.DeadlineExceeded,
		},
		{
			name: "cancelled during extraction",
			setup: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				t.Cleanup(cancel)
				return &companyResearchCancelContext{Context: ctx, cancel: cancel, remaining: 100}
			},
			want: context.Canceled,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			text, err := extractCompanyResearchText(test.setup(t), companyResearchPage{
				ContentType: "text/html; charset=utf-8",
				Body:        []byte(strings.Repeat("<p>Company</p>", 1000)),
			})
			if !errors.Is(err, test.want) {
				t.Fatalf("unexpected cancellation error: got %v, want %v", err, test.want)
			}
			if text != "" {
				t.Fatalf("cancelled extraction returned %d bytes of text", len(text))
			}
		})
	}
}

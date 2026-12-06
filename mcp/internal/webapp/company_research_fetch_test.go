package webapp

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

type companyResearchRoundTripper func(*http.Request) (*http.Response, error)

func (f companyResearchRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type companyResearchReader func([]byte) (int, error)

func (f companyResearchReader) Read(p []byte) (int, error) {
	return f(p)
}

type companyResearchResponseBody struct {
	io.Reader
	readCalls  int
	bytesRead  int
	closeCalls int
}

func (b *companyResearchResponseBody) Read(p []byte) (int, error) {
	b.readCalls++
	n, err := b.Reader.Read(p)
	b.bytesRead += n
	return n, err
}

func (b *companyResearchResponseBody) Close() error {
	b.closeCalls++
	return nil
}

func TestFetchCompanyResearchPageSuccess(t *testing.T) {
	const initialURL = "https://company.example/about?lang=en"
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		redirect    bool
		wantURL     string
	}{
		{
			name:        "HTML",
			contentType: "text/html; charset=utf-8",
			body:        "<html><body>Company information</body></html>",
			wantURL:     initialURL,
		},
		{
			name:        "XHTML",
			contentType: "application/xhtml+xml; charset=utf-8",
			body:        `<html xmlns="http://www.w3.org/1999/xhtml"><body>Company information</body></html>`,
			wantURL:     initialURL,
		},
		{
			name:        "redirect",
			contentType: "text/html; charset=utf-8",
			body:        "<html><body>Company profile</body></html>",
			redirect:    true,
			wantURL:     "https://company.example/company",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			type requestDetails struct {
				method string
				url    string
				accept string
			}
			var requests []requestDetails
			client := newCompanyResearchClient(companyResearchDialer{})
			client.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
				requests = append(requests, requestDetails{req.Method, req.URL.String(), req.Header.Get("Accept")})
				if test.redirect && len(requests) == 1 {
					return &http.Response{
						StatusCode: http.StatusFound,
						Header:     http.Header{"Location": []string{"/company"}},
						Body:       io.NopCloser(strings.NewReader("")),
						Request:    req,
					}, nil
				}
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{test.contentType}},
					Body:          io.NopCloser(strings.NewReader(test.body)),
					ContentLength: int64(len(test.body)),
					Request:       req,
				}, nil
			})
			page, err := fetchCompanyResearchPage(context.Background(), client, initialURL+"#team")
			if err != nil {
				t.Fatal(err)
			}
			if page.URL != test.wantURL || page.ContentType != test.contentType || string(page.Body) != test.body {
				t.Fatalf("unexpected page: URL=%q content type=%q body=%q", page.URL, page.ContentType, page.Body)
			}
			wantURLs := []string{initialURL}
			if test.redirect {
				wantURLs = append(wantURLs, test.wantURL)
			}
			if len(requests) != len(wantURLs) {
				t.Fatalf("unexpected request count: got %d, want %d", len(requests), len(wantURLs))
			}
			for i, request := range requests {
				if request.method != http.MethodGet || request.url != wantURLs[i] || request.accept != "text/html, application/xhtml+xml" {
					t.Fatalf("unexpected request %d: method=%s URL=%s Accept=%q", i+1, request.method, request.url, request.accept)
				}
			}
		})
	}
}

func TestFetchCompanyResearchPageRejectsInvalidResponses(t *testing.T) {
	const responseText = "private website response details"
	for _, test := range []struct {
		name        string
		status      int
		contentType string
		encoding    string
		message     string
	}{
		{
			name:        "not found",
			status:      http.StatusNotFound,
			contentType: "text/html",
			message:     "Website returned HTTP 404",
		},
		{
			name:        "partial content",
			status:      http.StatusPartialContent,
			contentType: "text/html",
			message:     "Website returned HTTP 206",
		},
		{
			name:    "missing content type",
			status:  http.StatusOK,
			message: "Website must return an HTML page",
		},
		{
			name:        "malformed content type",
			status:      http.StatusOK,
			contentType: "text/html; charset",
			message:     "Website must return an HTML page",
		},
		{
			name:        "non-HTML content",
			status:      http.StatusOK,
			contentType: "application/json",
			message:     "Website must return an HTML page",
		},
		{
			name:        "unsupported encoding",
			status:      http.StatusOK,
			contentType: "text/html",
			encoding:    "br",
			message:     "Website returned an unsupported content encoding",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := &companyResearchResponseBody{Reader: strings.NewReader(responseText)}
			requests := 0
			client := newCompanyResearchClient(companyResearchDialer{})
			client.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
				requests++
				header := make(http.Header)
				if test.contentType != "" {
					header.Set("Content-Type", test.contentType)
				}
				if test.encoding != "" {
					header.Set("Content-Encoding", test.encoding)
				}
				return &http.Response{
					StatusCode:    test.status,
					Header:        header,
					Body:          body,
					ContentLength: int64(len(responseText)),
					Request:       req,
				}, nil
			})
			page, err := fetchCompanyResearchPage(context.Background(), client, "https://company.example/about")
			if err == nil || err.Error() != test.message {
				t.Fatalf("unexpected response error: got %v, want %q", err, test.message)
			}
			if page.URL != "" || page.ContentType != "" || page.Body != nil {
				t.Fatalf("rejected response returned a page: %+v", page)
			}
			if body.readCalls != 0 || body.closeCalls != 1 {
				t.Fatalf("unexpected body usage: reads=%d closes=%d", body.readCalls, body.closeCalls)
			}
			if requests != 1 {
				t.Fatalf("unexpected request count: got %d, want 1", requests)
			}
		})
	}
}

func TestFetchCompanyResearchPageBodyLimits(t *testing.T) {
	const pageURL = "https://company.example/about"
	limit := maxCompanyResearchPageBytes
	for _, test := range []struct {
		name          string
		contentLength int64
		bodySize      int
		wantBytes     int
		reject        bool
	}{
		{
			name:          "exactly at limit",
			contentLength: int64(limit),
			bodySize:      limit,
			wantBytes:     limit,
		},
		{
			name:          "declared oversized",
			contentLength: int64(limit + 1),
			bodySize:      16,
			wantBytes:     0,
			reject:        true,
		},
		{
			name:          "unknown length",
			contentLength: -1,
			bodySize:      limit + 1024,
			wantBytes:     limit + 1,
			reject:        true,
		},
		{
			name:          "understated length",
			contentLength: 1,
			bodySize:      limit + 1024,
			wantBytes:     limit + 1,
			reject:        true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			payload := strings.Repeat("a", test.bodySize)
			body := &companyResearchResponseBody{Reader: strings.NewReader(payload)}
			requests := 0
			client := newCompanyResearchClient(companyResearchDialer{})
			client.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
				requests++
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{"text/html"}},
					Body:          body,
					ContentLength: test.contentLength,
					Request:       req,
				}, nil
			})
			page, err := fetchCompanyResearchPage(context.Background(), client, pageURL)
			if test.reject {
				if err == nil || err.Error() != "Website page must not exceed 2 MiB" {
					t.Fatalf("unexpected body limit error: %v", err)
				}
				if page.URL != "" || page.ContentType != "" || page.Body != nil {
					t.Fatalf("rejected response returned a page: URL=%q content type=%q body length=%d", page.URL, page.ContentType, len(page.Body))
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if page.URL != pageURL || page.ContentType != "text/html" {
					t.Fatalf("unexpected page metadata: URL=%q content type=%q", page.URL, page.ContentType)
				}
				if string(page.Body) != payload {
					t.Fatalf("body differs from payload: got %d bytes, want %d", len(page.Body), len(payload))
				}
			}
			if body.bytesRead != test.wantBytes || body.closeCalls != 1 {
				t.Fatalf("unexpected body usage: bytes=%d want=%d closes=%d", body.bytesRead, test.wantBytes, body.closeCalls)
			}
			if test.wantBytes == 0 && body.readCalls != 0 {
				t.Fatalf("declared oversized body was read %d times", body.readCalls)
			}
			if requests != 1 {
				t.Fatalf("unexpected request count: got %d, want 1", requests)
			}
		})
	}
}

func TestFetchCompanyResearchPageGzip(t *testing.T) {
	const pageURL = "http://company.example/about"
	const contentType = "text/html; charset=utf-8"
	for _, test := range []struct {
		name    string
		payload string
		reject  bool
	}{
		{
			name:    "normal page",
			payload: "<html><body>Company information</body></html>",
		},
		{
			name:    "oversized page",
			payload: strings.Repeat("a", maxCompanyResearchPageBytes+1024),
			reject:  true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var compressed bytes.Buffer
			writer := gzip.NewWriter(&compressed)
			if _, err := io.WriteString(writer, test.payload); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if test.reject && compressed.Len() >= maxCompanyResearchPageBytes {
				t.Fatalf("compressed fixture exceeds the limit: %d bytes", compressed.Len())
			}
			clientConn, serverConn := net.Pipe()
			t.Cleanup(func() { clientConn.Close(); serverConn.Close() })
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			deadline, _ := ctx.Deadline()
			if err := serverConn.SetDeadline(deadline); err != nil {
				t.Fatal(err)
			}
			client := newCompanyResearchClient(companyResearchDialer{
				lookupIP: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
					if network != "ip" || host != "company.example" {
						return nil, errors.New("unexpected DNS lookup")
					}
					return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
				},
				dial: func(ctx context.Context, network, address string) (net.Conn, error) {
					if network != "tcp" || address != "1.1.1.1:80" {
						return nil, errors.New("unexpected connection attempt")
					}
					return clientConn, nil
				},
			})
			t.Cleanup(client.CloseIdleConnections)
			type serverResult struct {
				request  *http.Request
				readErr  error
				writeErr error
			}
			served := make(chan serverResult, 1)
			go func() {
				defer serverConn.Close()
				req, err := http.ReadRequest(bufio.NewReader(serverConn))
				if err != nil {
					served <- serverResult{readErr: err}
					return
				}
				req.Body.Close()
				_, err = fmt.Fprintf(serverConn, "HTTP/1.1 200 OK\r\n"+
					"Content-Type: %s\r\n"+
					"Content-Encoding: gzip\r\n"+
					"Content-Length: %d\r\n"+
					"Connection: close\r\n\r\n", contentType, compressed.Len())
				if err == nil {
					_, err = serverConn.Write(compressed.Bytes())
				}
				served <- serverResult{request: req, writeErr: err}
			}()
			page, err := fetchCompanyResearchPage(ctx, client, pageURL)
			if test.reject {
				if err == nil || err.Error() != "Website page must not exceed 2 MiB" {
					t.Fatalf("unexpected decompressed body limit error: %v", err)
				}
				if page.URL != "" || page.ContentType != "" || page.Body != nil {
					t.Fatalf("rejected response returned a page: URL=%q content type=%q body length=%d", page.URL, page.ContentType, len(page.Body))
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if page.URL != pageURL || page.ContentType != contentType {
					t.Fatalf("unexpected page metadata: URL=%q content type=%q", page.URL, page.ContentType)
				}
				if string(page.Body) != test.payload {
					t.Fatalf("decompressed body differs from payload: got %d bytes, want %d", len(page.Body), len(test.payload))
				}
			}
			select {
			case result := <-served:
				if result.readErr != nil {
					t.Fatalf("read request: %v", result.readErr)
				}
				if encoding := result.request.Header.Get("Accept-Encoding"); encoding != "gzip" {
					t.Fatalf("unexpected Accept-Encoding: got %q, want gzip", encoding)
				}
				if result.writeErr != nil && !(test.reject && errors.Is(result.writeErr, io.ErrClosedPipe)) {
					t.Fatalf("write compressed response: %v", result.writeErr)
				}
			case <-ctx.Done():
				t.Fatal("in-memory server did not finish the compressed response")
			}
		})
	}
}

func TestFetchCompanyResearchPageErrors(t *testing.T) {
	const pageURL = "https://company.example/about"
	const partialText = "partial private page"
	for _, test := range []struct {
		name         string
		url          string
		nilClient    bool
		transportErr error
		readFailure  bool
		message      string
		wantRequests int
	}{
		{
			name:    "invalid URL",
			url:     "https://user:secret@company.example",
			message: "Website URL must not include credentials",
		},
		{
			name:      "missing client",
			url:       pageURL,
			nilClient: true,
			message:   "Website client is required",
		},
		{
			name:         "transport failure",
			url:          pageURL,
			transportErr: errors.New("private transport details"),
			message:      "Could not fetch the website",
			wantRequests: 1,
		},
		{
			name:         "body read failure",
			url:          pageURL,
			readFailure:  true,
			message:      "Could not read the website page",
			wantRequests: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := &companyResearchResponseBody{
				Reader: io.MultiReader(
					strings.NewReader(partialText),
					iotest.ErrReader(errors.New("private read details")),
				),
			}
			requests := 0
			client := newCompanyResearchClient(companyResearchDialer{})
			client.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
				requests++
				if test.transportErr != nil {
					return nil, test.transportErr
				}
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{"text/html"}},
					Body:          body,
					ContentLength: -1,
					Request:       req,
				}, nil
			})
			if test.nilClient {
				client = nil
			}
			page, err := fetchCompanyResearchPage(context.Background(), client, test.url)
			if err == nil || err.Error() != test.message {
				t.Fatalf("unexpected fetch error: got %v, want %q", err, test.message)
			}
			if page.URL != "" || page.ContentType != "" || page.Body != nil {
				t.Fatalf("failed fetch returned a page: URL=%q content type=%q body length=%d", page.URL, page.ContentType, len(page.Body))
			}
			if requests != test.wantRequests {
				t.Fatalf("unexpected request count: got %d, want %d", requests, test.wantRequests)
			}
			if test.readFailure {
				if body.bytesRead != len(partialText) || body.closeCalls != 1 {
					t.Fatalf("unexpected body usage: bytes=%d want=%d closes=%d", body.bytesRead, len(partialText), body.closeCalls)
				}
			} else if body.readCalls != 0 || body.closeCalls != 0 {
				t.Fatalf("unused response body was accessed: reads=%d closes=%d", body.readCalls, body.closeCalls)
			}
		})
	}
}

func TestFetchCompanyResearchPageCancellation(t *testing.T) {
	const partialText = "partial private page"
	for _, test := range []struct {
		name       string
		stage      string
		expired    bool
		want       error
		wantBytes  int
		wantCloses int
	}{
		{
			name:  "already cancelled",
			stage: "before",
			want:  context.Canceled,
		},
		{
			name:    "already expired",
			stage:   "before",
			expired: true,
			want:    context.DeadlineExceeded,
		},
		{
			name:       "cancelled after headers",
			stage:      "headers",
			want:       context.Canceled,
			wantCloses: 1,
		},
		{
			name:       "cancelled during reading",
			stage:      "read",
			want:       context.Canceled,
			wantBytes:  len(partialText),
			wantCloses: 1,
		},
		{
			name:  "wrapped transport deadline",
			stage: "transport",
			want:  context.DeadlineExceeded,
		},
		{
			name:       "wrapped body deadline",
			stage:      "read deadline",
			want:       context.DeadlineExceeded,
			wantBytes:  len(partialText),
			wantCloses: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.expired {
				var deadlineCancel context.CancelFunc
				ctx, deadlineCancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer deadlineCancel()
			} else if test.stage == "before" {
				cancel()
			}
			body := &companyResearchResponseBody{Reader: strings.NewReader(partialText)}
			switch test.stage {
			case "read":
				body.Reader = companyResearchReader(func(p []byte) (int, error) {
					n := copy(p, partialText)
					cancel()
					return n, io.EOF
				})
			case "read deadline":
				body.Reader = io.MultiReader(
					strings.NewReader(partialText),
					iotest.ErrReader(fmt.Errorf("private details: %w", context.DeadlineExceeded)),
				)
			}
			client := newCompanyResearchClient(companyResearchDialer{})
			client.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
				switch test.stage {
				case "before":
					return nil, req.Context().Err()
				case "transport":
					return nil, fmt.Errorf("private details: %w", context.DeadlineExceeded)
				case "headers":
					cancel()
				}
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{"text/html"}},
					Body:          body,
					ContentLength: -1,
					Request:       req,
				}, nil
			})
			page, err := fetchCompanyResearchPage(ctx, client, "https://company.example/about")
			if !errors.Is(err, test.want) || err.Error() != test.want.Error() {
				t.Fatalf("unexpected cancellation error: got %v, want %v", err, test.want)
			}
			if page.URL != "" || page.ContentType != "" || page.Body != nil {
				t.Fatalf("cancelled fetch returned a page: URL=%q content type=%q body length=%d", page.URL, page.ContentType, len(page.Body))
			}
			if body.bytesRead != test.wantBytes || body.closeCalls != test.wantCloses {
				t.Fatalf("unexpected body usage: bytes=%d want=%d closes=%d want=%d", body.bytesRead, test.wantBytes, body.closeCalls, test.wantCloses)
			}
			if test.wantBytes == 0 && body.readCalls != 0 {
				t.Fatalf("body was read %d times after cancellation", body.readCalls)
			}
			wantContextErr := test.want
			if test.stage == "transport" || test.stage == "read deadline" {
				wantContextErr = nil
			}
			if ctx.Err() != wantContextErr {
				t.Fatalf("unexpected caller context error: got %v, want %v", ctx.Err(), wantContextErr)
			}
		})
	}
}

func TestParseCompanyResearchURL(t *testing.T) {
	prefix := "https://example.com/"
	maximumURL := prefix + strings.Repeat("a", 2048-len(prefix))
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "HTTP", input: "http://example.com", want: "http://example.com"},
		{name: "HTTPS", input: "https://example.com", want: "https://example.com"},
		{name: "HTTP default port", input: "http://example.com:80/about", want: "http://example.com:80/about"},
		{name: "HTTPS default port", input: "https://example.com:443/about", want: "https://example.com:443/about"},
		{name: "surrounding whitespace", input: " \t\nhttps://example.com/about\u2003", want: "https://example.com/about"},
		{name: "uppercase scheme", input: "HTTPS://EXAMPLE.COM/about", want: "https://EXAMPLE.COM/about"},
		{name: "fragment", input: "https://example.com/about#team", want: "https://example.com/about"},
		{
			name: "encoded path query and fragment", input: "https://example.com/products%2Ftools?q=one%2Btwo&lang=en#team%2Fpeople",
			want: "https://example.com/products%2Ftools?q=one%2Btwo&lang=en",
		},
		{name: "IPv6 syntax", input: "https://[2001:db8::1]:443/about", want: "https://[2001:db8::1]:443/about"},
		{name: "maximum bytes", input: maximumURL, want: maximumURL},
	} {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := parseCompanyResearchURL(test.input)
			if err != nil {
				t.Fatal(err)
			}
			if parsed == nil || parsed.String() != test.want {
				t.Fatalf("unexpected parsed URL: %v, want %q", parsed, test.want)
			}
			if parsed.Fragment != "" || parsed.RawFragment != "" {
				t.Fatal("parsed URL retained a fragment")
			}
		})
	}
}

func TestParseCompanyResearchURLRejectsInvalidInput(t *testing.T) {
	for _, test := range []struct {
		name    string
		input   string
		message string
	}{
		{name: "empty", message: "Website URL is required"},
		{name: "blank", input: " \t\n", message: "Website URL is required"},
		{name: "invalid UTF-8", input: "https://example.com/\xff", message: "Website URL contains invalid text"},
		{name: "too many bytes", input: "https://example.com/" + strings.Repeat("a", 2049-len("https://example.com/")), message: "Website URL must not exceed 2,048 bytes"},
		{name: "multibyte length", input: "https://example.com/" + strings.Repeat("é", 1024), message: "Website URL must not exceed 2,048 bytes"},
		{name: "relative path", input: "/about", message: "Website URL must use HTTP or HTTPS"},
		{name: "missing scheme", input: "example.com/about", message: "Website URL must use HTTP or HTTPS"},
		{name: "scheme-relative", input: "//example.com/about", message: "Website URL must use HTTP or HTTPS"},
		{name: "unsupported scheme", input: "ftp://example.com", message: "Website URL must use HTTP or HTTPS"},
		{name: "opaque URL", input: "https:example.com", message: "Website URL must be absolute and include a hostname"},
		{name: "missing hostname", input: "https:///about", message: "Website URL must be absolute and include a hostname"},
		{name: "port without hostname", input: "https://:443/about", message: "Website URL must be absolute and include a hostname"},
		{name: "username", input: "https://private-user@example.com", message: "Website URL must not include credentials"},
		{name: "password", input: "https://private-user:private-password@example.com", message: "Website URL must not include credentials"},
		{name: "empty credentials", input: "https://@example.com", message: "Website URL must not include credentials"},
		{name: "custom port", input: "https://example.com:8443", message: "Website URL must use the default port for HTTP or HTTPS"},
		{name: "HTTP wrong port", input: "http://example.com:443", message: "Website URL must use the default port for HTTP or HTTPS"},
		{name: "HTTPS wrong port", input: "https://example.com:80", message: "Website URL must use the default port for HTTP or HTTPS"},
		{name: "empty port", input: "https://example.com:", message: "Website URL must use the default port for HTTP or HTTPS"},
		{name: "IPv6 empty port", input: "https://[2001:db8::1]:/about", message: "Website URL must use the default port for HTTP or HTTPS"},
		{name: "invalid port", input: "https://example.com:invalid", message: "Website URL is invalid"},
		{name: "malformed URL with credentials", input: "https://private-user:private-password@example.com/%zz", message: "Website URL is invalid"},
		{name: "embedded newline", input: "https://example.com/\nprivate-text", message: "Website URL is invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := parseCompanyResearchURL(test.input)
			if parsed != nil || err == nil || err.Error() != test.message {
				t.Fatalf("unexpected validation result: URL=%v error=%v, want %q", parsed, err, test.message)
			}
		})
	}
}

func TestIsPublicCompanyResearchIP(t *testing.T) {
	for _, input := range []string{
		"1.1.1.1",
		"8.8.8.8",
		"93.184.216.34",
		"100.63.255.255",
		"100.128.0.0",
		"192.0.1.1",
		"198.17.255.255",
		"198.20.0.0",
		"203.0.114.1",
		"::ffff:1.1.1.1",
		"::ffff:808:808",
		"2001:200::1",
		"2001:4860:4860::8888",
		"2606:4700:4700::1111",
	} {
		t.Run(input, func(t *testing.T) {
			if !isPublicCompanyResearchIP(netip.MustParseAddr(input)) {
				t.Fatalf("public address was rejected: %s", input)
			}
		})
	}
}

func TestIsPublicCompanyResearchIPRejectsRestrictedAddresses(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
	}{
		{name: "invalid address"},
		{name: "IPv4 unspecified", input: "0.0.0.0"},
		{name: "current network", input: "0.1.2.3"},
		{name: "current network end", input: "0.255.255.255"},
		{name: "private 10", input: "10.0.0.1"},
		{name: "private 172", input: "172.16.0.1"},
		{name: "private 192", input: "192.168.1.1"},
		{name: "loopback", input: "127.0.0.1"},
		{name: "loopback range", input: "127.255.255.254"},
		{name: "link local", input: "169.254.1.1"},
		{name: "cloud metadata", input: "169.254.169.254"},
		{name: "shared space start", input: "100.64.0.0"},
		{name: "shared space end", input: "100.127.255.255"},
		{name: "protocol assignments start", input: "192.0.0.0"},
		{name: "protocol assignments exception", input: "192.0.0.9"},
		{name: "protocol assignments end", input: "192.0.0.255"},
		{name: "documentation one start", input: "192.0.2.0"},
		{name: "documentation one end", input: "192.0.2.255"},
		{name: "relay range start", input: "192.88.99.0"},
		{name: "relay range end", input: "192.88.99.255"},
		{name: "benchmark range start", input: "198.18.0.0"},
		{name: "benchmark range end", input: "198.19.255.255"},
		{name: "documentation two start", input: "198.51.100.0"},
		{name: "documentation two end", input: "198.51.100.255"},
		{name: "documentation three start", input: "203.0.113.0"},
		{name: "documentation three end", input: "203.0.113.255"},
		{name: "IPv4 multicast", input: "224.0.0.1"},
		{name: "reserved range start", input: "240.0.0.0"},
		{name: "reserved range end", input: "255.255.255.254"},
		{name: "broadcast", input: "255.255.255.255"},
		{name: "mapped loopback", input: "::ffff:127.0.0.1"},
		{name: "mapped private", input: "::ffff:10.0.0.1"},
		{name: "mapped metadata", input: "::ffff:169.254.169.254"},
		{name: "mapped shared space", input: "::ffff:100.64.0.1"},
		{name: "mapped documentation", input: "::ffff:192.0.2.1"},
		{name: "mapped reserved", input: "::ffff:240.0.0.1"},
		{name: "IPv6 unspecified", input: "::"},
		{name: "IPv6 loopback", input: "::1"},
		{name: "IPv6 unique local", input: "fc00::1"},
		{name: "IPv6 cloud metadata", input: "fd00:ec2::254"},
		{name: "IPv6 link local", input: "fe80::1"},
		{name: "IPv6 site local", input: "fec0::1"},
		{name: "IPv6 multicast", input: "ff02::1"},
		{name: "IPv4 compatible IPv6", input: "::127.0.0.1"},
		{name: "NAT64", input: "64:ff9b::a00:1"},
		{name: "local NAT64", input: "64:ff9b:1::a00:1"},
		{name: "discard only", input: "100::1"},
		{name: "dummy prefix", input: "100:0:0:1::1"},
		{name: "IPv6 below allowed range", input: "1fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{name: "IPv6 above allowed range", input: "4000::"},
		{name: "segment routing", input: "5f00::1"},
		{name: "IPv6 protocol assignments start", input: "2001::"},
		{name: "IPv6 protocol assignments exception", input: "2001:1::1"},
		{name: "IPv6 protocol assignments end", input: "2001:1ff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{name: "IPv6 documentation start", input: "2001:db8::"},
		{name: "IPv6 documentation end", input: "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"},
		{name: "6to4 start", input: "2002::"},
		{name: "6to4 end", input: "2002:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{name: "IPv6 documentation two start", input: "3fff::"},
		{name: "IPv6 documentation two end", input: "3fff:fff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{name: "scoped link local", input: "fe80::1%eth0"},
		{name: "scoped public IPv6", input: "2606:4700:4700::1111%eth0"},
		{name: "scoped mapped public IPv4", input: "::ffff:1.1.1.1%eth0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var addr netip.Addr
			if test.input != "" {
				addr = netip.MustParseAddr(test.input)
			}
			if isPublicCompanyResearchIP(addr) {
				t.Fatalf("restricted address was accepted: %v", addr)
			}
		})
	}
}

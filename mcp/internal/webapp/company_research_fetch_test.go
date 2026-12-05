package webapp

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

type companyResearchRoundTripper func(*http.Request) (*http.Response, error)

func (f companyResearchRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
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

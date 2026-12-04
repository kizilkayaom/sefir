package webapp

import (
	"strings"
	"testing"
)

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

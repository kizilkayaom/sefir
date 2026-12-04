package webapp

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

func parseCompanyResearchURL(rawURL string) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("Website URL is required")
	}
	if !utf8.ValidString(rawURL) {
		return nil, errors.New("Website URL contains invalid text")
	}
	if len(rawURL) > 2048 {
		return nil, errors.New("Website URL must not exceed 2,048 bytes")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("Website URL is invalid")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("Website URL must use HTTP or HTTPS")
	}
	if parsed.Hostname() == "" || parsed.Opaque != "" {
		return nil, errors.New("Website URL must be absolute and include a hostname")
	}
	if parsed.User != nil {
		return nil, errors.New("Website URL must not include credentials")
	}
	port := parsed.Port()
	if strings.HasSuffix(parsed.Host, ":") ||
		(port != "" && ((parsed.Scheme == "http" && port != "80") || (parsed.Scheme == "https" && port != "443"))) {
		return nil, errors.New("Website URL must use the default port for HTTP or HTTPS")
	}
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed, nil
}

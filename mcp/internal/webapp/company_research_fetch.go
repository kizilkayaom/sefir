package webapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const maxCompanyResearchPageBytes = 2 * 1024 * 1024

type companyResearchPage struct {
	URL         string
	ContentType string
	Body        []byte
}

type companyResearchDialer struct {
	lookupIP func(context.Context, string, string) ([]netip.Addr, error)
	dial     func(context.Context, string, string) (net.Conn, error)
}

var (
	companyResearchIPv4Exclusions = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.88.99.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"),
	}
	companyResearchIPv6GlobalUnicast = netip.MustParsePrefix("2000::/3")
	companyResearchIPv6Exclusions    = []netip.Prefix{
		netip.MustParsePrefix("2001::/23"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("2002::/16"),
		netip.MustParsePrefix("3fff::/20"),
	}
)

func newCompanyResearchClient(dialer companyResearchDialer) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            dialer.DialContext,
			TLSHandshakeTimeout:    5 * time.Second,
			ResponseHeaderTimeout:  5 * time.Second,
			MaxResponseHeaderBytes: 64 * 1024,
			DisableKeepAlives:      true,
		},
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 {
				return errors.New("Website must not redirect more than three times")
			}
			parsed, err := parseCompanyResearchURL(req.URL.String())
			if err != nil {
				return err
			}
			if len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && parsed.Scheme == "http" {
				return errors.New("Website must not redirect from HTTPS to HTTP")
			}
			req.URL = parsed
			return nil
		},
	}
}

func fetchCompanyResearchPage(ctx context.Context, client *http.Client, rawURL string) (companyResearchPage, error) {
	parsed, err := parseCompanyResearchURL(rawURL)
	if err != nil {
		return companyResearchPage{}, err
	}
	if client == nil {
		return companyResearchPage{}, errors.New("Website client is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return companyResearchPage{}, errors.New("Could not create the website request")
	}
	req.Header.Set("Accept", "text/html, application/xhtml+xml")
	response, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return companyResearchPage{}, ctx.Err()
		}
		if errors.Is(err, context.Canceled) {
			return companyResearchPage{}, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return companyResearchPage{}, context.DeadlineExceeded
		}
		return companyResearchPage{}, errors.New("Could not fetch the website")
	}
	defer response.Body.Close()
	if err := ctx.Err(); err != nil {
		return companyResearchPage{}, err
	}
	if response.StatusCode != http.StatusOK {
		return companyResearchPage{}, fmt.Errorf("Website returned HTTP %d", response.StatusCode)
	}
	contentType := response.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || (mediaType != "text/html" && mediaType != "application/xhtml+xml") {
		return companyResearchPage{}, errors.New("Website must return an HTML page")
	}
	encoding := strings.TrimSpace(strings.Join(response.Header.Values("Content-Encoding"), ","))
	if encoding != "" && !strings.EqualFold(encoding, "identity") {
		return companyResearchPage{}, errors.New("Website returned an unsupported content encoding")
	}
	if response.ContentLength > maxCompanyResearchPageBytes {
		return companyResearchPage{}, errors.New("Website page must not exceed 2 MiB")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxCompanyResearchPageBytes+1))
	if ctx.Err() != nil {
		return companyResearchPage{}, ctx.Err()
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return companyResearchPage{}, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return companyResearchPage{}, context.DeadlineExceeded
		}
		return companyResearchPage{}, errors.New("Could not read the website page")
	}
	if len(body) > maxCompanyResearchPageBytes {
		return companyResearchPage{}, errors.New("Website page must not exceed 2 MiB")
	}
	return companyResearchPage{
		URL:         response.Request.URL.String(),
		ContentType: contentType,
		Body:        body,
	}, nil
}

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

func isPublicCompanyResearchIP(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	exclusions := companyResearchIPv4Exclusions
	if addr.Is6() {
		if !companyResearchIPv6GlobalUnicast.Contains(addr) {
			return false
		}
		exclusions = companyResearchIPv6Exclusions
	}
	for _, prefix := range exclusions {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func (d companyResearchDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if network != "tcp" {
		return nil, errors.New("Website connection must use TCP")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || (port != "80" && port != "443") {
		return nil, errors.New("Website address must include a hostname and port 80 or 443")
	}
	var addresses []netip.Addr
	if addr, err := netip.ParseAddr(host); err == nil {
		addresses = []netip.Addr{addr}
	} else {
		lookupIP := d.lookupIP
		if lookupIP == nil {
			lookupIP = net.DefaultResolver.LookupNetIP
		}
		addresses, err = lookupIP(ctx, "ip", host)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil || len(addresses) == 0 {
			return nil, errors.New("Could not resolve the website hostname")
		}
	}
	for _, addr := range addresses {
		if !isPublicCompanyResearchIP(addr) {
			return nil, errors.New("Website address must be public")
		}
	}
	dial := d.dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	for _, addr := range addresses {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		conn, err := dial(ctx, network, net.JoinHostPort(addr.Unmap().String(), port))
		if ctx.Err() != nil {
			if conn != nil {
				conn.Close()
			}
			return nil, ctx.Err()
		}
		if err == nil && conn != nil {
			return conn, nil
		}
		if conn != nil {
			conn.Close()
		}
	}
	return nil, errors.New("Could not connect to the website")
}

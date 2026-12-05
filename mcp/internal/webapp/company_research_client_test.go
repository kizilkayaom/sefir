package webapp

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCompanyResearchClientAllowsRedirects(t *testing.T) {
	for _, test := range []struct {
		name string
		url  string
		via  []string
		want string
	}{
		{
			name: "HTTP to HTTPS",
			url:  "https://company.example/about?lang=en#team",
			via:  []string{"http://company.example/about?lang=en"},
			want: "https://company.example/about?lang=en",
		},
		{
			name: "HTTPS to HTTPS on another hostname",
			url:  "https://www.company.example/products%2Ftools?q=one%2Btwo#team%2Fpeople",
			via:  []string{"https://company.example/products"},
			want: "https://www.company.example/products%2Ftools?q=one%2Btwo",
		},
		{
			name: "third redirect",
			url:  "https://www.company.example/about",
			via: []string{
				"http://company.example",
				"https://company.example",
				"https://www.company.example",
			},
			want: "https://www.company.example/about",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := newCompanyResearchClient(companyResearchDialer{})
			if client.CheckRedirect == nil {
				t.Fatal("company research client has no redirect policy")
			}
			var via []*http.Request
			for _, rawURL := range test.via {
				previous, err := http.NewRequest(http.MethodGet, rawURL, nil)
				if err != nil {
					t.Fatal(err)
				}
				via = append(via, previous)
			}
			req, err := http.NewRequest(http.MethodGet, test.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := client.CheckRedirect(req, via); err != nil {
				t.Fatalf("allowed redirect was rejected: %v", err)
			}
			if req.URL.String() != test.want {
				t.Fatalf("unexpected redirect URL: got %q, want %q", req.URL.String(), test.want)
			}
			if req.URL.Fragment != "" || req.URL.RawFragment != "" {
				t.Fatal("redirect URL retained a fragment")
			}
		})
	}
}

func TestCompanyResearchClientRejectsRedirects(t *testing.T) {
	for _, test := range []struct {
		name    string
		url     string
		via     []string
		message string
	}{
		{
			name: "fourth redirect",
			url:  "https://www.company.example/products",
			via: []string{
				"http://company.example",
				"https://company.example",
				"https://www.company.example",
				"https://www.company.example/about",
			},
			message: "Website must not redirect more than three times",
		},
		{
			name: "HTTPS downgrade after HTTP upgrade",
			url:  "http://company.example/about",
			via: []string{
				"http://company.example",
				"https://company.example",
			},
			message: "Website must not redirect from HTTPS to HTTP",
		},
		{
			name:    "unsupported scheme",
			url:     "ftp://company.example/about",
			via:     []string{"https://company.example"},
			message: "Website URL must use HTTP or HTTPS",
		},
		{
			name:    "credentials",
			url:     "https://user:secret@company.example/about",
			via:     []string{"https://company.example"},
			message: "Website URL must not include credentials",
		},
		{
			name:    "non-default port",
			url:     "https://company.example:8443/about",
			via:     []string{"https://company.example"},
			message: "Website URL must use the default port for HTTP or HTTPS",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := newCompanyResearchClient(companyResearchDialer{})
			if client.CheckRedirect == nil {
				t.Fatal("company research client has no redirect policy")
			}
			var via []*http.Request
			for _, rawURL := range test.via {
				previous, err := http.NewRequest(http.MethodGet, rawURL, nil)
				if err != nil {
					t.Fatal(err)
				}
				via = append(via, previous)
			}
			req, err := http.NewRequest(http.MethodGet, test.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = client.CheckRedirect(req, via)
			if err == nil || err.Error() != test.message {
				t.Fatalf("unexpected redirect error: got %v, want %q", err, test.message)
			}
		})
	}
}

func TestCompanyResearchClientUsesValidatedDialer(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() { clientConn.Close(); serverConn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if err := serverConn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	type networkCall struct {
		network string
		address string
	}
	lookups := make(chan networkCall, 1)
	dials := make(chan networkCall, 1)
	client := newCompanyResearchClient(companyResearchDialer{
		lookupIP: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
			select {
			case lookups <- networkCall{network, host}:
				return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			select {
			case dials <- networkCall{network, address}:
				return clientConn, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	})
	t.Cleanup(client.CloseIdleConnections)
	type serverResult struct {
		request *http.Request
		err     error
	}
	served := make(chan serverResult, 1)
	go func() {
		defer serverConn.Close()
		req, err := http.ReadRequest(bufio.NewReader(serverConn))
		if err == nil {
			req.Body.Close()
			_, err = io.WriteString(serverConn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
		}
		served <- serverResult{req, err}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://company.example/about?lang=en", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("unexpected response: status=%d body=%q", response.StatusCode, body)
	}
	select {
	case call := <-lookups:
		if call.network != "ip" || call.address != "company.example" {
			t.Fatalf("unexpected DNS request: network=%s host=%s", call.network, call.address)
		}
	case <-ctx.Done():
		t.Fatal("client did not use the configured DNS lookup")
	}
	select {
	case call := <-dials:
		if call.network != "tcp" || call.address != "1.1.1.1:80" {
			t.Fatalf("unexpected connection: network=%s address=%s", call.network, call.address)
		}
	case <-ctx.Done():
		t.Fatal("client did not use the configured dialer")
	}
	select {
	case result := <-served:
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.request.Method != http.MethodGet || result.request.Host != "company.example" || result.request.RequestURI != "/about?lang=en" {
			t.Fatalf("unexpected HTTP request: method=%s host=%s URI=%s", result.request.Method, result.request.Host, result.request.RequestURI)
		}
	case <-ctx.Done():
		t.Fatal("in-memory server did not complete the request")
	}
}

func TestCompanyResearchClientIgnoresProxyEnvironment(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(
		ctx,
		executable,
		"-test.run=^TestCompanyResearchClientUsesValidatedDialer$",
		"-test.count=1",
		"-test.v",
	)
	command.Env = append(command.Environ(),
		"HTTP_PROXY=http://proxy.example:8080",
		"http_proxy=http://proxy.example:8080",
		"NO_PROXY=",
		"no_proxy=",
		"REQUEST_METHOD=",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("request with proxy environment failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "--- PASS: TestCompanyResearchClientUsesValidatedDialer (") {
		t.Fatalf("child process did not run the validated dialer test:\n%s", output)
	}
}

func TestCompanyResearchClientBlocksPrivateRedirect(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() { clientConn.Close(); serverConn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if err := serverConn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	type networkCall struct {
		network string
		address string
	}
	lookups := make(chan networkCall, 2)
	dials := make(chan networkCall, 2)
	client := newCompanyResearchClient(companyResearchDialer{
		lookupIP: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
			select {
			case lookups <- networkCall{network, host}:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			switch host {
			case "company.example":
				return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
			case "internal.company.example":
				return []netip.Addr{netip.MustParseAddr("10.0.0.1")}, nil
			default:
				return nil, errors.New("unexpected DNS lookup")
			}
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			select {
			case dials <- networkCall{network, address}:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if network != "tcp" || address != "1.1.1.1:80" {
				return nil, errors.New("unexpected connection attempt")
			}
			return clientConn, nil
		},
	})
	t.Cleanup(client.CloseIdleConnections)
	served := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		req, err := http.ReadRequest(bufio.NewReader(serverConn))
		if err == nil {
			req.Body.Close()
			_, err = io.WriteString(serverConn, "HTTP/1.1 302 Found\r\n"+
				"Location: http://internal.company.example/about\r\n"+
				"Content-Length: 0\r\n"+
				"Connection: close\r\n\r\n")
		}
		served <- err
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://company.example/about", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(req)
	if response != nil {
		defer response.Body.Close()
	}
	var urlErr *url.Error
	if !errors.As(err, &urlErr) || urlErr.Err == nil || urlErr.Err.Error() != "Website address must be public" {
		t.Fatalf("unexpected redirect error: %v", err)
	}
	select {
	case err := <-served:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("in-memory server did not complete the redirect response")
	}
	for _, host := range []string{"company.example", "internal.company.example"} {
		select {
		case call := <-lookups:
			if call.network != "ip" || call.address != host {
				t.Fatalf("unexpected DNS request: network=%s host=%s, want %s", call.network, call.address, host)
			}
		case <-ctx.Done():
			t.Fatalf("client did not look up %s", host)
		}
	}
	if len(lookups) != 0 || len(dials) != 1 {
		t.Fatalf("unexpected network calls: extra lookups=%d dials=%d", len(lookups), len(dials))
	}
	call := <-dials
	if call.network != "tcp" || call.address != "1.1.1.1:80" {
		t.Fatalf("unexpected connection: network=%s address=%s", call.network, call.address)
	}
}

func TestCompanyResearchClientRejectsOversizedHeaders(t *testing.T) {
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
		response := "HTTP/1.1 200 OK\r\n" +
			"X-Large: " + strings.Repeat("a", 70*1024) + "\r\n" +
			"Content-Length: 0\r\n" +
			"Connection: close\r\n\r\n"
		_, err = io.WriteString(serverConn, response)
		served <- serverResult{writeErr: err}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://company.example/about", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(req)
	if response != nil {
		defer response.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "server response headers exceeded") {
		t.Fatalf("expected oversized-header error, got %v", err)
	}
	select {
	case result := <-served:
		if result.readErr != nil {
			t.Fatalf("read request: %v", result.readErr)
		}
		if result.writeErr != nil && !errors.Is(result.writeErr, io.ErrClosedPipe) {
			t.Fatalf("write oversized headers: %v", result.writeErr)
		}
	case <-ctx.Done():
		t.Fatal("in-memory server did not finish writing oversized headers")
	}
}

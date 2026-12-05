package webapp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"reflect"
	"testing"
	"time"
)

func TestCompanyResearchDialerUsesValidatedAddresses(t *testing.T) {
	for _, test := range []struct {
		name     string
		address  string
		resolved string
		want     string
		shorter  bool
	}{
		{name: "DNS IPv4", address: "company.example:443", resolved: "1.1.1.1", want: "1.1.1.1:443"},
		{name: "DNS IPv6", address: "company.example:80", resolved: "2606:4700:4700::1111", want: "[2606:4700:4700::1111]:80"},
		{name: "DNS mapped IPv4", address: "company.example:443", resolved: "::ffff:1.1.1.1", want: "1.1.1.1:443"},
		{name: "literal IPv4", address: "1.1.1.1:80", want: "1.1.1.1:80"},
		{name: "literal IPv6", address: "[2606:4700:4700::1111]:443", want: "[2606:4700:4700::1111]:443"},
		{name: "literal mapped IPv4", address: "[::ffff:1.1.1.1]:443", want: "1.1.1.1:443"},
		{name: "earlier parent deadline", address: "company.example:443", resolved: "1.1.1.1", want: "1.1.1.1:443", shorter: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, peer := net.Pipe()
			t.Cleanup(func() { client.Close(); peer.Close() })
			ctx := context.Background()
			var parentDeadline time.Time
			if test.shorter {
				parentDeadline = time.Now().Add(4 * time.Second)
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, parentDeadline)
				defer cancel()
			}
			lookupCalls, dialCalls := 0, 0
			var lookupDeadline, dialDeadline time.Time
			dialer := companyResearchDialer{
				lookupIP: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
					lookupCalls++
					if test.resolved == "" || network != "ip" || host != "company.example" {
						t.Fatalf("unexpected DNS request: network=%s host=%s", network, host)
					}
					lookupDeadline, _ = ctx.Deadline()
					return []netip.Addr{netip.MustParseAddr(test.resolved)}, nil
				},
				dial: func(ctx context.Context, network, address string) (net.Conn, error) {
					dialCalls++
					if network != "tcp" || address != test.want {
						t.Fatalf("unexpected connection: network=%s address=%s, want %s", network, address, test.want)
					}
					dialDeadline, _ = ctx.Deadline()
					return client, nil
				},
			}
			before := time.Now()
			conn, err := dialer.DialContext(ctx, "tcp", test.address)
			if err != nil || conn != client || dialCalls != 1 {
				t.Fatalf("unexpected connection result: conn=%v error=%v calls=%d", conn, err, dialCalls)
			}
			wantLookups := 0
			if test.resolved != "" {
				wantLookups = 1
				if !lookupDeadline.Equal(dialDeadline) {
					t.Fatal("DNS and connection did not share a deadline")
				}
			}
			if lookupCalls != wantLookups {
				t.Fatalf("DNS calls: got %d, want %d", lookupCalls, wantLookups)
			}
			if test.shorter {
				if !dialDeadline.Equal(parentDeadline) {
					t.Fatal("connection extended the parent's deadline")
				}
			} else if dialDeadline.Before(before.Add(5*time.Second)) || dialDeadline.After(time.Now().Add(5*time.Second)) {
				t.Fatal("connection did not receive a five-second deadline")
			}
			if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatalf("successful connection was closed: %v", err)
			}
		})
	}
}

func TestCompanyResearchDialerRejectsDestinationsBeforeConnecting(t *testing.T) {
	public := netip.MustParseAddr("1.1.1.1")
	private := netip.MustParseAddr("10.0.0.1")
	for _, test := range []struct {
		name      string
		network   string
		address   string
		addresses []netip.Addr
		lookupErr error
		lookup    bool
		message   string
	}{
		{name: "UDP", network: "udp", message: "Website connection must use TCP"},
		{name: "Unix socket", network: "unix", message: "Website connection must use TCP"},
		{name: "missing port", address: "company.example", message: "Website address must include a hostname and port 80 or 443"},
		{name: "missing hostname", address: ":443", message: "Website address must include a hostname and port 80 or 443"},
		{name: "empty port", address: "company.example:", message: "Website address must include a hostname and port 80 or 443"},
		{name: "custom port", address: "private-host.example:8443", message: "Website address must include a hostname and port 80 or 443"},
		{name: "named port", address: "company.example:https", message: "Website address must include a hostname and port 80 or 443"},
		{name: "loopback literal", address: "127.0.0.1:80", message: "Website address must be public"},
		{name: "metadata literal", address: "169.254.169.254:80", message: "Website address must be public"},
		{name: "mapped private literal", address: "[::ffff:10.0.0.1]:443", message: "Website address must be public"},
		{name: "scoped public literal", address: "[2606:4700:4700::1111%eth0]:443", message: "Website address must be public"},
		{name: "DNS failure", lookup: true, lookupErr: errors.New("private DNS details"), message: "Could not resolve the website hostname"},
		{name: "partial DNS failure", lookup: true, addresses: []netip.Addr{public}, lookupErr: errors.New("private DNS details"), message: "Could not resolve the website hostname"},
		{name: "nil DNS results", lookup: true, message: "Could not resolve the website hostname"},
		{name: "empty DNS results", lookup: true, addresses: []netip.Addr{}, message: "Could not resolve the website hostname"},
		{name: "private DNS result", lookup: true, addresses: []netip.Addr{private}, message: "Website address must be public"},
		{name: "public then private DNS result", lookup: true, addresses: []netip.Addr{public, private}, message: "Website address must be public"},
		{name: "private then public DNS result", lookup: true, addresses: []netip.Addr{private, public}, message: "Website address must be public"},
		{name: "public then invalid DNS result", lookup: true, addresses: []netip.Addr{public, {}}, message: "Website address must be public"},
		{name: "public then mapped private DNS result", lookup: true, addresses: []netip.Addr{public, netip.MustParseAddr("::ffff:10.0.0.1")}, message: "Website address must be public"},
	} {
		t.Run(test.name, func(t *testing.T) {
			network, address := test.network, test.address
			if network == "" {
				network = "tcp"
			}
			if address == "" {
				address = "company.example:443"
			}
			lookupCalls, dialCalls := 0, 0
			dialer := companyResearchDialer{
				lookupIP: func(context.Context, string, string) ([]netip.Addr, error) {
					lookupCalls++
					return test.addresses, test.lookupErr
				},
				dial: func(context.Context, string, string) (net.Conn, error) {
					dialCalls++
					return nil, errors.New("unexpected connection attempt")
				},
			}
			conn, err := dialer.DialContext(context.Background(), network, address)
			if conn != nil || err == nil || err.Error() != test.message {
				t.Fatalf("unexpected rejection: conn=%v error=%v, want %q", conn, err, test.message)
			}
			wantLookups := 0
			if test.lookup {
				wantLookups = 1
			}
			if lookupCalls != wantLookups || dialCalls != 0 {
				t.Fatalf("unexpected network calls: lookups=%d dials=%d", lookupCalls, dialCalls)
			}
		})
	}
}

func TestCompanyResearchDialerFallsBackWithoutResolvingAgain(t *testing.T) {
	for _, allFail := range []bool{false, true} {
		name := "fallback succeeds"
		if allFail {
			name = "all addresses fail"
		}
		t.Run(name, func(t *testing.T) {
			client, peer := net.Pipe()
			t.Cleanup(func() { client.Close(); peer.Close() })
			lookupCalls := 0
			var attempts []string
			var deadline time.Time
			dialer := companyResearchDialer{
				lookupIP: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
					lookupCalls++
					deadline, _ = ctx.Deadline()
					if lookupCalls > 1 {
						return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
					}
					return []netip.Addr{netip.MustParseAddr("2606:4700:4700::1111"), netip.MustParseAddr("::ffff:1.1.1.1")}, nil
				},
				dial: func(ctx context.Context, network, address string) (net.Conn, error) {
					attempts = append(attempts, address)
					if current, ok := ctx.Deadline(); !ok || !current.Equal(deadline) {
						t.Fatal("fallback reset the connection deadline")
					}
					if allFail || len(attempts) == 1 {
						return nil, errors.New("private connection details")
					}
					return client, nil
				},
			}
			conn, err := dialer.DialContext(context.Background(), "tcp", "company.example:443")
			if allFail {
				if conn != nil || err == nil || err.Error() != "Could not connect to the website" {
					t.Fatalf("unexpected connection error: conn=%v error=%v", conn, err)
				}
			} else if conn != client || err != nil {
				t.Fatalf("fallback failed: conn=%v error=%v", conn, err)
			}
			want := []string{"[2606:4700:4700::1111]:443", "1.1.1.1:443"}
			if lookupCalls != 1 || !reflect.DeepEqual(attempts, want) {
				t.Fatalf("unexpected connection attempts: lookups=%d attempts=%v", lookupCalls, attempts)
			}
		})
	}
}

func TestCompanyResearchDialerHonorsCancellation(t *testing.T) {
	for _, test := range []struct {
		name       string
		stage      string
		expired    bool
		returnConn bool
	}{
		{name: "already cancelled", stage: "before"},
		{name: "already expired", stage: "before", expired: true},
		{name: "during DNS", stage: "lookup"},
		{name: "during connection", stage: "dial"},
		{name: "connection arrives after cancellation", stage: "dial", returnConn: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := context.Canceled
			if test.expired {
				var deadlineCancel context.CancelFunc
				ctx, deadlineCancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer deadlineCancel()
				want = context.DeadlineExceeded
			} else if test.stage == "before" {
				cancel()
			}
			client, peer := net.Pipe()
			t.Cleanup(func() { client.Close(); peer.Close() })
			lookupCalls, dialCalls := 0, 0
			dialer := companyResearchDialer{
				lookupIP: func(context.Context, string, string) ([]netip.Addr, error) {
					lookupCalls++
					if test.stage == "lookup" {
						cancel()
					}
					return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("8.8.8.8")}, nil
				},
				dial: func(context.Context, string, string) (net.Conn, error) {
					dialCalls++
					cancel()
					if test.returnConn {
						return client, nil
					}
					return nil, errors.New("private connection details")
				},
			}
			if test.returnConn {
				if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
					t.Fatal(err)
				}
			}
			conn, err := dialer.DialContext(ctx, "tcp", "company.example:443")
			if conn != nil || !errors.Is(err, want) {
				t.Fatalf("unexpected cancellation result: conn=%v error=%v, want %v", conn, err, want)
			}
			wantLookups, wantDials := 1, 0
			if test.stage == "before" {
				wantLookups = 0
			} else if test.stage == "dial" {
				wantDials = 1
			}
			if lookupCalls != wantLookups || dialCalls != wantDials {
				t.Fatalf("network activity continued after cancellation: lookups=%d dials=%d", lookupCalls, dialCalls)
			}
			if test.returnConn {
				if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
					t.Fatalf("connection returned after cancellation was not closed: %v", err)
				}
			}
		})
	}
}

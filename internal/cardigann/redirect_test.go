package cardigann

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"

	"github.com/braedonsaunders/ether/internal/safefetch"
)

func TestRedirectDropsCredentialsAndRefusesNonPublicTarget(t *testing.T) {
	type observedRequest struct {
		forwardedPrivateHeader bool
		method                 string
		hasBody                bool
	}
	observed := make(chan observedRequest, 1)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		observed <- observedRequest{
			forwardedPrivateHeader: r.Header.Get("X-Api-Key") != "" ||
				r.Header.Get("Authorization") != "" || r.Header.Get("X-Private") != "",
			method:  r.Method,
			hasBody: len(body) != 0,
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()

	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusTemporaryRedirect)
	}))
	defer site.Close()

	// Cross-host redirect to another host on loopback/private address is refused by default.
	siteURL, _ := url.Parse(site.URL)
	otherURL, _ := url.Parse(other.URL)
	s := newHTTPSession(&Definition{Name: "t"}, siteURL, nil, nil, nil)
	_, err := s.do(context.Background(), request{
		method:  http.MethodPost,
		url:     site.URL,
		raw:     "user=a&pass=b",
		headers: http.Header{"X-Api-Key": {"SECRET"}, "Authorization": {"Bearer tok"}, "X-Private": {"synthetic"}},
		follow:  true,
	})
	if !errors.Is(err, safefetch.ErrBlocked) {
		t.Fatalf("redirect to %s: err = %v, want safefetch.ErrBlocked", otherURL.Host, err)
	}

	// When a cross-host redirect target is allowed, credentials and POST body are dropped.
	guard := &safefetch.Guard{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("192.0.2.12")}, nil
		},
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, otherURL.Host)
		},
	}
	allowed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://redirect.test:"+otherURL.Port()+"/x", http.StatusTemporaryRedirect)
	}))
	defer allowed.Close()
	s.origin, _ = url.Parse(allowed.URL)
	s.publicClient = guard.Client(&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
	_, err = s.do(context.Background(), request{
		method:  http.MethodPost,
		url:     allowed.URL,
		raw:     "user=a&pass=b",
		headers: http.Header{"X-Api-Key": {"SECRET"}, "Authorization": {"Bearer tok"}, "X-Private": {"synthetic"}},
		follow:  true,
	})
	if err != nil {
		t.Fatalf("allowed redirect failed: %v", err)
	}
	select {
	case got := <-observed:
		if got.forwardedPrivateHeader {
			t.Fatal("cross-origin redirect forwarded private headers")
		}
		if got.method != http.MethodGet || got.hasBody {
			t.Fatal("cross-origin redirect did not become a bodyless GET")
		}
	default:
		t.Fatal("redirect did not reach the public endpoint")
	}
}

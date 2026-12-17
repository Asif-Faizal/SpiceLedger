package gateway

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/metadata"

	pb "github.com/Asif-Faizal/SpiceLedger-Backend/control/pb"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

const secret = "test-jwt-secret"

type fakeVerifier struct {
	revoked map[string]bool
	calls   atomic.Int32
}

func (f *fakeVerifier) GetAccountInfo(ctx context.Context, _ *pb.GetAccountInfoRequest) (*pb.GetAccountByIDResponse, error) {
	f.calls.Add(1)
	md, _ := metadata.FromOutgoingContext(ctx)
	auth := md.Get("authorization")
	if len(auth) != 1 {
		return nil, errors.New("no auth")
	}
	tok := strings.TrimPrefix(auth[0], "Bearer ")
	if f.revoked[tok] {
		return nil, errors.New("session revoked or invalid")
	}
	claims, err := util.ValidateToken(tok, secret)
	if err != nil {
		return nil, err
	}
	return &pb.GetAccountByIDResponse{Account: &pb.Account{Id: claims.AccountID, Usertype: claims.UserType}}, nil
}

func token(t *testing.T, userType string, ttl time.Duration) string {
	tok, err := util.GenerateToken("acc_1", userType, "a@b.c", secret, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func setup(t *testing.T) (*httptest.Server, *fakeVerifier, *[]*http.Request) {
	var seen []*http.Request
	pulse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Clone(context.Background()))
		if r.URL.Path == "/api/v1/events" {
			w.Header().Set("Content-Type", "text/event-stream")
			fl := w.(http.Flusher)
			for i := 1; ; i++ {
				if _, err := fmt.Fprintf(w, "id: %d\nevent: tick\ndata: {}\n\n", i); err != nil {
					return
				}
				fl.Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(20 * time.Millisecond):
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"path":"` + r.URL.Path + `"}}`))
	}))
	t.Cleanup(pulse.Close)
	v := &fakeVerifier{revoked: map[string]bool{}}
	proxy, err := NewPulseProxy(pulse.URL, "internal-secret", secret, v, util.NewLogger("error"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(PulsePrefix+"/", proxy)
	gw := httptest.NewServer(mux)
	t.Cleanup(gw.Close)
	return gw, v, &seen
}

func do(t *testing.T, method, url, auth string) *http.Response {
	req, _ := http.NewRequest(method, url, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestPulseProxyAuthorization(t *testing.T) {
	gw, v, seen := setup(t)
	url := gw.URL + PulsePrefix + "/prices/daily?from=2026-12-10"
	cases := []struct {
		name, auth string
		want       int
	}{
		{"no token", "", 401},
		{"basic auth", "Basic YWRtaW46c2VjcmV0MTIz", 401},
		{"garbage", "Bearer nope", 401},
		{"expired", "Bearer " + token(t, "admin", -time.Minute), 401},
		{"merchant", "Bearer " + token(t, "merchant", time.Minute), 403},
	}
	for _, c := range cases {
		resp := do(t, http.MethodGet, url, c.auth)
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s: %d want %d", c.name, resp.StatusCode, c.want)
		}
	}
	if len(*seen) != 0 {
		t.Fatal("unauthorised request reached pulse")
	}

	admin := token(t, "admin", time.Minute)
	resp := do(t, http.MethodGet, url, "Bearer "+admin)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(*seen) != 1 {
		t.Fatalf("admin: %d", resp.StatusCode)
	}
	r := (*seen)[0]
	if r.URL.Path != "/api/v1/prices/daily" || r.URL.Query().Get("from") != "2026-12-10" {
		t.Fatalf("rewritten to %s", r.URL)
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get(pulseInternalHeader) != "internal-secret" {
		t.Fatal("user token must not reach pulse; internal token must")
	}
	// Session check is cached briefly.
	resp = do(t, http.MethodGet, url, "Bearer "+admin)
	resp.Body.Close()
	if v.calls.Load() != 1 {
		t.Fatalf("verifier calls %d", v.calls.Load())
	}
	// Revoked session (logout) is rejected.
	revoked := token(t, "admin", 2*time.Minute)
	v.revoked[revoked] = true
	resp = do(t, http.MethodGet, url, "Bearer "+revoked)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("revoked: %d", resp.StatusCode)
	}
	// Read-only.
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		resp = do(t, m, url, "Bearer "+admin)
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s → %d", m, resp.StatusCode)
		}
	}
}

func TestPulseProxyStreamsSSEAndEndsAtTokenExpiry(t *testing.T) {
	gw, _, _ := setup(t)
	tok := token(t, "admin", 2*time.Second) // JWT exp has 1s resolution
	resp := do(t, http.MethodGet, gw.URL+PulsePrefix+"/events", "Bearer "+tok)
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content-type %q", resp.Header.Get("Content-Type"))
	}
	sc := bufio.NewScanner(resp.Body)
	start := time.Now()
	events := 0
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "event: tick") {
			events++
			if events == 1 && time.Since(start) > time.Second {
				t.Fatal("first event was buffered, not streamed")
			}
		}
	}
	elapsed := time.Since(start)
	if events < 3 {
		t.Fatalf("only %d events streamed", events)
	}
	if elapsed > 4*time.Second {
		t.Fatalf("stream not closed at token expiry (%s)", elapsed)
	}
}

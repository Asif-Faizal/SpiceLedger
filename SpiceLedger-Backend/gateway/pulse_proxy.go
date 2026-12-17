package gateway

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/metadata"

	pb "github.com/Asif-Faizal/SpiceLedger-Backend/control/pb"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

const (
	// PulsePrefix is the public path for Pulse Desk APIs on the Gateway.
	PulsePrefix         = "/api/v1/pulse"
	pulseInternalHeader = "X-Pulse-Internal-Token"
	sessionCacheTTL     = 30 * time.Second
)

// AccountVerifier confirms a bearer token's session with Control (revocation-aware).
type AccountVerifier interface {
	GetAccountInfo(ctx context.Context, request *pb.GetAccountInfoRequest) (*pb.GetAccountByIDResponse, error)
}

// PulseProxy exposes Pulse's read-only REST and SSE endpoints to authenticated admins.
// Pulse itself stays on the private network and only accepts the internal token.
type PulseProxy struct {
	target        *url.URL
	internalToken string
	jwtSecret     string
	verifier      AccountVerifier
	logger        util.Logger
	proxy         *httputil.ReverseProxy

	mu    sync.Mutex
	cache map[[32]byte]time.Time
}

// NewPulseProxy builds the proxy; pulseURL like http://pulse:50053.
func NewPulseProxy(pulseURL, internalToken, jwtSecret string, verifier AccountVerifier, logger util.Logger) (*PulseProxy, error) {
	target, err := url.Parse(pulseURL)
	if err != nil {
		return nil, err
	}
	p := &PulseProxy{target: target, internalToken: internalToken, jwtSecret: jwtSecret, verifier: verifier, logger: logger,
		cache: map[[32]byte]time.Time{}}
	p.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = "/api/v1" + strings.TrimPrefix(pr.In.URL.Path, PulsePrefix)
			pr.Out.URL.RawPath = ""
			pr.Out.Header.Del("Authorization")
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Set(pulseInternalHeader, internalToken)
			pr.SetXForwarded()
		},
		FlushInterval: -1, // stream SSE frames immediately
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() != nil {
				return // client went away or token expired mid-stream
			}
			logger.Transport().Error().Err(err).Str("path", r.URL.Path).Msg("pulse proxy")
			util.WriteJSONResponse(w, http.StatusBadGateway, false, "pulse unavailable", nil)
		},
	}
	return p, nil
}

func (p *PulseProxy) sessionValid(ctx context.Context, authHeader string) bool {
	key := sha256.Sum256([]byte(authHeader))
	now := time.Now()
	p.mu.Lock()
	exp, ok := p.cache[key]
	p.mu.Unlock()
	if ok && now.Before(exp) {
		return true
	}
	vctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := p.verifier.GetAccountInfo(metadata.AppendToOutgoingContext(vctx, "authorization", authHeader), &pb.GetAccountInfoRequest{})
	if err != nil || resp.GetAccount() == nil {
		return false
	}
	if t := resp.GetAccount().GetUsertype(); t != util.UserTypeAdmin && t != util.UserTypeSuperAdmin {
		return false
	}
	p.mu.Lock()
	if len(p.cache) > 10000 {
		p.cache = map[[32]byte]time.Time{}
	}
	p.cache[key] = now.Add(sessionCacheTTL)
	p.mu.Unlock()
	return true
}

func (p *PulseProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		util.WriteJSONResponse(w, http.StatusMethodNotAllowed, false, "pulse desk is read-only", nil)
		return
	}
	auth := r.Header.Get("Authorization")
	token, found := strings.CutPrefix(auth, "Bearer ")
	if !found || token == "" {
		util.WriteJSONResponse(w, http.StatusUnauthorized, false, "bearer token required", nil)
		return
	}
	claims, err := util.ValidateToken(token, p.jwtSecret)
	if err != nil {
		util.WriteJSONResponse(w, http.StatusUnauthorized, false, "invalid or expired token", nil)
		return
	}
	if claims.UserType != util.UserTypeAdmin && claims.UserType != util.UserTypeSuperAdmin {
		util.WriteJSONResponse(w, http.StatusForbidden, false, "admin access required", nil)
		return
	}
	if !p.sessionValid(r.Context(), auth) {
		util.WriteJSONResponse(w, http.StatusUnauthorized, false, "session revoked or invalid", nil)
		return
	}

	ctx := r.Context()
	if strings.HasSuffix(r.URL.Path, "/events") {
		// Long-lived stream: lift the server write timeout and end the stream when the token expires,
		// so the client reconnects with a refreshed token (never a token in the URL).
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		if claims.ExpiresAt != nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(ctx, claims.ExpiresAt.Time)
			defer cancel()
		}
	}
	p.proxy.ServeHTTP(w, r.WithContext(ctx))
}

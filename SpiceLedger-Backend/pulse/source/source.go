// Package source holds Pulse's modular data-source adapters. Every adapter returns the raw
// responses it read together with normalised records, so each record keeps its attribution.
package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const dateLayout = "2006-01-02"

// Raw is one source HTTP exchange or file read, persisted verbatim.
type Raw struct {
	Source    string
	Endpoint  string
	Status    int
	Body      []byte
	Err       error
	FetchedAt time.Time
}

// Hash returns the SHA-256 of the body.
func (r *Raw) Hash() string { return HashBytes(r.Body) }

// Session is one auctioneer's auction on one date.
type Session struct {
	Date            string
	Auctioneer      string
	SourceRecordID  string
	Lots            int
	QtyArrived      decimal.Decimal
	QtySold         decimal.Decimal
	AvgPrice        decimal.Decimal
	MaxPrice        decimal.Decimal
	MinPrice        *decimal.Decimal
	SourceCreatedAt *time.Time
	SourceUpdatedAt *time.Time
	RawIndex        int
}

// Day is the overall auction benchmark for one date (never a grade price).
type Day struct {
	Date       string
	AvgPrice   decimal.Decimal
	MaxPrice   decimal.Decimal
	MinPrice   *decimal.Decimal
	QtyArrived decimal.Decimal
	QtySold    decimal.Decimal
	Lots       int
	Sessions   []Session
	RawIndex   int
}

// GradePrice is genuine grade-level transaction data from a grade-capable source.
type GradePrice struct {
	Date          string
	Auctioneer    string
	ExternalGrade string
	ExternalSize  string
	QtySold       decimal.Decimal
	Price         decimal.Decimal
	MinPrice      *decimal.Decimal
	MaxPrice      *decimal.Decimal
	Lots          int
	RawIndex      int
}

// Result is what one adapter fetch produced.
type Result struct {
	Raw    []Raw
	Days   []Day
	Grades []GradePrice
	// Covered is true when the source answered for the whole window, so a missing date means
	// no auction / not yet published rather than a fetch failure.
	Covered bool
}

// AuctionSource provides auction-level (benchmark) data.
type AuctionSource interface {
	Name() string
	FetchAuctions(ctx context.Context, from, to time.Time) (*Result, error)
}

// GradeSource provides genuine grade-level price data (future auctioneer APIs, authorised CSV feeds).
type GradeSource interface {
	Name() string
	FetchGrades(ctx context.Context, from, to time.Time) (*Result, error)
}

// HashBytes hashes a byte slice.
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// Key normalises a name (auctioneer, grade) for matching.
func Key(s string) string {
	return strings.TrimSpace(nonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

// HTTPClient performs GETs with a timeout, bounded retries and exponential backoff with jitter.
type HTTPClient struct {
	Client    *http.Client
	Retries   int
	Backoff   time.Duration
	UserAgent string
	MaxBody   int64
}

// NewHTTPClient builds a client with sane defaults.
func NewHTTPClient(timeout time.Duration, retries int) *HTTPClient {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &HTTPClient{
		Client:    &http.Client{Timeout: timeout},
		Retries:   retries,
		Backoff:   time.Second,
		UserAgent: "SpiceLedger-Pulse/1.0",
		MaxBody:   16 << 20,
	}
}

// RetryableError reports whether an HTTP status should be retried.
func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

// Get fetches url and always returns a Raw describing the final attempt.
func (c *HTTPClient) Get(ctx context.Context, sourceName, url string, headers map[string]string) Raw {
	var raw Raw
	for attempt := 0; ; attempt++ {
		raw = c.once(ctx, sourceName, url, headers)
		if raw.Err == nil && !retryable(raw.Status) {
			return raw
		}
		if attempt >= c.Retries || ctx.Err() != nil {
			if raw.Err == nil {
				raw.Err = fmt.Errorf("http status %d", raw.Status)
			}
			return raw
		}
		wait := c.Backoff * time.Duration(1<<attempt)
		wait += time.Duration(rand.Int64N(int64(wait/2) + 1))
		select {
		case <-ctx.Done():
			raw.Err = ctx.Err()
			return raw
		case <-time.After(wait):
		}
	}
}

func (c *HTTPClient) once(ctx context.Context, sourceName, url string, headers map[string]string) Raw {
	raw := Raw{Source: sourceName, Endpoint: url, FetchedAt: time.Now().UTC()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		raw.Err = err
		return raw
	}
	req.Header.Set("User-Agent", c.UserAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		raw.Err = err
		return raw
	}
	defer resp.Body.Close()
	raw.Status = resp.StatusCode
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.MaxBody+1))
	if err != nil {
		raw.Err = err
		return raw
	}
	if int64(len(body)) > c.MaxBody {
		raw.Err = errors.New("response body too large")
		body = body[:c.MaxBody]
	}
	raw.Body = body
	return raw
}

// dec parses an exact decimal from a JSON number or text cell ("2,928.00" allowed).
func dec(s string) (decimal.Decimal, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return decimal.Zero, errors.New("empty number")
	}
	return decimal.NewFromString(s)
}

func inWindow(date string, from, to time.Time) bool {
	return date >= from.Format(dateLayout) && date <= to.Format(dateLayout)
}

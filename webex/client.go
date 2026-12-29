// Package webex is a client for the Webex API: messages, rooms, people and webhooks,
// and read-only Webex Calling analytics.
//
// For call analytics, ListCDRs returns the organization's call log, SummarizeUserCalls
// totals it by user, and ListActiveCalls shows who is on a call now. The call log needs
// an administrator's token and another member's live calls a service app's or an
// administrator's; with an ordinary user's token, pass MemberMe to read that user's own
// calls.
package webex

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	"golang.org/x/oauth2"

	"github.com/thecoretg/tctg-go/internal/httpx"
	"github.com/thecoretg/tctg-go/ratelimit"
)

type Config struct {
	// Token is a static bearer token. Set it or TokenSource, not both.
	Token string
	// TokenSource supplies the token for each request, for one that expires, such
	// as an OAuth integration's or a service app's. Wrap a source that fetches a
	// token on every call in oauth2.ReuseTokenSource.
	TokenSource oauth2.TokenSource

	// CDRBaseURL is the regional host of the call history API, one of the
	// CDRBaseURL constants. Empty uses CDRBaseURLUS.
	CDRBaseURL string
	// CDRLimiter and CDRPageLimiter pace call history requests: the first of each
	// query, and those for its further pages. nil uses DefaultCDRLimiter() and
	// DefaultCDRPageLimiter(); ratelimit.None turns pacing off. Share them between
	// clients that use the same token.
	CDRLimiter     ratelimit.Limiter
	CDRPageLimiter ratelimit.Limiter
}

type Client struct {
	httpClient *http.Client

	// cdrClient and cdrPageClient differ from httpClient only in their limiter.
	cdrClient     *http.Client
	cdrPageClient *http.Client
	cdrBaseURL    string
}

// NewClient builds a Webex client from cfg. The ctx parameter is accepted for
// signature consistency with the other tctg-go clients; it is not used here.
func NewClient(_ context.Context, cfg Config) (*Client, error) {
	return newClient(cfg, http.DefaultTransport)
}

func newClient(cfg Config, base http.RoundTripper) (*Client, error) {
	if cfg.Token == "" && cfg.TokenSource == nil {
		return nil, errors.New("missing webex config fields: Token or TokenSource")
	}
	if cfg.Token != "" && cfg.TokenSource != nil {
		return nil, errors.New("webex config has both Token and TokenSource; set one")
	}

	headers := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
	}
	if cfg.TokenSource != nil {
		base = &oauth2.Transport{Source: cfg.TokenSource, Base: base}
	} else {
		headers["Authorization"] = "Bearer " + cfg.Token
	}

	if cfg.CDRBaseURL == "" {
		cfg.CDRBaseURL = CDRBaseURLUS
	}
	if cfg.CDRLimiter == nil {
		cfg.CDRLimiter = DefaultCDRLimiter()
	}
	if cfg.CDRPageLimiter == nil {
		cfg.CDRPageLimiter = DefaultCDRPageLimiter()
	}

	build := func(lim ratelimit.Limiter) *http.Client {
		return httpx.NewClient(base, headers, httpx.Policy{Retries: 3, Limiter: lim, CheckRetry: checkRetry})
	}
	return &Client{
		httpClient:    build(nil),
		cdrClient:     build(cfg.CDRLimiter),
		cdrPageClient: build(cfg.CDRPageLimiter),
		cdrBaseURL:    strings.TrimRight(cfg.CDRBaseURL, "/"),
	}, nil
}

// checkRetry is httpx.DefaultCheckRetry, except that a token the TokenSource was
// refused is not asked for again: the answer would be the same, and on the call
// history API each retry waits a minute.
func checkRetry(resp *http.Response, err error) bool {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && re.Response != nil {
		code := re.Response.StatusCode
		if code >= 400 && code < 500 && code != http.StatusTooManyRequests {
			return false
		}
	}
	return httpx.DefaultCheckRetry(resp, err)
}

// NewClientFromEnv builds a client from WEBEX_TOKEN and, for an organization outside
// the United States and Canada, WEBEX_CDR_BASE_URL.
func NewClientFromEnv(ctx context.Context) (*Client, error) {
	return NewClient(ctx, Config{
		Token:      os.Getenv("WEBEX_TOKEN"),
		CDRBaseURL: os.Getenv("WEBEX_CDR_BASE_URL"),
	})
}

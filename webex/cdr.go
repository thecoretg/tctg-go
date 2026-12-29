package webex

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/thecoretg/tctg-go/ratelimit"
)

// Hosts of the detailed call history API. It is served per region, apart from the
// rest of the Webex API. A request to a region that does not hold the
// organization's data is refused with a 451 whose body names the right one.
const (
	CDRBaseURLUS        = "https://analytics-calling.webexapis.com/v1" // United States and Canada
	CDRBaseURLEU        = "https://analytics-calling-eu.webexapis.com/v1"
	CDRBaseURLIndia     = "https://analytics-calling-in.webexapis.com/v1"
	CDRBaseURLAustralia = "https://analytics-calling-au.webexapis.com/v1"
	CDRBaseURLGov       = "https://analytics-calling-gov.webexapis.com/v1"
)

const (
	// cdrFeedWindow and cdrStreamWindow are the longest spans one request to
	// each endpoint may cover.
	cdrFeedWindow   = 12 * time.Hour
	cdrStreamWindow = 2 * time.Hour
	// cdrFeedDelay and cdrStreamDelay are how recent an end time each endpoint
	// accepts, with a margin for clock skew.
	cdrFeedDelay   = 5*time.Minute + 10*time.Second
	cdrStreamDelay = time.Minute + 10*time.Second

	cdrTimeLayout = "2006-01-02T15:04:05.000Z"
	cdrMaxPage    = "5000"
)

// CDRQuery selects detailed call history records.
type CDRQuery struct {
	// Start is required.
	Start time.Time
	// End defaults to the most recent time the endpoint accepts.
	End time.Time
	// Locations limits the records to up to 10 locations, by name as shown in
	// Control Hub. This needs the spark-admin:locations_read scope as well.
	Locations []string
}

// DefaultCDRLimiter paces the first request of each detailed call history query to
// Webex's limit of 1 per minute per token. Each call returns a new limiter.
func DefaultCDRLimiter() *ratelimit.Window { return ratelimit.NewWindow(1, 61*time.Second) }

// DefaultCDRPageLimiter paces the requests for a query's further pages, which Webex
// limits separately to 10 per minute per token. Each call returns a new limiter.
func DefaultCDRPageLimiter() *ratelimit.Window { return ratelimit.NewWindow(10, 61*time.Second) }

// ListCDRs returns the organization's detailed call history records for calls that
// finished between q.Start and q.End. Webex keeps 30 days of them, and has a record
// ready about 5 minutes after the call ends, though some arrive later.
//
// One request covers at most 12 hours and Webex allows 1 such request per minute,
// so a longer range is split and paced: a day takes about a minute and 30 days
// about an hour. If ctx has a deadline the wait would outlast, ListCDRs stops and
// returns a *ratelimit.Error. On any error it returns no records.
//
// The token needs the spark-admin:calling_cdr_read scope, and must belong to an
// administrator whose custom role in Control Hub includes "Webex Calling Detailed Call
// History API access".
func (c *Client) ListCDRs(ctx context.Context, q CDRQuery) ([]CDR, error) {
	return c.listCDRs(ctx, "cdr_feed", q, cdrFeedWindow, cdrFeedDelay)
}

// ListRecentCDRs is ListCDRs for polling. It selects records by when Webex stored
// them rather than by when the call finished, so successive polls also pick up late
// records. Records are ready about a minute after a call ends, q.Start may be at most
// 12 hours ago, and one request covers 2 hours. It shares ListCDRs's rate limit.
func (c *Client) ListRecentCDRs(ctx context.Context, q CDRQuery) ([]CDR, error) {
	return c.listCDRs(ctx, "cdr_stream", q, cdrStreamWindow, cdrStreamDelay)
}

func (c *Client) listCDRs(ctx context.Context, endpoint string, q CDRQuery, window, delay time.Duration) ([]CDR, error) {
	if q.Start.IsZero() {
		return nil, errors.New("listing call history: Start is required")
	}
	end := q.End
	if end.IsZero() {
		end = time.Now().Add(-delay)
	}
	if !end.After(q.Start) {
		return nil, fmt.Errorf("listing call history: end %s is not after start %s", end, q.Start)
	}

	var all []CDR
	// Consecutive windows share a boundary, and a record on it is in both.
	seen := map[string]bool{}
	for start := q.Start; start.Before(end); start = start.Add(window) {
		stop := start.Add(window)
		if stop.After(end) {
			stop = end
		}
		params := map[string]string{
			"startTime": start.UTC().Format(cdrTimeLayout),
			"endTime":   stop.UTC().Format(cdrTimeLayout),
			"max":       cdrMaxPage,
		}
		if len(q.Locations) > 0 {
			params["locations"] = strings.Join(q.Locations, ",")
		}
		records, err := listItems[CDR](ctx, c.cdrClient, c.cdrPageClient, fullURL(c.cdrBaseURL, endpoint), params)
		if err != nil {
			return nil, fmt.Errorf("listing call history from %s: %w", params["startTime"], err)
		}
		for _, r := range records {
			if r.ReportID != "" {
				if seen[r.ReportID] {
					continue
				}
				seen[r.ReportID] = true
			}
			all = append(all, r)
		}
	}
	return all, nil
}

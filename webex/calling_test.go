package webex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/thecoretg/tctg-go/internal/httpxtest"
	"github.com/thecoretg/tctg-go/ratelimit"
)

func testClient(t *testing.T, cfg Config, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	if cfg.Token == "" && cfg.TokenSource == nil {
		cfg.Token = "tok"
	}
	if cfg.CDRLimiter == nil {
		cfg.CDRLimiter = ratelimit.None
	}
	if cfg.CDRPageLimiter == nil {
		cfg.CDRPageLimiter = ratelimit.None
	}
	c, err := newClient(cfg, httpxtest.Redirect(srv))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type countLimiter struct{ n int }

func (l *countLimiter) Wait(context.Context) error { l.n++; return nil }

// TestListCDRs pins that a range is split into 12-hour windows, that pages are
// followed under their own limiter, and that a record on a shared boundary is
// returned once.
func TestListCDRs(t *testing.T) {
	var got []string
	first, pages := &countLimiter{}, &countLimiter{}
	c := testClient(t, Config{CDRLimiter: first, CDRPageLimiter: pages}, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v1/cdr_feed" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("request %s with auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		if q.Get("page") == "2" {
			_, _ = w.Write([]byte(`{"items":[{"Report ID":"b"}]}`))
			return
		}
		got = append(got, q.Get("startTime")+" "+q.Get("endTime")+" "+q.Get("locations"))
		if len(got) == 1 {
			// The bracket and comma forms the API's docs and location filter produce.
			w.Header().Set("Link", `<<`+CDRBaseURLUS+`/cdr_feed?locations=A,B&page=2>;rel="next"`)
			_, _ = w.Write([]byte(`{"items":[{"Report ID":"a"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":[{"Report ID":"b"},{"Report ID":"c"}]}`))
	})

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	records, err := c.ListCDRs(context.Background(), CDRQuery{Start: start, End: start.Add(13 * time.Hour), Locations: []string{"A", "B"}})
	if err != nil {
		t.Fatal(err)
	}
	var ids string
	for _, r := range records {
		ids += r.ReportID
	}
	if ids != "abc" {
		t.Errorf("records = %q, want abc", ids)
	}
	want := []string{
		"2026-12-01T00:00:00.000Z 2026-12-01T12:00:00.000Z A,B",
		"2026-12-01T12:00:00.000Z 2026-12-01T13:00:00.000Z A,B",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("windows = %v, want %v", got, want)
	}
	if first.n != 2 || pages.n != 1 {
		t.Errorf("limiter waits = %d first, %d pages, want 2 and 1", first.n, pages.n)
	}
}

func TestListRecentCDRsDefaultsEnd(t *testing.T) {
	var q url.Values
	calls := 0
	c := testClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		calls++
		q = r.URL.Query()
		if r.URL.Path != "/v1/cdr_stream" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	if _, err := c.ListRecentCDRs(context.Background(), CDRQuery{Start: time.Now().Add(-3 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	end, err := time.Parse(time.RFC3339, q.Get("endTime"))
	if age := time.Since(end); err != nil || age < time.Minute || age > 2*time.Minute || calls != 2 {
		t.Errorf("last end is %s old after %d requests (%v), want just over 1m after 2", age, calls, err)
	}
}

func TestListCDRsRejectsBadRange(t *testing.T) {
	c := testClient(t, Config{}, func(http.ResponseWriter, *http.Request) { t.Error("sent a request") })
	for _, q := range []CDRQuery{{}, {Start: time.Now(), End: time.Now().Add(-time.Hour)}} {
		if _, err := c.ListCDRs(context.Background(), q); err == nil {
			t.Errorf("ListCDRs(%+v) succeeded", q)
		}
	}
}

// TestListCDRsLongRangeHitsDeadline pins that the default pacing refuses at once
// when the wait for the second window would outlast the deadline.
func TestListCDRsLongRangeHitsDeadline(t *testing.T) {
	c := testClient(t, Config{CDRLimiter: DefaultCDRLimiter()}, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	began := time.Now()
	_, err := c.ListCDRs(ctx, CDRQuery{Start: time.Now().Add(-24 * time.Hour)})
	if !errors.Is(err, ratelimit.ErrRateLimited) || time.Since(began) > 5*time.Second {
		t.Errorf("err = %v after %s, want ErrRateLimited at once", err, time.Since(began))
	}
}

func TestListAllRefusesForeignNextLink(t *testing.T) {
	c := testClient(t, Config{}, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", `<https://evil.example/v1/people>; rel="next"`)
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	if _, err := c.ListAll[Person](context.Background(), "people", nil); err == nil || !strings.Contains(err.Error(), "evil.example") {
		t.Errorf("err = %v, want the foreign host refused", err)
	}
}

func TestParseLinkHeader(t *testing.T) {
	h := `<https://x/a?l=1,2>; rel="first", <https://x/b;c>; rel="next"`
	if got := parseLinkHeader(h, "next"); got != "https://x/b;c" {
		t.Errorf("next = %q", got)
	}
	if got := parseLinkHeader(h, "last"); got != "" {
		t.Errorf("last = %q", got)
	}
}

func TestCDRDecode(t *testing.T) {
	var r CDR
	err := json.Unmarshal([]byte(`{
		"Answer time":"2020-05-14T11:01:17.551Z","Answered":"true","Duration":"36","Hold Duration":4,"Ring duration":"",
		"Call transfer Time":"","Release time":"2023-10-12 21:22:32.621","Start time":"soon",
		"Local SessionID":"82bb","User UUID":"47f0","WxCC consult merge status":"No"}`), &r)
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsAnswered() || r.Duration != 36 || r.HoldDuration != 4 || r.RingDuration != 0 || r.LocalSessionID != "82bb" || r.UserUUID != "47f0" || r.WxCCConsultMergeStatus != "No" {
		t.Errorf("record = %+v", r)
	}
	if want := time.Date(2023, 10, 12, 21, 22, 32, 621e6, time.UTC); !r.ReleaseTime.Equal(want) {
		t.Errorf("release = %v", r.ReleaseTime)
	}
	if r.AnswerTime.IsZero() || !r.CallTransferTime.IsZero() || !r.StartTime.IsZero() || r.StartTime.Raw != "soon" {
		t.Errorf("times = %+v %+v %+v", r.AnswerTime, r.CallTransferTime, r.StartTime)
	}
}

func TestSummarizeUserCalls(t *testing.T) {
	at := func(min int) CDRTime {
		return CDRTime{Time: time.Date(2026, 12, 1, 9, min, 0, 0, time.UTC)}
	}
	leg := func(user, dir, call string, from, to int) CDR {
		return CDR{
			UserUUID: user, User: user, UserType: "User", Direction: dir, CorrelationID: call,
			Answered: "true", AnswerTime: at(from), ReleaseTime: at(to), Duration: CDRInt((to - from) * 60),
		}
	}
	missed := CDR{UserUUID: "ann", UserType: "User", Direction: "TERMINATING", CorrelationID: "3", Answered: "false"}
	elsewhere := missed
	elsewhere.CorrelationID, elsewhere.AnsweredElsewhere = "4", "Yes"
	// A call that rang ann and went to voicemail, as the live API records it.
	rang := leg("ann", "TERMINATING", "5", 30, 50)
	rang.AnswerIndicator = "Yes-PostRedirection"
	forwarded := leg("ann", "ORIGINATING", "5", 30, 50)
	forwarded.RedirectingPartyUUID = "ann"
	neverRang := missed
	neverRang.CorrelationID, neverRang.RedirectReason = "8", "HuntGroup"
	parked := CDR{UserUUID: "ann", UserType: "User", Direction: "ORIGINATING", CorrelationID: "9", Answered: "false", RelatedReason: "CallPark"}
	retrieved := leg("ann", "ORIGINATING", "10", 52, 54)
	retrieved.RelatedReason = "CallParkRetrieve"
	queue := leg("queue", "TERMINATING", "1", 0, 10)
	queue.UserType = "CallCenterStandard"
	held := leg("ann", "TERMINATING", "1", 0, 10)
	held.HoldDuration = 30
	untimed := CDR{UserUUID: "bob", User: "bob", UserType: "User", Direction: "ORIGINATING", CorrelationID: "6", Answered: "true", Duration: 90}

	got := SummarizeUserCalls([]CDR{
		held, queue,
		leg("ann", "TERMINATING", "1", 0, 10),  // a second device's leg of the same call
		leg("ann", "ORIGINATING", "2", 5, 15),  // overlaps by 5 minutes
		leg("ann", "ORIGINATING", "7", 20, 21), // separate
		missed, elsewhere, rang, forwarded, neverRang, parked, retrieved, untimed,
	})
	want := []UserCallStats{
		{UserUUID: "ann", Name: "ann", Placed: 2, PlacedAnswered: 2, Received: 4, Answered: 1, Missed: 2, TalkTime: 18 * time.Minute, HoldTime: 30 * time.Second},
		{UserUUID: "bob", Name: "bob", Placed: 1, PlacedAnswered: 1, TalkTime: 90 * time.Second},
	}
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want) {
		t.Errorf("stats =\n%+v\nwant\n%+v", got, want)
	}
}

func TestMemberCalls(t *testing.T) {
	var got []string
	c := testClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.String())
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	ctx := context.Background()
	_, err1 := c.ListMemberCalls(ctx, MemberMe)
	_, err2 := c.ListMemberCallHistory(ctx, "p1", CallHistoryMissed)
	_, err3 := c.ListQueueCalls(ctx, "q1")
	_, err4 := c.GetMemberCall(ctx, "p1", "c1")
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /v1/telephony/calls/members/me/calls",
		"GET /v1/telephony/calls/members/p1/history?type=missed",
		"GET /v1/telephony/queues/q1/calls",
		"GET /v1/telephony/calls/members/p1/calls/c1",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("requests = %v, want %v", got, want)
	}
}

func TestListActiveCalls(t *testing.T) {
	c := testClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		switch id := strings.Split(r.URL.Path, "/")[5]; id {
		case "busy1", "busy2":
			_, _ = fmt.Fprintf(w, `{"items":[{"id":"c-%s","state":"connected","remoteParty":{"name":"Pat"},"created":"2026-12-01T09:00:00.000Z"}]}`, id)
		case "bad":
			http.Error(w, "nope", http.StatusForbidden)
		default:
			_, _ = w.Write([]byte(`{"items":[]}`))
		}
	})
	people := []Person{{ID: "busy1"}, {ID: "idle"}, {ID: "bad", DisplayName: "Bad Person"}, {ID: "busy2"}}
	got, err := c.ListActiveCalls(context.Background(), people)
	if err == nil || !strings.Contains(err.Error(), "Bad Person") || !strings.Contains(err.Error(), "403") {
		t.Errorf("err = %v, want the failed person's", err)
	}
	if len(got) != 2 || got[0].Person.ID != "busy1" || got[1].Person.ID != "busy2" || got[1].Calls[0].RemoteParty.Name != "Pat" {
		t.Errorf("active = %+v", got)
	}
}

func TestListActiveCallsStopsAtRateLimit(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]bool{}
	c := testClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path] = true
		mu.Unlock()
		w.WriteHeader(http.StatusTooManyRequests)
	})
	people := make([]Person, 100)
	for i := range people {
		people[i].ID = fmt.Sprint(i)
	}
	_, err := c.ListActiveCalls(context.Background(), people)
	if !errors.Is(err, ratelimit.ErrRateLimited) {
		t.Errorf("err = %v, want ErrRateLimited", err)
	}
	if len(seen) > 2*activeCallsWorkers {
		t.Errorf("asked about %d people after the limit was hit", len(seen))
	}
}

func TestListCallingPeople(t *testing.T) {
	c := testClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			if r.URL.Query().Get("callingData") != "true" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			w.Header().Set("Link", `<`+baseURL+`/people?cursor=2>; rel="next"`)
			_, _ = w.Write([]byte(`{"items":[{"displayName":"No calling"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":[{"id":"Y2lzY29zcGFyazovL3VzL1BFT1BMRS9mNWIzNjE4Ny1jOGRkLTQ3MjctOGIyZi1mOWM0NDdmMjkwNDY","locationId":"loc","extension":"133"}]}`))
	})
	people, err := c.ListCallingPeople(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 1 || people[0].Extension != "133" || people[0].UUID() != "f5b36187-c8dd-4727-8b2f-f9c447f29046" {
		t.Errorf("people = %+v", people)
	}
	if got := (&Person{ID: "not base64!"}).UUID(); got != "" {
		t.Errorf("UUID of a malformed ID = %q", got)
	}
}

type rotatingSource struct{ n int }

func (s *rotatingSource) Token() (*oauth2.Token, error) {
	s.n++
	return &oauth2.Token{AccessToken: fmt.Sprintf("t%d", s.n)}, nil
}

type refusedSource struct{ n int }

func (s *refusedSource) Token() (*oauth2.Token, error) {
	s.n++
	return nil, &oauth2.RetrieveError{Response: &http.Response{StatusCode: http.StatusBadRequest}}
}

func TestTokenSource(t *testing.T) {
	var auth []string
	h := func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"items":[]}`))
	}
	c := testClient(t, Config{TokenSource: &rotatingSource{}}, h)
	for range 2 {
		if _, err := c.ListMemberCalls(context.Background(), MemberMe); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(auth) != "[Bearer t1 Bearer t2]" {
		t.Errorf("auth = %v, want each request to ask the source", auth)
	}

	refused := &refusedSource{}
	c = testClient(t, Config{TokenSource: refused}, h)
	if _, err := c.ListMemberCalls(context.Background(), MemberMe); err == nil || refused.n != 1 {
		t.Errorf("err = %v after %d token requests, want one refusal", err, refused.n)
	}

	for _, cfg := range []Config{{}, {Token: "a", TokenSource: refused}} {
		if _, err := NewClient(context.Background(), cfg); err == nil {
			t.Errorf("NewClient(%+v) succeeded", cfg)
		}
	}
}

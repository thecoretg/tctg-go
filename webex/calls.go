package webex

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"github.com/thecoretg/tctg-go/ratelimit"
)

// MemberMe stands for the token's own user in place of a member ID. It works with an
// ordinary user's token and the spark:calls_read scope.
const MemberMe = "me"

// Values of Call.State.
const (
	CallStateConnecting   = "connecting"
	CallStateAlerting     = "alerting"
	CallStateConnected    = "connected"
	CallStateHeld         = "held"
	CallStateRemoteHeld   = "remoteHeld"
	CallStateDisconnected = "disconnected"
)

// Values of CallHistoryRecord.Type.
const (
	CallHistoryPlaced   = "placed"
	CallHistoryMissed   = "missed"
	CallHistoryReceived = "received"
)

// activeCallsWorkers is how many members ListActiveCalls asks about at once.
const activeCallsWorkers = 4

// ListMemberCalls returns the calls a member is on right now. memberID is the ID of a
// person, workspace or virtual line, or MemberMe. Any ID but MemberMe needs the
// spark-admin:calls_read scope. Webex documents it for service apps only, but a full
// administrator's personal access token works too.
func (c *Client) ListMemberCalls(ctx context.Context, memberID string) ([]Call, error) {
	calls, err := c.ListAll[Call](ctx, memberPath(memberID, "calls"), nil)
	if err != nil {
		return nil, fmt.Errorf("listing member calls: %w", err)
	}
	return calls, nil
}

// GetMemberCall returns one of a member's active calls. It takes the same member IDs
// and tokens as ListMemberCalls.
func (c *Client) GetMemberCall(ctx context.Context, memberID, callID string) (*Call, error) {
	return c.Get[Call](ctx, memberPath(memberID, "calls/"+url.PathEscape(callID)), nil)
}

// ListMemberCallHistory returns a member's latest calls: at most 20 each of placed,
// missed and received ones, with no durations. Use ListCDRs for a full history.
// historyType is one of the CallHistory constants, or "" for all three. It takes the
// same member IDs and tokens as ListMemberCalls.
func (c *Client) ListMemberCallHistory(ctx context.Context, memberID, historyType string) ([]CallHistoryRecord, error) {
	var params map[string]string
	if historyType != "" {
		params = map[string]string{"type": historyType}
	}
	records, err := c.ListAll[CallHistoryRecord](ctx, memberPath(memberID, "history"), params)
	if err != nil {
		return nil, fmt.Errorf("listing member call history: %w", err)
	}
	return records, nil
}

// ListQueueCalls returns the calls now in a call queue. It needs a user's token with
// the spark:calls_read scope; Webex does not support service apps here.
func (c *Client) ListQueueCalls(ctx context.Context, queueID string) ([]QueueCall, error) {
	calls, err := c.ListAll[QueueCall](ctx, fmt.Sprintf("telephony/queues/%s/calls", url.PathEscape(queueID)), nil)
	if err != nil {
		return nil, fmt.Errorf("listing queue calls: %w", err)
	}
	return calls, nil
}

// PersonCalls is a person and the calls they are on.
type PersonCalls struct {
	Person Person
	Calls  []Call
}

// ListActiveCalls returns who among people is on a call right now, and with whom, in
// the order of people. Those with no calls are left out. Webex has no
// organization-wide list of live calls, so this makes one request per person; get
// people from ListCallingPeople, and see ListMemberCalls for the token it needs.
//
// If some people cannot be read it returns the rest along with an error that joins
// each failure. It gives up on the remainder once Webex refuses a request for its rate
// limit or ctx ends.
func (c *Client) ListActiveCalls(ctx context.Context, people []Person) ([]PersonCalls, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	calls := make([][]Call, len(people))
	errs := make([]error, len(people))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(activeCallsWorkers, len(people)) {
		wg.Go(func() {
			for i := range next {
				var err error
				calls[i], err = c.ListMemberCalls(ctx, people[i].ID)
				if err == nil {
					continue
				}
				if ctx.Err() == nil || errors.Is(err, ratelimit.ErrRateLimited) {
					errs[i] = fmt.Errorf("%s: %w", people[i].DisplayName, err)
				}
				if errors.Is(err, ratelimit.ErrRateLimited) {
					cancel(err)
				}
			}
		})
	}
feed:
	for i := range people {
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()

	var active []PersonCalls
	for i, cs := range calls {
		if len(cs) > 0 {
			active = append(active, PersonCalls{Person: people[i], Calls: cs})
		}
	}
	if ctx.Err() != nil {
		errs = append(errs, fmt.Errorf("listing active calls stopped early: %w", context.Cause(ctx)))
	}
	return active, errors.Join(errs...)
}

func memberPath(memberID, rest string) string {
	return fmt.Sprintf("telephony/calls/members/%s/%s", url.PathEscape(memberID), rest)
}

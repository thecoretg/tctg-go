package webex

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// UserCallStats totals one user's calls over a set of CDRs. Calls are counted once
// each, however many legs the user had in them.
type UserCallStats struct {
	UserUUID string
	Name     string
	Number   string
	Location string

	Placed         int // outgoing calls the user dialed
	PlacedAnswered int
	Received       int // incoming calls, answered or not
	Answered       int // incoming calls this user answered
	// Missed counts incoming calls the user did not answer, those that went to
	// voicemail or were forwarded included, except where another member of a hunt
	// group or queue answered.
	Missed int
	// TalkTime is how long the user was in answered calls, from answer to
	// release, including time on hold. Calls that overlap count once, so it
	// never exceeds the time that passed.
	TalkTime time.Duration
	// HoldTime is the total time calls spent on hold.
	HoldTime time.Duration
}

type span struct{ from, to time.Time }

// userCall gathers a user's legs of one call in one direction.
type userCall struct{ answered, elsewhere bool }

type userTally struct {
	stats UserCallStats
	calls map[[2]string]*userCall // by direction and correlation ID
	spans []span
}

// SummarizeUserCalls totals the calls in records for each user, longest TalkTime
// first. It counts only people: records made by queues, hunt groups, auto
// attendants, workspaces and other services are skipped, so one call is not credited
// to both a queue and its agent.
//
// Webex marks a call that was forwarded, to voicemail for example, as answered on the
// legs of the user who did not take it. Such a call counts as missed, with no talk
// time. A hunt group or queue call that never rang the user, because no device was
// signed in for example, is not counted at all.
func SummarizeUserCalls(records []CDR) []UserCallStats {
	users := map[string]*userTally{}
	for i := range records {
		r := &records[i]
		if r.UserUUID == "" || !strings.EqualFold(r.UserType, "User") || r.redirectedAway() || r.neverOffered() {
			continue
		}
		u := users[r.UserUUID]
		if u == nil {
			u = &userTally{
				stats: UserCallStats{UserUUID: r.UserUUID, Name: r.User, Number: r.UserNumber, Location: r.Location},
				calls: map[[2]string]*userCall{},
			}
			users[r.UserUUID] = u
		}
		u.add(r)
	}

	out := make([]UserCallStats, 0, len(users))
	for _, u := range users {
		out = append(out, u.total())
	}
	slices.SortFunc(out, func(a, b UserCallStats) int {
		return cmp.Or(cmp.Compare(b.TalkTime, a.TalkTime), cmp.Compare(a.Name, b.Name), cmp.Compare(a.UserUUID, b.UserUUID))
	})
	return out
}

func (u *userTally) add(r *CDR) {
	call := &userCall{}
	if !r.serviceLeg() {
		key := [2]string{strings.ToUpper(r.Direction), cmp.Or(r.CorrelationID, r.ReportID)}
		if u.calls[key] == nil {
			u.calls[key] = call
		}
		call = u.calls[key]
	}
	if strings.EqualFold(r.AnsweredElsewhere, "Yes") {
		call.elsewhere = true
	}
	if !r.answeredByUser() {
		return
	}
	call.answered = true
	u.stats.HoldTime += time.Duration(r.HoldDuration) * time.Second

	from, to := r.AnswerTime.Time, r.ReleaseTime.Time
	if !from.IsZero() && to.IsZero() {
		to = from.Add(time.Duration(r.Duration) * time.Second)
	}
	if from.IsZero() || to.Before(from) {
		// Without an answer time the call cannot be placed against the others.
		u.stats.TalkTime += time.Duration(r.Duration) * time.Second
		return
	}
	u.spans = append(u.spans, span{from, to})
}

func (u *userTally) total() UserCallStats {
	s := u.stats
	for key, call := range u.calls {
		switch key[0] {
		case "ORIGINATING":
			s.Placed++
			if call.answered {
				s.PlacedAnswered++
			}
		case "TERMINATING":
			s.Received++
			if call.answered {
				s.Answered++
			} else if !call.elsewhere {
				s.Missed++
			}
		}
	}

	slices.SortFunc(u.spans, func(a, b span) int { return a.from.Compare(b.from) })
	var end time.Time
	for _, sp := range u.spans {
		if sp.from.Before(end) {
			sp.from = end
		}
		if sp.to.After(sp.from) {
			s.TalkTime += sp.to.Sub(sp.from)
			end = sp.to
		}
	}
	return s
}

package webex

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CDR is one detailed call history record. A record describes one leg of a call
// as one party saw it, not a whole call: a call between two users makes at least
// two, and a hunt group or queue call makes more. CorrelationID ties the legs of
// a call together, and ReportID is unique to the record.
//
// Fields Webex left out or sent empty are zero. Durations are in seconds.
type CDR struct {
	AnswerIndicator               string  `json:"Answer indicator"`
	AnswerTime                    CDRTime `json:"Answer time"`
	Answered                      string  `json:"Answered"`
	AuthorizationCode             string  `json:"Authorization code"`
	CallID                        string  `json:"Call ID"`
	CallerIDNumber                string  `json:"Caller ID number"`
	CallOutcome                   string  `json:"Call outcome"`
	CallOutcomeReason             string  `json:"Call outcome reason"`
	CallRecordingPlatformName     string  `json:"Call Recording Platform Name"`
	CallRecordingResult           string  `json:"Call Recording Result"`
	CallRecordingTrigger          string  `json:"Call Recording Trigger"`
	CallTransferTime              CDRTime `json:"Call transfer Time"`
	CallType                      string  `json:"Call type"`
	CalledLineID                  string  `json:"Called line ID"`
	CalledNumber                  string  `json:"Called number"`
	CallingLineID                 string  `json:"Calling line ID"`
	CallingNumber                 string  `json:"Calling number"`
	ClientType                    string  `json:"Client type"`
	ClientVersion                 string  `json:"Client version"`
	CorrelationID                 string  `json:"Correlation ID"`
	DepartmentID                  string  `json:"Department ID"`
	DeviceMAC                     string  `json:"Device MAC"`
	DeviceOwnerUUID               string  `json:"Device owner UUID"`
	DialedDigits                  string  `json:"Dialed digits"`
	Direction                     string  `json:"Direction"`
	Duration                      CDRInt  `json:"Duration"`
	ExternalCallerIDNumber        string  `json:"External caller ID number"`
	FinalLocalSessionID           string  `json:"Final local SessionID"`
	FinalRemoteSessionID          string  `json:"Final remote SessionID"`
	InboundTrunk                  string  `json:"Inbound trunk"`
	InternationalCountry          string  `json:"International country"`
	LocalCallID                   string  `json:"Local call ID"`
	LocalSessionID                string  `json:"Local SessionID"`
	Location                      string  `json:"Location"`
	Model                         string  `json:"Model"`
	NetworkCallID                 string  `json:"Network call ID"`
	OrgUUID                       string  `json:"Org UUID"`
	OriginalReason                string  `json:"Original reason"`
	OSType                        string  `json:"OS type"`
	OutboundTrunk                 string  `json:"Outbound trunk"`
	PublicCalledIPAddress         string  `json:"Public Called IP Address"`
	PublicCallingIPAddress        string  `json:"Public Calling IP Address"`
	ReleaseTime                   CDRTime `json:"Release time"`
	RingDuration                  CDRInt  `json:"Ring duration"`
	RedirectingPartyUUID          string  `json:"Redirecting party UUID"`
	RedirectReason                string  `json:"Redirect reason"`
	RedirectingNumber             string  `json:"Redirecting number"`
	RelatedCallID                 string  `json:"Related call ID"`
	RelatedReason                 string  `json:"Related reason"`
	ReleasingParty                string  `json:"Releasing party"`
	RemoteCallID                  string  `json:"Remote call ID"`
	RemoteSessionID               string  `json:"Remote SessionID"`
	ReportID                      string  `json:"Report ID"`
	ReportTime                    CDRTime `json:"Report time"`
	RouteGroup                    string  `json:"Route group"`
	RouteListCallsOverage         string  `json:"Route list calls overage"`
	SiteMainNumber                string  `json:"Site main number"`
	SiteTimezone                  string  `json:"Site timezone"`
	SiteUUID                      string  `json:"Site UUID"`
	StartTime                     CDRTime `json:"Start time"`
	SubClientType                 string  `json:"Sub client type"`
	TransferRelatedCallID         string  `json:"Transfer related call ID"`
	User                          string  `json:"User"`
	UserNumber                    string  `json:"User number"`
	UserType                      string  `json:"User type"`
	UserUUID                      string  `json:"User UUID"`
	PSTNVendorName                string  `json:"PSTN Vendor Name"`
	PSTNLegalEntity               string  `json:"PSTN Legal Entity"`
	PSTNVendorOrgID               string  `json:"PSTN Vendor Org ID"`
	PSTNProviderID                string  `json:"PSTN Provider ID"`
	OriginalCalledPartyUUID       string  `json:"Original Called Party UUID"`
	RecallType                    string  `json:"Recall Type"`
	HoldDuration                  CDRInt  `json:"Hold Duration"`
	AutoAttendantKeyPressed       string  `json:"Auto Attendant Key Pressed"`
	QueueType                     string  `json:"Queue Type"`
	AnsweredElsewhere             string  `json:"Answered Elsewhere"`
	CallerReputationScore         string  `json:"Caller Reputation Score"`
	CallerReputationServiceResult string  `json:"Caller Reputation Service Result"`
	CallerReputationScoreReason   string  `json:"Caller Reputation Score Reason"`
	InteractionID                 string  `json:"Interaction ID"`
	WxCCConsultMergeStatus        string  `json:"WxCC consult merge status"`
	ELIN                          string  `json:"ELIN"`
	EmergencyNumberSource         string  `json:"Emergency number source"`
	TransferType                  string  `json:"Transfer type"`
	TransferTypeContext           string  `json:"Transfer type context"`
	AnswerReason                  string  `json:"Answer reason"`
}

// CDRTime is a timestamp in a CDR, in UTC. Webex documents two layouts for these
// fields, RFC 3339 and "2006-01-02 15:04:05.000" with no zone, and sends an empty
// value for an event that never happened. A value in neither layout leaves Time
// zero rather than failing the whole page of records; Raw always holds what the
// API sent.
type CDRTime struct {
	time.Time
	Raw string
}

// CDRInt is a whole number in a CDR. The API's schema calls these fields numbers, but
// the live API has sent strings as well; both decode, and an empty value is 0.
type CDRInt int

func (n *CDRInt) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `" `)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("decoding call history number: %w", err)
	}
	*n = CDRInt(v)
	return nil
}

const cdrZonelessLayout = "2006-01-02 15:04:05.999999999"

func (t *CDRTime) UnmarshalJSON(data []byte) error {
	*t = CDRTime{}
	var s *string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s == nil {
		return nil
	}
	t.Raw = *s
	for _, layout := range []string{time.RFC3339, cdrZonelessLayout} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(*s)); err == nil {
			t.Time = parsed.UTC()
			break
		}
	}
	return nil
}

func (t CDRTime) MarshalJSON() ([]byte, error) {
	if t.Raw == "" && !t.IsZero() {
		return json.Marshal(t.Time)
	}
	return json.Marshal(t.Raw)
}

// IsAnswered reports whether this leg was answered, by anyone: it is also true of a
// call that rang this user and was then forwarded and answered elsewhere.
func (c *CDR) IsAnswered() bool { return strings.EqualFold(c.Answered, "true") }

// answeredByUser reports whether the leg's own user took part in the answered call. An
// incoming leg marked Yes-PostRedirection rang the user, then was answered by whoever
// it was forwarded to.
func (c *CDR) answeredByUser() bool {
	return c.IsAnswered() &&
		(!strings.EqualFold(c.Direction, "TERMINATING") || !strings.EqualFold(c.AnswerIndicator, "Yes-PostRedirection"))
}

// redirectedAway reports whether this is the outgoing leg Webex makes on a user's
// behalf when their call is forwarded.
func (c *CDR) redirectedAway() bool {
	return c.UserUUID != "" && strings.EqualFold(c.RedirectingPartyUUID, c.UserUUID)
}

// neverOffered reports whether a hunt group or queue tried this user without ringing
// them.
func (c *CDR) neverOffered() bool {
	return (c.RedirectReason == "HuntGroup" || c.RedirectReason == "CallQueue") &&
		strings.EqualFold(c.Direction, "TERMINATING") && !c.IsAnswered() && c.RingDuration == 0
}

// serviceLeg reports whether the leg handled an existing call, by parking it or picking
// it up again, rather than dialing a new one.
func (c *CDR) serviceLeg() bool {
	switch c.RelatedReason {
	case "CallPark", "CallParkRetrieve", "CallRetrieve", "PushNotificationRetrieval":
		return true
	}
	return false
}

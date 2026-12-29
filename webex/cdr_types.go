package webex

import (
	"encoding/json"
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
	Duration                      int     `json:"Duration"`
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
	RingDuration                  int     `json:"Ring duration"`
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
	HoldDuration                  int     `json:"Hold Duration"`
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

// IsAnswered reports whether this leg was answered.
func (c *CDR) IsAnswered() bool { return strings.EqualFold(c.Answered, "true") }

// redirectedAway reports whether the leg's own user sent the call elsewhere, by
// forwarding for example. Someone else took such a call, so its time is theirs.
func (c *CDR) redirectedAway() bool {
	return c.UserUUID != "" && strings.EqualFold(c.RedirectingPartyUUID, c.UserUUID)
}

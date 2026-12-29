package webex

import (
	"encoding/json"
	"time"
)

type ListWebhooksResp struct {
	Items []Webhook `json:"items"`
}

type Webhook struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	TargetURL string `json:"targetUrl"`
	Resource  string `json:"resource"`
	Event     string `json:"event"`
	Filter    string `json:"filter,omitempty"`
	Secret    string `json:"secret,omitempty"`
}

type MessageHookPayload struct {
	Data Message `json:"data"`
}

type Message struct {
	ID          string            `json:"id,omitempty"`
	RoomID      string            `json:"roomId,omitempty"`
	RoomType    string            `json:"roomType,omitempty"`
	Text        string            `json:"text,omitempty"`
	Markdown    string            `json:"markdown,omitempty"`
	Attachments []json.RawMessage `json:"attachments,omitempty"`

	// Use ToPersonEmail for posts. PersonEmail (no to) is returned in gets.
	// Same with ToPersonId and PersonId.
	// I don't make the rules. Thanks Webex <3
	ToPersonEmail string `json:"toPersonEmail,omitempty"`
	ToPersonID    string `json:"toPersonId,omitempty"`
	PersonEmail   string `json:"personEmail,omitempty"`
	PersonID      string `json:"personId,omitempty"`

	// This does not go to the request; it is used for logging in the server message requests,
	// specifically for rooms so the name can be identified
	// TODO: get rid of these
	RecipientType string
	RecipientName string
}

type AttachmentAction struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"`
	MessageID string            `json:"messageId"`
	Inputs    map[string]string `json:"inputs"`
	PersonID  string            `json:"personId"`
	RoomID    string            `json:"roomId"`
	Created   time.Time         `json:"created"`
}

type ListRoomsResp struct {
	Items []Room `json:"items"`
}

type Room struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Type         string    `json:"type"`
	IsLocked     bool      `json:"isLocked"`
	LastActivity time.Time `json:"lastActivity"`
	CreatorID    string    `json:"creatorId"`
	Created      time.Time `json:"created"`
	OwnerID      string    `json:"ownerId"`
	IsPublic     bool      `json:"isPublic"`
	IsReadOnly   bool      `json:"isReadOnly"`
}

type ListPeopleResp struct {
	NotFoundIds any      `json:"notFoundIds"`
	Items       []Person `json:"items"`
}

type Person struct {
	ID           string   `json:"id"`
	Emails       []string `json:"emails"`
	PhoneNumbers []struct {
		Type    string `json:"type"`
		Value   string `json:"value"`
		Primary bool   `json:"primary"`
	} `json:"phoneNumbers"`
	DisplayName  string    `json:"displayName"`
	NickName     string    `json:"nickName"`
	FirstName    string    `json:"firstName"`
	LastName     string    `json:"lastName"`
	Avatar       string    `json:"avatar"`
	OrgID        string    `json:"orgId"`
	Created      time.Time `json:"created"`
	LastModified time.Time `json:"lastModified"`
	LastActivity time.Time `json:"lastActivity"`
	Status       string    `json:"status"`
	Type         string    `json:"type"`
	Title        string    `json:"title"`
	Department   string    `json:"department"`
	Timezone     string    `json:"timezone"`

	// Extension and LocationID are set only for a person with a Webex Calling
	// license, and only when the request asked for callingData.
	Extension  string `json:"extension"`
	LocationID string `json:"locationId"`
}

// Call is a call in progress, from the side of the member it was listed for.
type Call struct {
	ID            string `json:"id"`
	CallSessionID string `json:"callSessionId"`
	// Personality is "originator" for an outgoing call, "terminator" for an
	// incoming one, or "clickToDial".
	Personality string `json:"personality"`
	// State is one of the CallState constants.
	State string `json:"state"`
	// RemoteParty is who the member is on the call with.
	RemoteParty CallParty `json:"remoteParty"`
	Appearance  int       `json:"appearance"`
	Created     time.Time `json:"created"`
	// Answered is zero until the call is answered.
	Answered       time.Time         `json:"answered"`
	Redirections   []CallRedirection `json:"redirections"`
	Recall         *CallRecall       `json:"recall"`
	RecordingState string            `json:"recordingState"`
	MuteCapable    bool              `json:"muteCapable"`
	Muted          bool              `json:"muted"`
}

// CallParty is the other party to a call. Its name, number and IDs are empty when they
// are not known or PrivacyEnabled is set.
type CallParty struct {
	Name           string `json:"name"`
	Number         string `json:"number"`
	PersonID       string `json:"personId"`
	PlaceID        string `json:"placeId"`
	PrivacyEnabled bool   `json:"privacyEnabled"`
	CallType       string `json:"callType"`
}

type CallRedirection struct {
	Reason           string    `json:"reason"`
	RedirectingParty CallParty `json:"redirectingParty"`
}

type CallRecall struct {
	Type  string    `json:"type"`
	Party CallParty `json:"party"`
}

type CallHistoryRecord struct {
	// Type is one of the CallHistory constants.
	Type           string `json:"type"`
	Name           string `json:"name"`
	Number         string `json:"number"`
	PrivacyEnabled bool   `json:"privacyEnabled"`
	// Time is when a placed call was placed, a received call was answered, or a
	// missed call was disconnected.
	Time time.Time `json:"time"`
}

// QueueCall is a call in a call queue.
type QueueCall struct {
	CallID            string    `json:"callId"`
	OrigCallID        string    `json:"origCallId"`
	CallSessionID     string    `json:"callSessionId"`
	RemoteParty       CallParty `json:"remoteParty"`
	AddTime           time.Time `json:"addTime"`
	RemoveTime        time.Time `json:"removeTime"`
	MandatoryEntrance bool      `json:"mandatoryEntrance"`
	Bounced           bool      `json:"bounced"`
	Reordered         bool      `json:"reordered"`
	// PreservedWaitTime is in milliseconds.
	PreservedWaitTime      int    `json:"preservedWaitTime"`
	QueueNumber            string `json:"queueNumber"`
	QueueName              string `json:"queueName"`
	Priority               string `json:"priority"`
	AnsweringAgentID       string `json:"answeringAgentId"`
	AnsweringAgentType     string `json:"answeringAgentType"`
	AnsweringCallID        string `json:"answeringCallId"`
	AnsweringNetworkCallID string `json:"answeringNetworkCallId"`
}

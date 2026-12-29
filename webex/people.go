package webex

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
)

func (c *Client) ListPeople(ctx context.Context, email string) ([]Person, error) {
	params := map[string]string{
		"email": email,
	}

	resp, err := c.Get[ListPeopleResp](ctx, "people", params)
	if err != nil {
		return nil, fmt.Errorf("listing people: %w", err)
	}

	return resp.Items, nil
}

// ListCallingPeople returns everyone in the organization with a Webex Calling license.
// The token must be an administrator's, with the spark-admin:people_read scope.
func (c *Client) ListCallingPeople(ctx context.Context) ([]Person, error) {
	people, err := c.ListAll[Person](ctx, "people", map[string]string{
		"callingData":   "true",
		"excludeStatus": "true",
		"max":           "100",
	})
	if err != nil {
		return nil, fmt.Errorf("listing calling people: %w", err)
	}
	return slices.DeleteFunc(people, func(p Person) bool { return p.LocationID == "" }), nil
}

// UUID returns the ID by which CDRs know this person, as CDR.UserUUID. The person's ID
// is that UUID wrapped in a base64-encoded URI. It returns "" if ID has another form.
func (p *Person) UUID() string {
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(p.ID, "="))
	if err != nil {
		return ""
	}
	_, uuid, ok := strings.Cut(string(raw), "/PEOPLE/")
	if !ok {
		return ""
	}
	return uuid
}

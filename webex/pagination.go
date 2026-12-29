package webex

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/thecoretg/tctg-go/internal/httpx"
)

// ListAll fetches every page of a Webex list endpoint and decodes its items into T.
// Pass json.RawMessage to keep each item exactly as the API returned it. path is
// relative to the API root, e.g. "people". params are sent with the first request;
// the Link header carries them to the rest.
func (c *Client) ListAll[T any](ctx context.Context, path string, params map[string]string) ([]T, error) {
	return listItems[T](ctx, c.httpClient, c.httpClient, fullURL(baseURL, path), params)
}

// listItems collects the items of every page from endpoint on, following the Link
// header. It sends the first request with first and the others with rest, since the
// call history API limits the two separately.
func listItems[T any](ctx context.Context, first, rest *http.Client, endpoint string, params map[string]string) ([]T, error) {
	origin, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}

	var all []T
	client := first
	for {
		res, err := httpx.Do(ctx, client, http.MethodGet, endpoint, params, nil)
		if err != nil {
			return nil, err
		}
		if res.StatusCode >= 400 {
			if res.StatusCode == http.StatusNotFound {
				return nil, ErrNotFound
			}
			return nil, apiError(res)
		}

		var page struct {
			Items []T `json:"items"`
		}
		if err := httpx.DecodeJSON(res.Body, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Items...)

		link := parseLinkHeader(res.Header.Get("Link"), "next")
		if link == "" {
			return all, nil
		}
		// Every request carries the token, so a link may not lead off the API.
		next, err := url.Parse(link)
		if err != nil {
			return nil, fmt.Errorf("parsing next page link: %w", err)
		}
		if next.Scheme != origin.Scheme || next.Host != origin.Host {
			return nil, fmt.Errorf("next page link leaves %s: %s", origin.Host, next.Host)
		}
		client, endpoint, params = rest, link, nil
	}
}

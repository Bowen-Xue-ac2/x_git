package hub

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
)

// Release assets and Actions logs may redirect to a short-lived storage URL.
func (c *Client) Archive(ctx context.Context, path string) ([]byte, error) {
	if c.Demo {
		return nil, errors.New("downloads disabled for demo assets")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com"+path, nil)
	if err != nil {
		return nil, errors.New("invalid archive")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/octet-stream")
	client := *c.HTTP
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		r.Header.Del("Authorization")
		h := r.URL.Hostname()
		if len(via) > 4 || r.URL.Scheme != "https" || !(strings.HasSuffix(h, ".githubusercontent.com") || strings.HasSuffix(h, ".blob.core.windows.net") || strings.HasSuffix(h, ".actions.githubusercontent.com")) {
			return errors.New("unrecognized archive location")
		}
		return nil
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, errors.New("archive unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("archive unavailable · check permissions")
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, (64<<20)+1))
	if e != nil || len(data) > 64<<20 {
		return nil, errors.New("incomplete or over 64 MiB")
	}
	return data, nil
}

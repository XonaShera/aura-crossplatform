package subsonic

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

func (c *Client) streamURL(id string, maxBitRate int, format string, timeOffset int) (string, error) {
	params := url.Values{}
	params.Set("id", id)
	if maxBitRate > 0 {
		params.Set("maxBitRate", strconv.Itoa(maxBitRate))
	}
	if format != "" {
		params.Set("format", format)
	}
	if timeOffset > 0 {
		params.Set("timeOffset", strconv.Itoa(timeOffset))
	}
	return c.buildURL("stream", params)
}

func (c *Client) StreamURL(id string, maxBitRate int, format string) (string, error) {
	return c.streamURL(id, maxBitRate, format, 0)
}

func (c *Client) StreamURLAt(id string, maxBitRate int, format string, timeOffsetSeconds int) (string, error) {
	return c.streamURL(id, maxBitRate, format, timeOffsetSeconds)
}

func (c *Client) DownloadURL(id string) (string, error) {
	params := url.Values{}
	params.Set("id", id)
	return c.buildURL("download", params)
}

func (c *Client) CoverArtURL(id string, size int) (string, error) {
	params := url.Values{}
	params.Set("id", id)
	if size > 0 {
		params.Set("size", strconv.Itoa(size))
	}
	return c.buildURL("getCoverArt", params)
}

func (c *Client) Headers() map[string]string {
	out := make(map[string]string, len(c.server.Headers))
	for k, v := range c.server.Headers {
		out[k] = v
	}
	return out
}

func (c *Client) GetBytes(ctx context.Context, rawURL string) ([]byte, string, error) {
	if err := c.waitThrottle(ctx); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	for k, v := range c.server.Headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", &httpStatusError{Code: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, "", err
	}
	return data, resp.Header.Get("Content-Type"), nil
}

type httpStatusError struct {
	Code int
}

func (e *httpStatusError) Error() string {
	return "http status " + strconv.Itoa(e.Code)
}

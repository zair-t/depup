package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

const DefaultBaseURL = "https://proxy.golang.org"

var ErrNotFound = errors.New("module not found on proxy")

type Client struct {
	baseURL string
	http    *http.Client
}

func New(baseURL string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    httpClient,
	}
}

func (c *Client) Latest(ctx context.Context, modPath string) (string, error) {
	esc, err := module.EscapePath(modPath)
	if err != nil {
		return "", fmt.Errorf("escaping module path %q: %w", modPath, err)
	}

	versions, err := c.list(ctx, esc)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	if v := pickLatest(versions); v != "" {
		return v, nil
	}

	return c.latestEndpoint(ctx, esc)
}

func pickLatest(versions []string) string {
	var release, prerelease string
	for _, v := range versions {
		if !semver.IsValid(v) {
			continue
		}
		if semver.Prerelease(v) == "" {
			if release == "" || semver.Compare(v, release) > 0 {
				release = v
			}
			continue
		}
		if prerelease == "" || semver.Compare(v, prerelease) > 0 {
			prerelease = v
		}
	}
	if release != "" {
		return release
	}
	return prerelease
}

func (c *Client) list(ctx context.Context, escapedPath string) ([]string, error) {
	body, err := c.get(ctx, escapedPath+"/@v/list")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(body), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out, nil
}

type latestInfo struct {
	Version string `json:"Version"`
	Time    string `json:"Time"`
}

func (c *Client) latestEndpoint(ctx context.Context, escapedPath string) (string, error) {
	body, err := c.get(ctx, escapedPath+"/@latest")
	if err != nil {
		return "", err
	}
	var info latestInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("decoding @latest response: %w", err)
	}
	return info.Version, nil
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	url := c.baseURL + "/" + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting %s: %w", url, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	case http.StatusNotFound, http.StatusGone:
		return nil, ErrNotFound
	default:
		return nil, fmt.Errorf("proxy %s: unexpected status %s", url, resp.Status)
	}
}

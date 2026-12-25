// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

// Package unifi is the provider's client for the parts of the UniFi Network
// API it manages: a site's DNS records, traffic routes and networks.
//
// The controller replaces a whole object on every update, and its objects
// hold fields that this provider does not know. So the client keeps every
// object as the controller sent it, and an update sends all of it back with
// only the managed fields changed.
package unifi

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// DefaultTimeout bounds every HTTP request.
	DefaultTimeout = 30 * time.Second

	// maxResponseBytes bounds the response that the client reads.
	maxResponseBytes = 16 << 20

	// CloudURL is the address of the UniFi Site Manager API, which forwards
	// requests to a console that no network path reaches.
	CloudURL = "https://api.ui.com"

	// networkPath is where a UniFi OS console serves the Network API.
	networkPath = "/proxy/network"

	apiKeyHeader = "X-Api-Key" //nolint:gosec // The name of a header, not a credential.
)

var (
	errNoKey    = errors.New("the API key is empty")
	errBadKey   = errors.New("the API key contains characters that no key has; the Secret must hold only the key, not JSON")
	errURL      = errors.New("the controller URL is not a valid URL with only a scheme and a host")
	errHTTPS    = errors.New("the controller URL must use https")
	errRedirect = errors.New("refusing to follow a redirect from the controller")
	errSite     = errors.New("the site name may hold only letters, digits, - and _")
	errConsole  = errors.New("the API key's account must own exactly one console; use --controller-url to reach another one")
	errID       = errors.New("the object ID may hold only letters, digits, - and _")
	errNoID     = errors.New("the controller answered without the object's ID; it may have been created")
	errTooLarge = errors.New("the controller's answer is too large")
	errAnswer   = errors.New("the controller's answer is not the JSON the provider expects")
)

// segment is what a site name or an object ID may be: one path segment that
// cannot leave the collection it belongs to.
var segment = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// consoleID is the shape of a console's ID in the cloud.
var consoleID = regexp.MustCompile(`^[A-Za-z0-9:_-]{1,256}$`)

// Settings are the provider-wide settings of every client. They come from
// the provider's command line, never from a Kubernetes object that a user
// can write, because they decide where the provider sends its API keys.
type Settings struct {
	// ControllerURL is the address of a UniFi OS console, such as
	// https://unifi.example.com. When it is empty, the client goes through
	// the UniFi cloud to the one console that the API key's account owns.
	ControllerURL string

	// CloudURL replaces the address of the UniFi cloud, for tests.
	CloudURL string

	// HTTPClient sends every request. It must not follow redirects.
	HTTPClient *http.Client
}

// NewHTTPClient returns an HTTP client that times out after DefaultTimeout,
// never follows redirects and never uses a proxy, which would see the key.
func NewHTTPClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // The standard library's own type.
	t.Proxy = nil
	return &http.Client{
		Timeout:       DefaultTimeout,
		Transport:     t,
		CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
	}
}

// CheckSettings reports whether the settings are usable, so that the provider
// can refuse to start with a bad controller URL.
func CheckSettings(s Settings) error {
	_, _, err := s.base()
	return err
}

// base returns the address without a path, and whether it is the UniFi cloud.
// Both must use https, or http on a loopback address for tests.
func (s Settings) base() (string, bool, error) {
	raw, cloud := s.ControllerURL, false
	if raw == "" {
		raw, cloud = cmp.Or(s.CloudURL, CloudURL), true
	}
	u, err := url.Parse(raw)
	if err != nil || !bare(u) {
		return "", false, errURL
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname())) {
		return "", false, errHTTPS
	}
	return u.Scheme + "://" + u.Host, cloud, nil
}

// bare reports whether a URL holds only a scheme and a host.
func bare(u *url.URL) bool {
	return u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && strings.Trim(u.Path, "/") == ""
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// A Client calls the API of one site with one API key. It is made for one
// reconcile and is not safe for concurrent use.
type Client struct {
	http *http.Client
	// base is the address, and cloud is whether it is the UniFi cloud.
	base  string
	cloud bool
	// network is where the Network API is, once a request needed it.
	network string
	site    string
	key     string
}

// New returns a client for a site that authenticates with key.
func New(s Settings, site, key string) (*Client, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, errNoKey
	}
	for _, r := range key {
		if r <= ' ' || r > '~' || r == '{' || r == '"' {
			return nil, errBadKey
		}
	}
	if !segment.MatchString(site) {
		return nil, errSite
	}
	base, cloud, err := s.base()
	if err != nil {
		return nil, err
	}
	if s.HTTPClient == nil {
		s.HTTPClient = NewHTTPClient()
	}
	return &Client{http: s.HTTPClient, base: base, cloud: cloud, site: site, key: key}, nil
}

// A Collection is one kind of object of a site.
type Collection struct {
	c *Client
	// path of the collection below the Network API.
	path string
	// envelope is whether answers are wrapped as {"meta": …, "data": […]}.
	envelope bool
}

// DNSRecords are the site's local DNS records.
func (c *Client) DNSRecords() Collection {
	return Collection{c: c, path: "/v2/api/site/" + c.site + "/static-dns"}
}

// TrafficRoutes are the site's policy-based routes.
func (c *Client) TrafficRoutes() Collection {
	return Collection{c: c, path: "/v2/api/site/" + c.site + "/trafficroutes"}
}

// Networks are the site's networks, which include its VPN clients.
func (c *Client) Networks() Collection {
	return Collection{c: c, path: "/api/s/" + c.site + "/rest/networkconf", envelope: true}
}

// List returns every object of the collection.
func (l Collection) List(ctx context.Context) ([]Object, error) {
	body, err := l.c.do(ctx, http.MethodGet, l.path, nil)
	if err != nil {
		return nil, err
	}
	return l.objects(body)
}

// Get returns the object with an ID, or an error that IsNotFound recognizes.
// Not every collection answers for a single object, so it lists them.
func (l Collection) Get(ctx context.Context, id string) (Object, error) {
	if !segment.MatchString(id) {
		return nil, errID
	}
	all, err := l.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range all {
		if o.ID() == id {
			return o, nil
		}
	}
	return nil, errNotFound
}

// Create creates an object with the given fields and returns its ID.
func (l Collection) Create(ctx context.Context, fields Fields) (string, error) {
	o, err := Object{}.with(fields)
	if err != nil {
		return "", err
	}
	body, err := l.c.do(ctx, http.MethodPost, l.path, o)
	if err != nil {
		return "", err
	}
	id, err := l.createdID(body)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (l Collection) createdID(body []byte) (string, error) {
	var made Object
	if l.envelope {
		all, err := l.objects(body)
		if err != nil {
			return "", err
		}
		if len(all) != 1 {
			return "", errNoID
		}
		made = all[0]
	} else if err := json.Unmarshal(body, &made); err != nil {
		return "", errNoID
	}
	if !segment.MatchString(made.ID()) {
		return "", errNoID
	}
	return made.ID(), nil
}

// Update changes the given fields of an object and leaves its other fields as
// they are. It reads the object right before it writes, because the
// controller replaces all of it.
func (l Collection) Update(ctx context.Context, id string, fields Fields) error {
	live, err := l.Get(ctx, id)
	if err != nil {
		return err
	}
	o, err := live.with(fields)
	if err != nil {
		return err
	}
	_, err = l.c.do(ctx, http.MethodPut, l.path+"/"+id, o)
	return err
}

// Delete deletes an object. An object that is already gone is no error.
func (l Collection) Delete(ctx context.Context, id string) error {
	if !segment.MatchString(id) {
		return errID
	}
	_, err := l.c.do(ctx, http.MethodDelete, l.path+"/"+id, nil)
	var e *APIError
	if errors.As(err, &e) && e.StatusCode == http.StatusNotFound {
		return nil
	}
	return err
}

// objects reads a list of objects. An answer without a list is an error,
// never an empty list: the provider would create objects that exist.
func (l Collection) objects(body []byte) ([]Object, error) {
	raw := json.RawMessage(body)
	if l.envelope {
		var e struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(body, &e); err != nil {
			return nil, errAnswer
		}
		raw = e.Data
	}
	var out []Object
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return nil, errAnswer
	}
	for _, o := range out {
		if o == nil {
			return nil, errAnswer
		}
	}
	return out, nil
}

// networkURL returns where the Network API is. In the cloud it finds the
// console first, which must be the only one that the account owns: writing to
// a guessed one could change another network.
func (c *Client) networkURL(ctx context.Context) (string, error) {
	if c.network != "" {
		return c.network, nil
	}
	if !c.cloud {
		c.network = c.base + networkPath
		return c.network, nil
	}
	body, err := c.send(ctx, http.MethodGet, c.base+"/v1/hosts", nil)
	if err != nil {
		return "", fmt.Errorf("cannot find the console in the UniFi cloud: %w", err)
	}
	var hosts struct {
		Data []struct {
			ID    string `json:"id"`
			Owner bool   `json:"owner"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &hosts) != nil || hosts.Data == nil {
		return "", errAnswer
	}
	var owned []string
	for _, h := range hosts.Data {
		if h.Owner {
			owned = append(owned, h.ID)
		}
	}
	if len(owned) != 1 {
		return "", errConsole
	}
	if !consoleID.MatchString(owned[0]) {
		return "", errAnswer
	}
	c.network = c.base + "/v1/connector/consoles/" + owned[0] + networkPath
	return c.network, nil
}

// do sends one request to the Network API.
func (c *Client) do(ctx context.Context, method, path string, in any) ([]byte, error) {
	network, err := c.networkURL(ctx)
	if err != nil {
		return nil, err
	}
	return c.send(ctx, method, network+path, in)
}

// send sends one request and returns the body of a successful answer. Its
// errors never hold the URL, a header or a body: a network's holds VPN keys.
func (c *Client) send(ctx context.Context, method, address string, in any) ([]byte, error) {
	req, err := c.request(ctx, method, address, in)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("cannot reach the controller: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, &APIError{StatusCode: res.StatusCode, Code: errorCode(b)}
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the controller's answer: %w", err)
	}
	if len(b) > maxResponseBytes {
		return nil, errTooLarge
	}
	// The older API can report a failure with status 200.
	if code := errorCode(b); code != "" {
		return nil, &APIError{StatusCode: res.StatusCode, Code: code}
	}
	return b, nil
}

// request builds one request.
func (c *Client) request(ctx context.Context, method, address string, in any) (*http.Request, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, errors.New("cannot encode the request")
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, errors.New("cannot build the request")
	}
	req.Header.Set(apiKeyHeader, c.key)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

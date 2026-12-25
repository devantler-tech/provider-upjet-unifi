// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testKey  = "test-api-key"
	testSite = "default"
)

type call struct {
	method, path, key, body string
}

// serve answers each request with the next answer and records the requests.
func serve(t *testing.T, answers ...string) (*Client, *[]call) {
	t.Helper()
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.Path, r.Header.Get(apiKeyHeader), string(b)})
		if len(calls) > len(answers) {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		status, body, _ := strings.Cut(answers[len(calls)-1], " ")
		var code int
		_, _ = fmt.Sscan(status, &code)
		if code == http.StatusFound {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	c, err := New(Settings{ControllerURL: srv.URL}, testSite, testKey)
	if err != nil {
		t.Fatal(err)
	}
	return c, &calls
}

func TestUpdateKeepsUnknownFields(t *testing.T) {
	t.Parallel()
	c, calls := serve(t,
		`200 [{"_id":"a1","key":"old.example","value":"192.0.2.1","big":12345678901234567890,"nested":{"x":[1,null]}},{"_id":"b2"}]`,
		`200 {}`)
	if err := c.DNSRecords().Update(context.Background(), "a1", Fields{"value": "192.0.2.2"}); err != nil {
		t.Fatal(err)
	}
	put := (*calls)[1]
	if put.method != http.MethodPut || put.path != "/proxy/network/v2/api/site/default/static-dns/a1" || put.key != testKey {
		t.Errorf("unexpected request: %s %s", put.method, put.path)
	}
	want := `{"_id":"a1","big":12345678901234567890,"key":"old.example","nested":{"x":[1,null]},"value":"192.0.2.2"}`
	if put.body != want {
		t.Errorf("sent %s, want %s", put.body, want)
	}
}

func TestUpdateOfAMissingObjectWritesNothing(t *testing.T) {
	t.Parallel()
	c, calls := serve(t, `200 [{"_id":"b2"}]`)
	err := c.DNSRecords().Update(context.Background(), "a1", Fields{"value": "x"})
	if !IsNotFound(err) || len(*calls) != 1 {
		t.Errorf("got %v after %d requests, want not found after 1", err, len(*calls))
	}
}

// A provider that takes one of these for "the object does not exist" creates
// an object that is already there.
func TestGetNeverMistakesAFailureForAMissingObject(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]string{
		"site missing":     `404 {}`,
		"no list":          `200 {}`,
		"null list":        `200 {"meta":{"rc":"ok"},"data":null}`,
		"null object":      `200 {"meta":{"rc":"ok"},"data":[null]}`,
		"error in a 200":   `200 {"meta":{"rc":"error","msg":"api.err.NoSiteContext"},"data":[]}`,
		"unknown error":    `200 {"meta":{"rc":"error"},"data":[]}`,
		"web page":         `200 <html></html>`,
		"key rejected":     `401 {}`,
		"redirect":         `302 `,
		"controller error": `500 {}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, _ := serve(t, answer)
			if _, err := c.Networks().Get(context.Background(), "a1"); err == nil || IsNotFound(err) {
				t.Errorf("got %v, want an error that is not \"not found\"", err)
			}
		})
	}
	c, _ := serve(t, `200 {"meta":{"rc":"ok"},"data":[]}`)
	if _, err := c.Networks().Get(context.Background(), "a1"); !IsNotFound(err) {
		t.Errorf("got %v for an empty list, want not found", err)
	}
}

func TestCreate(t *testing.T) {
	t.Parallel()
	c, calls := serve(t, `200 {"meta":{"rc":"ok"},"data":[{"_id":"n1"}]}`, `200 {"_id":"r1"}`, `200 {}`)
	ctx := context.Background()
	if id, err := c.Networks().Create(ctx, Fields{"name": "vpn"}); err != nil || id != "n1" {
		t.Errorf("network: got %q, %v", id, err)
	}
	if id, err := c.TrafficRoutes().Create(ctx, Fields{"enabled": false}); err != nil || id != "r1" {
		t.Errorf("route: got %q, %v", id, err)
	}
	if _, err := c.TrafficRoutes().Create(ctx, Fields{}); err == nil {
		t.Error("an answer without an ID must be an error")
	}
	if got := (*calls)[0]; got.method != http.MethodPost || got.path != "/proxy/network/api/s/default/rest/networkconf" || got.body != `{"name":"vpn"}` {
		t.Errorf("unexpected request: %+v", got)
	}
	if got := (*calls)[1].path; got != "/proxy/network/v2/api/site/default/trafficroutes" {
		t.Errorf("unexpected path %s", got)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	c, calls := serve(t, `200 `, `404 {}`, `500 {}`)
	ctx := context.Background()
	if err := c.DNSRecords().Delete(ctx, "a1"); err != nil {
		t.Error(err)
	}
	if err := c.DNSRecords().Delete(ctx, "a1"); err != nil {
		t.Errorf("an object that is gone: %v", err)
	}
	if err := c.DNSRecords().Delete(ctx, "a1"); err == nil {
		t.Error("a failed deletion must be an error")
	}
	for _, id := range []string{"", "..", "a/b", "a?b", "a%2fb"} {
		if err := c.DNSRecords().Delete(ctx, id); err == nil {
			t.Errorf("ID %q must be refused", id)
		}
	}
	if len(*calls) != 3 {
		t.Errorf("%d requests, want 3: a bad ID must never be sent", len(*calls))
	}
}

// Conditions, events and logs carry these errors.
func TestErrorsHoldNoSecret(t *testing.T) {
	t.Parallel()
	const secret = "hunter2hunter2"
	for _, answer := range []string{
		`400 {"meta":{"rc":"error","msg":"bad key ` + secret + `"}}`,
		`400 {"code":"` + secret + `"}`,
		`200 {"meta":{"rc":"error","msg":"` + secret + `"}}`,
		`200 ` + secret,
	} {
		c, _ := serve(t, answer)
		_, err := c.Networks().Create(context.Background(), Fields{"x_wireguard_private_key": secret})
		if err == nil {
			t.Fatalf("no error for %s", answer)
		}
		for _, s := range []string{secret, testKey, "127.0.0.1", "networkconf"} {
			if strings.Contains(err.Error(), s) {
				t.Errorf("the error %q holds %q", err, s)
			}
		}
	}
	o := Object{"x_wireguard_private_key": json.RawMessage(`"` + secret + `"`)}
	if s := fmt.Sprintf("%v %+v %#v %s", o, o, o, o); strings.Contains(s, secret) {
		t.Errorf("printing an object shows its content: %s", s)
	}
}

func TestUnreachableControllerErrorHoldsNoURL(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	c, err := New(Settings{ControllerURL: srv.URL}, testSite, testKey)
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()
	_, err = c.Networks().List(context.Background())
	if err == nil || strings.Contains(err.Error(), "networkconf") || strings.Contains(err.Error(), testKey) {
		t.Errorf("unexpected error %v", err)
	}
}

func TestNewRefusesUnsafeSettings(t *testing.T) {
	t.Parallel()
	const good = "https://unifi.example.com"
	for name, tc := range map[string]struct {
		url, site, key string
		ok             bool
	}{
		"good":               {good, testSite, testKey, true},
		"trailing slash":     {good + "/", testSite, testKey, true},
		"key with a newline": {good, testSite, testKey + "\n", true},
		"plain http":         {"http://unifi.example.com", testSite, testKey, false},
		"path":               {good + "/x", testSite, testKey, false},
		"query":              {good + "?x=1", testSite, testKey, false},
		"user":               {"https://a:b@unifi.example.com", testSite, testKey, false},
		"no URL, the cloud":  {"", testSite, testKey, true},
		"no key":             {good, testSite, " \n", false},
		"split header":       {good, testSite, "a\r\nX: y", false},
		"JSON of version 1":  {good, testSite, `{"api_key":"a"}`, false},
		"no site":            {good, "", testKey, false},
		"site leaves path":   {good, "../x", testKey, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := New(Settings{ControllerURL: tc.url}, tc.site, tc.key); (err == nil) != tc.ok {
				t.Errorf("got error %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestValue(t *testing.T) {
	t.Parallel()
	o := Object{"b": json.RawMessage(`false`), "n": json.RawMessage(`null`), "s": json.RawMessage(`"x"`)}
	if v, ok := Value[bool](o, "b"); v || !ok {
		t.Error("a false value must count as present")
	}
	for _, f := range []string{"n", "s", "missing"} {
		if _, ok := Value[bool](o, f); ok {
			t.Errorf("%s must not count as a bool", f)
		}
	}
	if _, err := o.with(Fields{idField: "x"}); err == nil {
		t.Error("changing the ID must be refused")
	}
}

func TestDiffers(t *testing.T) {
	t.Parallel()
	o := Object{
		"port":  json.RawMessage(`"51820"`),
		"name":  json.RawMessage(`"a"`),
		"on":    json.RawMessage(`true`),
		"x_key": json.RawMessage(`"old"`),
	}
	got, err := o.Differs(Fields{
		"port": 51820, "name": "b", "on": true, "x_key": "new",
		"x_hidden": "secret", "missing_false": false, "missing_empty": "", "missing_list": []string{}, "missing_true": true,
	})
	if want := "missing_true name x_key"; err != nil || strings.Join(got, " ") != want {
		t.Errorf("got %v, %v, want %s", got, err, want)
	}
}

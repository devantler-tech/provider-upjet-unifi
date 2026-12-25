// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

// Package unifitest is a fake UniFi controller, reached directly or through a
// fake UniFi cloud. Like the real one, it replaces a whole object on update.
package unifitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
)

const (
	// Key is the API key that the server accepts.
	Key = "unifitest-api-key"
	// Site is the only site.
	Site = "default"

	console = "ABC123:456"

	// DNS, Routes and Networks are the collections of the site.
	DNS      = "/v2/api/site/" + Site + "/static-dns"
	Routes   = "/v2/api/site/" + Site + "/trafficroutes"
	Networks = "/api/s/" + Site + "/rest/networkconf"
)

// Object is an object that the server holds.
type Object = map[string]any

// A Server is a fake controller.
type Server struct {
	url string

	mu       sync.Mutex
	next     int
	objects  map[string][]Object
	requests []string
	hosts    []Object
}

// New starts a server, which stops with the test.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{
		objects: map[string][]Object{DNS: {}, Routes: {}, Networks: {}},
		hosts:   []Object{{"id": console, "owner": true}, {"id": "other", "owner": false}},
	}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// Direct are the settings to reach the controller directly.
func (s *Server) Direct() unifi.Settings { return unifi.Settings{ControllerURL: s.url} }

// Cloud are the settings to reach the controller through the cloud.
func (s *Server) Cloud() unifi.Settings { return unifi.Settings{CloudURL: s.url} }

// SetHosts replaces the consoles that the cloud lists.
func (s *Server) SetHosts(hosts ...Object) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hosts = hosts
}

// Add puts an object in a collection and returns its ID.
func (s *Server) Add(collection string, o Object) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.add(collection, o)
}

func (s *Server) add(collection string, o Object) string {
	s.next++
	id := fmt.Sprintf("id%d", s.next)
	o["_id"] = id
	s.objects[collection] = append(s.objects[collection], o)
	return id
}

// Objects returns the objects of a collection.
func (s *Server) Objects(collection string) []Object {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Object{}, s.objects[collection]...)
}

// Requests returns the requests so far, such as "GET /v1/hosts".
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.requests...)
}

// Writes returns the requests that were not reads.
func (s *Server) Writes() []string {
	var out []string
	for _, r := range s.Requests() {
		if !strings.HasPrefix(r, http.MethodGet) {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	if r.Header.Get("X-Api-Key") != Key {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.URL.Path == "/v1/hosts" {
		reply(w, Object{"data": s.hosts})
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/connector/consoles/"+console)
	path, ok := strings.CutPrefix(path, "/proxy/network")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	for collection := range s.objects {
		if rest, ok := strings.CutPrefix(path, collection); ok {
			s.serve(w, r, collection, strings.TrimPrefix(rest, "/"))
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, collection, id string) {
	in, err := body(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	all := s.objects[collection]
	switch {
	case r.Method == http.MethodGet && id == "":
		reply(w, wrap(collection, all, false))
		return
	case r.Method == http.MethodPost && id == "":
		s.add(collection, in)
		reply(w, wrap(collection, []Object{in}, true))
		return
	}
	for i, o := range all {
		if o["_id"] != id {
			continue
		}
		switch r.Method {
		case http.MethodPut:
			all[i] = in
			reply(w, wrap(collection, []Object{in}, true))
			return
		case http.MethodDelete:
			s.objects[collection] = append(append([]Object{}, all[:i]...), all[i+1:]...)
			w.WriteHeader(http.StatusOK)
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

func body(r *http.Request) (Object, error) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		return nil, nil
	}
	var in Object
	err := json.NewDecoder(r.Body).Decode(&in)
	return in, err
}

// wrap returns the answer of a collection: only networks have an envelope.
func wrap(collection string, all []Object, one bool) any {
	if collection == Networks {
		return Object{"meta": Object{"rc": "ok"}, "data": all}
	}
	if one {
		return all[0]
	}
	return all
}

func reply(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

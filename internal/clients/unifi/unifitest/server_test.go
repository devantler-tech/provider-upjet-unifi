// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package unifitest_test

import (
	"context"
	"testing"

	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi/unifitest"
)

func TestCloudReachesTheOwnedConsole(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.Add(unifitest.DNS, unifitest.Object{"key": "a.example"})
	c, err := unifi.New(srv.Cloud(), unifitest.Site, unifitest.Key)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if all, err := c.DNSRecords().List(context.Background()); err != nil || len(all) != 1 {
			t.Fatalf("got %v, %v", all, err)
		}
	}
	if got := len(srv.Requests()); got != 3 {
		t.Errorf("%d requests, want 3: the console is found once", got)
	}
}

func TestCloudNeverGuessesTheConsole(t *testing.T) {
	t.Parallel()
	for name, hosts := range map[string][]unifitest.Object{
		"none owned":  {{"id": "a", "owner": false}},
		"two owned":   {{"id": "a", "owner": true}, {"id": "b", "owner": true}},
		"none at all": {},
		"unsafe ID":   {{"id": "../../x", "owner": true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := unifitest.New(t)
			srv.SetHosts(hosts...)
			c, err := unifi.New(srv.Cloud(), unifitest.Site, unifitest.Key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.DNSRecords().Create(context.Background(), unifi.Fields{"key": "a"}); err == nil {
				t.Error("want an error")
			}
			if w := srv.Writes(); len(w) != 0 {
				t.Errorf("wrote %v", w)
			}
		})
	}
}

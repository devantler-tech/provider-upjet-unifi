// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package unifi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
)

// An APIError is an error answer of the controller. It never carries the
// controller's own text, which can repeat values such as a VPN key.
type APIError struct {
	StatusCode int
	// Code is the controller's error code, such as
	// api.err.InvalidObject, or empty.
	Code string
}

// Error describes the error and how to act on it.
func (e *APIError) Error() string {
	msg := fmt.Sprintf("the controller answered %d", e.StatusCode)
	if e.Code != "" {
		msg += " (" + e.Code + ")"
	}
	if hint := hintFor(e.StatusCode); hint != "" {
		msg += ": " + hint
	}
	return msg
}

func hintFor(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "it rejected the request as invalid"
	case http.StatusUnauthorized:
		return "it rejected the API key; check the Secret the provider config names"
	case http.StatusForbidden:
		return "the API key is not allowed to do this"
	case http.StatusNotFound:
		return "the site, the object or this part of the API does not exist"
	case http.StatusTooManyRequests:
		return "rate limited; the provider retries later"
	}
	if status >= http.StatusInternalServerError {
		return "the provider retries later"
	}
	return ""
}

// errNotFound says that a collection does not hold an object.
var errNotFound = errors.New("the object does not exist")

// IsNotFound reports whether err says that a collection was read and does not
// hold the object. A 404 answer is something else: the site or the API is not
// there, which says nothing about the object, so nothing may be created.
func IsNotFound(err error) bool { return errors.Is(err, errNotFound) }

// codePattern is the shape of a controller error code. Anything else, such as
// free text, is dropped.
var codePattern = regexp.MustCompile(`^api\.err\.[A-Za-z0-9]{1,64}$`)

// errorCode returns the error code of an answer, or empty when it has none.
// An answer that reports an error without a readable code gives "unknown".
func errorCode(body []byte) string {
	var e struct {
		Code string `json:"code"`
		Meta struct {
			RC  string `json:"rc"`
			Msg string `json:"msg"`
		} `json:"meta"`
	}
	if json.Unmarshal(body, &e) != nil {
		return ""
	}
	for _, code := range []string{e.Meta.Msg, e.Code} {
		if codePattern.MatchString(code) {
			return code
		}
	}
	if e.Meta.RC != "" && e.Meta.RC != "ok" {
		return "unknown"
	}
	return ""
}

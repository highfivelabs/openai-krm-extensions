// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// exchange is what a hook changes in one sync's calls to the API: the body
// of an update, and what the API answers. Either may be nil. seen is the
// last object the API answered in this sync, as it answered it.
type exchange struct {
	// update is for a POST made after the object was read: OpenAI updates
	// with POST too, and a create follows no read that found one.
	update func(body, seen map[string]any) error
	answer func(object map[string]any) error
}

// with makes the client's calls pass through x for the rest of this sync:
// a hook is given a client of its own each time.
func (x exchange) with(api *rest.Client) {
	client := *api.HTTP
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	client.Transport = &exchangeTransport{exchange: x, next: next, max: api.Policy.MaxResponse()}
	api.HTTP = &client
}

type asIsKey struct{}

// asIs marks a call an exchange makes itself, for more than the answer it
// has: neither its body nor its answer is changed.
func asIs(ctx context.Context) context.Context { return context.WithValue(ctx, asIsKey{}, true) }

type exchangeTransport struct {
	exchange
	next http.RoundTripper
	max  int64
	seen map[string]any
}

func (t *exchangeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Context().Value(asIsKey{}) != nil {
		return t.next.RoundTrip(req)
	}
	if t.update != nil && req.Method == http.MethodPost && t.seen != nil && req.Body != nil {
		var err error
		if req, err = t.rewrite(req); err != nil {
			return nil, err
		}
	}
	resp, err := t.next.RoundTrip(req)
	if err != nil || req.Method == http.MethodDelete || resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, t.max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > t.max {
		return nil, rest.ErrResponseTooLarge
	}
	if len(bytes.TrimSpace(data)) > 0 {
		if data, err = t.project(data); err != nil {
			return nil, err
		}
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	resp.ContentLength = int64(len(data))
	resp.Header.Del("Content-Length")
	return resp, nil
}

// rewrite applies the exchange's update to a request's body.
func (t *exchangeTransport) rewrite(req *http.Request) (*http.Request, error) {
	data, err := io.ReadAll(req.Body)
	_ = req.Body.Close()
	if err != nil {
		return nil, err
	}
	body, err := object(data)
	if err != nil {
		return nil, fmt.Errorf("update body: %w", err)
	}
	if err := t.update(body, t.seen); err != nil {
		return nil, err
	}
	if data, err = json.Marshal(body); err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Body = io.NopCloser(bytes.NewReader(data))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	req.ContentLength = int64(len(data))
	req.Header.Del("Content-Length")
	return req, nil
}

// project applies the exchange's answer to a response's body.
func (t *exchangeTransport) project(data []byte) ([]byte, error) {
	seen, err := object(data)
	if err != nil {
		return nil, fmt.Errorf("OpenAI's answer: %w", err)
	}
	t.seen = seen
	if t.answer == nil {
		return data, nil
	}
	answered, err := object(data) // a copy: seen stays as the API answered it
	if err != nil {
		return nil, err
	}
	if err := t.answer(answered); err != nil {
		return nil, err
	}
	return json.Marshal(answered)
}

// object decodes a JSON object, numbers as they are written.
func object(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil || out == nil {
		return nil, errors.New("not a JSON object")
	}
	return out, nil
}

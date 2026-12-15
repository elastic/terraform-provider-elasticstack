// Licensed to Elasticsearch B.V. under one or more contributor
// license agreements. See the NOTICE file distributed with
// this work for additional information regarding copyright
// ownership. Elasticsearch B.V. licenses this file to you under
// the Apache License, Version 2.0 (the "License"); you may
// not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package fleet

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

type redirectRoundTripper func(*http.Request) (*http.Response, error)

func (f redirectRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClient_CustomHeadersRejectCrossOriginRedirect(t *testing.T) {
	var destinationRequests atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, strings.Replace(server.URL, "127.0.0.1", "localhost", 1)+"/redirected", http.StatusFound)
		case "/redirected":
			destinationRequests.Add(1)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(Config{URL: server.URL, Headers: map[string]string{"cf-access-token": "xyz"}})
	require.NoError(t, err)

	response, err := client.HTTP.Get(server.URL + "/start")
	if response != nil {
		t.Cleanup(func() { _ = response.Body.Close() })
	}
	require.ErrorContains(t, err, "refusing to forward custom headers")
	require.Zero(t, destinationRequests.Load())
}

func TestClient_CustomHeadersRejectSchemeChangeRedirect(t *testing.T) {
	var destinationRequests atomic.Int32
	client, err := NewClient(Config{URL: "http://kibana.example.com", Headers: map[string]string{"cf-access-token": "xyz"}})
	require.NoError(t, err)
	client.HTTP.Transport = redirectRoundTripper(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/redirected" {
			destinationRequests.Add(1)
			return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody, Header: make(http.Header), Request: req}, nil
		}
		return &http.Response{
			StatusCode: http.StatusFound,
			Body:       io.NopCloser(strings.NewReader("redirecting")),
			Header:     http.Header{"Location": []string{"https://kibana.example.com/redirected"}},
			Request:    req,
		}, nil
	})

	response, err := client.HTTP.Get("http://kibana.example.com/start")
	if response != nil {
		t.Cleanup(func() { _ = response.Body.Close() })
	}
	require.ErrorContains(t, err, "refusing to forward custom headers")
	require.Zero(t, destinationRequests.Load())
}

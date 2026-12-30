// Licensed to the Apache Software Foundation (ASF) under one
// or more contributor license agreements.  See the NOTICE file
// distributed with this work for additional information
// regarding copyright ownership.  The ASF licenses this file
// to you under the Apache License, Version 2.0 (the
// "License"); you may not use this file except in compliance
// with the License.  You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/apache/cloudstack-cloudmonkey/config"
)

type twoFactorCall struct {
	method string
	query  string
	code   string
	signed bool
}

// newTwoFactorTestServer refuses requests without the 2FA code 123456
func newTwoFactorTestServer(t *testing.T) (*httptest.Server, *[]twoFactorCall) {
	t.Helper()
	calls := &[]twoFactorCall{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req.ParseForm()
		code := req.Form.Get("codefor2fa")
		*calls = append(*calls, twoFactorCall{
			method: req.Method,
			query:  req.URL.RawQuery,
			code:   code,
			signed: identifySignatureAlgorithm(req.Form) == config.SignatureAlgorithmHmacSHA512,
		})
		if code != "123456" {
			w.WriteHeader(512)
			fmt.Fprint(w, `{"registeruserkeysresponse":{"errorcode":512,"cserrorcode":9999,"errortext":"2FA code required"}}`)
			return
		}
		fmt.Fprint(w, successResponse("registerUserKeys"))
	}))
	t.Cleanup(server.Close)
	return server, calls
}

func runRegisterUserKeys(t *testing.T, serverURL string, hasShell bool, input string, args ...string) error {
	t.Helper()
	stdin, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	writer.WriteString(input)
	writer.Close()
	original := os.Stdin
	os.Stdin = stdin
	defer func() {
		os.Stdin = original
		stdin.Close()
	}()

	r := newTestRequest(t, serverURL, config.SignatureAlgorithmHmacSHA512)
	r.Config.Core.PostRequest = false
	r.Config.HasShell = hasShell
	r.Args = append([]string{"registerUserKeys", "id=1"}, args...)
	return GetAPIHandler().Handle(r)
}

func checkTwoFactorCalls(t *testing.T, calls []twoFactorCall, methods ...string) {
	t.Helper()
	if len(calls) != len(methods) {
		t.Fatalf("expected %d calls, got %+v", len(methods), calls)
	}
	for i, call := range calls {
		if call.method != methods[i] || !call.signed {
			t.Fatalf("unexpected call %d: %+v", i, call)
		}
		if call.method == http.MethodPost && call.query != "" {
			t.Fatalf("POST call must not have a query string: %s", call.query)
		}
	}
}

func TestTwoFactorCodeIsPromptedInShellAndSentByPost(t *testing.T) {
	server, calls := newTwoFactorTestServer(t)
	if err := runRegisterUserKeys(t, server.URL, true, "123456\n"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	checkTwoFactorCalls(t, *calls, http.MethodGet, http.MethodPost)
}

func TestTwoFactorCodeIsPromptedOnlyOnce(t *testing.T) {
	server, calls := newTwoFactorTestServer(t)
	if err := runRegisterUserKeys(t, server.URL, true, "000000\n123456\n"); !isTwoFactorCodeRequired(err) {
		t.Fatalf("expected a 2FA error, got %v", err)
	}
	checkTwoFactorCalls(t, *calls, http.MethodGet, http.MethodPost)
}

func TestEmptyTwoFactorCodeIsNotSent(t *testing.T) {
	server, calls := newTwoFactorTestServer(t)
	if err := runRegisterUserKeys(t, server.URL, true, "\n"); !isTwoFactorCodeRequired(err) {
		t.Fatalf("expected a 2FA error, got %v", err)
	}
	checkTwoFactorCalls(t, *calls, http.MethodGet)
}

func TestTwoFactorCodeIsNotPromptedOutsideShell(t *testing.T) {
	server, calls := newTwoFactorTestServer(t)
	if err := runRegisterUserKeys(t, server.URL, false, "123456\n"); !isTwoFactorCodeRequired(err) {
		t.Fatalf("expected a 2FA error, got %v", err)
	}
	checkTwoFactorCalls(t, *calls, http.MethodGet)
}

func TestTwoFactorCodeArgument(t *testing.T) {
	server, calls := newTwoFactorTestServer(t)
	if err := runRegisterUserKeys(t, server.URL, false, "", "codefor2fa=123456"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	// A wrong code given by the user is not followed by a prompt
	if err := runRegisterUserKeys(t, server.URL, true, "123456\n", "codefor2fa=000000"); !isTwoFactorCodeRequired(err) {
		t.Fatalf("expected a 2FA error, got %v", err)
	}
	checkTwoFactorCalls(t, *calls, http.MethodPost, http.MethodPost)
}

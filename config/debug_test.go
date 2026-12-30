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

package config

import (
	"fmt"
	"net/url"
	"testing"
)

func TestMaskTwoFactorCode(t *testing.T) {
	for message, expected := range map[string]string{
		"http://localhost/client/api?codefor2fa=123456&command=registerUserKeys":  "http://localhost/client/api?codefor2fa=***&command=registerUserKeys",
		"register, userkeys, codeFor2FA=123456, id=1":                             "register, userkeys, codeFor2FA=***, id=1",
		fmt.Sprint(url.Values{"codefor2fa": {"123456"}, "command": {"validate"}}): "map[codefor2fa:[***] command:[validate]]",
		"please provide it using the codefor2fa parameter":                        "please provide it using the codefor2fa parameter",
	} {
		if actual := maskTwoFactorCode(message); actual != expected {
			t.Errorf("expected %q, got %q", expected, actual)
		}
	}
}

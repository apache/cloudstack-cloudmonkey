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
	"encoding/json"
	"testing"

	"github.com/apache/cloudstack-cloudmonkey/config"
)

func TestProfilesResponse(t *testing.T) {
	resp := profilesResponse([]config.ProfileSummary{
		{Name: "localcloud", URL: "http://localhost:8080/client/api", Active: true},
		{Name: "prod", URL: "https://cloud.example.com/client/api"},
	})
	if resp["count"] != 2 {
		t.Fatalf("count = %v, want 2", resp["count"])
	}
	items, ok := resp["profile"].([]interface{})
	if !ok || len(items) != 2 {
		t.Fatalf("profile = %#v, want 2 items", resp["profile"])
	}
	first := items[0].(map[string]interface{})
	if first["name"] != "localcloud" || first["active"] != true {
		t.Fatalf("first profile = %#v", first)
	}
	if _, err := json.Marshal(resp); err != nil {
		t.Fatalf("response does not marshal to JSON: %v", err)
	}
	for _, item := range items {
		row := item.(map[string]interface{})
		if len(row) != 3 {
			t.Fatalf("profile row has unexpected fields: %#v", row)
		}
	}
}

func TestProfilesResponseEmpty(t *testing.T) {
	resp := profilesResponse(nil)
	if resp["count"] != 0 {
		t.Fatalf("count = %v, want 0", resp["count"])
	}
	if items, ok := resp["profile"].([]interface{}); !ok || len(items) != 0 {
		t.Fatalf("profile = %#v, want empty list", resp["profile"])
	}
}

func TestShowAndSwitchCommandsRegistered(t *testing.T) {
	show := FindCommand("show")
	if show == nil {
		t.Fatal("show command not registered")
	}
	if _, ok := show.SubCommands["profiles"]; !ok {
		t.Fatal("show command has no profiles sub-command")
	}
	if FindCommand("switch") == nil {
		t.Fatal("switch command not registered")
	}
}

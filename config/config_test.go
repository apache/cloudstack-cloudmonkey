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
	"path/filepath"
	"strings"
	"testing"

	ini "gopkg.in/ini.v1"
)

func testCore() *Core {
	return &Core{
		Prompt:       "cmk",
		AsyncBlock:   true,
		Timeout:      1800,
		Output:       JSON,
		VerifyCert:   true,
		ProfileName:  "localcloud",
		AutoComplete: true,
		PostRequest:  true,
	}
}

func TestDefaultProfileSignatureAlgorithmAuto(t *testing.T) {
	profile := defaultProfile()
	if profile.SignatureAlgorithm != SignatureAlgorithmAuto {
		t.Fatalf("default signature algorithm = %q, want %q", profile.SignatureAlgorithm, SignatureAlgorithmAuto)
	}
}

func TestNormalizeSignatureAlgorithmCanonicalizesInput(t *testing.T) {
	tests := map[string]string{
		"":            SignatureAlgorithmAuto,
		" AUTO ":      SignatureAlgorithmAuto,
		"hmacsha1":    SignatureAlgorithmHmacSHA1,
		"HMACSHA512":  SignatureAlgorithmHmacSHA512,
		"HmacSHA512":  SignatureAlgorithmHmacSHA512,
		" HmacSHA1  ": SignatureAlgorithmHmacSHA1,
	}

	for input, want := range tests {
		got, err := NormalizeSignatureAlgorithm(input)
		if err != nil {
			t.Fatalf("NormalizeSignatureAlgorithm(%q) returned error: %v", input, err)
		}
		if got != want {
			t.Fatalf("NormalizeSignatureAlgorithm(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSaveConfigMigratesMissingSignatureAlgorithmToAuto(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config")
	conf := ini.Empty()
	conf.Section(ini.DEFAULT_SECTION).ReflectFrom(testCore())
	conf.Section("localcloud").ReflectFrom(&ServerProfile{
		URL:       DefaultACSAPIEndpoint,
		Username:  "admin",
		Password:  "password",
		Domain:    "/",
		APIKey:    "api-key",
		SecretKey: "secret-key",
	})
	conf.Section("localcloud").DeleteKey("signaturealgorithm")
	if err := conf.SaveTo(configFile); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{
		Dir:         dir,
		ConfigFile:  configFile,
		HistoryFile: filepath.Join(dir, "history"),
		Core:        testCore(),
	}
	saveConfig(cfg)

	updated := readConfig(cfg)
	got := updated.Section("localcloud").Key("signaturealgorithm").String()
	if got != SignatureAlgorithmAuto {
		t.Fatalf("persisted signaturealgorithm = %q, want %q", got, SignatureAlgorithmAuto)
	}
	if cfg.ActiveProfile.SignatureAlgorithm != SignatureAlgorithmAuto {
		t.Fatalf("active profile signature algorithm = %q, want %q", cfg.ActiveProfile.SignatureAlgorithm, SignatureAlgorithmAuto)
	}
}

func TestPromptAddsFIPSIndicatorForHmacSHA512(t *testing.T) {
	cfg := &Config{
		Core: testCore(),
		ActiveProfile: &ServerProfile{
			SignatureAlgorithm: SignatureAlgorithmHmacSHA512,
		},
	}

	if got := cfg.GetPrompt(); !strings.Contains(got, "(localcloud-fips)") {
		t.Fatalf("prompt = %q, want FIPS profile indicator", got)
	}
}

func TestListProfilesMarksActiveAndOmitsCredentials(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config")
	conf := ini.Empty()
	conf.Section(ini.DEFAULT_SECTION).ReflectFrom(testCore())
	conf.Section("localcloud").ReflectFrom(&ServerProfile{
		URL:       DefaultACSAPIEndpoint,
		Username:  "admin",
		Password:  "password",
		APIKey:    "api-key",
		SecretKey: "secret-key",
	})
	conf.Section("prod").ReflectFrom(&ServerProfile{
		URL:       "https://user:hunter2@cloud.example.com/client/api",
		APIKey:    "prod-api-key",
		SecretKey: "prod-secret-key",
	})
	if err := conf.SaveTo(configFile); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{ConfigFile: configFile, Core: testCore()}
	got := cfg.ListProfiles()
	want := []ProfileSummary{
		{Name: "localcloud", URL: DefaultACSAPIEndpoint, Active: true},
		{Name: "prod", URL: "https://cloud.example.com/client/api", Active: false},
	}
	if len(got) != len(want) {
		t.Fatalf("ListProfiles() returned %d profiles, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ListProfiles()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	for _, p := range got {
		for _, secret := range []string{"password", "hunter2", "api-key", "secret-key"} {
			if strings.Contains(p.URL, secret) {
				t.Fatalf("profile %q leaks %q in URL %q", p.Name, secret, p.URL)
			}
		}
	}
}

func TestListProfilesNoActiveMatch(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config")
	conf := ini.Empty()
	core := testCore()
	core.ProfileName = "missing"
	conf.Section(ini.DEFAULT_SECTION).ReflectFrom(core)
	conf.Section("localcloud").ReflectFrom(&ServerProfile{URL: DefaultACSAPIEndpoint})
	if err := conf.SaveTo(configFile); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{ConfigFile: configFile, Core: core}
	for _, p := range cfg.ListProfiles() {
		if p.Active {
			t.Fatalf("profile %q marked active, but active profile is %q", p.Name, core.ProfileName)
		}
	}
}

func TestLoadProfileResetsCredentialsSupplied(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config")
	conf := ini.Empty()
	conf.Section(ini.DEFAULT_SECTION).ReflectFrom(testCore())
	conf.Section("passwordprofile").ReflectFrom(&ServerProfile{
		URL:      DefaultACSAPIEndpoint,
		Username: "admin",
		Password: "secret",
		Domain:   "/",
	})
	if err := conf.SaveTo(configFile); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{
		Dir:                 dir,
		ConfigFile:          configFile,
		HistoryFile:         filepath.Join(dir, "history"),
		Core:                testCore(),
		CredentialsSupplied: true,
	}

	// Failed profile load must not clear CredentialsSupplied.
	if err := cfg.LoadProfile("nonexistent", false); err == nil {
		t.Fatal("expected error loading nonexistent profile, got nil")
	}
	if !cfg.CredentialsSupplied {
		t.Fatal("CredentialsSupplied was cleared on failed LoadProfile")
	}

	// Successful profile load resets CredentialsSupplied so the loaded profile's
	// authentication settings take effect (e.g. interactive `switch profile`).
	if err := cfg.LoadProfile("passwordprofile", false); err != nil {
		t.Fatalf("LoadProfile(passwordprofile) returned error: %v", err)
	}
	if cfg.CredentialsSupplied {
		t.Fatal("CredentialsSupplied = true after LoadProfile, want false")
	}
	if cfg.Core.ProfileName != "passwordprofile" {
		t.Fatalf("ProfileName = %q, want %q", cfg.Core.ProfileName, "passwordprofile")
	}
}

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
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/gofrs/flock"
	homedir "github.com/mitchellh/go-homedir"
	ini "gopkg.in/ini.v1"
)

// Output formats
const (
	COLUMN  = "column"
	CSV     = "csv"
	JSON    = "json"
	TABLE   = "table"
	TEXT    = "text"
	DEFAULT = "default"
)

var nonEmptyConfigKeys = map[string]bool{
	"output":  true,
	"timeout": true,
	"profile": true,
	"url":     true,
}

// DefaultACSAPIEndpoint is the default API endpoint for CloudStack.
const DefaultACSAPIEndpoint = "http://localhost:8080/client/api"

// Supported API request signature algorithms.
const (
	SignatureAlgorithmAuto       = "auto"
	SignatureAlgorithmHmacSHA1   = "HmacSHA1"
	SignatureAlgorithmHmacSHA512 = "HmacSHA512"
)

// Environment variables that mirror CLI flags; flags take precedence.
const (
	// ConfigFileEnvVar sets the config file path when -c is not passed
	ConfigFileEnvVar = "CMK_CONFIG"
	// ProfileEnvVar sets the server profile when -p is not passed
	ProfileEnvVar = "CMK_PROFILE"
	// URLEnvVar sets CloudStack's API endpoint URL when -u is not passed
	URLEnvVar = "CMK_URL"
	// APIKeyEnvVar sets CloudStack user's API key when -k is not passed
	APIKeyEnvVar = "CMK_API_KEY"
	// SecretKeyEnvVar sets CloudStack user's secret key when -s is not passed
	SecretKeyEnvVar = "CMK_SECRET_KEY"
	// OutputEnvVar sets the API response output format when -o is not passed
	OutputEnvVar = "CMK_OUTPUT"
	// DebugEnvVar enables debug mode when set to a boolean true value
	// (e.g. true or 1) and -d is not passed
	DebugEnvVar = "CMK_DEBUG"
)

// ServerProfile describes a management server
type ServerProfile struct {
	URL                string       `ini:"url"`
	Username           string       `ini:"username"`
	Password           string       `ini:"password"`
	Domain             string       `ini:"domain"`
	APIKey             string       `ini:"apikey"`
	SecretKey          string       `ini:"secretkey"`
	SignatureAlgorithm string       `ini:"signaturealgorithm"`
	Client             *http.Client `ini:"-"`
}

// Core block describes common options for the CLI
type Core struct {
	Prompt       string `ini:"prompt"`
	AsyncBlock   bool   `ini:"asyncblock"`
	Timeout      int    `ini:"timeout"`
	Output       string `ini:"output"`
	VerifyCert   bool   `ini:"verifycert"`
	ProfileName  string `ini:"profile"`
	AutoComplete bool   `ini:"autocomplete"`
	PostRequest  bool   `ini:"postrequest"`
}

// Config describes CLI config file and default options
type Config struct {
	Dir                 string
	ConfigFile          string
	HistoryFile         string
	LogFile             string
	HasShell            bool
	CredentialsSupplied bool
	Core                *Core
	ActiveProfile       *ServerProfile
	Context             *context.Context
	Cancel              context.CancelFunc
	C                   chan bool
	activeSpinners      []*spinner.Spinner
}

// GetOutputFormats returns the supported output formats.
func GetOutputFormats() []string {
	return []string{"column", "csv", "json", "table", "text", "default"}
}

// GetSignatureAlgorithms returns the supported API request signature algorithms.
func GetSignatureAlgorithms() []string {
	return []string{SignatureAlgorithmAuto, SignatureAlgorithmHmacSHA1, SignatureAlgorithmHmacSHA512}
}

// NormalizeSignatureAlgorithm returns a canonical signature algorithm name.
func NormalizeSignatureAlgorithm(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", SignatureAlgorithmAuto:
		return SignatureAlgorithmAuto, nil
	case strings.ToLower(SignatureAlgorithmHmacSHA1):
		return SignatureAlgorithmHmacSHA1, nil
	case strings.ToLower(SignatureAlgorithmHmacSHA512):
		return SignatureAlgorithmHmacSHA512, nil
	default:
		return "", errors.New("unsupported signature algorithm")
	}
}

func normalizeProfile(profile *ServerProfile) {
	if profile == nil {
		return
	}
	signatureAlgorithm, err := NormalizeSignatureAlgorithm(profile.SignatureAlgorithm)
	if err != nil {
		signatureAlgorithm = SignatureAlgorithmAuto
	}
	profile.SignatureAlgorithm = signatureAlgorithm
}

// CheckIfValuePresent checks if an element is present in the dataset.
func CheckIfValuePresent(dataset []string, element string) bool {
	for _, arg := range dataset {
		if arg == element {
			return true
		}
	}
	return false
}

// CacheFile returns the path to the cache file for a server profile
func (c Config) CacheFile() string {
	cacheDir := path.Join(c.Dir, "profiles")
	cacheFileName := "cache"
	if c.Core != nil && len(c.Core.ProfileName) > 0 {
		cacheFileName = c.Core.ProfileName + ".cache"
	}
	checkAndCreateDir(cacheDir)
	return path.Join(cacheDir, cacheFileName)
}

func hasAccess(path string) bool {
	status := true
	file, err := os.Open(path)
	if err != nil {
		status = false
	}
	file.Close()
	return status
}

func checkAndCreateDir(path string) string {
	if fileInfo, err := os.Stat(path); os.IsNotExist(err) || !fileInfo.IsDir() {
		err := os.Mkdir(path, 0700)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	isAccsessible := hasAccess(path)
	if !isAccsessible {
		fmt.Println("User isn't authorized to access the config file")
		os.Exit(1)
	}
	return path
}

func getDefaultConfigDir() string {
	home, err := homedir.Dir()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	return checkAndCreateDir(path.Join(home, ".cmk"))
}

func defaultCoreConfig() Core {
	return Core{
		Prompt:       "🐱",
		AsyncBlock:   true,
		Timeout:      1800,
		Output:       JSON,
		VerifyCert:   true,
		ProfileName:  "localcloud",
		AutoComplete: true,
		PostRequest:  true,
	}
}

func defaultProfile() ServerProfile {
	return ServerProfile{
		URL:                DefaultACSAPIEndpoint,
		Username:           "admin",
		Password:           "password",
		Domain:             "/",
		APIKey:             "",
		SecretKey:          "",
		SignatureAlgorithm: SignatureAlgorithmAuto,
	}
}

func defaultConfig() *Config {
	configDir := getDefaultConfigDir()
	defaultCoreConfig := defaultCoreConfig()
	defaultProfile := defaultProfile()
	return &Config{
		Dir:           configDir,
		ConfigFile:    path.Join(configDir, "config"),
		HistoryFile:   path.Join(configDir, "history"),
		LogFile:       path.Join(configDir, "log"),
		HasShell:      false,
		Core:          &defaultCoreConfig,
		ActiveProfile: &defaultProfile,
	}
}

var profiles []string

// GetProfiles returns list of available profiles
func GetProfiles() []string {
	return profiles
}

// ProfileSummary describes a configured profile without its credentials
type ProfileSummary struct {
	Name   string
	URL    string
	Active bool
}

// redactURL drops any user info (user:password@) from a profile URL
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	return u.String()
}

// ListProfiles returns the profiles in the config file, in file order,
// with the active profile marked. Credentials are never included.
func (c *Config) ListProfiles() []ProfileSummary {
	conf := readConfig(c)
	activeProfile := ""
	if c.Core != nil {
		activeProfile = c.Core.ProfileName
	}
	var summaries []ProfileSummary
	for _, section := range conf.Sections() {
		if section.Name() == ini.DEFAULT_SECTION {
			continue
		}
		summaries = append(summaries, ProfileSummary{
			Name:   section.Name(),
			URL:    redactURL(section.Key("url").String()),
			Active: section.Name() == activeProfile,
		})
	}
	return summaries
}

// SetupContext initializes the context and signal handling for the config.
func SetupContext(cfg *Config) {
	cfg.C = make(chan bool)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	ctx, cancel := context.WithCancel(context.Background())
	cfg.Context = &ctx
	cfg.Cancel = cancel
	go func() {
		<-signals
		cfg.Cancel()
		cfg.C <- true
	}()
}

func newHTTPClient(cfg *Config) *http.Client {
	SetupContext(cfg)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		Transport: &http.Transport{
			Proxy:           http.ProxyFromEnvironment,
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !cfg.Core.VerifyCert},
		},
	}
	client.Timeout = time.Duration(time.Duration(cfg.Core.Timeout) * time.Second)
	return client
}

func setActiveProfile(cfg *Config, profile *ServerProfile) {
	normalizeProfile(profile)
	cfg.ActiveProfile = profile
	cfg.ActiveProfile.Client = newHTTPClient(cfg)
}

func reloadConfig(cfg *Config, loadCache bool) *Config {
	fileLock := flock.New(path.Join(getDefaultConfigDir(), "lock"))
	err := fileLock.Lock()
	if err != nil {
		fmt.Println("Failed to grab config file lock, please try again")
		return cfg
	}
	cfg = saveConfig(cfg)
	fileLock.Unlock()
	if loadCache {
		LoadCache(cfg)
	}
	return cfg
}

func readConfig(cfg *Config) *ini.File {
	conf, err := ini.LoadSources(ini.LoadOptions{
		IgnoreInlineComment: true,
	}, cfg.ConfigFile)

	if err != nil {
		fmt.Printf("Fail to read config file: %v", err)
		os.Exit(1)
	}
	return conf
}

func saveConfig(cfg *Config) *Config {
	if _, err := os.Stat(cfg.Dir); err != nil {
		os.Mkdir(cfg.Dir, 0700)
	}

	// Save on missing config
	if _, err := os.Stat(cfg.ConfigFile); err != nil {
		defaultCoreConfig := defaultCoreConfig()
		defaultProfile := defaultProfile()
		conf := ini.Empty()
		conf.Section(ini.DEFAULT_SECTION).ReflectFrom(&defaultCoreConfig)
		conf.Section(defaultCoreConfig.ProfileName).ReflectFrom(&defaultProfile)
		conf.SaveTo(cfg.ConfigFile)
	}
	makeFileUserPrivate(cfg.ConfigFile)

	conf := readConfig(cfg)

	core, err := conf.GetSection(ini.DEFAULT_SECTION)
	if core == nil || err != nil {
		defaultCore := defaultCoreConfig()
		section, _ := conf.NewSection(ini.DEFAULT_SECTION)
		section.ReflectFrom(&defaultCore)
		cfg.Core = &defaultCore
	} else {
		// Write
		if cfg.Core != nil {
			conf.Section(ini.DEFAULT_SECTION).ReflectFrom(&cfg.Core)
		}
		// Update
		core := new(Core)
		conf.Section(ini.DEFAULT_SECTION).MapTo(core)
		if !conf.Section(ini.DEFAULT_SECTION).HasKey("autocomplete") {
			core.AutoComplete = true
			core.Output = JSON
		}
		if !conf.Section(ini.DEFAULT_SECTION).HasKey("postrequest") {
			core.PostRequest = true
		}
		cfg.Core = core
	}

	profile, err := conf.GetSection(cfg.Core.ProfileName)
	if profile == nil {
		activeProfile := defaultProfile()
		section, _ := conf.NewSection(cfg.Core.ProfileName)
		section.ReflectFrom(&activeProfile)
		setActiveProfile(cfg, &activeProfile)
	} else {
		// Write
		if cfg.ActiveProfile != nil {
			conf.Section(cfg.Core.ProfileName).ReflectFrom(&cfg.ActiveProfile)
		}
		// Update
		profile := new(ServerProfile)
		conf.Section(cfg.Core.ProfileName).MapTo(profile)
		setActiveProfile(cfg, profile)
	}
	for _, section := range conf.Sections() {
		if section.Name() == ini.DEFAULT_SECTION {
			continue
		}
		signatureAlgorithm, err := NormalizeSignatureAlgorithm(section.Key("signaturealgorithm").String())
		if err != nil {
			signatureAlgorithm = SignatureAlgorithmAuto
		}
		section.Key("signaturealgorithm").SetValue(signatureAlgorithm)
		if section.Name() == cfg.Core.ProfileName && cfg.ActiveProfile != nil {
			cfg.ActiveProfile.SignatureAlgorithm = signatureAlgorithm
		}
	}
	// Save
	conf.SaveTo(cfg.ConfigFile)

	// Update available profiles list
	profiles = []string{}
	for _, profile := range conf.Sections() {
		if profile.Name() == ini.DEFAULT_SECTION {
			continue
		}
		profiles = append(profiles, profile.Name())
	}

	if cfg.HistoryFile != "" {
		makeFileUserPrivate(cfg.HistoryFile)
	}

	return cfg
}

// LoadProfile loads an existing profile
func (c *Config) LoadProfile(name string, isExit bool) error {
	Debug("Trying to load profile: " + name)
	conf := readConfig(c)
	section, err := conf.GetSection(name)
	if err != nil || section == nil {
		if isExit {
			fmt.Printf("Unable to load profile '%s': %v", name, err)
			os.Exit(1)
		}
		return err
	}
	profile := new(ServerProfile)
	conf.Section(name).MapTo(profile)
	setActiveProfile(c, profile)
	c.Core.ProfileName = name
	c.CredentialsSupplied = false
	return nil
}

// UpdateConfig updates and saves config
func (c *Config) UpdateConfig(key string, value string, update bool) {
	if nonEmptyConfigKeys[key] && value == "" {
		fmt.Printf("Error: value for '%s' must not be empty\n", key)
		return
	}
	switch key {
	case "prompt":
		c.Core.Prompt = value
	case "asyncblock":
		c.Core.AsyncBlock = value == "true"
	case "display":
		fallthrough
	case "output":
		c.Core.Output = value
	case "timeout":
		intValue, err := strconv.Atoi(value)
		if err != nil {
			fmt.Println("Error caught while setting timeout:", err)
			return
		}
		c.Core.Timeout = intValue
	case "profile":
		c.Core.ProfileName = value
		c.ActiveProfile = nil
		c.CredentialsSupplied = false
	case "url":
		c.ActiveProfile.URL = value
	case "username":
		c.ActiveProfile.Username = value
		c.CredentialsSupplied = false
	case "password":
		c.ActiveProfile.Password = value
		c.CredentialsSupplied = false
	case "domain":
		c.ActiveProfile.Domain = value
	case "apikey":
		c.ActiveProfile.APIKey = value
	case "secretkey":
		c.ActiveProfile.SecretKey = value
	case "signaturealgorithm":
		signatureAlgorithm, err := NormalizeSignatureAlgorithm(value)
		if err != nil {
			fmt.Println("Invalid value set for signaturealgorithm. Supported values: " + strings.Join(GetSignatureAlgorithms(), ", "))
			return
		}
		c.ActiveProfile.SignatureAlgorithm = signatureAlgorithm
	case "verifycert":
		c.Core.VerifyCert = value == "true"
	case "debug":
		if value == "true" || value == "on" {
			EnableDebugging()
		} else {
			DisableDebugging()
		}
	case "autocomplete":
		c.Core.AutoComplete = value == "true"
	case "postrequest":
		c.Core.PostRequest = value == "true"
	default:
		fmt.Println("Invalid option provided:", key)
		return
	}

	Debug("UpdateConfig key:", key, " value:", value, " update:", update)

	if update {
		reloadConfig(c, true)
	}
}

func makeFileUserPrivate(filePath string) {
	if fi, err := os.Stat(filePath); err == nil && fi.Mode().IsRegular() {
		if err := os.Chmod(filePath, 0600); err != nil {
			fmt.Printf("Failed to set permissions on %s: %v\n", filePath, err)
		}
	}
}

// NewConfig creates or reload config and loads API cache
func NewConfig(configFilePath *string) *Config {
	defaultConf := defaultConfig()
	defaultConf.Core = nil
	defaultConf.ActiveProfile = nil
	if *configFilePath != "" {
		defaultConf.ConfigFile, _ = filepath.Abs(*configFilePath)
		if _, err := os.Stat(defaultConf.ConfigFile); os.IsNotExist(err) {
			fmt.Printf("Config file '%s' doesn't exist.\n", defaultConf.ConfigFile)
			os.Exit(1)
		}
	}
	cfg := reloadConfig(defaultConf, false)
	return cfg
}

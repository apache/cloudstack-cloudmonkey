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
	"reflect"

	"github.com/apache/cloudstack-cloudmonkey/config"
)

// profilesResponse builds a response map of the configured profiles,
// suitable for printResult. Credentials are never included.
func profilesResponse(summaries []config.ProfileSummary) map[string]interface{} {
	items := []interface{}{}
	for _, p := range summaries {
		items = append(items, map[string]interface{}{
			"name":   p.Name,
			"url":    p.URL,
			"active": p.Active,
		})
	}
	return map[string]interface{}{
		"count":   len(summaries),
		"profile": items,
	}
}

func printProfiles(r *Request) {
	printResult(r.Config.Core.Output, profilesResponse(r.Config.ListProfiles()), nil, nil)
}

func init() {
	AddCommand(&Command{
		Name: "show",
		Help: "Shows local cloudmonkey settings, such as the configured profiles",
		SubCommands: map[string][]string{
			"profiles": {},
		},
		Handle: func(r *Request) error {
			if len(r.Args) < 1 || r.Args[len(r.Args)-1] == "-h" {
				fmt.Println("Usage: show <subcommand>. Supported sub-commands: ", reflect.ValueOf(r.Command.SubCommands).MapKeys())
				return nil
			}
			switch r.Args[0] {
			case "profiles":
				printProfiles(r)
				return nil
			}
			return fmt.Errorf("Invalid sub-command for show: %s. Supported sub-commands: %v", r.Args[0], reflect.ValueOf(r.Command.SubCommands).MapKeys())
		},
	})
}

/*
Copyright 2026 The AlaudaDevops Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package config

import "testing"

func TestJiraEpicBoardID(t *testing.T) {
	tests := []struct {
		name    string
		boards  string
		project string
		want    int
	}{
		{"empty config", "", "AGENT", 0},
		{"single pair", "AGENT=1399", "AGENT", 1399},
		{"case-insensitive key (viper lowercases)", "agent=1399", "AGENT", 1399},
		{"several pairs with spaces", "DEVOPS=12, AGENT = 1399", "AGENT", 1399},
		{"project not listed", "DEVOPS=12", "AGENT", 0},
		{"malformed pairs are skipped", "AGENT, AGENT=abc, AGENT=-3, AGENT=7", "AGENT", 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Jira{EpicBoards: tt.boards}).EpicBoardID(tt.project); got != tt.want {
				t.Errorf("EpicBoardID(%q) with %q = %d, want %d", tt.project, tt.boards, got, tt.want)
			}
		})
	}
}

func TestLoadEpicBoardDefaultsAndEnv(t *testing.T) {
	t.Setenv("JIRA_EPIC_BOARDS", "AGENT=1399")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Jira.EpicBoardID("AGENT"); got != 1399 {
		t.Errorf("EpicBoardID from env = %d", got)
	}
	if cfg.Jira.EpicLinkField != "customfield_10002" || cfg.Jira.EpicProgressField != "customfield_15400" {
		t.Errorf("field defaults = %q %q", cfg.Jira.EpicLinkField, cfg.Jira.EpicProgressField)
	}
	if cfg.Jira.EpicBoardDoneDays != 90 {
		t.Errorf("EpicBoardDoneDays default = %d", cfg.Jira.EpicBoardDoneDays)
	}
}

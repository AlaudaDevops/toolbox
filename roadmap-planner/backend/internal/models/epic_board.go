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

package models

// EpicBoard is the read-only "epic kanban" view: epics laid out in columns
// by epic status (mirroring a Jira Kanban board's column config), each epic
// carrying the issues linked to it through Epic Link so the UI can expand
// a card in place.
type EpicBoard struct {
	Project string `json:"project"`
	// BoardID is the Jira board whose column config was used; 0 means the
	// columns were derived from the project's Epic workflow.
	BoardID     int                  `json:"board_id"`
	BoardName   string               `json:"board_name,omitempty"`
	Columns     []EpicBoardColumn    `json:"columns"`
	Pillars     []EpicBoardPillar    `json:"pillars"`
	Milestones  []EpicBoardMilestone `json:"milestones"`
	FixVersions []string             `json:"fix_versions"`
	Epics       []EpicBoardEpic      `json:"epics"`
}

// EpicBoardColumn is one board column and the epic statuses mapped to it.
type EpicBoardColumn struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	StatusIDs []string `json:"status_ids"`
	Statuses  []string `json:"statuses"`
}

// EpicBoardPillar is a pillar reference used for filtering.
type EpicBoardPillar struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// EpicBoardMilestone is a milestone reference used for filtering and for
// labelling epic cards.
type EpicBoardMilestone struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Name      string `json:"name"`
	Quarter   string `json:"quarter"`
	PillarKey string `json:"pillar_key"`
	Status    string `json:"status"`
	// Closed is true when the milestone itself is resolved (Done,
	// Cancelled, Duplicate...). Epics can still point at closed milestones.
	Closed bool `json:"closed"`
}

// EpicBoardEpic is one epic card.
type EpicBoardEpic struct {
	ID             string   `json:"id"`
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Status         string   `json:"status"`
	StatusID       string   `json:"status_id"`
	StatusCategory string   `json:"status_category"` // new | indeterminate | done
	ColumnID       string   `json:"column_id"`       // "" when no column maps the status
	Priority       string   `json:"priority"`
	Assignee       *User    `json:"assignee,omitempty"`
	FixVersions    []string `json:"fix_versions"`
	MilestoneKeys  []string `json:"milestone_keys"`
	PillarKeys     []string `json:"pillar_keys"`
	// ProgressText is the raw "Epic progress" script field, kept so the UI
	// (and reviewers) can compare it with the computed Progress.
	ProgressText string           `json:"progress_text,omitempty"`
	Progress     EpicProgress     `json:"progress"`
	Issues       []EpicBoardIssue `json:"issues"`
}

// EpicProgress counts an epic's child issues by status category.
// Cancelled issues are counted separately and excluded from Total.
type EpicProgress struct {
	Done       int `json:"done"`
	InProgress int `json:"in_progress"`
	ToDo       int `json:"todo"`
	Cancelled  int `json:"cancelled"`
	Total      int `json:"total"`
}

// EpicBoardIssue is one child issue shown when an epic card is expanded.
type EpicBoardIssue struct {
	ID             string `json:"id"`
	Key            string `json:"key"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	StatusCategory string `json:"status_category"`
	Priority       string `json:"priority"`
	Assignee       *User  `json:"assignee,omitempty"`
}

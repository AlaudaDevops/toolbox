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

package jira

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/models"
)

// fakeJira serves the handful of read-only endpoints GetEpicBoard uses and
// records every request so tests can assert it never writes.
type fakeJira struct {
	t        *testing.T
	mu       sync.Mutex
	methods  []string
	searches []string
	// pageSize forces pagination of search results.
	pageSize int
}

func (f *fakeJira) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.methods = append(f.methods, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rest/api/2/project/AGENT/statuses":
			_, _ = w.Write([]byte(fakeStatuses))
		case "/rest/agile/1.0/board/1399/configuration":
			_, _ = w.Write([]byte(fakeBoardConfig))
		case "/rest/api/2/project/AGENT":
			_, _ = w.Write([]byte(`{"id":"1","key":"AGENT","name":"Agent Platform","versions":[{"id":"1","name":"AGP-v0.1.0"},{"id":"2","name":"AGP-v0.2.0"}]}`))
		case "/rest/api/2/search":
			jql := r.URL.Query().Get("jql")
			f.mu.Lock()
			f.searches = append(f.searches, jql)
			f.mu.Unlock()
			var issues []json.RawMessage
			switch {
			case strings.Contains(jql, "issuetype in (Pillar, Milestone)"):
				issues = fakePillarsAndMilestones
			case strings.Contains(jql, "issuetype = Epic"):
				issues = fakeEpics
			case strings.Contains(jql, `"Epic Link" in`):
				issues = fakeChildren
			default:
				f.t.Errorf("unexpected search %q", jql)
			}
			startAt, _ := strconv.Atoi(r.URL.Query().Get("startAt"))
			end := min(startAt+f.pageSize, len(issues))
			if startAt > len(issues) {
				startAt = len(issues)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"startAt":    startAt,
				"maxResults": f.pageSize,
				"total":      len(issues),
				"issues":     issues[startAt:end],
			})
		default:
			f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

const fakeStatuses = `[
 {"name":"Epic","statuses":[
  {"id":"10400","name":"待处理","statusCategory":{"key":"new"}},
  {"id":"12200","name":"调研中","statusCategory":{"key":"indeterminate"}},
  {"id":"12202","name":"设计完成","statusCategory":{"key":"indeterminate"}},
  {"id":"12206","name":"已完成","statusCategory":{"key":"done"}},
  {"id":"12207","name":"已取消","statusCategory":{"key":"done"}}]},
 {"name":"Story","statuses":[
  {"id":"1","name":"Open","statusCategory":{"key":"new"}},
  {"id":"12500","name":"Developing","statusCategory":{"key":"indeterminate"}},
  {"id":"10013","name":"Done","statusCategory":{"key":"done"}},
  {"id":"10016","name":"Cancelled","statusCategory":{"key":"done"}}]}
]`

const fakeBoardConfig = `{"id":1399,"name":"AGENT epic board","columnConfig":{"columns":[
 {"name":"Backlog","statuses":[]},
 {"name":"Backlog (ranked)","statuses":[{"id":"10400"}]},
 {"name":"Shaping","statuses":[{"id":"12200"},{"id":"12201"}]},
 {"name":"Done","statuses":[{"id":"12206"}]}]}}`

func raw(s string) json.RawMessage { return json.RawMessage(s) }

var fakePillarsAndMilestones = []json.RawMessage{
	raw(`{"id":"1","key":"AGENT-1","fields":{"summary":"Agent Lifecycle","issuetype":{"name":"Pillar"},"status":{"name":"Backlog"}}}`),
	raw(`{"id":"2","key":"AGENT-2","fields":{"summary":"Agent Gateway","issuetype":{"name":"Pillar"},"status":{"name":"Backlog"}}}`),
	raw(`{"id":"580","key":"AGENT-580","fields":{"summary":"Beyond one-shot","issuetype":{"name":"Milestone"},"status":{"name":"Backlog"},"parent":{"id":"1","key":"AGENT-1"},"customfield_12242":{"value":"2027Q1"}}}`),
	raw(`{"id":"218","key":"AGENT-218","fields":{"summary":"MCP credentials","issuetype":{"name":"Milestone"},"status":{"name":"Cancelled"},"resolution":{"name":"Won't Do"},"parent":{"id":"2","key":"AGENT-2"},"customfield_12242":{"value":"2026Q4"}}}`),
}

var fakeEpics = []json.RawMessage{
	raw(`{"id":"627","key":"AGENT-627","fields":{"summary":"MVP phase 2","status":{"id":"10400","name":"待处理","statusCategory":{"key":"new"}},
	  "priority":{"name":"L1 - High"},"assignee":{"name":"daniel","displayName":"Daniel"},"fixVersions":[],
	  "customfield_15400":"1/2 done (50%)",
	  "issuelinks":[{"type":{"name":"Blocks"},"outwardIssue":{"id":"580","key":"AGENT-580","fields":{"issuetype":{"name":"Milestone"}}}},
	                {"type":{"name":"Relates"},"outwardIssue":{"id":"218","key":"AGENT-218","fields":{"issuetype":{"name":"Milestone"}}}}]}}`),
	raw(`{"id":"197","key":"AGENT-197","fields":{"summary":"Tool egress","status":{"id":"12206","name":"已完成","statusCategory":{"key":"done"}},
	  "fixVersions":[{"name":"AGP-v0.1.0"}],
	  "issuelinks":[{"type":{"name":"Blocks"},"outwardIssue":{"id":"218","key":"AGENT-218","fields":{"issuetype":{"name":"Milestone"}}}}]}}`),
	raw(`{"id":"806","key":"AGENT-806","fields":{"summary":"Odd status","status":{"id":"99999","name":"Weird","statusCategory":{"key":"new"}},"issuelinks":[]}}`),
}

var fakeChildren = []json.RawMessage{
	raw(`{"id":"701","key":"AGENT-701","fields":{"summary":"done story","issuetype":{"name":"Story"},"status":{"name":"Done","statusCategory":{"key":"done"}},"customfield_10002":"AGENT-627"}}`),
	raw(`{"id":"702","key":"AGENT-702","fields":{"summary":"dev story","issuetype":{"name":"Story"},"status":{"name":"Developing","statusCategory":{"key":"indeterminate"}},"assignee":{"name":"qing","displayName":"Qing"},"priority":{"name":"L2 - Medium"},"customfield_10002":"AGENT-627"}}`),
	raw(`{"id":"703","key":"AGENT-703","fields":{"summary":"open bug","issuetype":{"name":"Bug"},"status":{"name":"Open","statusCategory":{"key":"new"}},"customfield_10002":"AGENT-627"}}`),
	raw(`{"id":"704","key":"AGENT-704","fields":{"summary":"cancelled story","issuetype":{"name":"Story"},"status":{"name":"Cancelled","statusCategory":{"key":"done"}},"customfield_10002":"AGENT-627"}}`),
	raw(`{"id":"705","key":"OTHER-5","fields":{"summary":"cross-project story","issuetype":{"name":"Story"},"status":{"name":"Done","statusCategory":{"key":"done"}},"customfield_10002":"AGENT-197"}}`),
	raw(`{"id":"706","key":"AGENT-706","fields":{"summary":"no epic link value","issuetype":{"name":"Story"},"status":{"name":"Open","statusCategory":{"key":"new"}}}}`),
}

func newFakeClient(t *testing.T, pageSize int) (*Client, *fakeJira) {
	t.Helper()
	fake := &fakeJira{t: t, pageSize: pageSize}
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, "user", "secret", "AGENT")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c, fake
}

func findEpic(t *testing.T, b *models.EpicBoard, key string) models.EpicBoardEpic {
	t.Helper()
	for _, e := range b.Epics {
		if e.Key == key {
			return e
		}
	}
	t.Fatalf("epic %s not on board", key)
	return models.EpicBoardEpic{}
}

func TestGetEpicBoardWithBoardColumns(t *testing.T) {
	// pageSize 2 forces every search to paginate.
	c, fake := newFakeClient(t, 2)

	board, err := c.GetEpicBoard(context.Background(), EpicBoardOptions{BoardID: 1399})
	if err != nil {
		t.Fatalf("GetEpicBoard: %v", err)
	}

	for _, m := range fake.methods {
		if !strings.HasPrefix(m, "GET ") {
			t.Errorf("epic board must be read-only, got %s", m)
		}
	}

	if board.BoardID != 1399 || board.BoardName != "AGENT epic board" {
		t.Errorf("board = %d %q", board.BoardID, board.BoardName)
	}
	// The status-less "Backlog" column is dropped; status names are resolved.
	wantCols := []string{"Backlog (ranked)", "Shaping", "Done"}
	if len(board.Columns) != len(wantCols) {
		t.Fatalf("columns = %+v", board.Columns)
	}
	for i, name := range wantCols {
		if board.Columns[i].Name != name {
			t.Errorf("column %d = %q, want %q", i, board.Columns[i].Name, name)
		}
	}
	if got := board.Columns[1].Statuses; len(got) != 2 || got[0] != "调研中" || got[1] != "12201" {
		t.Errorf("Shaping statuses = %v (unknown ids fall back to the id)", got)
	}

	if len(board.Pillars) != 2 || len(board.Milestones) != 2 {
		t.Fatalf("pillars=%d milestones=%d", len(board.Pillars), len(board.Milestones))
	}
	if got := strings.Join(board.FixVersions, ","); got != "AGP-v0.1.0,AGP-v0.2.0" {
		t.Errorf("fix versions = %s", got)
	}
	if len(board.Epics) != 3 {
		t.Fatalf("epics = %d, want 3", len(board.Epics))
	}

	e := findEpic(t, board, "AGENT-627")
	if e.ColumnID != board.Columns[0].ID {
		t.Errorf("AGENT-627 column = %q", e.ColumnID)
	}
	// Only the Blocks link counts as milestone membership.
	if strings.Join(e.MilestoneKeys, ",") != "AGENT-580" || strings.Join(e.PillarKeys, ",") != "AGENT-1" {
		t.Errorf("milestones=%v pillars=%v", e.MilestoneKeys, e.PillarKeys)
	}
	want := models.EpicProgress{Done: 1, InProgress: 1, ToDo: 1, Cancelled: 1, Total: 3}
	if e.Progress != want {
		t.Errorf("progress = %+v, want %+v", e.Progress, want)
	}
	if len(e.Issues) != 3 {
		t.Errorf("issues = %d, cancelled ones must be left out", len(e.Issues))
	}
	if e.ProgressText != "1/2 done (50%)" || e.Priority != "L1 - High" || e.Assignee == nil || e.Assignee.DisplayName != "Daniel" {
		t.Errorf("epic fields = %+v", e)
	}
	if e.Issues[1].Assignee == nil || e.Issues[1].Assignee.DisplayName != "Qing" || e.Issues[1].Type != "Story" || e.Issues[1].Priority != "L2 - Medium" {
		t.Errorf("child fields = %+v", e.Issues[1])
	}

	closed := findEpic(t, board, "AGENT-197")
	if closed.Progress.Total != 1 || closed.Issues[0].Key != "OTHER-5" {
		t.Errorf("cross-project child not attached: %+v", closed.Issues)
	}
	if closed.PillarKeys[0] != "AGENT-2" || closed.FixVersions[0] != "AGP-v0.1.0" {
		t.Errorf("epic under a closed milestone keeps its pillar: %+v", closed)
	}

	if odd := findEpic(t, board, "AGENT-806"); odd.ColumnID != "" || len(odd.Issues) != 0 {
		t.Errorf("unmapped status must have empty column: %+v", odd)
	}

	var epicJQL string
	for _, q := range fake.searches {
		if strings.Contains(q, "issuetype = Epic") {
			epicJQL = q
		}
	}
	if !strings.Contains(epicJQL, `status not in ("Cancelled", "已取消")`) {
		t.Errorf("epic JQL must exclude cancelled epics: %s", epicJQL)
	}
	if strings.Contains(epicJQL, "resolutiondate") {
		t.Errorf("DoneWithinDays 0 must keep every resolved epic: %s", epicJQL)
	}
}

func TestEpicBoardJQL(t *testing.T) {
	if got, want := epicBoardJQL("AGENT", 0),
		`project = AGENT AND issuetype = Epic AND status not in ("Cancelled", "已取消") ORDER BY Rank ASC`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got, want := epicBoardJQL("DEVOPS", 90),
		`project = DEVOPS AND issuetype = Epic AND status not in ("Cancelled", "已取消") AND (resolution is EMPTY OR resolutiondate >= -90d) ORDER BY Rank ASC`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestGetEpicBoardWithoutBoardUsesEpicWorkflow(t *testing.T) {
	c, fake := newFakeClient(t, 100)

	board, err := c.GetEpicBoard(context.Background(), EpicBoardOptions{})
	if err != nil {
		t.Fatalf("GetEpicBoard: %v", err)
	}
	for _, m := range fake.methods {
		if strings.Contains(m, "/rest/agile/") {
			t.Errorf("no board configured, but read %s", m)
		}
	}
	names := make([]string, 0, len(board.Columns))
	for _, col := range board.Columns {
		names = append(names, col.Name)
	}
	// One column per Epic status, cancelled left out, Story statuses ignored.
	if got := strings.Join(names, ","); got != "待处理,调研中,设计完成,已完成" {
		t.Errorf("columns = %s", got)
	}
	if board.BoardID != 0 {
		t.Errorf("board id = %d", board.BoardID)
	}
	if e := findEpic(t, board, "AGENT-197"); e.ColumnID != "status-12206" {
		t.Errorf("AGENT-197 column = %q", e.ColumnID)
	}
}

func TestGetEpicBoardPropagatesJiraErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"errorMessages":["upstream down"]}`))
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, "user", "secret", "AGENT")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetEpicBoard(context.Background(), EpicBoardOptions{}); err == nil {
		t.Fatal("expected an error when Jira fails")
	}
}

func TestIsCancelledStatus(t *testing.T) {
	for name, want := range map[string]bool{"Cancelled": true, "已取消": true, "Done": false, "": false} {
		if got := IsCancelledStatus(name); got != want {
			t.Errorf("IsCancelledStatus(%q) = %v", name, got)
		}
	}
}

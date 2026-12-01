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

package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/api/middleware"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/config"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/jira"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/models"
	"github.com/gin-gonic/gin"
)

// emptyJira answers the epic board's reads with an empty project and
// records which board configurations and searches were requested.
func emptyJira(t *testing.T) (*jira.Client, *[]string) {
	client, boards, _ := emptyJiraWithSearches(t)
	return client, boards
}

func emptyJiraWithSearches(t *testing.T) (*jira.Client, *[]string, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var boards, searches []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method != http.MethodGet:
			t.Errorf("unexpected write %s %s", r.Method, r.URL.Path)
		case strings.HasSuffix(r.URL.Path, "/statuses"):
			_, _ = w.Write([]byte(`[{"name":"Epic","statuses":[{"id":"1","name":"待处理","statusCategory":{"key":"new"}}]}]`))
		case strings.HasPrefix(r.URL.Path, "/rest/agile/1.0/board/"):
			mu.Lock()
			boards = append(boards, r.URL.Path)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"id":42,"name":"b","columnConfig":{"columns":[{"name":"Todo","statuses":[{"id":"1"}]}]}}`))
		case r.URL.Path == "/rest/api/2/search":
			mu.Lock()
			searches = append(searches, r.URL.Query().Get("jql"))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"startAt":0,"maxResults":100,"total":0,"issues":[]}`))
		case r.URL.Path == "/rest/api/2/project/AGENT":
			_, _ = w.Write([]byte(`{"key":"AGENT","versions":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	client, err := jira.NewClient(srv.URL, "u", "p", "AGENT")
	if err != nil {
		t.Fatal(err)
	}
	return client, &boards, &searches
}

func serveEpicBoard(t *testing.T, cfg *config.Config, client *jira.Client, query string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewRoadmapHandler(cfg)
	r.GET("/api/epic-board", func(c *gin.Context) {
		if client != nil {
			c.Set(middleware.JiraClientKey, client)
			c.Set(middleware.ProjectKey, "AGENT")
		}
		h.GetEpicBoard(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/epic-board"+query, nil))
	return w
}

func TestGetEpicBoardHandler(t *testing.T) {
	cfg := &config.Config{Jira: config.Jira{EpicBoards: "AGENT=1399", EpicBoardDoneDays: 90}}

	epicSearch := func(searches []string) string {
		for _, q := range searches {
			if strings.Contains(q, "issuetype = Epic") {
				return q
			}
		}
		return ""
	}

	t.Run("done_days defaults to config and can be overridden", func(t *testing.T) {
		client, _, searches := emptyJiraWithSearches(t)
		if w := serveEpicBoard(t, cfg, client, ""); w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
		if q := epicSearch(*searches); !strings.Contains(q, "resolutiondate >= -90d") {
			t.Errorf("default window missing: %s", q)
		}

		client, _, searches = emptyJiraWithSearches(t)
		if w := serveEpicBoard(t, cfg, client, "?done_days=0"); w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
		if q := epicSearch(*searches); strings.Contains(q, "resolutiondate") {
			t.Errorf("done_days=0 must keep all resolved epics: %s", q)
		}
	})

	t.Run("uses the board configured for the project", func(t *testing.T) {
		client, boards := emptyJira(t)
		w := serveEpicBoard(t, cfg, client, "")
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body = %s", w.Code, w.Body)
		}
		if len(*boards) != 1 || (*boards)[0] != "/rest/agile/1.0/board/1399/configuration" {
			t.Errorf("board reads = %v", *boards)
		}
		var board models.EpicBoard
		if err := json.Unmarshal(w.Body.Bytes(), &board); err != nil {
			t.Fatal(err)
		}
		if board.Project != "AGENT" || len(board.Columns) != 1 || board.Epics == nil {
			t.Errorf("board = %+v", board)
		}
	})

	t.Run("board_id query overrides config", func(t *testing.T) {
		client, boards := emptyJira(t)
		if w := serveEpicBoard(t, cfg, client, "?board_id=7"); w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
		if len(*boards) != 1 || (*boards)[0] != "/rest/agile/1.0/board/7/configuration" {
			t.Errorf("board reads = %v", *boards)
		}
	})

	t.Run("board_id=0 falls back to epic workflow columns", func(t *testing.T) {
		client, boards := emptyJira(t)
		if w := serveEpicBoard(t, cfg, client, "?board_id=0"); w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
		if len(*boards) != 0 {
			t.Errorf("board reads = %v", *boards)
		}
	})

	t.Run("rejects a bad board_id", func(t *testing.T) {
		client, _ := emptyJira(t)
		for _, q := range []string{"?board_id=abc", "?board_id=-1", "?done_days=x", "?done_days=-5"} {
			if w := serveEpicBoard(t, cfg, client, q); w.Code != http.StatusBadRequest {
				t.Errorf("%s: status = %d", q, w.Code)
			}
		}
	})

	t.Run("no jira client", func(t *testing.T) {
		if w := serveEpicBoard(t, cfg, nil, ""); w.Code != http.StatusInternalServerError {
			t.Errorf("status = %d", w.Code)
		}
	})
}

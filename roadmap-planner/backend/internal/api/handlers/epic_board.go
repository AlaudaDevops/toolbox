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
	"net/http"
	"strconv"

	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/api/middleware"
	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/jira"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// GetEpicBoard returns the read-only epic kanban for the session's project:
// columns by epic status, every non-cancelled epic, and each epic's child
// issues with done/in-progress/to-do counts.
//
// Query parameters:
//
//	board_id  — Jira board whose column config to copy; overrides
//	            jira.epic_boards. 0 forces one column per epic status.
//	done_days — keep resolved epics resolved in the last N days; overrides
//	            jira.epic_board_done_days. 0 keeps every resolved epic.
func (h *RoadmapHandler) GetEpicBoard(c *gin.Context) {
	jiraClient, ok := middleware.GetJiraClient(c)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Jira client not available"})
		return
	}

	project, ok := middleware.GetProject(c)
	if !ok {
		project = h.config.Jira.Project
	}

	boardID, ok := nonNegativeQuery(c, "board_id", h.config.Jira.EpicBoardID(project))
	if !ok {
		return
	}
	doneDays, ok := nonNegativeQuery(c, "done_days", h.config.Jira.EpicBoardDoneDays)
	if !ok {
		return
	}

	board, err := jiraClient.GetEpicBoard(c.Request.Context(), jira.EpicBoardOptions{
		BoardID:        boardID,
		EpicLinkField:  h.config.Jira.EpicLinkField,
		ProgressField:  h.config.Jira.EpicProgressField,
		DoneWithinDays: doneDays,
	})
	if err != nil {
		h.logger.Error("Failed to build epic board", zap.String("project", project), zap.Int("board_id", boardID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load epic board"})
		return
	}

	c.JSON(http.StatusOK, board)
}

// nonNegativeQuery reads an optional non-negative integer query parameter,
// falling back to def when absent. On a bad value it writes a 400 and
// returns ok=false.
func nonNegativeQuery(c *gin.Context, name string, def int) (int, bool) {
	raw, present := c.GetQuery(name)
	if !present {
		return def, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": name + " must be a non-negative integer"})
		return 0, false
	}
	return v, true
}

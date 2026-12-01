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
	"fmt"
	"slices"
	"strings"

	"github.com/AlaudaDevops/toolbox/roadmap-planner/backend/internal/models"
	"github.com/andygrunwald/go-jira"
	"go.uber.org/zap"
)

// Default custom field ids on jira.alauda.cn. Both are overridable through
// EpicBoardOptions because they differ between Jira instances.
const (
	DefaultEpicLinkField     = "customfield_10002"
	DefaultEpicProgressField = "customfield_15400"
	// epicKeysPerQuery bounds the `"Epic Link" in (...)` clause length.
	epicKeysPerQuery = 50
	searchPageSize   = 100
)

// cancelledStatuses are status names treated as "cancelled": such epics are
// left off the board and such child issues are left out of progress.
var cancelledStatuses = []string{"Cancelled", "已取消"}

// IsCancelledStatus reports whether a status name means "cancelled".
func IsCancelledStatus(name string) bool {
	return slices.Contains(cancelledStatuses, name)
}

// EpicBoardOptions tunes how GetEpicBoard reads Jira.
type EpicBoardOptions struct {
	// BoardID, when > 0, copies the column config of that Jira board.
	// Otherwise there is one column per Epic workflow status.
	BoardID int
	// EpicLinkField is the custom field id of "Epic Link" on child issues.
	EpicLinkField string
	// ProgressField is an optional text field shown next to computed progress.
	ProgressField string
	// DoneWithinDays keeps resolved epics only when they were resolved in
	// the last N days, like a Kanban board's "recently done" sub-filter.
	// Open epics are always shown. 0 keeps every resolved epic.
	DoneWithinDays int
}

// projectIssueTypeStatuses is one entry of GET /project/{key}/statuses.
type projectIssueTypeStatuses struct {
	Name     string `json:"name"`
	Statuses []struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		StatusCategory struct {
			Key string `json:"key"`
		} `json:"statusCategory"`
	} `json:"statuses"`
}

type statusInfo struct {
	ID       string
	Name     string
	Category string
}

// GetEpicBoard loads everything the epic kanban needs in a handful of
// read-only searches: board columns, pillars + milestones, epics, and the
// child issues of those epics. It never writes to Jira.
func (c *Client) GetEpicBoard(ctx context.Context, opts EpicBoardOptions) (*models.EpicBoard, error) {
	if opts.EpicLinkField == "" {
		opts.EpicLinkField = DefaultEpicLinkField
	}
	if opts.ProgressField == "" {
		opts.ProgressField = DefaultEpicProgressField
	}

	statusTypes, err := c.getProjectStatuses(ctx)
	if err != nil {
		return nil, err
	}

	board := &models.EpicBoard{Project: c.project}

	if opts.BoardID > 0 {
		cfg, resp, err := c.inner.Board.GetBoardConfigurationWithContext(ctx, opts.BoardID)
		if err != nil {
			return nil, fmt.Errorf("failed to read board %d configuration: %s", opts.BoardID, c.handleError(resp, err))
		}
		board.BoardID = cfg.ID
		board.BoardName = cfg.Name
		board.Columns = columnsFromBoard(cfg, statusTypes)
	} else {
		board.Columns = columnsFromEpicWorkflow(statusTypes)
	}

	pmIssues, err := c.searchAll(ctx,
		fmt.Sprintf("project = %s AND issuetype in (Pillar, Milestone) ORDER BY key ASC", c.project),
		[]string{"summary", "status", "issuetype", "parent", "resolution", "customfield_12242"})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch pillars and milestones: %w", err)
	}

	epicIssues, err := c.searchAll(ctx, epicBoardJQL(c.project, opts.DoneWithinDays),
		[]string{"summary", "status", "priority", "assignee", "fixVersions", "issuelinks", opts.ProgressField})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch epics: %w", err)
	}

	epicKeys := make([]string, 0, len(epicIssues))
	for _, e := range epicIssues {
		epicKeys = append(epicKeys, e.Key)
	}
	var childIssues []jira.Issue
	for start := 0; start < len(epicKeys); start += epicKeysPerQuery {
		end := min(start+epicKeysPerQuery, len(epicKeys))
		// No project clause: stories may live in another project.
		jql := fmt.Sprintf(`"Epic Link" in (%s) ORDER BY Rank ASC`, strings.Join(epicKeys[start:end], ","))
		chunk, err := c.searchAll(ctx, jql,
			[]string{"summary", "status", "priority", "assignee", "issuetype", opts.EpicLinkField})
		if err != nil {
			return nil, fmt.Errorf("failed to fetch epic children: %w", err)
		}
		childIssues = append(childIssues, chunk...)
	}

	project, err := c.GetProjectDetails(ctx, c.project)
	if err != nil {
		c.logger.Warn("Failed to read project versions for the fix version filter", zap.Error(err))
	} else {
		for _, v := range project.Versions {
			board.FixVersions = append(board.FixVersions, v.Name)
		}
	}

	assembleEpicBoard(board, pmIssues, epicIssues, childIssues, opts)

	c.logger.Info("Built epic board",
		zap.String("project", c.project),
		zap.Int("board_id", board.BoardID),
		zap.Int("epics", len(board.Epics)),
		zap.Int("child_issues", len(childIssues)))
	return board, nil
}

// searchAll runs a JQL search and follows pagination.
func (c *Client) searchAll(ctx context.Context, jql string, fields []string) ([]jira.Issue, error) {
	var out []jira.Issue
	opts := &jira.SearchOptions{Fields: fields, MaxResults: searchPageSize}
	err := c.inner.Issue.SearchPagesWithContext(ctx, jql, opts, func(i jira.Issue) error {
		out = append(out, i)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("search %q: %w", jql, err)
	}
	return out, nil
}

// getProjectStatuses reads the per-issue-type workflow statuses of the project.
func (c *Client) getProjectStatuses(ctx context.Context) ([]projectIssueTypeStatuses, error) {
	req, err := c.inner.NewRequestWithContext(ctx, "GET", fmt.Sprintf("rest/api/2/project/%s/statuses", c.project), nil)
	if err != nil {
		return nil, err
	}
	var out []projectIssueTypeStatuses
	resp, err := c.inner.Do(req, &out)
	if err != nil {
		return nil, fmt.Errorf("failed to read project statuses: %s", c.handleError(resp, err))
	}
	return out, nil
}

// epicBoardJQL selects the epics shown on the board.
func epicBoardJQL(project string, doneWithinDays int) string {
	jql := fmt.Sprintf("project = %s AND issuetype = Epic AND status not in (%s)", project, cancelledJQLList())
	if doneWithinDays > 0 {
		jql += fmt.Sprintf(" AND (resolution is EMPTY OR resolutiondate >= -%dd)", doneWithinDays)
	}
	return jql + " ORDER BY Rank ASC"
}

func cancelledJQLList() string {
	quoted := make([]string, 0, len(cancelledStatuses))
	for _, n := range cancelledStatuses {
		quoted = append(quoted, fmt.Sprintf("%q", n))
	}
	return strings.Join(quoted, ", ")
}

// statusIndex flattens project statuses into id -> info (status ids are global).
func statusIndex(types []projectIssueTypeStatuses) map[string]statusInfo {
	idx := map[string]statusInfo{}
	for _, t := range types {
		for _, s := range t.Statuses {
			idx[s.ID] = statusInfo{ID: s.ID, Name: s.Name, Category: s.StatusCategory.Key}
		}
	}
	return idx
}

func columnsFromBoard(cfg *jira.BoardConfiguration, types []projectIssueTypeStatuses) []models.EpicBoardColumn {
	idx := statusIndex(types)
	cols := make([]models.EpicBoardColumn, 0, len(cfg.ColumnConfig.Columns))
	for i, col := range cfg.ColumnConfig.Columns {
		if len(col.Status) == 0 {
			// Kanban "Backlog" placeholder column without statuses.
			continue
		}
		bc := models.EpicBoardColumn{ID: fmt.Sprintf("col-%d", i), Name: col.Name}
		for _, s := range col.Status {
			bc.StatusIDs = append(bc.StatusIDs, s.ID)
			name := s.ID
			if info, ok := idx[s.ID]; ok {
				name = info.Name
			}
			bc.Statuses = append(bc.Statuses, name)
		}
		cols = append(cols, bc)
	}
	return cols
}

func columnsFromEpicWorkflow(types []projectIssueTypeStatuses) []models.EpicBoardColumn {
	var cols []models.EpicBoardColumn
	for _, t := range types {
		if t.Name != "Epic" {
			continue
		}
		for _, s := range t.Statuses {
			if IsCancelledStatus(s.Name) {
				continue
			}
			cols = append(cols, models.EpicBoardColumn{
				ID:        "status-" + s.ID,
				Name:      s.Name,
				StatusIDs: []string{s.ID},
				Statuses:  []string{s.Name},
			})
		}
	}
	return cols
}

// assembleEpicBoard is the pure part of GetEpicBoard: it joins the raw Jira
// issues into the board model. Kept free of I/O so it can be unit tested.
func assembleEpicBoard(board *models.EpicBoard, pmIssues, epicIssues, childIssues []jira.Issue, opts EpicBoardOptions) {
	columnByStatus := map[string]string{}
	for _, col := range board.Columns {
		for _, id := range col.StatusIDs {
			columnByStatus[id] = col.ID
		}
	}

	milestoneByKey := map[string]models.EpicBoardMilestone{}
	for i := range pmIssues {
		issue := &pmIssues[i]
		f := issue.Fields
		if f == nil {
			continue
		}
		switch f.Type.Name {
		case "Pillar":
			board.Pillars = append(board.Pillars, models.EpicBoardPillar{ID: issue.ID, Key: issue.Key, Name: f.Summary})
		case "Milestone":
			m := models.EpicBoardMilestone{
				ID:      issue.ID,
				Key:     issue.Key,
				Name:    f.Summary,
				Quarter: extractQuarter(issue),
				Closed:  f.Resolution != nil,
			}
			if f.Parent != nil {
				m.PillarKey = f.Parent.Key
			}
			if f.Status != nil {
				m.Status = f.Status.Name
			}
			milestoneByKey[m.Key] = m
			board.Milestones = append(board.Milestones, m)
		}
	}

	childrenByEpic := map[string][]jira.Issue{}
	for _, child := range childIssues {
		if child.Fields == nil {
			continue
		}
		epicKey, _ := child.Fields.Unknowns[opts.EpicLinkField].(string)
		if epicKey == "" {
			continue
		}
		childrenByEpic[epicKey] = append(childrenByEpic[epicKey], child)
	}

	board.Epics = make([]models.EpicBoardEpic, 0, len(epicIssues))
	for i := range epicIssues {
		issue := &epicIssues[i]
		f := issue.Fields
		if f == nil {
			continue
		}
		e := models.EpicBoardEpic{
			ID:            issue.ID,
			Key:           issue.Key,
			Name:          f.Summary,
			FixVersions:   []string{},
			MilestoneKeys: []string{},
			PillarKeys:    []string{},
			Issues:        []models.EpicBoardIssue{},
		}
		if f.Status != nil {
			e.Status = f.Status.Name
			e.StatusID = f.Status.ID
			e.StatusCategory = f.Status.StatusCategory.Key
			e.ColumnID = columnByStatus[f.Status.ID]
		}
		if f.Priority != nil {
			e.Priority = f.Priority.Name
		}
		e.Assignee = convertUser(f.Assignee)
		for _, v := range f.FixVersions {
			e.FixVersions = append(e.FixVersions, v.Name)
		}
		if s, ok := f.Unknowns[opts.ProgressField].(string); ok {
			e.ProgressText = s
		}

		seenPillar := map[string]bool{}
		for _, link := range f.IssueLinks {
			// "epic blocks milestone": the milestone is the outward issue.
			if link == nil || link.Type.Name != "Blocks" || link.OutwardIssue == nil {
				continue
			}
			ms, ok := milestoneByKey[link.OutwardIssue.Key]
			if !ok {
				continue
			}
			e.MilestoneKeys = append(e.MilestoneKeys, ms.Key)
			if ms.PillarKey != "" && !seenPillar[ms.PillarKey] {
				seenPillar[ms.PillarKey] = true
				e.PillarKeys = append(e.PillarKeys, ms.PillarKey)
			}
		}

		for _, child := range childrenByEpic[issue.Key] {
			addChildIssue(&e, child)
		}
		e.Progress.Total = e.Progress.Done + e.Progress.InProgress + e.Progress.ToDo

		board.Epics = append(board.Epics, e)
	}
}

// addChildIssue counts child in e.Progress by status category and lists it
// in e.Issues, unless it is cancelled (then it is only counted as such).
func addChildIssue(e *models.EpicBoardEpic, child jira.Issue) {
	f := child.Fields
	status, category := "", ""
	if f.Status != nil {
		status = f.Status.Name
		category = f.Status.StatusCategory.Key
	}
	if IsCancelledStatus(status) {
		e.Progress.Cancelled++
		return
	}
	switch category {
	case jira.StatusCategoryComplete:
		e.Progress.Done++
	case jira.StatusCategoryInProgress:
		e.Progress.InProgress++
	default:
		e.Progress.ToDo++
	}
	issue := models.EpicBoardIssue{
		ID:             child.ID,
		Key:            child.Key,
		Name:           f.Summary,
		Type:           f.Type.Name,
		Status:         status,
		StatusCategory: category,
		Assignee:       convertUser(f.Assignee),
	}
	if f.Priority != nil {
		issue.Priority = f.Priority.Name
	}
	e.Issues = append(e.Issues, issue)
}

func extractQuarter(issue *jira.Issue) string {
	if issue.Fields == nil || issue.Fields.Unknowns == nil {
		return ""
	}
	if v, ok := issue.Fields.Unknowns["customfield_12242"].(map[string]interface{}); ok {
		if s, ok := v["value"].(string); ok {
			return s
		}
	}
	return ""
}

func convertUser(u *jira.User) *models.User {
	if u == nil {
		return nil
	}
	return &models.User{
		AccountID:    u.AccountID,
		Name:         u.Name,
		DisplayName:  u.DisplayName,
		EmailAddress: u.EmailAddress,
		Active:       u.Active,
	}
}

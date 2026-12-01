import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { ChevronDown, ChevronRight, Compass, ExternalLink, RefreshCw, Tag, Flag, ChevronsDownUp, ChevronsUpDown } from 'lucide-react';
import { roadmapAPI, handleAPIError } from '../services/api';
import { getJiraIssueUrl } from '../utils/jiraUtils';
import {
  ANY,
  NONE,
  filterEpics,
  groupByColumn,
  milestonesForPillar,
  progressSegments,
  sortIssues,
} from '../utils/epicBoardUtils';
import './EpicBoard.css';

const FILTERS_KEY = 'roadmap-planner-epic-board-filters';
const EMPTY_FILTERS = { pillar: ANY, milestone: ANY, fixVersion: ANY };

const readFilters = () => {
  try {
    const raw = window.localStorage.getItem(FILTERS_KEY);
    return raw ? { ...EMPTY_FILTERS, ...JSON.parse(raw) } : EMPTY_FILTERS;
  } catch {
    return EMPTY_FILTERS;
  }
};

const IssueLink = ({ issueKey, className = '' }) => {
  const url = getJiraIssueUrl(issueKey);
  if (!url) return <span className={`mono ${className}`}>{issueKey}</span>;
  return (
    <a className={`mono ${className}`} href={url} target="_blank" rel="noopener noreferrer">
      {issueKey}
    </a>
  );
};

export const ProgressBar = ({ progress }) => {
  const seg = progressSegments(progress);
  const total = progress?.total || 0;
  const active = (progress?.in_progress || 0) + (progress?.todo || 0);
  return (
    <div className="eb-progress">
      <div
        className="eb-progress__bar"
        role="img"
        aria-label={`${progress?.done || 0} of ${total} done, ${active} active`}
      >
        <span className="eb-progress__seg eb-progress__seg--done" style={{ width: `${seg.done}%` }} />
        <span className="eb-progress__seg eb-progress__seg--progress" style={{ width: `${seg.inProgress}%` }} />
      </div>
      <div className="eb-progress__label mono">
        {total === 0 ? (
          <span>no issues yet</span>
        ) : (
          <>
            <span>{progress.done}/{total} done</span>
            <span className="eb-progress__sep">·</span>
            <span>{active} active</span>
          </>
        )}
      </div>
    </div>
  );
};

const IssueRow = ({ issue }) => (
  <li className={`eb-issue eb-issue--${issue.status_category || 'new'}`}>
    <IssueLink issueKey={issue.key} className="eb-issue__key" />
    <span className="eb-issue__name" title={issue.name}>{issue.name}</span>
    <span className={`eb-status eb-status--${issue.status_category || 'new'}`}>{issue.status}</span>
    <span className="eb-issue__assignee" title={issue.assignee?.display_name || 'Unassigned'}>
      {issue.assignee?.display_name || '—'}
    </span>
  </li>
);

export const EpicBoardCard = ({ epic, milestonesByKey, expanded, onToggle }) => {
  const issues = useMemo(() => sortIssues(epic.issues), [epic.issues]);
  const milestones = (epic.milestone_keys || []).map((k) => milestonesByKey[k]).filter(Boolean);
  const issueCount = epic.issues?.length || 0;

  return (
    <article className={`eb-card${expanded ? ' is-expanded' : ''}`} data-epic={epic.key}>
      <header className="eb-card__head">
        <button
          type="button"
          className="eb-card__toggle"
          onClick={() => onToggle(epic.key)}
          aria-expanded={expanded}
          aria-label={`${expanded ? 'Collapse' : 'Expand'} ${epic.key}`}
          disabled={issueCount === 0}
        >
          {expanded ? <ChevronDown size={14} strokeWidth={1.75} /> : <ChevronRight size={14} strokeWidth={1.75} />}
        </button>
        <div className="eb-card__title-wrap">
          <div className="eb-card__keyline">
            <IssueLink issueKey={epic.key} className="eb-card__key" />
            {getJiraIssueUrl(epic.key) && <ExternalLink size={10} strokeWidth={1.75} className="eb-card__ext" aria-hidden />}
            <span className="eb-card__status" title="Epic status">{epic.status}</span>
          </div>
          <h4 className="eb-card__title" title={epic.name}>{epic.name}</h4>
        </div>
      </header>

      <div className="eb-card__meta">
        {epic.assignee?.display_name && <span className="eb-card__assignee">{epic.assignee.display_name}</span>}
        {epic.fix_versions?.length > 0 && (
          <span className="eb-chip mono" title="Fix versions">
            <Tag size={10} strokeWidth={1.75} />
            {epic.fix_versions.join(', ')}
          </span>
        )}
        {milestones.map((m) => (
          <span key={m.key} className={`eb-chip${m.closed ? ' is-closed' : ''}`} title={`${m.key} · ${m.name}${m.closed ? ` (${m.status})` : ''}`}>
            <Flag size={10} strokeWidth={1.75} />
            <span className="mono">{m.quarter || m.key}</span>
            <span className="eb-chip__text">{m.name}</span>
          </span>
        ))}
      </div>

      <button
        type="button"
        className="eb-card__progress-btn"
        onClick={() => onToggle(epic.key)}
        disabled={issueCount === 0}
        title={epic.progress_text ? `Jira "Epic progress" field: ${epic.progress_text}` : undefined}
      >
        <ProgressBar progress={epic.progress} />
      </button>

      {expanded && issueCount > 0 && (
        <ul className="eb-issues" aria-label={`Issues in ${epic.key}`}>
          {issues.map((issue) => (
            <IssueRow key={issue.key} issue={issue} />
          ))}
        </ul>
      )}
    </article>
  );
};

const FilterSelect = ({ id, label, value, onChange, children }) => (
  <label className="eb-filter" htmlFor={id}>
    <span className="controls-bar__label">{label}</span>
    <select id={id} className="eb-filter__select" value={value} onChange={(e) => onChange(e.target.value)}>
      {children}
    </select>
  </label>
);

const EpicBoard = () => {
  const [board, setBoard] = useState(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState(null);
  const [filters, setFilters] = useState(readFilters);
  const [expanded, setExpanded] = useState(() => new Set());

  const load = useCallback(async () => {
    setIsLoading(true);
    setError(null);
    try {
      setBoard(await roadmapAPI.getEpicBoard());
    } catch (err) {
      setError(handleAPIError(err).message);
    } finally {
      setIsLoading(false);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  useEffect(() => {
    try { window.localStorage.setItem(FILTERS_KEY, JSON.stringify(filters)); } catch { /* ignore */ }
  }, [filters]);

  const milestonesByKey = useMemo(
    () => Object.fromEntries((board?.milestones || []).map((m) => [m.key, m])),
    [board]
  );
  const visibleEpics = useMemo(() => filterEpics(board?.epics, filters), [board, filters]);
  const buckets = useMemo(() => groupByColumn(board?.columns, visibleEpics), [board, visibleEpics]);
  // Closed milestones are offered only while an epic still points at them.
  const milestoneOptions = useMemo(() => {
    const referenced = new Set((board?.epics || []).flatMap((e) => e.milestone_keys));
    return milestonesForPillar(board?.milestones, filters.pillar)
      .filter((m) => !m.closed || referenced.has(m.key));
  }, [board, filters.pillar]);

  const setFilter = (name) => (value) =>
    setFilters((prev) => {
      const next = { ...prev, [name]: value };
      // A milestone outside the chosen pillar would hide every card.
      if (name === 'pillar' && value !== ANY && value !== NONE) {
        const ms = milestonesByKey[prev.milestone];
        if (ms && ms.pillar_key !== value) next.milestone = ANY;
      }
      return next;
    });

  const toggle = useCallback((key) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key); else next.add(key);
      return next;
    });
  }, []);

  const allExpanded = visibleEpics.length > 0 && visibleEpics.every((e) => expanded.has(e.key) || !e.issues?.length);
  const toggleAll = () =>
    setExpanded(allExpanded ? new Set() : new Set(visibleEpics.filter((e) => e.issues?.length).map((e) => e.key)));

  if (isLoading && !board) {
    return (
      <div className="kanban-state">
        <div className="atlas-spinner" />
        <p className="kanban-state__sub">Loading epics and their issues…</p>
      </div>
    );
  }

  if (error && !board) {
    return (
      <div className="kanban-state kanban-state--error">
        <Compass size={28} strokeWidth={1.5} />
        <h3 className="serif kanban-state__title">Could not load the epic board</h3>
        <p className="kanban-state__sub">{error}</p>
        <button onClick={load} className="btn btn-primary">
          <RefreshCw size={14} strokeWidth={1.75} />
          Try again
        </button>
      </div>
    );
  }

  const totals = visibleEpics.reduce(
    (acc, e) => ({ done: acc.done + e.progress.done, total: acc.total + e.progress.total }),
    { done: 0, total: 0 }
  );
  const filtered = filters.pillar !== ANY || filters.milestone !== ANY || filters.fixVersion !== ANY;

  return (
    <div className="kanban-container eb-container fade-in">
      <div className="kanban-masthead">
        <div className="kanban-masthead__head">
          <span className="kanban-masthead__chapter mono">CHAPTER 02</span>
          <h2 className="kanban-masthead__title">
            <span className="serif">The </span>
            <span>Epics</span>
            <span className="serif"> — by status, with their issues.</span>
          </h2>
          <p className="kanban-masthead__sub">
            {board?.board_id
              ? <>Columns follow Jira board <span className="mono">{board.board_id}</span> ({board.board_name}). Expand a card to see its issues. Read-only.</>
              : <>One column per epic status. Expand a card to see its issues. Read-only.</>}
          </p>
        </div>
        <dl className="kanban-stats">
          <div className="kanban-stat">
            <dt>Epics</dt>
            <dd className="mono tnum">{String(visibleEpics.length).padStart(2, '0')}</dd>
          </div>
          <div className="kanban-stat">
            <dt>Issues</dt>
            <dd className="mono tnum">{String(totals.total).padStart(2, '0')}</dd>
          </div>
          <div className="kanban-stat">
            <dt>Done</dt>
            <dd className="mono tnum">{totals.total ? `${Math.round((totals.done * 100) / totals.total)}%` : '—'}</dd>
          </div>
        </dl>
      </div>

      <div className="controls-bar">
        <div className="controls-bar__group">
          <FilterSelect id="eb-filter-pillar" label="Pillar" value={filters.pillar} onChange={setFilter('pillar')}>
            <option value={ANY}>All pillars</option>
            {(board?.pillars || []).map((p) => (
              <option key={p.key} value={p.key}>{p.name}</option>
            ))}
            <option value={NONE}>No pillar</option>
          </FilterSelect>
          <FilterSelect id="eb-filter-milestone" label="Milestone" value={filters.milestone} onChange={setFilter('milestone')}>
            <option value={ANY}>All milestones</option>
            {milestoneOptions.map((m) => (
              <option key={m.key} value={m.key}>
                {m.quarter ? `${m.quarter} · ` : ''}{m.name}{m.closed ? ` (${m.status})` : ''}
              </option>
            ))}
            <option value={NONE}>No milestone</option>
          </FilterSelect>
          <FilterSelect id="eb-filter-version" label="Fix version" value={filters.fixVersion} onChange={setFilter('fixVersion')}>
            <option value={ANY}>All versions</option>
            {(board?.fix_versions || []).map((v) => (
              <option key={v} value={v}>{v}</option>
            ))}
            <option value={NONE}>No fix version</option>
          </FilterSelect>
          {filtered && (
            <button type="button" className="btn btn-sm btn-ghost" onClick={() => setFilters(EMPTY_FILTERS)}>
              Clear
            </button>
          )}
        </div>
        <div className="controls-bar__group">
          <button type="button" onClick={toggleAll} className="btn btn-sm btn-ghost" disabled={visibleEpics.length === 0}>
            {allExpanded ? <ChevronsDownUp size={13} strokeWidth={1.75} /> : <ChevronsUpDown size={13} strokeWidth={1.75} />}
            {allExpanded ? 'Collapse all' : 'Expand all'}
          </button>
          <button onClick={load} className="btn btn-sm btn-ghost" title="Refresh data" disabled={isLoading}>
            <RefreshCw size={13} strokeWidth={1.75} className={isLoading ? 'eb-spin' : ''} />
            Refresh
          </button>
        </div>
      </div>

      <div className="eb-board" style={{ '--eb-cols': buckets.length || 1 }}>
        {buckets.map(({ column, epics }) => (
          <section key={column.id} className="eb-column" aria-label={column.name}>
            <header className="eb-column__head">
              <span className="eb-column__name">{column.name}</span>
              <span className="eb-column__count mono">{epics.length}</span>
              <span className="eb-column__statuses">{(column.statuses || []).join(' · ')}</span>
            </header>
            <div className="eb-column__body">
              {epics.length === 0 && <div className="eb-column__empty">No epics</div>}
              {epics.map((epic) => (
                <EpicBoardCard
                  key={epic.key}
                  epic={epic}
                  milestonesByKey={milestonesByKey}
                  expanded={expanded.has(epic.key)}
                  onToggle={toggle}
                />
              ))}
            </div>
          </section>
        ))}
      </div>
    </div>
  );
};

export default EpicBoard;

// Pure helpers for the epic board view. Kept out of the component so they
// can be unit tested without rendering.

export const ANY = '';
export const NONE = '__none__';

export const OTHER_COLUMN_ID = '__other__';

/**
 * Keeps the epics that match every active filter. A filter set to ANY is
 * ignored; NONE matches epics that have no value for that dimension.
 */
export const filterEpics = (epics = [], { pillar = ANY, milestone = ANY, fixVersion = ANY } = {}) =>
  epics.filter((epic) => {
    if (!matches(epic.pillar_keys, pillar)) return false;
    if (!matches(epic.milestone_keys, milestone)) return false;
    if (!matches(epic.fix_versions, fixVersion)) return false;
    return true;
  });

const matches = (values = [], wanted) => {
  if (wanted === ANY) return true;
  if (wanted === NONE) return values.length === 0;
  return values.includes(wanted);
};

/**
 * Buckets epics into the board's columns, preserving the incoming (rank)
 * order. Epics whose status no column maps land in an extra "Other" column
 * that only appears when it has cards.
 */
export const groupByColumn = (columns = [], epics = []) => {
  const known = new Set(columns.map((c) => c.id));
  const buckets = columns.map((column) => ({
    column,
    epics: epics.filter((e) => e.column_id === column.id),
  }));
  const unmapped = epics.filter((e) => !known.has(e.column_id));
  if (unmapped.length > 0) {
    buckets.push({
      column: {
        id: OTHER_COLUMN_ID,
        name: 'Other',
        statuses: [...new Set(unmapped.map((e) => e.status))],
      },
      epics: unmapped,
    });
  }
  return buckets;
};

/** Milestones offered by the milestone filter, narrowed by the pillar filter. */
export const milestonesForPillar = (milestones = [], pillar = ANY) =>
  pillar === ANY || pillar === NONE
    ? milestones
    : milestones.filter((m) => m.pillar_key === pillar);

/** Percent widths for the progress bar segments; all zero when empty. */
export const progressSegments = (progress = {}) => {
  const total = progress.total || 0;
  if (total === 0) return { done: 0, inProgress: 0, todo: 0 };
  const pct = (n) => ((n || 0) * 100) / total;
  return {
    done: pct(progress.done),
    inProgress: pct(progress.in_progress),
    todo: pct(progress.todo),
  };
};

const CATEGORY_ORDER = { indeterminate: 0, new: 1, done: 2 };

/** Active work first (in progress, then to do), done last; stable otherwise. */
export const sortIssues = (issues = []) =>
  issues
    .map((issue, index) => ({ issue, index }))
    .sort((a, b) => {
      const ca = CATEGORY_ORDER[a.issue.status_category] ?? 1;
      const cb = CATEGORY_ORDER[b.issue.status_category] ?? 1;
      return ca - cb || a.index - b.index;
    })
    .map(({ issue }) => issue);

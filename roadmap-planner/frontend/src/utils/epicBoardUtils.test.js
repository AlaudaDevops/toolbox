import { describe, expect, it } from 'vitest';
import {
  ANY,
  NONE,
  OTHER_COLUMN_ID,
  filterEpics,
  groupByColumn,
  milestonesForPillar,
  progressSegments,
  sortIssues,
} from './epicBoardUtils';

const epics = [
  { key: 'A-1', column_id: 'c1', status: '待处理', pillar_keys: ['P-1'], milestone_keys: ['M-1'], fix_versions: ['v1'] },
  { key: 'A-2', column_id: 'c2', status: '已完成', pillar_keys: ['P-2'], milestone_keys: ['M-2'], fix_versions: [] },
  { key: 'A-3', column_id: '', status: 'Weird', pillar_keys: [], milestone_keys: [], fix_versions: ['v1', 'v2'] },
];
const keys = (list) => list.map((e) => e.key);

describe('filterEpics', () => {
  it('returns everything without filters', () => {
    expect(keys(filterEpics(epics))).toEqual(['A-1', 'A-2', 'A-3']);
    expect(keys(filterEpics(epics, { pillar: ANY, milestone: ANY, fixVersion: ANY }))).toHaveLength(3);
  });

  it('filters by pillar, milestone and fix version together', () => {
    expect(keys(filterEpics(epics, { pillar: 'P-1' }))).toEqual(['A-1']);
    expect(keys(filterEpics(epics, { milestone: 'M-2' }))).toEqual(['A-2']);
    expect(keys(filterEpics(epics, { fixVersion: 'v1' }))).toEqual(['A-1', 'A-3']);
    expect(keys(filterEpics(epics, { fixVersion: 'v1', pillar: 'P-1' }))).toEqual(['A-1']);
  });

  it('NONE matches epics without a value', () => {
    expect(keys(filterEpics(epics, { pillar: NONE }))).toEqual(['A-3']);
    expect(keys(filterEpics(epics, { fixVersion: NONE }))).toEqual(['A-2']);
  });

  it('tolerates missing data', () => {
    expect(filterEpics(undefined)).toEqual([]);
    expect(keys(filterEpics([{ key: 'X' }], { pillar: NONE }))).toEqual(['X']);
  });
});

describe('groupByColumn', () => {
  const columns = [{ id: 'c1', name: 'Backlog' }, { id: 'c2', name: 'Done' }, { id: 'c3', name: 'Blocked' }];

  it('keeps column order, empty columns and rank order', () => {
    const buckets = groupByColumn(columns, epics.slice(0, 2));
    expect(buckets.map((b) => b.column.id)).toEqual(['c1', 'c2', 'c3']);
    expect(keys(buckets[0].epics)).toEqual(['A-1']);
    expect(buckets[2].epics).toEqual([]);
  });

  it('adds an Other column only for unmapped statuses', () => {
    const buckets = groupByColumn(columns, epics);
    const other = buckets[buckets.length - 1];
    expect(other.column.id).toBe(OTHER_COLUMN_ID);
    expect(other.column.statuses).toEqual(['Weird']);
    expect(keys(other.epics)).toEqual(['A-3']);
  });
});

describe('milestonesForPillar', () => {
  const milestones = [{ key: 'M-1', pillar_key: 'P-1' }, { key: 'M-2', pillar_key: 'P-2' }];
  it('narrows to the pillar, or returns all', () => {
    expect(milestonesForPillar(milestones, 'P-2').map((m) => m.key)).toEqual(['M-2']);
    expect(milestonesForPillar(milestones, ANY)).toHaveLength(2);
    expect(milestonesForPillar(milestones, NONE)).toHaveLength(2);
  });
});

describe('progressSegments', () => {
  it('turns counts into percentages', () => {
    expect(progressSegments({ done: 1, in_progress: 1, todo: 2, total: 4 })).toEqual({ done: 25, inProgress: 25, todo: 50 });
  });
  it('is all zero without issues', () => {
    expect(progressSegments({ total: 0 })).toEqual({ done: 0, inProgress: 0, todo: 0 });
    expect(progressSegments()).toEqual({ done: 0, inProgress: 0, todo: 0 });
  });
});

describe('sortIssues', () => {
  it('puts in-progress first, then to do, then done, stable within a group', () => {
    const issues = [
      { key: 'd1', status_category: 'done' },
      { key: 'n1', status_category: 'new' },
      { key: 'i1', status_category: 'indeterminate' },
      { key: 'n2', status_category: 'new' },
      { key: 'i2', status_category: 'indeterminate' },
    ];
    expect(sortIssues(issues).map((i) => i.key)).toEqual(['i1', 'i2', 'n1', 'n2', 'd1']);
  });
});

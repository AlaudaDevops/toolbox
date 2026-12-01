import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import EpicBoard from './EpicBoard';
import { roadmapAPI } from '../services/api';

vi.mock('../services/api', () => ({
  roadmapAPI: { getEpicBoard: vi.fn() },
  handleAPIError: (err) => ({ message: err.message }),
  getStoredAuth: () => ({ baseURL: 'https://jira.example.com/' }),
}));

const board = {
  project: 'AGENT',
  board_id: 1399,
  board_name: 'AGENT epic board',
  columns: [
    { id: 'col-1', name: 'Backlog (ranked)', statuses: ['待处理'] },
    { id: 'col-6', name: 'Done', statuses: ['已完成'] },
  ],
  pillars: [
    { key: 'AGENT-1', name: 'Agent Lifecycle' },
    { key: 'AGENT-2', name: 'Agent Gateway' },
  ],
  milestones: [
    { key: 'AGENT-580', name: 'Beyond one-shot', quarter: '2027Q1', pillar_key: 'AGENT-1', closed: false },
    { key: 'AGENT-218', name: 'MCP credentials', quarter: '2026Q4', pillar_key: 'AGENT-2', status: 'Cancelled', closed: true },
  ],
  fix_versions: ['AGP-v0.1.0', 'AGP-v0.2.0'],
  epics: [
    {
      key: 'AGENT-627', name: 'MVP phase 2', status: '待处理', column_id: 'col-1',
      fix_versions: [], milestone_keys: ['AGENT-580'], pillar_keys: ['AGENT-1'],
      assignee: { display_name: 'Daniel' },
      progress: { done: 1, in_progress: 1, todo: 0, cancelled: 2, total: 2 },
      issues: [
        { key: 'AGENT-701', name: 'Finished story', status: 'Done', status_category: 'done', assignee: { display_name: 'Qing' } },
        { key: 'AGENT-702', name: 'Story in flight', status: 'Developing', status_category: 'indeterminate' },
      ],
    },
    {
      key: 'AGENT-195', name: 'Laptop SSO', status: '已完成', column_id: 'col-6',
      fix_versions: ['AGP-v0.1.0'], milestone_keys: ['AGENT-218'], pillar_keys: ['AGENT-2'],
      progress: { done: 3, in_progress: 0, todo: 0, cancelled: 0, total: 3 },
      issues: [{ key: 'AGENT-196', name: 'SSO story', status: 'Done', status_category: 'done' }],
    },
    {
      key: 'AGENT-806', name: 'Leftovers', status: '待处理', column_id: 'col-1',
      fix_versions: [], milestone_keys: [], pillar_keys: [],
      progress: { done: 0, in_progress: 0, todo: 0, cancelled: 27, total: 0 },
      issues: [],
    },
  ],
};

const column = (name) => screen.getByRole('region', { name });
const cardKeys = () => Array.from(document.querySelectorAll('.eb-card')).map((c) => c.dataset.epic);

describe('EpicBoard', () => {
  beforeEach(() => {
    window.localStorage.clear();
    roadmapAPI.getEpicBoard.mockReset();
    roadmapAPI.getEpicBoard.mockResolvedValue(board);
  });

  it('lays epics out in the board columns with progress', async () => {
    render(<EpicBoard />);
    await screen.findByText('MVP phase 2');
    expect(within(column('Backlog (ranked)')).getByText('MVP phase 2')).toBeInTheDocument();
    expect(within(column('Done')).getByText('Laptop SSO')).toBeInTheDocument();
    expect(screen.getByText('1/2 done')).toBeInTheDocument();
    expect(screen.getByText('no issues yet')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'AGENT-627' })).toHaveAttribute('href', 'https://jira.example.com/browse/AGENT-627');
  });

  it('expands a card to list its issues, active ones first', async () => {
    render(<EpicBoard />);
    const toggle = await screen.findByRole('button', { name: 'Expand AGENT-627' });
    expect(screen.queryByText('Story in flight')).not.toBeInTheDocument();

    fireEvent.click(toggle);
    const list = screen.getByRole('list', { name: 'Issues in AGENT-627' });
    const rows = within(list).getAllByRole('listitem');
    expect(rows.map((r) => r.querySelector('.eb-issue__key').textContent)).toEqual(['AGENT-702', 'AGENT-701']);
    expect(within(list).getByText('Developing')).toBeInTheDocument();
    expect(within(list).getByText('Qing')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Collapse AGENT-627' }));
    expect(screen.queryByText('Story in flight')).not.toBeInTheDocument();
  });

  it('cannot expand an epic without issues', async () => {
    render(<EpicBoard />);
    expect(await screen.findByRole('button', { name: 'Expand AGENT-806' })).toBeDisabled();
  });

  it('expands and collapses all visible cards', async () => {
    render(<EpicBoard />);
    fireEvent.click(await screen.findByRole('button', { name: /expand all/i }));
    expect(screen.getByText('Story in flight')).toBeInTheDocument();
    expect(screen.getByText('SSO story')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /collapse all/i }));
    expect(screen.queryByText('SSO story')).not.toBeInTheDocument();
  });

  it('filters by fix version, pillar and milestone', async () => {
    render(<EpicBoard />);
    await screen.findByText('MVP phase 2');

    fireEvent.change(screen.getByLabelText('Fix version'), { target: { value: 'AGP-v0.1.0' } });
    expect(cardKeys()).toEqual(['AGENT-195']);

    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    fireEvent.change(screen.getByLabelText('Pillar'), { target: { value: 'AGENT-1' } });
    expect(cardKeys()).toEqual(['AGENT-627']);
    // milestone options narrow to the pillar
    const msOptions = within(screen.getByLabelText('Milestone')).getAllByRole('option').map((o) => o.value);
    expect(msOptions).toEqual(['', 'AGENT-580', '__none__']);

    fireEvent.change(screen.getByLabelText('Pillar'), { target: { value: '' } });
    fireEvent.change(screen.getByLabelText('Milestone'), { target: { value: '__none__' } });
    expect(cardKeys()).toEqual(['AGENT-806']);
  });

  it('remembers filters across mounts', async () => {
    const { unmount } = render(<EpicBoard />);
    await screen.findByText('MVP phase 2');
    fireEvent.change(screen.getByLabelText('Fix version'), { target: { value: 'AGP-v0.1.0' } });
    unmount();

    render(<EpicBoard />);
    await screen.findByText('Laptop SSO');
    expect(cardKeys()).toEqual(['AGENT-195']);
  });

  it('shows an error with a retry', async () => {
    roadmapAPI.getEpicBoard.mockRejectedValueOnce(new Error('Jira is down'));
    render(<EpicBoard />);
    expect(await screen.findByText('Jira is down')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /try again/i }));
    await waitFor(() => expect(screen.getByText('MVP phase 2')).toBeInTheDocument());
    expect(roadmapAPI.getEpicBoard).toHaveBeenCalledTimes(2);
  });
});

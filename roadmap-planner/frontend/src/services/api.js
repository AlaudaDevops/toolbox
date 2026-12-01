import axios from 'axios';

// Create axios instance with default configuration
// In development with Vite, leave baseURL empty so the dev-server proxy handles /api → http://localhost:8080
const apiBaseURL = import.meta.env?.VITE_API_URL ?? '';

const api = axios.create({
  baseURL: apiBaseURL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// Request interceptor to add authentication headers
api.interceptors.request.use(
  (config) => {
    const auth = getStoredAuth();
    if (auth) {
      config.headers['X-Jira-Username'] = auth.username;
      config.headers['X-Jira-Password'] = auth.password;
      config.headers['X-Jira-BaseURL'] = auth.baseURL;
      config.headers['X-Jira-Project'] = auth.project || 'DEVOPS';
    }
    return config;
  },
  (error) => {
    return Promise.reject(error);
  }
);

// Response interceptor to handle errors
api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401) {
      // Clear stored auth on unauthorized
      clearStoredAuth();
      window.location.reload();
    }
    return Promise.reject(error);
  }
);

// Auth storage helpers
const AUTH_STORAGE_KEY = 'roadmap_planner_auth';

export const getStoredAuth = () => {
  try {
    const stored = localStorage.getItem(AUTH_STORAGE_KEY);
    return stored ? JSON.parse(stored) : null;
  } catch {
    return null;
  }
};

export const setStoredAuth = (auth) => {
  localStorage.setItem(AUTH_STORAGE_KEY, JSON.stringify(auth));
};

export const clearStoredAuth = () => {
  localStorage.removeItem(AUTH_STORAGE_KEY);
};

// API methods
export const authAPI = {
  login: async (credentials) => {
    const response = await api.post('/api/auth/login', credentials);
    return response.data;
  },

  logout: async () => {
    const response = await api.post('/api/auth/logout');
    clearStoredAuth();
    return response.data;
  },

  status: async () => {
    const response = await api.get('/api/auth/status');
    return response.data;
  },
};

export const roadmapAPI = {
  getBasicData: async () => {
    const response = await api.get('/api/basic');
    return response.data;
  },

  // Filtering APIs for batch operations
  getMilestones: async (filters = {}) => {
    const params = new URLSearchParams();
    if (filters.pillarIds) {
      filters.pillarIds.forEach(id => params.append('pillar_id', id));
    }
    if (filters.quarters) {
      filters.quarters.forEach(quarter => params.append('quarter', quarter));
    }
    const response = await api.get(`/api/milestones?${params.toString()}`);
    return response.data;
  },

  getEpics: async (filters = {}) => {
    const params = new URLSearchParams();
    if (filters.milestoneIds) {
      filters.milestoneIds.forEach(id => params.append('milestone_id', id));
    }
    if (filters.pillarIds) {
      filters.pillarIds.forEach(id => params.append('pillar_id', id));
    }
    if (filters.components) {
      filters.components.forEach(component => params.append('component', component));
    }
    if (filters.versions) {
      filters.versions.forEach(version => params.append('version', version));
    }
    const response = await api.get(`/api/epics?${params.toString()}`);
    return response.data;
  },

  // Read-only epic kanban: columns by epic status, epics with their issues.
  // boardId overrides the server's jira.epic_boards mapping; omit it to use
  // the configured board for the session's project.
  getEpicBoard: async (boardId) => {
    const params = new URLSearchParams();
    if (boardId !== undefined && boardId !== null && boardId !== '') {
      params.append('board_id', boardId);
    }
    const query = params.toString();
    const response = await api.get(`/api/epic-board${query ? `?${query}` : ''}`);
    return response.data;
  },

  createMilestone: async (milestoneData) => {
    const response = await api.post('/api/milestones', milestoneData);
    return response.data;
  },

  updateMilestone: async (milestoneId, milestoneData) => {
    const response = await api.put(`/api/milestones/${milestoneId}`, milestoneData);
    return response.data;
  },

  createEpic: async (epicData) => {
    const response = await api.post('/api/epics', epicData);
    return response.data;
  },

  updateEpic: async (epicId, epicData) => {
    const response = await api.put(`/api/epics/${epicId}`, epicData);
    return response.data;
  },

  updateEpicMilestone: async (epicId, milestoneId) => {
    const response = await api.put(`/api/epics/${epicId}/milestone`, {
      milestone_id: milestoneId,
    });
    return response.data;
  },

  getComponentVersions: async (componentName) => {
    const response = await api.get(`/api/components/${componentName}/versions`);
    return response.data;
  },

  getAssignableUsers: async (issueKey, query = '') => {
    const params = new URLSearchParams();
    if (issueKey) {
      params.append('issueKey', issueKey);
    }
    if (query) {
      params.append('query', query);
    }

    const response = await api.get(`/api/users/assignable?${params.toString()}`);
    return response.data;
  },
};

export const metricsAPI = {
  // Get all available metrics
  listMetrics: async () => {
    const response = await api.get('/api/metrics');
    return response.data;
  },

  // Get specific metric with filters
  getMetric: async (name, filters = {}) => {
    const params = new URLSearchParams();
    if (filters.components) {
      filters.components.forEach(c => params.append('component', c));
    }
    const response = await api.get(`/api/metrics/${name}?${params.toString()}`);
    return response.data;
  },

  // Get all metrics summary
  getSummary: async (filters = {}) => {
    const params = new URLSearchParams();
    if (filters.components) {
      filters.components.forEach(c => params.append('component', c));
    }
    const response = await api.get(`/api/metrics/summary?${params.toString()}`);
    return response.data;
  },

  // Get collector status
  getStatus: async () => {
    const response = await api.get('/api/metrics/status');
    return response.data;
  },
};

export const contributionsAPI = {
  // Directory of known members.
  listMembers: async () => {
    const response = await api.get('/api/contributions/members');
    return response.data;
  },

  // Team rollup for a window. `from` / `to` are ISO YYYY-MM-DD; if
  // omitted, the backend defaults to the last 12 weeks (matches the
  // prototype).
  team: async (filters = {}) => {
    const params = new URLSearchParams();
    if (filters.from) params.set('from', filters.from);
    if (filters.to) params.set('to', filters.to);
    if (filters.pillar) params.set('pillar', filters.pillar);
    if (filters.component) params.set('component', filters.component);
    const response = await api.get(`/api/contributions/team?${params.toString()}`);
    return response.data;
  },

  member: async (id, filters = {}) => {
    const params = new URLSearchParams();
    if (filters.from) params.set('from', filters.from);
    if (filters.to) params.set('to', filters.to);
    const response = await api.get(`/api/contributions/members/${id}?${params.toString()}`);
    return response.data;
  },

  // Update editable identity fields on a member. Only `github_login`,
  // `display_name` and `pillar_id` are accepted today; the backend
  // triggers an aggregator rebuild after the upsert so PR/review counts
  // refresh against the new linkage on the next read.
  updateMember: async (id, payload) => {
    const response = await api.patch(`/api/contributions/members/${id}`, payload);
    return response.data;
  },

  // Aggregate review-network density (orphan rate, p50/p90 first-review
  // latency, cross-pillar review %). Powers the panel on the Team tab.
  network: async (filters = {}) => {
    const params = new URLSearchParams();
    if (filters.from) params.set('from', filters.from);
    if (filters.to) params.set('to', filters.to);
    const response = await api.get(`/api/contributions/network?${params.toString()}`);
    return response.data;
  },

  // Weekly PR-merged + Jira-done counts grouped by pillar. Powers the
  // throughput-by-pillar stack chart on the Team tab.
  pillars: async (filters = {}) => {
    const params = new URLSearchParams();
    if (filters.from) params.set('from', filters.from);
    if (filters.to) params.set('to', filters.to);
    const response = await api.get(`/api/contributions/pillars?${params.toString()}`);
    return response.data;
  },

  // Last-sync timestamps per source (jira / github).
  status: async () => {
    const response = await api.get('/api/contributions/status');
    return response.data;
  },
};

// Error handling helper
export const handleAPIError = (error) => {
  if (error.response) {
    // Server responded with error status
    const message = error.response.data?.error || error.response.data?.message || 'Server error';
    return {
      message,
      status: error.response.status,
      data: error.response.data,
    };
  } else if (error.request) {
    // Request was made but no response received
    return {
      message: 'Network error - please check your connection',
      status: 0,
      data: null,
    };
  } else {
    // Something else happened
    return {
      message: error.message || 'An unexpected error occurred',
      status: 0,
      data: null,
    };
  }
};

export default api;

export type NodeStatus = 'RUNNING' | 'WAITING_HUMAN' | 'DONE' | 'PENDING' | 'PAUSED';

export type NodeRole = 'planner' | 'coding' | 'shell' | 'human_gate';

export type PaneId = 'tree' | 'human' | 'console';

export interface RunnerInfo {
  profile: string;
  activeAdapter: string;
  networkLabel: string;
  runtime: string;
  isMockMode: boolean;
}

export interface TaskNode {
  id: string;
  name: string;
  path: string;
  depth: number;
  role: NodeRole;
  status: NodeStatus;
  goal: string;
  branch?: string;
  repoUrl?: string;
  repoPath?: string;
  baseBranch?: string;
  worktreePath?: string;
  waitingQuestion?: string;
  contextHistory?: string;
  chatHistory?: string;
  summary?: string;
  children: TaskNode[];
}

export interface TreeSnapshot {
  runner: RunnerInfo;
  roots: TaskNode[];
}

export interface CreateRootTaskPayload {
  name: string;
  goal: string;
  role: NodeRole;
  repoUrl: string;
  repoPath: string;
  baseBranch: string;
}

export interface UpdateNodeRepoPayload {
  repoUrl: string;
  repoPath: string;
  baseBranch: string;
  clone: boolean;
}

export interface AddChildTaskPayload {
  parentId: string;
  name: string;
  role: NodeRole;
  goal: string;
}

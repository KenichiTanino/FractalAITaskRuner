import {
  AddChildTaskPayload,
  CreateRootTaskPayload,
  NodeStatus,
  TaskNode,
  TreeSnapshot,
  UpdateNodeRepoPayload,
} from '../types';

const INITIAL_MOCK_SNAPSHOT: TreeSnapshot = {
  runner: {
    profile: 'home',
    activeAdapter: 'agy (oneshot)',
    networkLabel: 'Direct (No Proxy)',
    runtime: 'local',
    isMockMode: true,
  },
  roots: [
    {
      id: 'root-001',
      name: 'root-001_auth-refactor',
      path: './tasks/root-001_auth-refactor',
      depth: 0,
      role: 'planner',
      status: 'RUNNING',
      goal: '認証基盤をJWTミドルウェアへ刷新し、既存エンドポイントの検証を通す',
      branch: 'agent/root-001_auth-refactor',
      worktreePath: '.worktrees/root-001_auth-refactor',
      contextHistory: '[SYSTEM] Initialized root task with autopilot oneshot mode.',
      children: [
        {
          id: '01_backend',
          name: '01_backend',
          path: './tasks/root-001_auth-refactor/01_backend',
          depth: 1,
          role: 'planner',
          status: 'RUNNING',
          goal: 'バックエンドAPIの認証ミドルウェアとテストを整備する',
          branch: 'agent/root-001/01_backend',
          children: [
            {
              id: '01_db-schema',
              name: '01_db-schema',
              path: './tasks/root-001_auth-refactor/01_backend/01_db-schema',
              depth: 2,
              role: 'coding',
              status: 'DONE',
              goal: 'refresh_tokens テーブルおよびマイグレーション追加',
              branch: 'agent/root-001/01_backend/01_db-schema',
              summary: 'refresh_tokens テーブルを作成し、pytest 3件が通過。親ブランチへマージ済み。',
              children: [],
            },
            {
              id: '02_api-endpoints',
              name: '02_api-endpoints',
              path: './tasks/root-001_auth-refactor/01_backend/02_api-endpoints',
              depth: 2,
              role: 'planner',
              status: 'RUNNING',
              goal: '各APIエンドポイントにJWT検証を適用する',
              branch: 'agent/root-001/01_backend/02_api-endpoints',
              children: [
                {
                  id: '01_auth',
                  name: '01_auth',
                  path: './tasks/root-001_auth-refactor/01_backend/02_api-endpoints/01_auth',
                  depth: 3,
                  role: 'coding',
                  status: 'RUNNING',
                  goal: 'POST /auth/login と /auth/refresh の実装',
                  branch: 'agent/root-001/01_backend/02_api-endpoints/01_auth',
                  worktreePath: '.worktrees/01_auth',
                  children: [],
                },
                {
                  id: '02_user-endpoint',
                  name: '02_user-endpoint',
                  path: './tasks/root-001_auth-refactor/01_backend/02_api-endpoints/02_user-endpoint',
                  depth: 3,
                  role: 'coding',
                  status: 'WAITING_HUMAN',
                  goal: 'GET /users/me のJWTミドルウェア適用とレスポンス検証',
                  branch: 'agent/root-001/01_backend/02_api-endpoints/02_user-endpoint',
                  worktreePath: '.worktrees/02_user-endpoint',
                  waitingQuestion:
                    'GET /users/me のレスポンスに `roles` 配列を含める破壊的変更が必要ですが、既存クライアント互換性を優先して別フィールドにしますか？',
                  contextHistory:
                    '[HUMAN 14:12] 既存フィールド `role` は残しつつ拡張を検討してください。',
                  children: [],
                },
              ],
            },
          ],
        },
        {
          id: '02_frontend',
          name: '02_frontend',
          path: './tasks/root-001_auth-refactor/02_frontend',
          depth: 1,
          role: 'coding',
          status: 'PENDING',
          goal: 'ログイン画面のトークンリフレッシュ対応',
          branch: 'agent/root-001/02_frontend',
          children: [],
        },
      ],
    },
  ],
};

let mockState: TreeSnapshot = structuredClone(INITIAL_MOCK_SNAPSHOT);

function updateNodeInTree(
  nodes: TaskNode[],
  id: string,
  updater: (node: TaskNode) => TaskNode
): TaskNode[] {
  return nodes.map((node) => {
    if (node.id === id) {
      return updater({ ...node });
    }
    if (node.children.length > 0) {
      return {
        ...node,
        children: updateNodeInTree(node.children, id, updater),
      };
    }
    return node;
  });
}

function setSubtreeStatus(node: TaskNode, status: NodeStatus): TaskNode {
  return {
    ...node,
    status,
    children: node.children.map((c) => setSubtreeStatus(c, status)),
  };
}

export async function fetchTreeSnapshot(): Promise<TreeSnapshot> {
  try {
    const res = await fetch('/api/tree');
    if (res.ok) {
      const data = (await res.json()) as TreeSnapshot;
      return {
        ...data,
        roots: Array.isArray(data.roots) ? data.roots : [],
        runner: { ...data.runner, isMockMode: false },
      };
    }
  } catch {
    // Fallback to interactive mock mode when Go backend is not running.
  }
  return structuredClone(mockState);
}

export async function submitHumanAnswer(nodeId: string, answer: string): Promise<void> {
  try {
    const res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/answer`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ answer }),
    });
    if (res.ok) return;
  } catch {
    // fallback
  }
  mockState = {
    ...mockState,
    roots: updateNodeInTree(mockState.roots, nodeId, (node) => ({
      ...node,
      status: 'RUNNING',
      waitingQuestion: undefined,
      contextHistory: `${node.contextHistory ?? ''}\n[ANSWER] ${answer}`.trim(),
    })),
  };
}

export async function updateNodeGoal(nodeId: string, goal: string): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/goal`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ goal }),
    });
  } catch {
    // fallback in preview mock mode when Go backend is not running
    mockState = {
      ...mockState,
      roots: updateNodeInTree(mockState.roots, nodeId, (node) => ({
        ...node,
        goal,
      })),
    };
    return;
  }
  if (!res.ok) {
    const msg = (await res.text()).trim();
    throw new Error(msg || `Goal の更新に失敗しました (${res.status})`);
  }
}

export async function sendChatMessage(nodeId: string, message: string): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/chat`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ message }),
    });
  } catch {
    // fallback in preview mock mode when Go backend is not running
    const now = new Date().toTimeString().slice(0, 8);
    mockState = {
      ...mockState,
      roots: updateNodeInTree(mockState.roots, nodeId, (node) => ({
        ...node,
        status: 'RUNNING',
        chatHistory: `${node.chatHistory ? `${node.chatHistory}\n\n` : ''}## [HUMAN ${now}]\n${message}\n\n## [ASSISTANT ${now}]\n(mock mode) メッセージを受信しました。`,
      })),
    };
    return;
  }
  if (!res.ok) {
    const msg = (await res.text()).trim();
    throw new Error(msg || `チャット送信・タスク起動に失敗しました (${res.status})`);
  }
}

export async function togglePauseSubtree(nodeId: string, pause: boolean): Promise<void> {
  try {
    const res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/pause`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ pause }),
    });
    if (res.ok) return;
  } catch {
    // fallback
  }
  mockState = {
    ...mockState,
    roots: updateNodeInTree(mockState.roots, nodeId, (node) =>
      setSubtreeStatus(node, pause ? 'PAUSED' : 'RUNNING')
    ),
  };
}

export async function addChildTask(payload: AddChildTaskPayload): Promise<void> {
  try {
    const res = await fetch(`/api/nodes/${encodeURIComponent(payload.parentId)}/children`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (res.ok) return;
  } catch {
    // fallback
  }
  mockState = {
    ...mockState,
    roots: updateNodeInTree(mockState.roots, payload.parentId, (parent) => ({
      ...parent,
      children: [
        ...parent.children,
        {
          id: `${parent.id}_${payload.name}`,
          name: payload.name,
          path: `${parent.path}/${payload.name}`,
          depth: parent.depth + 1,
          role: payload.role,
          status: 'PENDING',
          goal: payload.goal || `${payload.name} を実装する`,
          branch: `${parent.branch ?? 'agent'}/${payload.name}`,
          children: [],
        },
      ],
    })),
  };
}

export async function createRepository(repoPath: string, baseBranch: string): Promise<string> {
  let res: Response;
  try {
    res = await fetch('/api/repos', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ repoPath, baseBranch }),
    });
  } catch {
    // Fallback for preview mock mode when Go backend is not running.
    return repoPath;
  }
  if (!res.ok) {
    const msg = (await res.text()).trim();
    throw new Error(msg || `リポジトリの作成に失敗しました (${res.status})`);
  }
  const data = (await res.json()) as { repoPath: string };
  return data.repoPath;
}

export async function cloneRepository(
  repoUrl: string,
  repoPath: string,
  baseBranch: string,
  taskName: string
): Promise<{ repoPath: string; baseBranch: string }> {
  let res: Response;
  try {
    res = await fetch('/api/repos/clone', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ repoUrl, repoPath, baseBranch, taskName }),
    });
  } catch {
    return { repoPath: repoPath || `./work/${taskName}`, baseBranch: baseBranch || 'main' };
  }
  if (!res.ok) {
    const msg = (await res.text()).trim();
    throw new Error(msg || `リポジトリの clone に失敗しました (${res.status})`);
  }
  const data = (await res.json()) as { repoPath: string; baseBranch: string };
  return { repoPath: data.repoPath, baseBranch: data.baseBranch };
}

export async function updateNodeRepo(
  nodeId: string,
  payload: UpdateNodeRepoPayload
): Promise<{ repoUrl: string; repoPath: string; baseBranch: string }> {
  let res: Response;
  try {
    res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/repo`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  } catch {
    const nextPath = payload.repoPath || (payload.clone ? `./work/${nodeId}` : '');
    mockState = {
      ...mockState,
      roots: updateNodeInTree(mockState.roots, nodeId, (node) => ({
        ...node,
        repoUrl: payload.repoUrl,
        repoPath: nextPath,
        baseBranch: payload.baseBranch,
      })),
    };
    return {
      repoUrl: payload.repoUrl,
      repoPath: nextPath,
      baseBranch: payload.baseBranch,
    };
  }
  if (!res.ok) {
    const msg = (await res.text()).trim();
    throw new Error(msg || `リポジトリ設定の更新に失敗しました (${res.status})`);
  }
  const data = (await res.json()) as {
    repoUrl: string;
    repoPath: string;
    baseBranch: string;
  };
  return {
    repoUrl: data.repoUrl,
    repoPath: data.repoPath,
    baseBranch: data.baseBranch,
  };
}

export async function createRootTask(payload: CreateRootTaskPayload): Promise<void> {
  let res: Response;
  try {
    res = await fetch('/api/roots', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  } catch {
    const id = payload.name.trim() || `root-${Date.now()}`;
    mockState = {
      ...mockState,
      roots: [
        ...mockState.roots,
        {
          id,
          name: id,
          path: `./tasks/${id}`,
          depth: 0,
          role: payload.role,
          status: 'PENDING',
          goal: payload.goal,
          branch: `agent/${id}`,
          repoUrl: payload.repoUrl,
          repoPath: payload.repoPath,
          baseBranch: payload.baseBranch,
          children: [],
        },
      ],
    };
    return;
  }
  if (!res.ok) {
    const msg = (await res.text()).trim();
    throw new Error(msg || `タスクの起票に失敗しました (${res.status})`);
  }
}

export async function fetchGitDiff(nodeId: string): Promise<string> {
  try {
    const res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/diff`);
    if (res.ok) {
      const data = (await res.json()) as { diff: string };
      return data.diff;
    }
  } catch {
    // fallback
  }
  return [
    `diff --git a/src/api/users.py b/src/api/users.py`,
    `index 83a12f0..91c4b22 100644`,
    `--- a/src/api/users.py`,
    `+++ b/src/api/users.py`,
    `@@ -12,6 +12,11 @@ from fastapi import APIRouter, Depends`,
    `+from app.auth import require_jwt_claims`,
    ` `,
    ` router = APIRouter()`,
    ` `,
    `-@router.get("/users/me")`,
    `-def get_me(user=Depends(get_current_user)):`,
    `+@router.get("/users/me")`,
    `+def get_me(claims=Depends(require_jwt_claims)):`,
    `+    # Node: ${nodeId} (Autopilot oneshot edit)`,
    `     return {"id": claims.sub, "role": claims.role}`,
  ].join('\n');
}

export async function setTakeOverMode(nodeId: string, takeOver: boolean): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`/api/nodes/${encodeURIComponent(nodeId)}/takeover`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ takeOver }),
    });
  } catch {
    // ignore in preview mock mode when Go backend is not running
    return;
  }
  if (!res.ok) {
    const msg = (await res.text()).trim();
    throw new Error(msg || `Take Over の切替に失敗しました (${res.status})`);
  }
}

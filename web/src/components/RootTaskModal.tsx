import React, { useState } from 'react';
import { FolderPlus, X } from 'lucide-react';
import { createRepository } from '../api/client';
import { CreateRootTaskPayload, NodeRole } from '../types';

interface RootTaskModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSubmit: (payload: CreateRootTaskPayload) => Promise<void>;
}

export function RootTaskModal({ isOpen, onClose, onSubmit }: RootTaskModalProps) {
  const [name, setName] = useState('root-002_new-feature');
  const [goal, setGoal] = useState('');
  const [role, setRole] = useState<NodeRole>('planner');
  const [repoPath, setRepoPath] = useState('');
  const [baseBranch, setBaseBranch] = useState('main');
  const [submitting, setSubmitting] = useState(false);
  const [creatingRepo, setCreatingRepo] = useState(false);
  const [repoNotice, setRepoNotice] = useState<string | null>(null);
  const [repoError, setRepoError] = useState<string | null>(null);

  if (!isOpen) return null;

  const handleCreateRepo = async () => {
    const target = repoPath.trim();
    setRepoNotice(null);
    setRepoError(null);
    if (!target) {
      setRepoError('作成先のパスを入力してください（例: ./repos/my-repo）');
      return;
    }
    setCreatingRepo(true);
    try {
      const createdPath = await createRepository(target, baseBranch.trim() || 'main');
      setRepoPath(createdPath);
      setRepoNotice(`新規リポジトリを作成しました: ${createdPath}`);
    } catch (err) {
      setRepoError(err instanceof Error ? err.message : 'リポジトリの作成に失敗しました');
    } finally {
      setCreatingRepo(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || !goal.trim()) return;
    setSubmitting(true);
    try {
      await onSubmit({
        name: name.trim(),
        goal: goal.trim(),
        role,
        repoPath: repoPath.trim(),
        baseBranch: baseBranch.trim() || 'main',
      });
      setGoal('');
      onClose();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="w-full max-w-lg rounded-lg border border-slate-700 bg-slate-900 shadow-2xl">
        <div className="flex items-center justify-between border-b border-slate-800 px-4 py-3">
          <h2 className="font-mono text-sm font-semibold text-slate-100">
            + New Root Task
          </h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="space-y-3 p-4 text-xs">
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block font-mono text-slate-400">Task ID / Dir Name</label>
              <input
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 focus:border-sky-500 focus:outline-none"
              />
            </div>
            <div>
              <label className="mb-1 block font-mono text-slate-400">Role</label>
              <select
                value={role}
                onChange={(e) => setRole(e.target.value as NodeRole)}
                className="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 focus:border-sky-500 focus:outline-none"
              >
                <option value="planner">planner</option>
                <option value="coding">coding</option>
                <option value="shell">shell</option>
                <option value="human_gate">human_gate</option>
              </select>
            </div>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div className="col-span-2">
              <label className="mb-1 block font-mono text-slate-400">Repository Path</label>
              <div className="flex gap-1.5">
                <input
                  type="text"
                  value={repoPath}
                  onChange={(e) => {
                    setRepoPath(e.target.value);
                    setRepoNotice(null);
                    setRepoError(null);
                  }}
                  placeholder="./repos/my-project"
                  className="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
                <button
                  type="button"
                  disabled={creatingRepo || submitting}
                  onClick={handleCreateRepo}
                  title="指定したパスに新規Gitリポジトリを作成（git init + 初回空コミット）"
                  className="inline-flex shrink-0 items-center gap-1 rounded border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-1.5 font-mono font-medium text-emerald-300 transition hover:bg-emerald-500/25 disabled:opacity-50"
                >
                  <FolderPlus className="h-3.5 w-3.5" />
                  {creatingRepo ? '作成中...' : 'New'}
                </button>
              </div>
              {repoNotice && (
                <p className="mt-1 font-mono text-[11px] text-emerald-400 break-all">
                  {repoNotice}
                </p>
              )}
              {repoError && (
                <p className="mt-1 font-mono text-[11px] text-rose-400 break-all">
                  {repoError}
                </p>
              )}
            </div>
            <div>
              <label className="mb-1 block font-mono text-slate-400">Base Branch</label>
              <input
                type="text"
                value={baseBranch}
                onChange={(e) => setBaseBranch(e.target.value)}
                className="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 focus:border-sky-500 focus:outline-none"
              />
            </div>
          </div>

          <div>
            <label className="mb-1 block font-mono text-slate-400">Spec Goal</label>
            <textarea
              required
              rows={3}
              value={goal}
              onChange={(e) => setGoal(e.target.value)}
              placeholder="タスクの達成目標や制約を入力..."
              className="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-slate-100 focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded border border-slate-700 px-3 py-1.5 text-slate-300 hover:bg-slate-800"
            >
              キャンセル
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="rounded bg-sky-600 px-3 py-1.5 font-medium text-white hover:bg-sky-500 disabled:opacity-50"
            >
              {submitting ? '起票中...' : 'タスクを起票'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

import React, { useState } from 'react';
import { Download, FolderPlus, X } from 'lucide-react';
import { cloneRepository, createRepository } from '../api/client';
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
  const [repoUrl, setRepoUrl] = useState('');
  const [repoPath, setRepoPath] = useState('');
  const [baseBranch, setBaseBranch] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [creatingRepo, setCreatingRepo] = useState(false);
  const [cloningRepo, setCloningRepo] = useState(false);
  const [repoNotice, setRepoNotice] = useState<string | null>(null);
  const [repoError, setRepoError] = useState<string | null>(null);
  const [submitError, setSubmitError] = useState<string | null>(null);

  if (!isOpen) return null;

  const handleCloneRepo = async () => {
    const url = repoUrl.trim();
    setRepoNotice(null);
    setRepoError(null);
    if (!url) {
      setRepoError('clone 元のリポジトリ URL を入力してください');
      return;
    }
    setCloningRepo(true);
    try {
      const result = await cloneRepository(
        url,
        repoPath.trim(),
        baseBranch.trim(),
        name.trim() || 'task-repo'
      );
      setRepoPath(result.repoPath);
      setBaseBranch(result.baseBranch);
      setRepoNotice(`clone しました: ${result.repoPath} (${result.baseBranch})`);
    } catch (err) {
      setRepoError(err instanceof Error ? err.message : 'clone に失敗しました');
    } finally {
      setCloningRepo(false);
    }
  };

  const handleCreateRepo = async () => {
    const target = repoPath.trim();
    setRepoNotice(null);
    setRepoError(null);
    if (!target) {
      setRepoError('作成先のパスを入力してください（例: ./work/my-repo）');
      return;
    }
    setCreatingRepo(true);
    try {
      const createdPath = await createRepository(target, baseBranch.trim() || 'main');
      setRepoPath(createdPath);
      if (!baseBranch.trim()) {
        setBaseBranch('main');
      }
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
    setSubmitError(null);
    try {
      await onSubmit({
        name: name.trim(),
        goal: goal.trim(),
        role,
        repoUrl: repoUrl.trim(),
        repoPath: repoPath.trim(),
        baseBranch: baseBranch.trim(),
      });
      setGoal('');
      setRepoUrl('');
      setRepoPath('');
      setBaseBranch('');
      setRepoNotice(null);
      setRepoError(null);
      onClose();
    } catch (err) {
      setSubmitError(err instanceof Error ? err.message : 'タスクの起票に失敗しました');
    } finally {
      setSubmitting(false);
    }
  };

  const repoBusy = creatingRepo || cloningRepo || submitting;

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

          <div className="rounded-md border border-slate-800 bg-slate-950/40 p-2.5 space-y-2.5">
            <div>
              <label className="mb-1 block font-mono text-slate-400">
                Repository URL (Clone 元・任意)
              </label>
              <div className="flex gap-1.5">
                <input
                  type="text"
                  value={repoUrl}
                  onChange={(e) => {
                    setRepoUrl(e.target.value);
                    setRepoNotice(null);
                    setRepoError(null);
                  }}
                  placeholder="https://github.com/user/repo.git"
                  className="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
                <button
                  type="button"
                  disabled={repoBusy}
                  onClick={handleCloneRepo}
                  title="指定URLをローカルパス（空なら ./work/<タスク名>）へ git clone"
                  className="inline-flex shrink-0 items-center gap-1 rounded border border-sky-500/40 bg-sky-500/15 px-2.5 py-1.5 font-mono font-medium text-sky-300 transition hover:bg-sky-500/25 disabled:opacity-50"
                >
                  <Download className="h-3.5 w-3.5" />
                  {cloningRepo ? 'Clone中...' : 'Clone'}
                </button>
              </div>
              <p className="mt-1 text-[10px] text-slate-500">
                URL を入力して起票すると自動 clone されます（保存先パスが空なら ./work/&lt;タスク名&gt;）。
              </p>
            </div>

            <div className="grid grid-cols-3 gap-3">
              <div className="col-span-2">
                <label className="mb-1 block font-mono text-slate-400">
                  Repository Path (ローカル保存先)
                </label>
                <div className="flex gap-1.5">
                  <input
                    type="text"
                    value={repoPath}
                    onChange={(e) => {
                      setRepoPath(e.target.value);
                      setRepoNotice(null);
                      setRepoError(null);
                    }}
                    placeholder="./work/my-project"
                    className="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                  />
                  <button
                    type="button"
                    disabled={repoBusy}
                    onClick={handleCreateRepo}
                    title="指定したパスに新規Gitリポジトリを作成（git init + 初回空コミット）"
                    className="inline-flex shrink-0 items-center gap-1 rounded border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-1.5 font-mono font-medium text-emerald-300 transition hover:bg-emerald-500/25 disabled:opacity-50"
                  >
                    <FolderPlus className="h-3.5 w-3.5" />
                    {creatingRepo ? '作成中...' : 'New'}
                  </button>
                </div>
              </div>
              <div>
                <label className="mb-1 block font-mono text-slate-400">Base Branch</label>
                <input
                  type="text"
                  value={baseBranch}
                  onChange={(e) => setBaseBranch(e.target.value)}
                  placeholder="デフォルト"
                  className="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
              </div>
            </div>

            {repoNotice && (
              <p className="font-mono text-[11px] text-emerald-400 break-all">{repoNotice}</p>
            )}
            {repoError && (
              <p className="font-mono text-[11px] text-rose-400 break-all">{repoError}</p>
            )}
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

          {submitError && (
            <p className="font-mono text-[11px] text-rose-400 break-all">{submitError}</p>
          )}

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
              disabled={repoBusy}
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

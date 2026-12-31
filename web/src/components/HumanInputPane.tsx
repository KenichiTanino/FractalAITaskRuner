import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle,
  Bot,
  Check,
  CheckCircle2,
  Download,
  FolderGit2,
  GitBranch,
  History,
  Maximize2,
  MessageSquare,
  MessageSquarePlus,
  Minimize2,
  Pause,
  Pencil,
  Play,
  Plus,
  Send,
  User,
  X,
} from 'lucide-react';
import { AddChildTaskPayload, NodeRole, TaskNode, UpdateNodeRepoPayload } from '../types';

interface ChatEntry {
  role: string;
  time: string;
  body: string;
}

function parseChatMarkdown(md?: string): ChatEntry[] {
  if (!md?.trim()) return [];
  const entries: ChatEntry[] = [];
  const regex = /^## \[([^\s\]]+)(?:\s+([^\]]+))?\]\s*$/gm;
  let match: RegExpExecArray | null;
  const headers: { role: string; time: string; start: number; end: number }[] = [];
  while ((match = regex.exec(md)) !== null) {
    headers.push({
      role: match[1].toUpperCase(),
      time: match[2] ?? '',
      start: match.index,
      end: regex.lastIndex,
    });
  }
  if (headers.length === 0) {
    return [{ role: 'CHAT', time: '', body: md.trim() }];
  }
  for (let i = 0; i < headers.length; i++) {
    const h = headers[i];
    const nextStart = i + 1 < headers.length ? headers[i + 1].start : md.length;
    entries.push({
      role: h.role,
      time: h.time,
      body: md.slice(h.end, nextStart).trim(),
    });
  }
  return entries;
}

interface HumanInputPaneProps {
  node: TaskNode | null;
  isMaximized: boolean;
  onMinimize: () => void;
  onToggleMaximize: () => void;
  onOpenNewRoot: () => void;
  onSubmitAnswer: (nodeId: string, answer: string) => Promise<void>;
  onUpdateGoal: (nodeId: string, goal: string) => Promise<void>;
  onUpdateRepo: (nodeId: string, payload: UpdateNodeRepoPayload) => Promise<void>;
  onSendChat: (nodeId: string, message: string) => Promise<void>;
  onTogglePause: (nodeId: string, pause: boolean) => Promise<void>;
  onAddChild: (payload: AddChildTaskPayload) => Promise<void>;
}

export function HumanInputPane({
  node,
  isMaximized,
  onMinimize,
  onToggleMaximize,
  onOpenNewRoot,
  onSubmitAnswer,
  onUpdateGoal,
  onUpdateRepo,
  onSendChat,
  onTogglePause,
  onAddChild,
}: HumanInputPaneProps) {
  const [answerText, setAnswerText] = useState('');
  const [chatText, setChatText] = useState('');
  const [childName, setChildName] = useState('');
  const [childRole, setChildRole] = useState<NodeRole>('coding');
  const [childGoal, setChildGoal] = useState('');
  const [busy, setBusy] = useState(false);
  const [isEditingGoal, setIsEditingGoal] = useState(false);
  const [goalDraft, setGoalDraft] = useState('');
  const [savingGoal, setSavingGoal] = useState(false);
  const [goalError, setGoalError] = useState<string | null>(null);
  const [isEditingRepo, setIsEditingRepo] = useState(false);
  const [repoUrlDraft, setRepoUrlDraft] = useState('');
  const [repoPathDraft, setRepoPathDraft] = useState('');
  const [baseBranchDraft, setBaseBranchDraft] = useState('');
  const [savingRepo, setSavingRepo] = useState(false);
  const [repoNotice, setRepoNotice] = useState<string | null>(null);
  const [repoError, setRepoError] = useState<string | null>(null);
  const [chatNotice, setChatNotice] = useState<string | null>(null);
  const [chatError, setChatError] = useState<string | null>(null);
  const chatEndRef = useRef<HTMLDivElement | null>(null);

  const chatEntries = useMemo(() => parseChatMarkdown(node?.chatHistory), [node?.chatHistory]);

  useEffect(() => {
    setIsEditingGoal(false);
    setGoalDraft('');
    setGoalError(null);
    setIsEditingRepo(false);
    setRepoNotice(null);
    setRepoError(null);
  }, [node?.id]);

  const startEditRepo = () => {
    if (!node) return;
    setRepoUrlDraft(node.repoUrl ?? '');
    setRepoPathDraft(node.repoPath ?? '');
    setBaseBranchDraft(node.baseBranch ?? '');
    setRepoNotice(null);
    setRepoError(null);
    setIsEditingRepo(true);
  };

  const cancelEditRepo = () => {
    setIsEditingRepo(false);
    setRepoError(null);
  };

  const saveRepo = async (clone: boolean) => {
    if (!node || savingRepo) return;
    if (clone && !repoUrlDraft.trim()) {
      setRepoError('clone 元のリポジトリ URL を入力してください');
      return;
    }
    setSavingRepo(true);
    setRepoNotice(null);
    setRepoError(null);
    try {
      await onUpdateRepo(node.id, {
        repoUrl: repoUrlDraft.trim(),
        repoPath: repoPathDraft.trim(),
        baseBranch: baseBranchDraft.trim(),
        clone,
      });
      setIsEditingRepo(false);
      setRepoNotice(clone ? 'リポジトリを clone して設定しました。' : 'リポジトリ設定を保存しました。');
    } catch (err) {
      setRepoError(
        err instanceof Error
          ? err.message
          : clone
          ? 'リポジトリの clone に失敗しました。'
          : 'リポジトリ設定の保存に失敗しました。'
      );
    } finally {
      setSavingRepo(false);
    }
  };

  const startEditGoal = () => {
    if (!node) return;
    setGoalDraft(node.goal ?? '');
    setGoalError(null);
    setIsEditingGoal(true);
  };

  const cancelEditGoal = () => {
    setIsEditingGoal(false);
    setGoalError(null);
  };

  const saveGoal = async () => {
    if (!node || savingGoal) return;
    setSavingGoal(true);
    setGoalError(null);
    try {
      await onUpdateGoal(node.id, goalDraft.trim());
      setIsEditingGoal(false);
    } catch (err) {
      setGoalError(err instanceof Error ? err.message : 'Goal の保存に失敗しました。');
    } finally {
      setSavingGoal(false);
    }
  };

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' });
  }, [node?.id, chatEntries.length]);

  const handleAnswer = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!node || !answerText.trim()) return;
    setBusy(true);
    try {
      await onSubmitAnswer(node.id, answerText.trim());
      setAnswerText('');
    } finally {
      setBusy(false);
    }
  };

  const submitChat = async () => {
    if (!node || !chatText.trim() || busy) return;
    setBusy(true);
    setChatNotice(null);
    setChatError(null);
    try {
      await onSendChat(node.id, chatText.trim());
      setChatText('');
      setChatNotice('送信して AI タスクを起動しました。返答は CHAT.md に追記されます。');
    } catch (err) {
      setChatError(
        err instanceof Error ? err.message : 'チャット送信・タスク起動に失敗しました。'
      );
    } finally {
      setBusy(false);
    }
  };

  const handleChatSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    await submitChat();
  };

  const handleAddChild = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!node || !childName.trim()) return;
    setBusy(true);
    try {
      await onAddChild({
        parentId: node.id,
        name: childName.trim(),
        role: childRole,
        goal: childGoal.trim(),
      });
      setChildName('');
      setChildGoal('');
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="flex h-full min-h-0 flex-col bg-slate-950">
      <div className="flex items-center justify-between border-b border-slate-800 bg-slate-900 px-3 py-2">
        <div className="flex items-center gap-2 font-mono text-xs font-semibold text-slate-200">
          <MessageSquarePlus className="h-3.5 w-3.5 text-amber-400" />
          <span>PANE B: HUMAN INPUT</span>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            title="ペインを格納"
            onClick={onMinimize}
            className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
          >
            <Minimize2 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            title={isMaximized ? '元のサイズに戻す' : '単一最大化'}
            onClick={onToggleMaximize}
            className={`rounded p-1 hover:bg-slate-800 ${
              isMaximized ? 'text-sky-400' : 'text-slate-400 hover:text-slate-100'
            }`}
          >
            <Maximize2 className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-4 space-y-4 text-xs">
        {!node ? (
          <div className="rounded border border-slate-800 bg-slate-900/50 p-6 text-center text-slate-400">
            左のツリーから操作対象のタスクノードを選択してください。
          </div>
        ) : (
          <>
            {/* Target header & top actions */}
            <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-3 space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <div className="font-mono text-sm font-semibold text-slate-100">
                    {node.name}{' '}
                    <span className="text-xs font-normal text-slate-400">
                      (Depth:{node.depth} / {node.role})
                    </span>
                  </div>
                  {node.branch && (
                    <div className="mt-0.5 flex items-center gap-1 font-mono text-[11px] text-slate-400">
                      <GitBranch className="h-3 w-3 text-sky-400" />
                      <span>{node.branch}</span>
                    </div>
                  )}
                </div>

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => onTogglePause(node.id, node.status !== 'PAUSED')}
                    className={`inline-flex items-center gap-1 rounded border px-2.5 py-1 font-mono text-[11px] transition ${
                      node.status === 'PAUSED'
                        ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
                        : 'border-rose-500/40 bg-rose-500/15 text-rose-300 hover:bg-rose-500/25'
                    }`}
                  >
                    {node.status === 'PAUSED' ? (
                      <>
                        <Play className="h-3 w-3" /> Resume Subtree
                      </>
                    ) : (
                      <>
                        <Pause className="h-3 w-3" /> Pause Subtree
                      </>
                    )}
                  </button>
                  <button
                    type="button"
                    onClick={onOpenNewRoot}
                    className="inline-flex items-center gap-1 rounded border border-slate-700 bg-slate-800 px-2.5 py-1 font-mono text-[11px] text-slate-200 hover:bg-slate-700"
                  >
                    <Plus className="h-3 w-3" /> New Root Task
                  </button>
                </div>
              </div>

              {isEditingRepo ? (
                <div className="space-y-2 rounded border border-slate-700 bg-slate-950/90 p-2.5">
                  <div className="flex items-center gap-1.5 font-mono text-[11px] font-semibold text-slate-300">
                    <FolderGit2 className="h-3.5 w-3.5 text-sky-400" />
                    <span>リポジトリ設定 (1タスク1リポジトリ)</span>
                  </div>
                  <div className="space-y-1.5">
                    <div>
                      <label className="mb-0.5 block font-mono text-[10px] text-slate-400">
                        Repository URL (Clone 元)
                      </label>
                      <input
                        type="text"
                        value={repoUrlDraft}
                        onChange={(e) => setRepoUrlDraft(e.target.value)}
                        placeholder="https://github.com/user/repo.git"
                        className="w-full rounded border border-slate-700 bg-slate-900 px-2 py-1 font-mono text-[11px] text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                      />
                    </div>
                    <div className="grid grid-cols-3 gap-2">
                      <div className="col-span-2">
                        <label className="mb-0.5 block font-mono text-[10px] text-slate-400">
                          Repository Path (空なら自動割り当て)
                        </label>
                        <input
                          type="text"
                          value={repoPathDraft}
                          onChange={(e) => setRepoPathDraft(e.target.value)}
                          placeholder="./work/task-repo"
                          className="w-full rounded border border-slate-700 bg-slate-900 px-2 py-1 font-mono text-[11px] text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                        />
                      </div>
                      <div>
                        <label className="mb-0.5 block font-mono text-[10px] text-slate-400">
                          Base Branch
                        </label>
                        <input
                          type="text"
                          value={baseBranchDraft}
                          onChange={(e) => setBaseBranchDraft(e.target.value)}
                          placeholder="デフォルト"
                          className="w-full rounded border border-slate-700 bg-slate-900 px-2 py-1 font-mono text-[11px] text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                        />
                      </div>
                    </div>
                  </div>
                  {repoError && (
                    <p className="font-mono text-[11px] text-rose-400 break-all">{repoError}</p>
                  )}
                  <div className="flex flex-wrap items-center justify-end gap-1.5">
                    <button
                      type="button"
                      disabled={savingRepo}
                      onClick={cancelEditRepo}
                      className="inline-flex items-center gap-1 rounded border border-slate-700 bg-slate-800 px-2 py-1 font-mono text-[11px] text-slate-300 hover:bg-slate-700 disabled:opacity-40"
                    >
                      <X className="h-3 w-3" /> キャンセル
                    </button>
                    <button
                      type="button"
                      disabled={savingRepo}
                      onClick={() => void saveRepo(false)}
                      className="inline-flex items-center gap-1 rounded border border-slate-600 bg-slate-800 px-2 py-1 font-mono text-[11px] text-slate-100 hover:bg-slate-700 disabled:opacity-40"
                    >
                      <Check className="h-3 w-3" /> 設定を保存
                    </button>
                    <button
                      type="button"
                      disabled={savingRepo}
                      onClick={() => void saveRepo(true)}
                      className="inline-flex items-center gap-1 rounded bg-sky-600 px-2.5 py-1 font-mono text-[11px] font-medium text-white hover:bg-sky-500 disabled:opacity-40"
                    >
                      <Download className="h-3 w-3" />
                      {savingRepo ? '処理中...' : 'Clone して設定'}
                    </button>
                  </div>
                </div>
              ) : (
                <div className="flex flex-wrap items-center justify-between gap-2 rounded bg-slate-950/60 px-2.5 py-1.5 font-mono text-[11px]">
                  <div className="flex min-w-0 flex-1 items-center gap-1.5 text-slate-400">
                    <FolderGit2 className="h-3.5 w-3.5 shrink-0 text-slate-500" />
                    {node.repoPath || node.repoUrl ? (
                      <span className="truncate" title={`${node.repoUrl || ''} ${node.repoPath || ''}`.trim()}>
                        <span className="text-slate-200">{node.repoPath || node.repoUrl}</span>
                        {node.baseBranch && (
                          <span className="ml-1.5 text-slate-500">({node.baseBranch})</span>
                        )}
                      </span>
                    ) : (
                      <span className="text-slate-500">リポジトリ未設定</span>
                    )}
                  </div>
                  <button
                    type="button"
                    onClick={startEditRepo}
                    className="inline-flex shrink-0 items-center gap-1 rounded border border-slate-700 bg-slate-800/80 px-2 py-0.5 text-[10px] text-slate-300 transition hover:bg-slate-700 hover:text-sky-300"
                  >
                    <Pencil className="h-2.5 w-2.5" />
                    {node.repoPath || node.repoUrl ? 'リポジトリ変更' : 'Clone / 設定'}
                  </button>
                </div>
              )}
              {repoNotice && !isEditingRepo && (
                <p className="font-mono text-[11px] text-emerald-400">{repoNotice}</p>
              )}

              {isEditingGoal ? (
                <div className="space-y-1.5">
                  <textarea
                    rows={3}
                    autoFocus
                    value={goalDraft}
                    onChange={(e) => setGoalDraft(e.target.value)}
                    onKeyDown={(e) => {
                      if ((e.ctrlKey || e.metaKey) && e.key === 'Enter' && !e.nativeEvent.isComposing) {
                        e.preventDefault();
                        void saveGoal();
                      } else if (e.key === 'Escape' && !e.nativeEvent.isComposing) {
                        e.preventDefault();
                        cancelEditGoal();
                      }
                    }}
                    placeholder="タスクの Goal を入力..."
                    className="w-full resize-y rounded border border-sky-500/60 bg-slate-950 px-2.5 py-2 text-slate-100 placeholder-slate-500 leading-relaxed focus:border-sky-400 focus:outline-none"
                  />
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[10px] text-slate-500">
                      Ctrl+Enter で保存 / Esc でキャンセル
                    </span>
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        disabled={savingGoal}
                        onClick={cancelEditGoal}
                        className="inline-flex items-center gap-1 rounded border border-slate-700 bg-slate-800 px-2 py-1 font-mono text-[11px] text-slate-300 hover:bg-slate-700 disabled:opacity-40"
                      >
                        <X className="h-3 w-3" /> キャンセル
                      </button>
                      <button
                        type="button"
                        disabled={savingGoal}
                        onClick={() => void saveGoal()}
                        className="inline-flex items-center gap-1 rounded bg-sky-600 px-2.5 py-1 font-mono text-[11px] font-medium text-white hover:bg-sky-500 disabled:opacity-40"
                      >
                        <Check className="h-3 w-3" /> 保存
                      </button>
                    </div>
                  </div>
                  {goalError && (
                    <p className="font-mono text-[11px] text-rose-400 break-all">{goalError}</p>
                  )}
                </div>
              ) : (
                <div
                  role="button"
                  tabIndex={0}
                  title="クリックして Goal を編集"
                  onClick={startEditGoal}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      startEditGoal();
                    }
                  }}
                  className="group flex cursor-pointer items-start justify-between gap-2 rounded bg-slate-950/80 px-2.5 py-2 text-slate-300 leading-relaxed transition hover:bg-slate-950 hover:ring-1 hover:ring-slate-700"
                >
                  <p className="min-w-0 flex-1 whitespace-pre-wrap break-words">
                    {node.goal || (
                      <span className="text-slate-500">Goal 未設定（クリックして入力）</span>
                    )}
                  </p>
                  <span className="mt-0.5 inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[10px] text-slate-500 transition group-hover:bg-slate-800 group-hover:text-sky-300">
                    <Pencil className="h-3 w-3" />
                    編集
                  </span>
                </div>
              )}
            </div>

            {/* WAITING_HUMAN.md section */}
            {node.status === 'WAITING_HUMAN' && (
              <form
                onSubmit={handleAnswer}
                className="rounded-lg border border-amber-500/50 bg-amber-500/10 p-3.5 space-y-2.5"
              >
                <div className="flex items-center gap-2 font-mono font-semibold text-amber-300">
                  <AlertTriangle className="h-4 w-4 shrink-0" />
                  <span>WAITING_HUMAN.md — 人間の回答待ち</span>
                </div>
                <p className="rounded bg-slate-950/70 p-2.5 text-amber-100 leading-relaxed">
                  {node.waitingQuestion || 'エージェントが判断を仰いでいます。'}
                </p>
                <textarea
                  rows={3}
                  required
                  value={answerText}
                  onChange={(e) => setAnswerText(e.target.value)}
                  placeholder="回答を入力（ANSWER.md / context_history.md に記録され、ワーカーが再起動します）..."
                  className="w-full rounded border border-amber-500/40 bg-slate-950 px-2.5 py-2 text-slate-100 placeholder-slate-500 focus:border-amber-400 focus:outline-none"
                />
                <div className="flex justify-end">
                  <button
                    type="submit"
                    disabled={busy}
                    className="inline-flex items-center gap-1.5 rounded bg-amber-600 px-3 py-1.5 font-medium text-white transition hover:bg-amber-500 disabled:opacity-50"
                  >
                    <Send className="h-3.5 w-3.5" />
                    回答を送信して再開 (Resume)
                  </button>
                </div>
              </form>
            )}

            {/* summary.md (shown right below Goal / WAITING_HUMAN for immediate visibility) */}
            {node.summary && (
              <details
                key={`summary-${node.id}`}
                open
                className={`group rounded-lg border p-3 ${
                  node.status === 'DONE'
                    ? 'border-emerald-500/35 bg-emerald-500/5'
                    : 'border-sky-500/30 bg-sky-500/5'
                }`}
              >
                <summary className="flex cursor-pointer list-none items-center justify-between gap-2 font-mono text-[11px] font-semibold">
                  <span
                    className={`inline-flex items-center gap-1.5 ${
                      node.status === 'DONE' ? 'text-emerald-300' : 'text-sky-300'
                    }`}
                  >
                    <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
                    summary.md
                  </span>
                  <span className="text-[10px] font-normal text-slate-400">
                    <span className="group-open:hidden">開く</span>
                    <span className="hidden group-open:inline">折りたたむ</span>
                  </span>
                </summary>
                <pre className="mt-2 max-h-40 overflow-y-auto whitespace-pre-wrap break-words rounded bg-slate-950/90 p-2 font-mono text-[11px] text-slate-200 leading-relaxed">
                  {node.summary}
                </pre>
              </details>
            )}

            {/* Chat (CHAT.md) */}
            <form
              onSubmit={handleChatSubmit}
              className="rounded-lg border border-slate-800 bg-slate-900/50 p-3 space-y-2.5"
            >
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-1.5 font-mono font-semibold text-slate-200">
                  <MessageSquare className="h-3.5 w-3.5 text-sky-400" />
                  <span>チャット (CHAT.md)</span>
                </div>
                {node.status === 'RUNNING' && (
                  <span className="rounded border border-emerald-500/30 bg-emerald-500/15 px-1.5 py-0.5 font-mono text-[10px] text-emerald-300 animate-pulse">
                    応答生成中...
                  </span>
                )}
              </div>

              <div className="max-h-72 overflow-y-auto rounded border border-slate-800 bg-slate-950 p-2.5 space-y-2">
                {chatEntries.length === 0 ? (
                  <p className="py-4 text-center text-[11px] text-slate-500">
                    まだメッセージはありません。送信すると AI の返答とともに CHAT.md に保存されます。
                  </p>
                ) : (
                  chatEntries.map((entry, idx) => {
                    const isHuman = entry.role === 'HUMAN';
                    const isError = entry.role === 'ERROR';
                    return (
                      <div
                        key={idx}
                        className={`rounded-md border p-2 text-[11px] leading-relaxed ${
                          isHuman
                            ? 'ml-6 border-sky-500/30 bg-sky-500/10 text-sky-100'
                            : isError
                            ? 'mr-6 border-rose-500/40 bg-rose-500/10 text-rose-200'
                            : 'mr-6 border-slate-700 bg-slate-900 text-slate-200'
                        }`}
                      >
                        <div className="mb-1 flex items-center gap-1.5 font-mono text-[10px] text-slate-400">
                          {isHuman ? (
                            <User className="h-3 w-3 text-sky-400" />
                          ) : (
                            <Bot
                              className={`h-3 w-3 ${isError ? 'text-rose-400' : 'text-emerald-400'}`}
                            />
                          )}
                          <span className="font-semibold text-slate-300">{entry.role}</span>
                          {entry.time && <span>{entry.time}</span>}
                        </div>
                        <div className="whitespace-pre-wrap break-words font-mono">{entry.body}</div>
                      </div>
                    );
                  })
                )}
                <div ref={chatEndRef} />
              </div>

              <div className="flex items-end gap-2">
                <textarea
                  rows={2}
                  value={chatText}
                  onChange={(e) => {
                    setChatText(e.target.value);
                    setChatNotice(null);
                    setChatError(null);
                  }}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                      e.preventDefault();
                      void submitChat();
                    }
                  }}
                  placeholder="AI への指示・質問を入力（Enter で送信 / Shift+Enter で改行）..."
                  className="min-w-0 flex-1 resize-y rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
                <button
                  type="submit"
                  disabled={busy || !chatText.trim()}
                  className="inline-flex shrink-0 items-center gap-1 rounded bg-sky-600 px-3 py-2 font-medium text-white hover:bg-sky-500 disabled:opacity-40"
                >
                  <Send className="h-3.5 w-3.5" />
                  送信
                </button>
              </div>
              {chatNotice && (
                <p className="font-mono text-[11px] text-emerald-400">{chatNotice}</p>
              )}
              {chatError && (
                <p className="font-mono text-[11px] text-rose-400 break-all">{chatError}</p>
              )}
            </form>

            {/* Add Child */}
            <form
              onSubmit={handleAddChild}
              className="rounded-lg border border-slate-800 bg-slate-900/50 p-3 space-y-2"
            >
              <div className="font-mono font-semibold text-slate-200">
                子ノード手動分割 (Add Child)
              </div>
              <div className="flex flex-wrap gap-2">
                <input
                  type="text"
                  value={childName}
                  onChange={(e) => setChildName(e.target.value)}
                  placeholder="03_subtask"
                  className="min-w-[140px] flex-1 rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 font-mono text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
                />
                <select
                  value={childRole}
                  onChange={(e) => setChildRole(e.target.value as NodeRole)}
                  className="rounded border border-slate-700 bg-slate-950 px-2 py-1.5 font-mono text-slate-100 focus:border-sky-500 focus:outline-none"
                >
                  <option value="coding">coding</option>
                  <option value="planner">planner</option>
                  <option value="shell">shell</option>
                  <option value="human_gate">human_gate</option>
                </select>
                <button
                  type="submit"
                  disabled={busy || !childName.trim()}
                  className="rounded border border-slate-600 bg-slate-800 px-3 py-1.5 font-medium text-slate-100 hover:bg-slate-700 disabled:opacity-40"
                >
                  追加
                </button>
              </div>
              <input
                type="text"
                value={childGoal}
                onChange={(e) => setChildGoal(e.target.value)}
                placeholder="子タスクの Goal（任意）"
                className="w-full rounded border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-slate-100 placeholder-slate-500 focus:border-sky-500 focus:outline-none"
              />
            </form>

            {/* context_history.md (SSOT) */}
            {node.contextHistory && (
              <details
                key={`history-${node.id}`}
                className="group rounded-lg border border-slate-800 bg-slate-900/40 p-3"
              >
                <summary className="flex cursor-pointer list-none items-center justify-between gap-2 font-mono text-[11px] font-semibold text-slate-400">
                  <span className="inline-flex items-center gap-1.5">
                    <History className="h-3.5 w-3.5 shrink-0" />
                    context_history.md (SSOT)
                  </span>
                  <span className="text-[10px] font-normal text-slate-500">
                    <span className="group-open:hidden">開く</span>
                    <span className="hidden group-open:inline">折りたたむ</span>
                  </span>
                </summary>
                <pre className="mt-2 max-h-40 overflow-y-auto whitespace-pre-wrap break-words rounded bg-slate-950 p-2 font-mono text-[11px] text-slate-300">
                  {node.contextHistory}
                </pre>
              </details>
            )}
          </>
        )}
      </div>
    </section>
  );
}

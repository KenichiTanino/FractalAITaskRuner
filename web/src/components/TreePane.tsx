import { useState } from 'react';
import {
  ChevronDown,
  ChevronRight,
  Minimize2,
  Maximize2,
  FolderTree,
} from 'lucide-react';
import { NodeStatus, TaskNode } from '../types';

interface TreePaneProps {
  roots: TaskNode[];
  selectedNodeId: string | null;
  isMaximized: boolean;
  onSelectNode: (id: string) => void;
  onMinimize: () => void;
  onToggleMaximize: () => void;
}

const STATUS_BADGE: Record<NodeStatus, { label: string; cls: string }> = {
  RUNNING: {
    label: 'RUN',
    cls: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30',
  },
  WAITING_HUMAN: {
    label: 'WAIT',
    cls: 'bg-amber-500/20 text-amber-300 border-amber-500/40 animate-pulse',
  },
  DONE: {
    label: 'DONE',
    cls: 'bg-sky-500/15 text-sky-300 border-sky-500/30',
  },
  PENDING: {
    label: 'PEND',
    cls: 'bg-slate-700/50 text-slate-400 border-slate-600/50',
  },
  PAUSED: {
    label: 'PAUSE',
    cls: 'bg-rose-500/15 text-rose-300 border-rose-500/30',
  },
};

export function TreePane({
  roots,
  selectedNodeId,
  isMaximized,
  onSelectNode,
  onMinimize,
  onToggleMaximize,
}: TreePaneProps) {
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});

  const toggleExpand = (id: string) => {
    setCollapsed((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const renderNode = (node: TaskNode, depth: number) => {
    const hasChildren = node.children.length > 0;
    const isCollapsed = !!collapsed[node.id];
    const isSelected = node.id === selectedNodeId;
    const badge = STATUS_BADGE[node.status];

    return (
      <div key={node.id}>
        <div
          onClick={() => onSelectNode(node.id)}
          style={{ paddingLeft: `${depth * 14 + 8}px` }}
          className={`group flex cursor-pointer items-center justify-between gap-2 rounded px-2 py-1.5 text-xs transition ${
            isSelected
              ? 'bg-sky-500/20 text-sky-100 ring-1 ring-inset ring-sky-500/50'
              : 'text-slate-300 hover:bg-slate-800/70'
          }`}
        >
          <div className="flex min-w-0 items-center gap-1.5">
            {hasChildren ? (
              <button
                type="button"
                onClick={(e) => {
                  e.stopPropagation();
                  toggleExpand(node.id);
                }}
                className="rounded p-0.5 text-slate-400 hover:bg-slate-700 hover:text-slate-100"
              >
                {isCollapsed ? (
                  <ChevronRight className="h-3.5 w-3.5" />
                ) : (
                  <ChevronDown className="h-3.5 w-3.5" />
                )}
              </button>
            ) : (
              <span className="inline-block w-4 text-center text-slate-600">•</span>
            )}
            <span className="truncate font-mono">{node.name}</span>
          </div>

          <span
            className={`shrink-0 rounded border px-1.5 py-0.5 font-mono text-[10px] font-semibold ${badge.cls}`}
          >
            {badge.label}
          </span>
        </div>

        {hasChildren && !isCollapsed && (
          <div className="mt-0.5 space-y-0.5">
            {node.children.map((child) => renderNode(child, depth + 1))}
          </div>
        )}
      </div>
    );
  };

  return (
    <section className="flex h-full min-h-0 flex-col bg-slate-900/50">
      <div className="flex items-center justify-between border-b border-slate-800 bg-slate-900 px-3 py-2">
        <div className="flex items-center gap-2 font-mono text-xs font-semibold text-slate-200">
          <FolderTree className="h-3.5 w-3.5 text-sky-400" />
          <span>PANE A: TREE</span>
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

      <div className="min-h-0 flex-1 overflow-y-auto p-2 space-y-0.5">
        {roots.length === 0 ? (
          <div className="p-4 text-center text-xs text-slate-500">
            タスクがありません。「+ Root」から起票してください。
          </div>
        ) : (
          roots.map((root) => renderNode(root, 0))
        )}
      </div>
    </section>
  );
}

import { Plus, Layers, Wifi, Cpu } from 'lucide-react';
import { PaneId, RunnerInfo, TaskNode } from '../types';

interface HeaderBarProps {
  runner: RunnerInfo;
  roots: TaskNode[];
  visiblePanes: Record<PaneId, boolean>;
  maximizedPane: PaneId | null;
  onTogglePane: (pane: PaneId) => void;
  onOpenNewRoot: () => void;
}

interface Counts {
  run: number;
  wait: number;
  done: number;
  total: number;
}

function countNodes(nodes: TaskNode[]): Counts {
  return nodes.reduce<Counts>(
    (acc, node) => {
      acc.total += 1;
      if (node.status === 'RUNNING') acc.run += 1;
      else if (node.status === 'WAITING_HUMAN') acc.wait += 1;
      else if (node.status === 'DONE') acc.done += 1;

      const childCounts = countNodes(node.children);
      acc.run += childCounts.run;
      acc.wait += childCounts.wait;
      acc.done += childCounts.done;
      acc.total += childCounts.total;
      return acc;
    },
    { run: 0, wait: 0, done: 0, total: 0 }
  );
}

export function HeaderBar({
  runner,
  roots,
  visiblePanes,
  maximizedPane,
  onTogglePane,
  onOpenNewRoot,
}: HeaderBarProps) {
  const counts = countNodes(roots);

  const paneLabels: { id: PaneId; label: string }[] = [
    { id: 'tree', label: 'Tree' },
    { id: 'human', label: 'Human' },
    { id: 'console', label: 'Console' },
  ];

  return (
    <header className="flex flex-col gap-1.5 border-b border-slate-800 bg-slate-900/95 px-4 py-2.5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-2 font-mono text-sm font-bold tracking-wider text-sky-400">
            <Layers className="h-4 w-4" />
            <span>FRACTAL TASK RUNNER</span>
          </div>
          <div className="flex items-center gap-2 font-mono">
            <span className="rounded bg-emerald-500/15 px-2 py-0.5 text-emerald-300 border border-emerald-500/30">
              RUN:{counts.run}
            </span>
            <span className="rounded bg-amber-500/15 px-2 py-0.5 text-amber-300 border border-amber-500/30">
              WAIT:{counts.wait}
            </span>
            <span className="rounded bg-sky-500/15 px-2 py-0.5 text-sky-300 border border-sky-500/30">
              DONE:{counts.done}/{counts.total}
            </span>
          </div>
          {runner.isMockMode && (
            <span
              title="Goバックエンド未接続のためインタラクティブ・モックデータで動作中"
              className="rounded border border-purple-500/40 bg-purple-500/15 px-2 py-0.5 font-mono text-[11px] text-purple-300"
            >
              PREVIEW MOCK
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          <span className="rounded border border-slate-700 bg-slate-800 px-2 py-1 font-mono text-slate-300">
            Profile: <strong className="text-slate-100">{runner.profile}</strong>
          </span>
          <span className="rounded border border-slate-700 bg-slate-800 px-2 py-1 font-mono text-slate-300">
            Runtime: <strong className="text-slate-100">{runner.runtime}</strong>
          </span>
          <button
            type="button"
            onClick={onOpenNewRoot}
            className="inline-flex items-center gap-1 rounded bg-sky-600 px-2.5 py-1 font-medium text-white transition hover:bg-sky-500"
          >
            <Plus className="h-3.5 w-3.5" />
            Root
          </button>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-400">
        <div className="flex flex-wrap items-center gap-4 font-mono">
          <span className="inline-flex items-center gap-1.5">
            <Cpu className="h-3.5 w-3.5 text-sky-400" />
            Active LLM: <span className="text-slate-200">{runner.activeAdapter}</span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Wifi className="h-3.5 w-3.5 text-emerald-400" />
            Network: <span className="text-slate-200">{runner.networkLabel}</span>
          </span>
        </div>

        <div className="flex items-center gap-1.5 font-mono">
          <span className="text-slate-500">Layout:</span>
          {paneLabels.map(({ id, label }) => {
            const isOn = maximizedPane ? maximizedPane === id : visiblePanes[id];
            return (
              <button
                key={id}
                type="button"
                onClick={() => onTogglePane(id)}
                className={`rounded border px-2 py-0.5 transition ${
                  isOn
                    ? 'border-sky-500/40 bg-sky-500/15 text-sky-300'
                    : 'border-slate-700 bg-slate-800/60 text-slate-500 hover:text-slate-300'
                }`}
              >
                {label}:{isOn ? 'ON' : 'OFF'}
              </button>
            );
          })}
        </div>
      </div>
    </header>
  );
}

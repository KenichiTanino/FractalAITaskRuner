import { useEffect, useRef, useState } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';
import {
  FileDiff,
  Hand,
  Maximize2,
  Minimize2,
  RotateCcw,
  TerminalSquare,
} from 'lucide-react';
import { TaskNode } from '../types';
import { fetchGitDiff, setTakeOverMode } from '../api/client';

interface ConsolePaneProps {
  node: TaskNode | null;
  isMaximized: boolean;
  onMinimize: () => void;
  onToggleMaximize: () => void;
}

type ConsoleTab = 'console' | 'diff';

export function ConsolePane({
  node,
  isMaximized,
  onMinimize,
  onToggleMaximize,
}: ConsolePaneProps) {
  const [activeTab, setActiveTab] = useState<ConsoleTab>('console');
  const [takeOver, setTakeOver] = useState(false);
  const [togglingTakeOver, setTogglingTakeOver] = useState(false);
  const [sessionEpoch, setSessionEpoch] = useState(0);
  const [diffText, setDiffText] = useState('');
  const [loadingDiff, setLoadingDiff] = useState(false);

  const termContainerRef = useRef<HTMLDivElement | null>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitAddonRef = useRef<FitAddon | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const takeOverRef = useRef(takeOver);
  takeOverRef.current = takeOver;

  // Reset Take Over state when switching selected node
  useEffect(() => {
    setTakeOver(false);
  }, [node?.id]);

  // Initialize xterm.js once
  useEffect(() => {
    if (!termContainerRef.current) return;

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 12,
      fontFamily:
        'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace',
      theme: {
        background: '#020617',
        foreground: '#e2e8f0',
        cursor: '#38bdf8',
      },
    });
    const fitAddon = new FitAddon();
    term.loadAddon(fitAddon);
    term.open(termContainerRef.current);
    fitAddon.fit();

    termRef.current = term;
    fitAddonRef.current = fitAddon;

    const disposable = term.onData((data) => {
      if (!takeOverRef.current) return;
      if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
        wsRef.current.send(data);
      }
    });

    const observer = new ResizeObserver(() => {
      try {
        fitAddon.fit();
      } catch {
        // ignore resize errors while hidden
      }
    });
    observer.observe(termContainerRef.current);

    return () => {
      disposable.dispose();
      observer.disconnect();
      term.dispose();
      termRef.current = null;
      fitAddonRef.current = null;
    };
  }, []);

  // Refit terminal when switching back to console tab
  useEffect(() => {
    if (activeTab === 'console') {
      setTimeout(() => fitAddonRef.current?.fit(), 0);
    }
  }, [activeTab]);

  // Connect PTY WebSocket (or show informative stream in mock mode)
  useEffect(() => {
    const term = termRef.current;
    if (!term) return;

    wsRef.current?.close();
    wsRef.current = null;
    term.clear();

    if (!node) {
      term.writeln('\x1b[90m[PTY] Select a task node to attach console.\x1b[0m');
      return;
    }

    term.writeln(`\x1b[36m[PTY] Attached node: ${node.name} (${node.status})\x1b[0m`);
    term.writeln(
      `\x1b[90m[MODE] ${
        takeOver ? 'HUMAN CONTROL (TUI / Shell fallback)' : 'AUTOPILOT (oneshot non-interactive, read-only)'
      }\x1b[0m`
    );

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${proto}//${window.location.host}/ws/pty/${encodeURIComponent(node.id)}`;
    let opened = false;

    try {
      const ws = new WebSocket(wsUrl);
      wsRef.current = ws;

      ws.onopen = () => {
        opened = true;
        if (takeOverRef.current) {
          term.focus();
        }
      };
      ws.onmessage = (evt) => {
        term.write(typeof evt.data === 'string' ? evt.data : '');
      };
      ws.onerror = () => {
        if (!opened && !takeOverRef.current) {
          writeMockPTYLog(term, node);
        }
      };
    } catch {
      if (!takeOverRef.current) {
        writeMockPTYLog(term, node);
      }
    }

    return () => {
      wsRef.current?.close();
      wsRef.current = null;
    };
  }, [node?.id, sessionEpoch]);

  // Load Git Diff when diff tab is active
  useEffect(() => {
    if (activeTab !== 'diff' || !node) return;
    let cancelled = false;
    setLoadingDiff(true);
    fetchGitDiff(node.id)
      .then((diff) => {
        if (!cancelled) setDiffText(diff);
      })
      .finally(() => {
        if (!cancelled) setLoadingDiff(false);
      });
    return () => {
      cancelled = true;
    };
  }, [activeTab, node?.id]);

  const handleToggleTakeOver = async () => {
    if (!node || togglingTakeOver) return;
    const next = !takeOver;
    const term = termRef.current;
    setTogglingTakeOver(true);
    try {
      await setTakeOverMode(node.id, next);
      takeOverRef.current = next;
      setTakeOver(next);
      setSessionEpoch((n) => n + 1);
      if (next) {
        term?.focus();
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Take Over の切替に失敗しました';
      term?.writeln(`\r\n\x1b[31m[ERROR] ${msg}\x1b[0m`);
    } finally {
      setTogglingTakeOver(false);
    }
  };

  return (
    <section className="flex h-full min-h-0 flex-col bg-slate-950">
      <div className="flex items-center justify-between border-b border-slate-800 bg-slate-900 px-3 py-2">
        <div className="flex items-center gap-2 font-mono text-xs font-semibold text-slate-200">
          <TerminalSquare className="h-3.5 w-3.5 text-emerald-400" />
          <span>PANE C: CONSOLE</span>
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

      {/* Sub-toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 bg-slate-900/60 px-3 py-1.5 text-xs">
        <div className="flex items-center gap-1 font-mono">
          <button
            type="button"
            onClick={() => setActiveTab('console')}
            className={`inline-flex items-center gap-1 rounded px-2.5 py-1 transition ${
              activeTab === 'console'
                ? 'bg-slate-800 text-sky-300'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <TerminalSquare className="h-3.5 w-3.5" />
            Console
          </button>
          <button
            type="button"
            onClick={() => setActiveTab('diff')}
            className={`inline-flex items-center gap-1 rounded px-2.5 py-1 transition ${
              activeTab === 'diff'
                ? 'bg-slate-800 text-sky-300'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            <FileDiff className="h-3.5 w-3.5" />
            Git Diff
          </button>
        </div>

        <div className="flex items-center gap-2 font-mono">
          <span
            className={`rounded px-2 py-0.5 text-[10px] font-semibold ${
              takeOver
                ? 'bg-amber-500/20 text-amber-300 border border-amber-500/40'
                : 'bg-slate-800 text-slate-400 border border-slate-700'
            }`}
          >
            {takeOver ? 'HUMAN CONTROL' : 'AUTOPILOT (READ-ONLY)'}
          </span>
          <button
            type="button"
            disabled={!node || togglingTakeOver}
            onClick={handleToggleTakeOver}
            className={`inline-flex items-center gap-1 rounded px-2.5 py-1 text-[11px] font-medium transition disabled:opacity-40 ${
              takeOver
                ? 'bg-sky-600 text-white hover:bg-sky-500'
                : 'border border-amber-500/50 bg-amber-500/15 text-amber-300 hover:bg-amber-500/25'
            }`}
          >
            {takeOver ? (
              <>
                <RotateCcw className="h-3 w-3" /> Hand Back
              </>
            ) : (
              <>
                <Hand className="h-3 w-3" /> Take Over
              </>
            )}
          </button>
        </div>
      </div>

      {/* Content */}
      <div className="relative min-h-0 flex-1 bg-slate-950">
        <div
          ref={termContainerRef}
          className={`h-full w-full p-2 ${activeTab === 'console' ? 'block' : 'hidden'}`}
        />

        {activeTab === 'diff' && (
          <div className="h-full overflow-auto p-3 font-mono text-xs leading-5">
            {loadingDiff ? (
              <div className="text-slate-500">Loading git diff...</div>
            ) : (
              diffText.split('\n').map((line, idx) => {
                let cls = 'text-slate-300';
                if (line.startsWith('+') && !line.startsWith('+++')) {
                  cls = 'bg-emerald-500/10 text-emerald-300';
                } else if (line.startsWith('-') && !line.startsWith('---')) {
                  cls = 'bg-rose-500/10 text-rose-300';
                } else if (line.startsWith('@@')) {
                  cls = 'text-sky-400';
                }
                return (
                  <div key={idx} className={`whitespace-pre px-1 ${cls}`}>
                    {line || ' '}
                  </div>
                );
              })
            )}
          </div>
        )}
      </div>
    </section>
  );
}

function writeMockPTYLog(term: Terminal, node: TaskNode) {
  term.writeln(`\x1b[90mWorktree: ${node.worktreePath ?? node.path}\x1b[0m`);
  term.writeln(`\x1b[32m> Launching oneshot worker for goal: ${node.goal}\x1b[0m`);
  if (node.status === 'WAITING_HUMAN') {
    term.writeln('\x1b[33m[ESCALATION] stop_if condition matched.\x1b[0m');
    term.writeln('-> wrote WAITING_HUMAN.md');
    term.writeln('\x1b[33m[WAITING_HUMAN] Paused until human answer.\x1b[0m');
  } else if (node.status === 'DONE') {
    term.writeln('\x1b[32m[VERIFY] All verification commands passed.\x1b[0m');
    term.writeln('\x1b[36m-> wrote summary.md & DONE, merged up to parent.\x1b[0m');
  } else {
    term.writeln('\x1b[90m[STREAM] Running tests & editing target files...\x1b[0m');
  }
}

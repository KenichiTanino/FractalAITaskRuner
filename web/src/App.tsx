import { useCallback, useEffect, useRef, useState } from 'react';
import {
  addChildTask,
  createRootTask,
  fetchTreeSnapshot,
  sendChatMessage,
  submitHumanAnswer,
  togglePauseSubtree,
  updateNodeGoal,
  updateNodeRepo,
} from './api/client';
import { ConsolePane } from './components/ConsolePane';
import { HeaderBar } from './components/HeaderBar';
import { HumanInputPane } from './components/HumanInputPane';
import { RootTaskModal } from './components/RootTaskModal';
import { TreePane } from './components/TreePane';
import {
  AddChildTaskPayload,
  CreateRootTaskPayload,
  PaneId,
  TaskNode,
  TreeSnapshot,
} from './types';

function findNodeById(nodes: TaskNode[], id: string | null): TaskNode | null {
  if (!id) return null;
  for (const node of nodes) {
    if (node.id === id) return node;
    const found = findNodeById(node.children, id);
    if (found) return found;
  }
  return null;
}

function findFirstInterestingNode(nodes: TaskNode[]): TaskNode | null {
  for (const node of nodes) {
    if (node.status === 'WAITING_HUMAN') return node;
    const found = findFirstInterestingNode(node.children);
    if (found) return found;
  }
  return nodes[0] ?? null;
}

export function App() {
  const [snapshot, setSnapshot] = useState<TreeSnapshot | null>(null);
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null);
  const [visiblePanes, setVisiblePanes] = useState<Record<PaneId, boolean>>({
    tree: true,
    human: true,
    console: true,
  });
  const [maximizedPane, setMaximizedPane] = useState<PaneId | null>(null);
  const [isNewRootOpen, setIsNewRootOpen] = useState(false);

  // Width percentages for 3-pane layout
  const [paneWidths, setPaneWidths] = useState<[number, number, number]>([24, 38, 38]);
  const containerRef = useRef<HTMLDivElement | null>(null);

  const refreshTree = useCallback(async () => {
    const data = await fetchTreeSnapshot();
    setSnapshot(data);
    setSelectedNodeId((prev) => {
      if (prev && findNodeById(data.roots, prev)) return prev;
      return findFirstInterestingNode(data.roots)?.id ?? null;
    });
  }, []);

  useEffect(() => {
    refreshTree();
    const timer = setInterval(refreshTree, 2000);
    return () => clearInterval(timer);
  }, [refreshTree]);

  const handleTogglePane = (pane: PaneId) => {
    if (maximizedPane) {
      setMaximizedPane(null);
      setVisiblePanes((prev) => ({ ...prev, [pane]: true }));
      return;
    }
    setVisiblePanes((prev) => {
      const next = { ...prev, [pane]: !prev[pane] };
      if (!next.tree && !next.human && !next.console) {
        return prev; // Keep at least one pane visible
      }
      return next;
    });
  };

  const handleMinimize = (pane: PaneId) => {
    if (maximizedPane === pane) {
      setMaximizedPane(null);
      return;
    }
    handleTogglePane(pane);
  };

  const handleToggleMaximize = (pane: PaneId) => {
    setMaximizedPane((prev) => (prev === pane ? null : pane));
  };

  const startResize = (separatorIndex: 0 | 1) => {
    const onMouseMove = (e: MouseEvent) => {
      const container = containerRef.current;
      if (!container) return;
      const rect = container.getBoundingClientRect();
      if (rect.width <= 0) return;

      const xPct = ((e.clientX - rect.left) / rect.width) * 100;
      setPaneWidths(([w0, w1, w2]) => {
        const minW = 14;
        if (separatorIndex === 0) {
          const max0 = w0 + w1 - minW;
          const next0 = Math.max(minW, Math.min(max0, xPct));
          const next1 = w0 + w1 - next0;
          return [next0, next1, w2];
        } else {
          const leftLimit = w0 + minW;
          const maxLeft = 100 - minW;
          const clamped = Math.max(leftLimit, Math.min(maxLeft, xPct));
          const next1 = clamped - w0;
          const next2 = 100 - clamped;
          return [w0, next1, next2];
        }
      });
    };

    const onMouseUp = () => {
      window.removeEventListener('mousemove', onMouseMove);
      window.removeEventListener('mouseup', onMouseUp);
    };

    window.addEventListener('mousemove', onMouseMove);
    window.addEventListener('mouseup', onMouseUp);
  };

  const selectedNode = snapshot ? findNodeById(snapshot.roots, selectedNodeId) : null;

  const activeOrder: PaneId[] = (['tree', 'human', 'console'] as PaneId[]).filter((p) =>
    maximizedPane ? maximizedPane === p : visiblePanes[p]
  );

  const getPaneStyle = (pane: PaneId) => {
    if (maximizedPane === pane || activeOrder.length === 1) {
      return { width: '100%' };
    }
    const totalActive = activeOrder.reduce((sum, p) => {
      const idx = p === 'tree' ? 0 : p === 'human' ? 1 : 2;
      return sum + paneWidths[idx];
    }, 0);
    const idx = pane === 'tree' ? 0 : pane === 'human' ? 1 : 2;
    return { width: `${(paneWidths[idx] / totalActive) * 100}%` };
  };

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-slate-950 text-slate-100">
      <HeaderBar
        runner={
          snapshot?.runner ?? {
            profile: 'home',
            activeAdapter: 'agy',
            networkLabel: 'Direct',
            runtime: 'local',
            isMockMode: true,
          }
        }
        roots={snapshot?.roots ?? []}
        visiblePanes={visiblePanes}
        maximizedPane={maximizedPane}
        onTogglePane={handleTogglePane}
        onOpenNewRoot={() => setIsNewRootOpen(true)}
      />

      <main ref={containerRef} className="flex min-h-0 flex-1 overflow-hidden">
        {activeOrder.map((pane, idx) => {
          const showSep = idx < activeOrder.length - 1;
          const sepIndex: 0 | 1 = pane === 'tree' ? 0 : 1;

          return (
            <div key={pane} className="flex h-full min-w-0" style={getPaneStyle(pane)}>
              <div className="min-w-0 flex-1 overflow-hidden">
                {pane === 'tree' && (
                  <TreePane
                    roots={snapshot?.roots ?? []}
                    selectedNodeId={selectedNodeId}
                    isMaximized={maximizedPane === 'tree'}
                    onSelectNode={setSelectedNodeId}
                    onMinimize={() => handleMinimize('tree')}
                    onToggleMaximize={() => handleToggleMaximize('tree')}
                  />
                )}
                {pane === 'human' && (
                  <HumanInputPane
                    node={selectedNode}
                    isMaximized={maximizedPane === 'human'}
                    onMinimize={() => handleMinimize('human')}
                    onToggleMaximize={() => handleToggleMaximize('human')}
                    onOpenNewRoot={() => setIsNewRootOpen(true)}
                    onSubmitAnswer={async (id, ans) => {
                      await submitHumanAnswer(id, ans);
                      await refreshTree();
                    }}
                    onUpdateGoal={async (id, goal) => {
                      await updateNodeGoal(id, goal);
                      await refreshTree();
                    }}
                    onUpdateRepo={async (id, payload) => {
                      await updateNodeRepo(id, payload);
                      await refreshTree();
                    }}
                    onSendChat={async (id, message) => {
                      await sendChatMessage(id, message);
                      await refreshTree();
                    }}
                    onTogglePause={async (id, pause) => {
                      await togglePauseSubtree(id, pause);
                      await refreshTree();
                    }}
                    onAddChild={async (payload: AddChildTaskPayload) => {
                      await addChildTask(payload);
                      await refreshTree();
                    }}
                  />
                )}
                {pane === 'console' && (
                  <ConsolePane
                    node={selectedNode}
                    isMaximized={maximizedPane === 'console'}
                    onMinimize={() => handleMinimize('console')}
                    onToggleMaximize={() => handleToggleMaximize('console')}
                  />
                )}
              </div>

              {showSep && (
                <div
                  role="separator"
                  aria-orientation="vertical"
                  onMouseDown={() => startResize(sepIndex)}
                  className="w-1 shrink-0 cursor-col-resize bg-slate-800 transition-colors hover:bg-sky-500"
                />
              )}
            </div>
          );
        })}
      </main>

      <RootTaskModal
        isOpen={isNewRootOpen}
        onClose={() => setIsNewRootOpen(false)}
        onSubmit={async (payload: CreateRootTaskPayload) => {
          await createRootTask(payload);
          await refreshTree();
        }}
      />
    </div>
  );
}

export default App;

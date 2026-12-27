# Fractal AI Task Runner 設計仕様書（前提・アーキテクチャ・UI定義）

## 1. システムの目的とコアコンセプト

人間が単一の対話画面（IDE/CLI）に張り付いて逐次作業するスタイルから脱却し、**「人間はタスクの起票・監視・必要に応じた割り込み（Control Plane）に専念し、裏側でAIエージェント群および決定論的スクリプトがN階層のタスクツリーを並列・自律進行させる（Data Plane）」**ためのタスク駆動型オーケストレーション基盤。

### 6つの基本原則

1. **フラクタル（N階層再帰）タスクツリー:** 親 → 子 → 孫 → ひ孫…まで、深さに関わらず同一のデータ構造・ディレクトリ規約・実行ルールで再帰的に分割・並列実行・段階的マージ集約を行う。
2. **状態の正（SSOT）はWebアプリ（ファイルシステム）が保持:** 人間の入力履歴、質問への回答、割り込み指示はすべてタスクランナー管理下のファイル（TOML / Markdown）として永続化する。各AIエージェント（`agy`, `codex` 等）は「いつでも停止・再起動できるステートレスに近いワーカー」として扱う。
3. **環境差・LLM差・プロキシ差の完全吸収:** 自宅（Antigravity / プロキシなし）と会社（Codex等 / 社内プロキシ・独自ルート証明書あり）で、同一のバイナリ・同一の操作体験を維持し、ローカルの `env.toml` のみでアダプターとネットワーク設定を切り替える。
4. **PTYコンソール内蔵と人間割り込み（Human-in-the-Loop）:** タスクランナー自身が仮想コンソール（PTY）を保持し、その上で `agy` や `codex` をTUIとして稼働させる。普段は自動運転（Autopilot）しつつ、人間はいつでも非同期の指示注入やコンソール直接操作（Take Over）で介入できる。
5. **単一バイナリ配布＆ランタイム抽象化:** Go（バックエンド＋PTY＋ディスパッチャー）と React（WebUI）を `go:embed` で1バイナリに統合。コンソール実行基盤は抽象化インターフェースを介し、現状はホスト直接PTY（`local`）、将来的に `docker` / `microvm` へ差し替え可能とする。
6. **参照開発環境の統合・分離（Env Scope）:** AIが参照する開発環境（Worktree・依存環境・コンテナ/VMインスタンス等）は、タスクノード単位で「統合（共有）」と「分離（独立）」を柔軟に選択可能とする。例えば、`A1` タスクと `A12` タスクは同一の開発環境を参照・共有しつつ、`A2` タスクは完全に分離された別環境で独立稼働させる構成を可能にする。

---

## 2. 全体システムアーキテクチャ

```text
+---------------------------------------------------------------------------------------------------+
|                                   [ HUMAN (Control Plane) ]                                       |
|   Browser (React WebUI)  <--- HTTP REST / WebSocket (xterm.js & Tree State) --->  Go Single Binary|
+---------------------------------------------------------------------------------------------------+
                                                                                          |
+-----------------------------------------------------------------------------------------v---------+
|                               [ GO ORCHESTRATOR ENGINE ]                                          |
|                                                                                                   |
|  +---------------------------+    +-----------------------------+    +-------------------------+  |
|  | Fractal Tree Manager      |    | Recursive Dispatcher        |    | Env & Proxy Injector    |  |
|  | - N-depth dir scanner     |    | - DFS tree traversal        |    | - ~/.fractal-runner/    |  |
|  | - SSOT state files        |--->| - Concurrency limiter       |--->|   env.toml loader       |  |
|  |   (task.toml, ANSWER.md,  |    | - Git Worktree isolation    |    | - HTTP_PROXY / CA cert  |  |
|  |    INTERRUPT.md, PAUSE)   |    | - Env Scope (Share/Isolate) |    | - Role -> CLI adapter   |  |
|  |                           |    | - Child -> Parent merge-up  |    |                         |  |
|  +---------------------------+    +-----------------------------+    +-------------------------+  |
|                                                                                  |                |
|  +-------------------------------------------------------------------------------v-------------+  |
|  | Runtime Console Abstraction Layer (io.ReadWriteCloser + Resize + SignalInterrupt)           |  |
|  |   [ Phase 1 (Current): local PTY ]   [ Phase 2: docker exec/run ]   [ Phase 3: microvm ]    |  |
|  +---------------------------------------------------------------------------------------------+  |
+---------------------------------------------------------------------------------------------------+
           |                                      |                                      |
           v                                      v                                      v
+---------------------+                +---------------------+                +---------------------+
| Worker PTY #1       |                | Worker PTY #2       |                | Worker PTY #3       |
| Dir: worktree/01_.. |                | Dir: worktree/02_.. |                | Dir: worktree/03_.. |
| Cmd: agy / codex    |                | Cmd: agy / codex    |                | Cmd: sh -c pytest   |
+---------------------+                +---------------------+                +---------------------+
```

---

## 3. WebUI レイアウト仕様（独立3ペイン構成）

画面は **「PANE A（フラクタルツリー）」「PANE B（人間による入力・割り込み操作）」「PANE C（PTYコンソール／Git Diff）」** の3つの独立ペインで構成される。
各ペインは独立したスクロール領域・幅のドラッグリサイズハンドル・個別格納 `[_]`・単一最大化 `[O]` を備える。

```text
+--------------------------------------------------------------------------------------------------------+
| [FRACTAL TASK RUNNER]  RUN:3  WAIT:1  DONE:1/6   | [Home(agy) | Work(codex)] [Runtime:local] [+Root]   |
| Active LLM: agy | Network: Direct (No Proxy)     | Layout: [Tree:ON] [Human:ON] [Console:ON]           |
+-----------------------+---+---------------------------------------+---+--------------------------------+
| [PANE A: TREE] [_][O] |   | [PANE B: HUMAN INPUT]         [_][O] |   | [PANE C: CONSOLE]      [_][O] |
| v root-001      [RUN] |   | 対象: 02_user-endpoint (Depth:3)      |   | TTY: .../02_user-endpoint      |
|   v 01_backend  [RUN] |   | [Pause Subtree]       [+New Root Task]|   | [Console] [Git Diff] [TakeOver]|
|     • 01_db    [DONE] |   |                                       |   |                                |
|     v 02_api    [RUN] |   | +-----------------------------------+ |   | [PTY] Replaced session...      |
|       • 01_auth [RUN] |   | | ! WAITING_HUMAN.md                | |   | [ESCALATION] Breaking schema   |
|  ==> • 02_user [WAIT] |-->| | レスポンス形式を変更しますか？    | |   | -> wrote WAITING_HUMAN.md      |
|   • 02_front   [PEND] |   | | [ 回答を入力...                 ] | |   | [WAITING_HUMAN] Paused.        |
|                       |   | | [ 回答を送信して再開 (Resume)   ] | |   |                                |
|                       |   | +-----------------------------------+ |   |                                |
|                       |   |                                       |   |                                |
|                       |   | [非同期割り込み (INTERRUPT.md)]       |   |                                |
|                       |   | [ 修正指示を入力...         ] [注入]  | |   |                                |
|                       |   |                                       |   |                                |
|                       |   | [子ノード手動分割 (Add Child)]        |   |                                |
|                       |   | [ 03_subtask ] [coding v]   [追加]  | |   |                                |
|                       |   |                                       |   |                                |
|                       |   |                                       |   | $ [TakeOver時のみ直接入力可能] |
+-----------------------+---+---------------------------------------+---+--------------------------------+
                          ^                                           ^
                    独立セパレータ1                             独立セパレータ2
                 (ドラッグリサイズ・開閉)                    (ドラッグリサイズ・開閉)
```

### ペイン間の連動と責務分担
* **PANE A（Fractal Task Tree）:** 任意階層のディレクトリツリーをリアルタイム表示。ノードをクリックすると、そのノードが PANE B と PANE C の操作・表示対象になる。
* **PANE B（Human Input — 意味的・構造的入力の正）:**
  * 新規ルートタスクの起票
  * `WAITING_HUMAN.md` への回答送信（ファイル永続化＆再開）
  * 非同期割り込み指示（`INTERRUPT.md`）の注入
  * サブツリー単位での一時停止／再開（`PAUSE` ファイル配置）
  * 任意ノード配下への子・孫ノード手動分割追加
* **PANE C（PTY Console / Git Diff — 現場の実行画面＆緊急直接操作）:**
  * 選択ノードに紐づく仮想コンソール（`xterm.js`）の出力ストリーミング、および該当 Worktree の `git diff` 表示。
  * 通常時は `AUTOPILOT`（閲覧専用）。**`Take Over` 押下時のみ `HUMAN CONTROL` へ切り替わり**、TUI上の `y/N` 承認や `Ctrl+C` 停止、直接コマンド入力が可能となる。

---

## 4. ディレクトリ構造とファイル規約（SSOT設計）

データベースを持たず、ディレクトリ階層と制御ファイルの存在によって状態を確定させる。

### 4.1 リポジトリおよびローカル配置構成
```text
fractal-runner/                  # 【Git共通管理】家・会社で同一のツールリポジトリ
├── main.go                      # エントリーポイント（go:embed + HTTP/WS + Dispatcher）
├── internal/
│   ├── config/                  # env.toml 読み込み・プロキシ/証明書環境変数生成
│   ├── adapter/                 # 標準AIエージェントアダプタ (codex / claude / agy)
│   ├── tree/                    # 再帰スキャン・状態遷移・SSOTファイル操作
│   ├── runtime/                 # ConsoleRuntime 抽象化 (local.go / docker.go / microvm.go)
│   ├── runner/                  # DFSディスパッチャー・Git Worktree管理・段階マージ
│   └── api/                     # REST API + WebSocket PTYブリッジ
└── web/                         # React + Vite + Tailwind + xterm.js（ビルド後 dist/ を埋込）

~/.fractal-runner/
└── env.toml                     # 【環境固有・Git管理外】家と会社で差し替える環境プロファイル

./tasks/                         # 【環境固有・Git管理外】フラクタルタスクツリー実体
└── root-001_auth-refactor/                  # Depth 0 (Branch: agent/root-001_auth-refactor)
    ├── task.toml                            # タスク定義・役割・スコープ・検証コマンド
    ├── context_history.md                   # 人間の回答・割り込み履歴の累積ログ（SSOT）
    ├── 01_backend/                          # Depth 1 (Branch: agent/root-001/01_backend)
    │   ├── task.toml
    │   ├── 01_db-schema/                    # Depth 2 (Leaf)
    │   │   ├── task.toml
    │   │   ├── summary.md                   # 完了時の申し送り（親・兄弟へ継承）
    │   │   └── DONE                         # 完了マーカー
    │   └── 02_api-endpoints/                # Depth 2 (Composite)
    │       ├── task.toml
    │       └── 02_user-endpoint/            # Depth 3 (Leaf)
    │           ├── task.toml
    │           └── WAITING_HUMAN.md         # エージェントからの質問（人間介入待ちマーカー）
    └── 02_frontend/                         # Depth 1 (Leaf)
        └── task.toml
```

### 4.2 ノード状態遷移ルール（ディレクトリ内マーカー判定）
ディスパッチャーは以下の優先順位でノードの状態を確定する。
1. `PAUSE` ファイルが存在する（または祖先ノードに `PAUSE` がある） → **`PAUSED`**
2. `WAITING_HUMAN.md` が存在する → **`WAITING_HUMAN`**
3. `DONE` ファイルが存在する → **`DONE`**
4. アクティブなワーカーセッションが稼働中 → **`RUNNING`**
5. 上記以外 → **`PENDING`**

---

## 5. 設定スキーマ仕様

### 5.1 環境プロファイル（`~/.fractal-runner/env.toml`）

#### 自宅環境例（`profile = "home"`）
```toml
profile = "home"
max_concurrency = 4
max_depth = 5
default_runtime = "local"

[network]
use_proxy = false

[runtimes.local]
enabled = true

[runtimes.docker]
enabled = false

[runtimes.microvm]
enabled = false

[adapters.planner]
cmd = ["agy"]

[adapters.coding]
cmd = ["agy"]

[adapters.shell]
cmd = ["sh", "-c"]
```

#### 会社環境例（`profile = "work"`）
```toml
profile = "work"
max_concurrency = 3
max_depth = 5
default_runtime = "local"

[network]
use_proxy = true
http_proxy = "http://proxy.corp.example.co.jp:8080"
https_proxy = "http://proxy.corp.example.co.jp:8080"
no_proxy = ["localhost", "127.0.0.1", "::1", ".corp.example.co.jp"]
ca_bundle_path = "/etc/pki/ca-trust/source/anchors/corp-root-ca.pem"

[runtimes.local]
enabled = true

[adapters.planner]
cmd = ["codex", "--model", "enterprise-pro"]

[adapters.coding]
cmd = ["codex"]

[adapters.shell]
cmd = ["sh", "-c"]
```

### 5.2 各ノード共通タスク定義（`task.toml`）
```toml
role = "coding"                    # planner | coding | shell | human_gate
runtime = "inherit"                # inherit | local | docker | microvm
execution_mode = "parallel"         # parallel（兄弟同時可） | sequential（前の兄弟の完了待ち）
auto_decompose = true               # 粒度が大きい場合、子ディレクトリを生成して再帰分割することを許可

[git]
repo_path = "/path/to/target-repo"
base_branch = "main"               # ルートのみ指定。子以降は親ブランチを自動継承

[environment]
# AIが参照する開発環境（Worktree / 依存環境 / コンテナ等）の統合・分離ポリシー
# - "isolated" : 自ノード専用の独立環境を作成する（例: A2タスク）
# - "inherit"  : 親ノードと同一の開発環境を共有・統合する（例: A1配下のA12タスク）
# - "shared"   : 同一 env_group 名を指定したノード群で開発環境を統合する
mode = "isolated"                  # isolated | inherit | shared
env_group = ""                     # mode = "shared" 時に共有先を識別するグループID（例: "env-a1"）

[scope]
allowed_paths = ["src/api/users/", "tests/api/test_users.py"]
forbidden_paths = ["migrations/", "config/prod.toml"]

[spec]
goal = "GET /users/me のJWTミドルウェア適用とレスポンス検証"
constraints = [
  "公開APIの破壊的変更が必要な場合は推測で進めないこと"
]

[escalation]
stop_if = [
  "APIレスポンススキーマの互換性が失われる場合",
  "allowed_paths 外のファイル変更が必要になった場合"
]

[verification]
commands = ["uv run pytest tests/api/test_users.py"]
```

### 5.3 標準アダプタと実行モード方針（Autopilot / Take Over）

本ランナーでは、ステートレスなワーカー管理と Git Worktree 制御の安全性を両立するため、以下の標準アダプタを用意し、実行モードを明確に分離する。

* **標準サポート対象アダプタ:**
  * `codex`（OpenAI Codex CLI）
  * `claude`（Claude Code CLI）
  * `agy`（Antigravity CLI）
  * ※ 上記に加え、`gemini` や任意スクリプト（`shell`）も同一のアダプタインターフェースで差し替え可能とする。
* **基本方針1：通常運転（Autopilot）は「ワンショット非対話モード」を主軸にする**
  * `codex exec` や `claude -p`（`gemini -p` 等と同様の形式）のように、**「1指示で起動し、対象ファイルとテストの編集・実行だけを行ってプロセス終了する」** モードを基本とする。
  * これにより、エージェント固有のセッション状態に依存せず、プロセス終了＝1ステップ完了（または `WAITING_HUMAN.md` 生成による中断）としてGoランナー側で確実にライフサイクルを検知できる。
  * Gitのブランチ操作・コミット・親ノードへのマージはGoランナー側が専任し、エージェントによるGit操作を禁止・抑制することで Worktree 制御との衝突を防ぐ。
* **基本方針2：`Take Over` 時のみ通常TUIモード（またはシェル）へフォールバックする**
  * 普段のAutopilot出力はPTY経由で `xterm.js` にストリーミング表示しつつ、人間が WebUI から **`Take Over`** を押下した場合のみ、必要に応じて対象エージェントの通常の対話型TUIモード（または Worktree 上のインタラクティブシェル）へ切り替えて直接操作を行う。
  * 人間が問題を解決して **`Hand Back`** した後は、再びファイルシステム上のSSOT（`context_history.md` や最新の `git diff`）を正として、ワンショット非対話モードの再起動サイクルへ復帰する。

---

## 6. 実行・集約・割り込みの動作フロー

1. **コンテキストの自動組み立て（プロンプト生成）:**
   ワーカー起動時、ランナーは以下を結合して初期プロンプトを生成し、PTYへ流し込む。
   * 共通システム規約（「不明点や `stop_if` 条件に該当したら推測せず `WAITING_HUMAN.md` を作成して停止せよ」）
   * 祖先ノード群の `spec.goal`（パンくずリスト）
   * 先行兄弟ノードの `summary.md`
   * 当該ノードの `task.toml` および `context_history.md`（人間の過去の回答・割り込み指示）
2. **開発環境の統合・分離（Env Scope）と段階的マージアップ（Merge Up）:**
   * `task.toml` の `[environment]` 設定に基づき、ノードごとに開発環境（Worktree・依存キャッシュ・コンテナ等）を分離または統合する。
   * **分離（`mode = "isolated"`）:** 親ノードのブランチから専用ブランチ（`agent/<node_id>`）と独立 Worktree/環境を切り出し、他タスクと並列・非干渉で作業する（例：`A2` タスク）。`verification.commands` をパスして `DONE` になると、親ノードの環境へ自動的にマージされる。
   * **統合（`mode = "inherit"` または `"shared"`）:** 親ノードや同一 `env_group` の開発環境をそのまま共有参照する（例：`A1` タスクと `A12` タスクを同一開発環境で動作）。同一環境を共有するノード間はファイル競合を防ぐためディスパッチャーが共有ロック／直列制御を行い、別環境のタスク（`A2` 等）とは完全並列で進行する。
   * 全子ノードが完了すると親ノード自身の検証コマンドが走り、通過すればさらに上の祖先へとマージアップされる。
3. **人間による割り込みの2系統処理:**
   * **パターンA（WebUI PANE B からの回答・軌道修正）:** `context_history.md` に人間の入力を追記したうえで、現在のワーカーに `SIGINT` を送り、最新の `git diff` ＋ 累積履歴をプロンプトとして新しいワーカープロセスを再起動する（エージェントをステートレスに扱うため確実に文脈が引き継がれる）。
   * **パターンB（WebUI PANE C からの直接操作）:** `Take Over` により自動監視を一時ロックし、通常の対話型TUIモードまたはシェルへフォールバックして人間がブラウザ上の `xterm.js` から直接操作・解決したのち、`Hand Back` でワンショット自動運転へ戻す。

---

## 7. 実装ロードマップ（フェーズ分割）

* **Phase 1（MVP：基盤＋Local PTY＋基本WebUI）:**
  * `config/env.go`（プロキシ・証明書注入・アダプター切替）
  * `adapter/`（標準アダプタ：`codex` / `claude` / `agy` のワンショット非対話実行＋TUIフォールバック抽象化）
  * `tree/`（N階層再帰スキャン・状態ファイル操作）
  * `runtime/local.go`（Unix PTY / Windows ConPTY 抽象化）
  * `runner/`（並列ディスパッチャー・Git Worktree管理・プロンプト注入）
  * `api/` ＋ `web/`（独立3ペインReact UI・`xterm.js` WebSocket接続・`go:embed` 単一バイナリビルド）
* **Phase 2（Docker ランタイムドライバー追加）:**
  * `runtime/docker.go` の実装（Worktreeマウントおよびプロキシ環境変数のコンテナ転送）
* **Phase 3（MicroVM ランタイムドライバー追加）:**
  * `runtime/microvm.go` の実装（Firecracker / Kata Containers との `vsock` PTYブリッジ）
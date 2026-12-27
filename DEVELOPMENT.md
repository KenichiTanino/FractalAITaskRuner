# DEVELOPMENT.md

Fractal AI Task Runner のビルド・開発・テスト手順です。  
フロントエンド（React + Vite）のビルド成果物 `web/dist/` を `go:embed` で Go バイナリに埋め込み、単一バイナリとしてビルドします。

---

## 1. 前提環境

* **Go**: 1.22 以上（`go.mod` 指定。外部 Go モジュール依存なし）
* **Node.js / npm**: Vite 7 / TypeScript 7 が動作する環境

（確認環境: Go `1.22.2` / Node.js `v22.17.0` / npm `11.16.0`）

---

## 2. ビルド手順（単一バイナリ）

### ① フロントエンドのビルド（`web/`）

```bash
cd web
npm install
npm run build
cd ..
```

* `npm run build` は `tsc -b && vite build` を実行し、`web/dist/` に本番アセットを出力します。
* `web/dist/` は先に生成しておく必要があります（[web/embed.go](web/embed.go) の `//go:embed all:dist` で埋め込まれるため）。

### ② Go バイナリのビルド

リポジトリルートで実行します。

```bash
go build -o fractal-runner .
```

### ワンライナー

```bash
cd web && npm ci && npm run build && cd .. && go build -o fractal-runner .
```

> 初回や `web/package-lock.json` 未同期の場合は `npm ci` の代わりに `npm install` を使用してください。

---

## 3. 起動方法

```bash
./fractal-runner
```

デフォルトでは `http://localhost:8080` で待ち受けます。

### 主な起動オプション（[main.go](main.go)）

| オプション | デフォルト値 | 説明 |
| :--- | :--- | :--- |
| `-config` | `~/.fractal-runner/env.toml` | 環境プロファイル（`env.toml`）のパス。存在しない場合はデフォルト設定で起動 |
| `-tasks` | `./tasks` | フラクタルタスクツリーを格納するディレクトリ（未作成なら自動作成） |
| `-addr` | `:8080` | HTTP サーバーのリッスンアドレス |
| `-no-dispatch` | `false` | バックグラウンドディスパッチャーを起動せず、WebUI / API のみ提供 |

例:

```bash
./fractal-runner -addr :8080 -tasks ./tasks -no-dispatch
```

---

## 4. 開発モード（フロントエンドのホットリロード）

バックエンドと Vite 開発サーバーを別ターミナルで起動します。

**ターミナル 1（バックエンド）**

```bash
go run . -addr :8080 -no-dispatch
```

（ディスパッチャーも同時に動かす場合は `-no-dispatch` を外してください。）

**ターミナル 2（フロントエンド）**

```bash
cd web
npm run dev
```

* `http://localhost:5173` で開発サーバーが起動します。
* [web/vite.config.ts](web/vite.config.ts) の設定により、`/api` と `/ws` は `http://localhost:8080` / `ws://localhost:8080` にプロキシされます。
* 単一バイナリへ反映する際は、必ず `cd web && npm run build` を実行してから `go build` してください。

---

## 5. テスト・型チェック

### Go テスト

```bash
go test ./...
```

### フロントエンド型チェック & ビルド

```bash
cd web
npm run build
```

（ビルド出力を確認したい場合は `npm run preview` でローカルプレビューできます。）

---

## 6. トラブルシューティング

### `sh: 1: tsc: not found`
* `web/` で依存関係がインストールされていない、または `typescript` が欠落しています。
* `cd web && npm install` を実行してください（`typescript` は [web/package.json](web/package.json) の `devDependencies` に含まれています）。

### `TS2882: Cannot find module or type declarations for side-effect import`
* TypeScript のサイドエフェクト import チェックにより、CSS import（`@xterm/xterm/css/xterm.css`、`./index.css`）で型エラーが出る場合があります。
* [web/src/vite-env.d.ts](web/src/vite-env.d.ts) に `/// <reference types="vite/client" />` が含まれていることを確認してください。

### ビルド後のバイナリで画面が表示されない・古い画面が出る
* `web/dist/` が空（`.gitkeep` のみ）または古いまま `go build` している可能性があります。
* `cd web && npm run build` を実行してから再度 `go build -o fractal-runner .` を実行してください。

### `npm install` 時の `esbuild` `allowScripts` 警告
* ビルド時に `npm warn allow-scripts ... esbuild` が表示されても、`npm run build` が成功していれば動作に問題ありません。

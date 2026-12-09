# 現在の実装状況と仕様適合性レビュー

- 実施日: 2026-12-09
- 対象: リポジトリ全体。確定仕様の Stage 1 を中心に、将来構想との境界も確認
- 参照仕様: [Stage 1 仕様](../stage-1-install-and-run.md)、[OpenAPI](../openapi.yaml)
- 位置付け: 調査記録。確定仕様や設計案を変更するものではない

## 調査方法と確認範囲

Go、Astro UI、SQL マイグレーション、Docker Compose、Dockerfile、インストーラ、OpenAPI、既存テストを静的に確認した。以下を実行した。

| 確認 | 結果 |
|---|---|
| `go test ./...` | 成功 |
| `go vet ./...` | 成功 |
| `npm --prefix ui run build` | 成功 |
| Git Bash による `bash -n deploy/install.sh` | 成功 |
| `git diff --check` | 成功 |

Docker Engine、PostgreSQL、Linux サーバーを使った統合・受入確認は行っていない。インストーラは実行していない。したがって、インストール、Compose 起動、実 Docker API、実 DB 制約・トランザクション、ブラウザー上のセキュリティ挙動は未確認である。ビルド生成物は ignore 対象で、ソース・設定・スキーマ・確定仕様は変更していない。

## 1. 現在の実装概要

### システム構成と責務

- **UI:** Astro SSR / Node.js。ページから `/api/v1` を呼び、[middleware.ts](../../ui/src/middleware.ts) が Control Plane へ中継する。
- **Control Plane:** Go HTTP API。ログイン、セッション検証、アプリケーション操作、Environment 状態、Job の受付・結果記録を担当する（[server.go](../../internal/controlplane/server.go)、[apps.go](../../internal/controlplane/apps.go)）。
- **永続化:** PostgreSQL。マイグレーションは Go バイナリ内に埋め込み、起動時に未適用 SQL を適用する（[store.go](../../internal/store/store.go)、[001_init.sql](../../db/migrations/001_init.sql)）。
- **Agent:** Go プロセス。Control Plane をポーリングし、ローカル Docker Engine API を操作する（[loop.go](../../internal/agent/loop.go)、[engine.go](../../internal/agent/engine.go)）。
- **配布:** Compose は Postgres、Control Plane、Agent、UI を起動する。ホスト公開は UI の `8000` のみで、Docker Socket は Agent だけにマウントする（[compose.yaml](../../deploy/compose.yaml)）。

### 起動からデプロイまで

Linux 用インストーラが Docker / Compose を確認し、`/data/docker-paas` に秘密情報と `.env` を作り、Compose をビルド・起動する。Control Plane は DB 接続後にマイグレーションと初期管理者作成を実施する。Agent は Bearer token で Hello を送り、その後 3 秒間隔で Job を取得し、別ループで約 10 秒ごとに Heartbeat を送る。アプリケーション作成時、Control Plane は Deployment と Job を DB transaction に記録する。Agent は GitHub から clone し、Dockerfile のあるディレクトリを Build Context としてイメージをビルドし、旧コンテナを削除して新コンテナを起動する。

現時点で提供されるのは、単一ホストの公開 GitHub Dockerfile アプリの作成・デプロイ・再デプロイ・停止、単純な状態表示、ログ末尾の表示である。複数 Environment や Runtime Adapter、Swarm のデプロイは実装されていない。

### 将来拡張性の要約

DB の Environment / Agent テーブルや Runtime Mode 検出は将来の足場になるが、アプリケーションは Environment に紐付かず、Control Plane は Environment を 1 件に限定し、実行許可も `standalone` に固定している。複数 Environment、Swarm、Runtime Adapter を段階的に追加するには、データモデルと Job のルーティングから再設計が必要であり、現状の実装だけで拡張可能とは判断できない。

## 2. Stage 1 要件適合表

| 仕様項目 | 判定 | 関連実装 | 確認内容・不足 |
|---|---|---|---|
| Linux / root / Docker・Compose の確認と導入 | 一部実装 | [install.sh](../../deploy/install.sh) | Linux・root確認、Docker稼働確認、Debian/Ubuntuでの導入分岐あり。実機インストールと再実行の受入確認は未実施。 |
| 秘密情報の生成、保護、再実行時の保持 | 実装済み（静的確認） | [install.sh](../../deploy/install.sh) | 生成済みファイルを再利用し、秘密情報・`.env` を `0600`、ディレクトリを `0700` にする実装。実 OS 上の所有者・権限は未確認。 |
| Compose 起動、DB 永続化、UI のみ公開 | 実装済み（静的確認） | [compose.yaml](../../deploy/compose.yaml) | PostgreSQL named volume、内部通信、UI `8000:8000`、コンテナログのローテーション設定を確認。実際の bind / firewall / 再起動後の永続化は未確認。 |
| 初期管理者とセッション | 実装済み（静的確認） | [auth.go](../../internal/store/auth.go)、[server.go](../../internal/controlplane/server.go) | 初回だけ bcrypt で作成、セッショントークンは DB に SHA-256 を保存。Cookie は HttpOnly / SameSite=Lax / 7日。HTTP 前提の Secure 属性なしは仕様どおり。 |
| Environment 登録・Runtime Mode 検出 | 一部実装 | [env.go](../../internal/store/env.go)、[mode.go](../../internal/runtime/mode.go) | Agent Hello/Heartbeat、Swarm 状態との照合、30秒 freshness、モード不一致時の操作拒否を実装。登録 Environment は1件、登録 mode は `standalone` 固定。 |
| 公開 GitHub URL、ブランチ、Dockerfile パス、ポート検証 | 実装済み | [validate.go](../../internal/validate/validate.go) | URL 正規化、許可文字、パストラバーサル・Dockerfile Symlink 拒否、ポート範囲・8000除外あり。ユニットテスト成功。 |
| アプリ作成、Job・Deployment の記録、同一アプリ排他 | 一部実装 | [apps.go](../../internal/store/apps.go)、[001_init.sql](../../db/migrations/001_init.sql) | Job を DB に保存。DB advisory lock、アプリ行ロック、active Job 検査を実装。並行要求や制約の実 DB 検証は未実施。 |
| Agent による Git clone、ビルド、起動、停止 | 一部実装 | [runner.go](../../internal/agent/runner.go)、[engine.go](../../internal/agent/engine.go)、[git.go](../../internal/agent/git.go) | ユニットテストで順序・Dockerfile Context・build failure 時の旧コンテナ維持を確認。Docker Engine を使う実デプロイは未確認。 |
| 旧コンテナの所有確認 | 仕様と異なる実装 | [engine.go:164](../../internal/agent/engine.go#L164)、[runner.go:77](../../internal/agent/runner.go#L77) | 派生コンテナ名の一致は検証するが、Docker から既存コンテナのラベル／Application ID を検査せず、名前だけで force delete する。詳細は重大な問題に記載。 |
| 再デプロイ失敗後の状態表示 | 仕様と異なる実装 | [runner.go:77](../../internal/agent/runner.go#L77)、[apps.go:301](../../internal/store/apps.go#L301) | Build 失敗時は旧コンテナを残す。一方、旧削除後の新起動失敗時もアプリ状態を更新せず、旧 ID・`running` を保持し得る。 |
| Heartbeat、Observed State、ログ末尾 | 一部実装 | [loop.go](../../internal/agent/loop.go)、[env.go:119](../../internal/store/env.go#L119) | Agent による定期同期あり。ただし未対応 Docker 状態を `exited` と記録し、仕様の `unknown` と区別できない。 |
| 30分超過 Job の失敗記録 | 実装済み（静的確認） | [apps.go:415](../../internal/store/apps.go#L415) | Job claim 等の DB 操作時に timeout 処理。自動再試行ではなく、失敗後に再デプロイ可能とする挙動。DB 統合確認は未実施。 |
| UI 操作と API / OpenAPI | 一部実装 | [openapi.yaml](../openapi.yaml)、[apps/[id].astro](<../../ui/src/pages/apps/[id].astro>)、[apps.go](../../internal/controlplane/apps.go) | 主なエンドポイントとフォーム/JSON 応答あり。Stop の `202` 応答本文（Job JSON）が OpenAPI に記述されていない。ブラウザー上のエラー・リダイレクトは未確認。 |
| サンプルとローカル起動手順 | 実装済み（静的確認） | [examples/hello](../../examples/hello)、[stage-1-install-and-run.md](../stage-1-install-and-run.md) | サンプル Dockerfile とローカル Compose 手順が存在。実際の起動確認は未実施。 |

## 3. 重大な問題

### Medium — 再デプロイで起動に失敗すると稼働状態が古いまま残り得る

- **事実:** Runner はビルド成功後に既存コンテナを削除し、その後に新コンテナを起動する。起動失敗時は失敗結果だけを返す。DB は deploy 成功時にのみ Application のコンテナ ID / Observed State を更新し、失敗時はログだけ更新する（[runner.go](../../internal/agent/runner.go)、[apps.go](../../internal/store/apps.go#L301)）。
- **影響:** 以前のデプロイが `running` だった場合、Job 結果を記録した直後は実コンテナが消えているのに古いコンテナ ID と `running` が残り得る。次の正常な Heartbeat で補正される想定だが、Heartbeat が失敗または観測を省略すると古い表示が続く。
- **確認方法:** 既存デプロイ成功後、次のデプロイで Build を成功させ、旧コンテナ削除後の `RunContainer` を失敗させ、DB / UI の状態を比較する。既存ユニットテストにはこのケースがない。
- **仕様との関係:** 起動失敗時に旧コンテナを復元しない点は仕様どおりだが、実状態を古いまま表示する点は Desired / Observed State の分離と合わない。

### High — 管理画面と Agent 通信が HTTP のままネットワーク公開される

- **事実:** UI はホストの `8000` に公開され、インストーラは `http://<host>:8000` を案内する。セッション Cookie は Secure 属性なし。Agent から Control Plane への接続も Compose 内の HTTP で、共通 Bearer token を使用する（[compose.yaml](../../deploy/compose.yaml)、[server.go](../../internal/controlplane/server.go#L220)、[stage-1-install-and-run.md](../stage-1-install-and-run.md#L90)）。
- **影響:** 信頼できないネットワーク上ではログイン情報・セッションの盗聴リスクがあり、Agent token も暗号化されずに送信される。公開インターネットに直接接続する構成では安全な通信を保証できない。
- **仕様との関係:** HTTP および mTLS 後回しは Stage 1 で明示的に選択された制約であり、実装の仕様逸脱ではない。外部公開前に TLS 終端と Secure Cookie、Agent 通信の TLS/mTLS を追加する必要がある。
- **運用確認:** インストーラにホスト firewall / TLS proxy の設定はない。安全な露出範囲は利用者が別途制限する必要がある。

### High — Dockerfile のビルドは管理対象 Docker ホスト上で実行される

- **事実:** Agent は Docker Socket をマウントし、clone 済みソースから Docker Engine API の Build を実行する（[compose.yaml](../../deploy/compose.yaml)、[engine.go](../../internal/agent/engine.go#L142)）。独立 Build Worker、リソース上限、ビルド用ホスト分離はない。
- **影響:** Docker Socket を持つ Agent の侵害はホスト全体に影響し得る。信頼できない Dockerfile のビルドは高リスクで、ビルド負荷や出力が Agent / Engine の資源を消費する。
- **仕様との関係:** Stage 1 はこのリスクを UI で警告し、ユーザーが信頼できる公開リポジトリだけを選ぶ前提。警告はあるが、ビルド隔離は提供しない。実装上の仕様逸脱ではなく、明示された運用上の制約。
- **対応:** 信頼できる管理者に利用を限定し、外部利用者・任意 Git リポジトリを受け付けない。分離した Build Worker / BuildKit と Registry は後続設計で必須化する。

## 4. 修正・改善を推奨する問題

| 優先度 | 問題・影響 | 修正方針 | 関連箇所 |
|---|---|---|---|
| Medium | 既存コンテナを名前だけで削除する。誤った名前衝突時に他のコンテナを消す可能性がある。Stage 1 は名前と Application ID の双方で所有確認を要求する。 | 削除前に Inspect し、管理ラベルと Application ID が一致する場合のみ削除する。不一致は明示的に失敗させる。 | [engine.go:164](../../internal/agent/engine.go#L164)、[runner.go:77](../../internal/agent/runner.go#L77) |
| Medium | 未知の Container 状態を `exited` に変換するため、状態を誤表示する。 | 既知の停止状態だけを `exited` にし、それ以外を `unknown` として保存する。Docker 状態別のテストを追加する。 | [env.go:134](../../internal/store/env.go#L134) |
| Medium | Docker Engine HTTP Client に全体タイムアウトがなく、Info / Heartbeat 等が応答しない場合 Agent の処理が長時間止まる可能性がある。Job 実行には Context timeout があるが、通常の Docker API 呼び出しには統一 deadline がない。 | 操作ごとの Context deadline を設け、Build / Info / Container API で妥当な値を設定する。終了・再接続を検証する。 | [engine.go:65](../../internal/agent/engine.go#L65)、[loop.go:194](../../internal/agent/loop.go#L194) |
| Medium | clone 失敗時は部分 clone を削除せず、成功した clone の削除 defer も clone 後に登録される。clone サイズにも上限がなく、Build log もメモリに全量蓄積するため、Agent の永続 WorkDir / メモリを圧迫し得る。 | clone の成功・失敗両方で一時ディレクトリを確実に掃除し、取得量・実行時間・ログ出力量に上限を設ける。 | [runner.go:65](../../internal/agent/runner.go#L65)、[git.go](../../internal/agent/git.go)、[engine.go:291](../../internal/agent/engine.go#L291) |
| Medium | ログイン試行のレート制限・遅延が見当たらない。HTTP 公開と組み合わさると認証情報の総当たり耐性が低い。 | TLS と併せてレート制限、監査可能な失敗記録、管理者向け認証強化を設計する。 | [auth.go](../../internal/controlplane/auth.go)、[server.go](../../internal/controlplane/server.go) |
| Medium | Store / DB に対する自動テストがない。排他制御、Job claim、reaper、外部キー、移行の回帰をテストで検出できない。 | PostgreSQL を使う統合テストで並行作成・claim・timeout・FinishJob・migration を検証する。 | [internal/store](../../internal/store)、[001_init.sql](../../db/migrations/001_init.sql) |
| Medium | UI はビルドできるが、ブラウザー E2E / API proxy のテストがない。CSRF・Cookie・エラー時の遷移はビルドでは確認できない。Astro の `allowedDomains` は HTTP/HTTPS の scheme を広く許可する設定で、CSRF 保護の実効性は未確認。 | 信頼境界を明示し、Origin / CSRF 防御と SameSite の挙動をブラウザーで検証する。必要に応じて許可 Origin を制限する。 | [astro.config.mjs](../../ui/astro.config.mjs)、[middleware.ts](../../ui/src/middleware.ts) |
| Medium | Stop の API は `202` で Job JSON を返すが、OpenAPI に response body schema がない。 | `DeployResponse` とは別に Stop 用 response schema を定義し、API 契約テストを追加する。 | [openapi.yaml](../openapi.yaml#L143)、[apps.go](../../internal/controlplane/apps.go) |
| Low | セッション期限切れレコードや完了 Job / Deployment の保持上限・掃除がない。長期稼働で DB が増え続ける。 | Stage 1 の運用規模に応じて保持期間、削除方式、バックアップ前提を決める。 | [auth.go](../../internal/store/auth.go)、[apps.go](../../internal/store/apps.go) |
| Low | ログイン画面のメール初期値は `admin@localhost` 固定で、`ADMIN_EMAIL` を変更した構成では初回入力が一致しない。 | デフォルト値をなくすか、導入手順で変更後メールの入力を明示する。 | [login.astro](../../ui/src/pages/login.astro)、[stage-1-install-and-run.md](../stage-1-install-and-run.md) |

## 5. 今後の拡張に向けた設計上の課題

この節は `planning/docker-standalone-swarm-platform-spec.md` の将来案に対する現状評価であり、Stage 1 の未実装機能を不具合とは扱わない。

| 項目 | 現在できること | 追加設計・リスク |
|---|---|---|
| Docker Environment 管理 | ローカル Engine を `local` / `standalone` として登録し、状態表示する。 | 単一 row 前提、Environment を Application / Job に結び付けない。Agent の識別・個別 token・複数接続ルーティングが必要。 |
| Agent 管理・認証 | 単一共有 Bearer token と Hello / Heartbeat。 | Agent 固有 ID、資格情報の発行・失効・ローテーション、暗号化通信、再接続時の所有検証が必要。 |
| Runtime Mode 検出 | Docker Info の Swarm 状態を検出し、登録値と照合する。 | 環境登録は常に Standalone。Swarm ID の保存はあるが既存 Environment の Cluster identity 変更時の保護・確認フローはない。 |
| Runtime Adapter | なし。Agent は Container API の処理に固定。 | 共通操作と Standalone / Swarm 固有機能、Capability、非対応操作を API と Agent 双方で明確に分ける必要がある。 |
| Standalone / Swarm の機能差 | Standalone の単一コンテナのみ。Swarm は実行を拒否。 | Swarm Service / Task / Stack は Container と異なる状態・更新・rollback semantics。単純な共通 Container モデルに押し込まない。 |
| 複数独立 Swarm Cluster | なし。 | Agent と Environment の一対一 / Manager 配置、Cluster ID の照合、障害分離、Job routing が必要。 |
| Build Worker / BuildKit | Agent が Docker Engine API へ直接 Build、Context 上限 256 MiB。 | Target Engine から分離した Worker、ビルド資格情報、キャンセル、CPU / Memory / Disk 制限、成果物の追跡が必要。 |
| Registry | なし。イメージは Target Engine のローカルタグ。 | Registry 認証・秘密管理、Push/Pull、タグ不変性、複数 Target 間での配布を設計する必要がある。 |
| Application / Deployment Target | Application に単一 repo / port を直接保存し、Deployment がその定義を複製。 | Application と Environment ごとの Target を分離し、複数環境配備・環境別設定・ロールバックを設計する必要がある。 |
| Traefik / Network / Volume | ホストポートを直接公開。Network / Volume は API・UI から管理しない。 | Runtime ごとの Provider / Label、ポート・ドメイン、永続データと Node 配置の制約を別々に設計する。 |
| Backup / Restore | DB named volume のみ。アプリと DB のバックアップ手順はなし。 | DB、設定、Secret、アプリ Volume の整合性・暗号化・保存先・復元テストを実装・運用設計する。 |

## 6. 次に実施すべき作業

| 順位 | 作業 | 目的・関連仕様 | 変更候補 / 依存 | 完了条件・テスト |
|---|---|---|---|---|
| 1 | 再デプロイ失敗時の Observed State を修正 | 実コンテナがないのに稼働中と見える状態をなくす。Stage 1「再デプロイ」「Observed State」。 | `internal/agent/runner.go`、`internal/store/apps.go`、既存 Agent / Store test。独立。 | 旧削除後に起動失敗した場合、API が stale container ID / running を返さない。Build failure 時は既存稼働状態を維持する回帰テスト。 |
| 2 | コンテナ削除時の所有確認 | Stage 1 の「名前と Application ID が一致するコンテナだけ操作」を満たす。 | `internal/agent/engine.go`、`runner.go` と Docker API fake test。 | 正しい管理ラベルのみ削除し、名前一致・ラベル不一致や Application ID 不一致は削除しない。 |
| 3 | 状態変換・Docker API timeout・取得資源上限を定義・テスト | State / heartbeat の誤表示、Agent 停滞、失敗 clone / 出力による資源圧迫を防ぐ。 | `internal/store/env.go`、`internal/agent/engine.go`、`internal/agent/runner.go`、Agent test。 | Docker 状態ごとの期待値を網羅し、API hang の deadline / cancellation、clone 後 cleanup、ログ上限をテストする。 |
| 4 | PostgreSQL 統合テストを追加 | Stage 1 の Job 排他・timeout・永続化の主要リスクを検出する。 | `internal/store` tests、テスト用 PostgreSQL 起動設定。1〜3と並行可。 | 二重 Job / port conflict / claim 重複 / reaper / 完了処理 / migration を実 DB で再現する。 |
| 5 | Stage 1 のクリーン環境導入受入確認 | install / Compose / 永続化 / ログイン / サンプルデプロイを end-to-end で確認する。 | Linux Debian/Ubuntu + Docker の検証環境。上記コード修正を取り込んだ後。 | 初回導入、秘密情報保持の再実行、アプリ作成・ログ・停止・再デプロイを記録し、再起動後も DB が保持される。 |
| 6 | インターネット公開条件を決定し通信を保護 | HTTP、Cookie、Agent token の制約を解消。Stage 1 は HTTP 前提のため、公開方式の仕様決定が先。 | `docs/` の仕様更新後に Compose / UI / Control Plane / Agent を変更。 | TLS 終端、Secure Cookie、Agent TLS/mTLS または閉域化、ログイン試行制御を受け入れ条件化し、ブラウザーと Agent 接続を検証する。 |
| 7 | 複数 Environment / Swarm 対応の詳細設計 | 将来案を実装可能な境界へ落とす。設計案の Environment / Adapter / Build / Target 節。 | `planning/docker-standalone-swarm-platform-spec.md` を前提に別途設計。1環境の堅牢性確認後。 | データモデル、Agent credential、Runtime capability、Job routing、Standalone/Swarm API 差、移行方針を決定し、必要なら確定仕様を先に更新する。 |

## 7. 未確認事項・判断が必要な事項

### 実環境で確認が必要

- Debian / Ubuntu の各対応バージョンでインストーラが Docker / Compose を導入し、管理 UI の readiness 判定に成功すること。
- secrets と `.env` の所有者・mode、root 再実行時の値保持、Compose volume の DB 永続性。
- Docker API の各 Engine バージョン、アプリが即時終了した場合、Dockerfile が別ディレクトリにある場合の実挙動。
- Docker ポート公開が想定ホストインターフェースに結び付くか、管理 UI を許可されたネットワークだけから到達可能にできるか。
- Astro の `allowedDomains` とブラウザーの Origin / SameSite Cookie の組合せで、意図しない cross-origin POST が成立しないこと。
- OpenAPI と HTTP 実装の自動契約テスト、依存パッケージ / ベースイメージの脆弱性スキャン。今回それらは実行していない。

### 仕様・運用判断が必要

- Stage 1 をインターネットへ直接公開する想定があるか。ある場合、TLS 終端、Secure Cookie、管理者認証保護をどのコンポーネントが担うか。
- 信頼できないユーザーが任意の公開 GitHub リポジトリを登録できる製品要件か。できる場合、現在の Agent / Docker Socket 共有モデルは安全境界として不十分。
- 起動失敗時の Observed State を `missing` / `unknown` のどちらにするか、最後に成功した Image Ref をどのように表示・保持するか。
- Agent の長時間ビルドの最大時間、Docker API timeout、ビルド Context / clone サイズ、ログ保持量の上限。
- 完了済み Job / Deployment、期限切れ Session の保持期間と DB バックアップ・リストア責任者。
- Swarm 対応を開始する時期、対象 API / Capability、Standalone と共通に扱う最小単位。

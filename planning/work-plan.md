# 開発計画

## 基準

- 実装対象は、[確定資料](../docs/README.md)に記載された範囲です。単一 Linux サーバー、Standalone Docker Engine、公開 GitHub リポジトリからの起動です。方式は Dockerfile の単一コンテナ、または Compose です。
- [Docker Standalone / Swarm 統合管理プラットフォーム仕様書](docker-standalone-swarm-platform-spec.md)、[Platform Management Model](platform-management-model.md)、[Kubernetes future support](kubernetes-future-support.md)は設計案または将来検討資料です。確定仕様への実装ではなく、別途確定手順を経てから採用します。
- 次の作業は完了済みです。[開発状況](../docs/reviews/2026-12-10-stage-1-status.md)
  - 単一 Linux サーバーへの導入
  - 初期管理者のログインとセッション
  - 単一 Docker Engine の登録
  - 公開 GitHub リポジトリからのコンテナ作成、再デプロイ、停止、ログ参照
  - Docker Compose の再作成およびサーバー再起動後のデータ確認
  - 基本的な自動テスト

## 完了ゲート

各フェーズは、次のゲートをすべて満たして完了とします。

1. 関連する確定仕様と実装の差分がない。
2. 最小の自動テストを追加または更新する。
3. `go test ./...` が成功する。
4. 手順がある機能は、記載された受入手順またはブラウザーテストで確認する。
5. データベース移行がある場合は、初回導入、再実行、既存データを保持した更新を確認する。
6. 設計案から確定仕様へ変更が必要な場合は、先に `docs/` を更新する。

---

## Phase 0：確定範囲の品質安定化

目的は、現在の確定仕様に対する実装差分と未検証箇所を解消することです。

### 作業

- インストーラの再実行、秘密情報の保持、Docker/Composeの検出をテストする。
- 初期管理者のログイン、ログアウト、セッション期限切れをテストする。
- Application の入力検証、ホストポートの予約、ポート競合をテストする。
- `queued` / `running` の排他、重複取得、実行中 Job の拒否をテストする。
- 30 分超過時の Job と Deployment の失敗記録をテストする。
- ビルド前の失敗、ビルド成功後の起動失敗、所有確認失敗をテストする。
- `unknown`、`mode_mismatch`、`connected`、未接続の Environment 状態遷移をテストする。
- 作業ディレクトリ、clone、Dockerfile、ビルドコンテキスト、ログの上限をテストする。
- 管理画面の作成、再デプロイ、停止、ログ参照をブラウザーテストで確認する。

### 完了条件

- 確定仕様に記載された正常系と主要な異常系を自動テストで再現できる。
- [Jobシステム](../docs/04-technical/job-system.md)の排他とタイムアウトをPostgreSQLで検証できる。
- 単一サーバーへの導入と再実行が安定している。
- Secure Cookie、インターネット公開時のTLS、Agent通信の保護は、このフェーズでは実装せず、未対応として明示する。

---

## Phase 1：管理基盤の拡張準備

目的は、将来の複数 Environment に備えつつ、現行の単一 Environment を壊さないことです。このフェーズで確定するのは現行の契約です。表の改名、`/api/v1/platform-environments`、Agent ごとの資格情報、アプリケーションや Job と Environment の関連は追加しません。それらは、実装するフェーズの直前に確定仕様へ書きます。

### 作業

- 接続状態、識別子、共有トークン、スキーマの維持、Environment API の維持を確定資料に書く。対応は [Docker Environment](../docs/03-specifications/docker-environment.md)、[実行方式](../docs/02-architecture/runtime-architecture.md)、[Agent 通信](../docs/04-technical/agent-protocol.md)、[セキュリティ](../docs/02-architecture/security-architecture.md)、[設定](../docs/04-technical/configuration.md)、[データベース](../docs/04-technical/database-schema.md)、[HTTP API](../docs/04-technical/api-specification.md)、[openapi.yaml](../docs/openapi.yaml) です。
- Hello、Heartbeat、Job 取得、Job 結果報告が、その確定仕様と差がないことをテストする。

### 完了条件

- 現行の `local` Environment を壊さずに再実行できる。
- `docker_environments` と `agents` を正本のまま維持し、`GET /api/v1/docker-environments` を削除予定にしない、と確定仕様に書いてある。
- Agent ごとの資格情報は、複数 Agent を実装するフェーズの確定仕様まで追加しない、と確定仕様に書いてある。
- このフェーズに破壊的なマイグレーションは無く、ロールバックはスキーマを変えないことで成立する、と確定仕様に書いてある。

---

## Phase 2：Runtime Adapter基盤

目的は、Dockerの実装差をControl Planeの共通処理から分離することです。

### 作業

- Runtime Adapterの共通操作と、Standalone固有操作をインターフェース化する。
- Standalone AdapterでContainerの一覧、詳細、起動、削除、ログ、Docker情報取得を実装する。
- Agentが検出したRuntime Modeと登録情報を照合する。
- 不一致、未接続、`unknown`の操作拒否をAPIとUIに反映する。
- Capabilityを機能単位で表現し、実行可否をUIとAPIで共通判定する。
- Swarm検出時はRuntime AdapterからSwarm操作を呼ばず、拒否する。

### 完了条件

- Standaloneの操作をAdapter経由で実行できる。
- 登録Runtime Modeと検出Runtime Modeの不一致を誤った操作へ変換しない。
- Standalone以外の検出結果に対して、デプロイと停止を拒否できる。

---

## Phase 3：複数Environmentと運用状態

目的は、独立したDocker環境を安全に登録・監視できるようにすることです。

確定した範囲は、[Docker Environment](../docs/03-specifications/docker-environment.md) です。Swarm の Service、Stack、Node、Task の閲覧は対象外です。追加 Environment へのアプリケーション配置は Phase 4 です。

### 作業

- 複数Docker Platform Environmentの登録、削除、参照を確定仕様に基づいて実装する。
- Agentごとの接続状態、最終接続時刻、Runtime ModeをEnvironment単位で管理する。
- Docker EngineのSwarm状態を検出し、StandaloneかSwarmか`unknown`かを記録する。
- Swarm の Service、Stack、Node、Task の閲覧は対象外とする。検出結果の記録と、standalone 以外のデプロイ拒否だけを行う。
- あるEnvironmentの障害が他のEnvironmentの操作へ波及しないことを確認する。
- 同一アプリケーションとEnvironmentの排他、Job履歴、状態同期を分離する。

### 完了条件

- 複数Environmentを登録し、それぞれ独立した接続状態を確認できる。
- 2件目以降のEnvironmentが、確定仕様外の暗黙的な操作を実行しない。
- Environment間の障害分離と、Agent資格情報の分離を確認できる。

---

## Phase 4：PaaSアプリケーション管理

目的は、現在のApplication定義を複数Environmentへ安全に配置できる構造へ拡張することです。

### 作業

- Deployment Targetを、Platform Environmentへの論理的な配置先として確定仕様へ追加する。
- ApplicationとEnvironment、Deployment Targetの関係をデータモデルへ追加する。
- ビルドをAgentから分離する必要性を検証し、Build Worker/BuildKitは別フェーズとして設計する。
- Container Registryは、確定仕様の承認後に追加する。
- 環境変数、Secret、構成ファイルは、現行のWebからの平文保持範囲を超える場合は先にセキュリティ仕様を確定する。
- デプロイ履歴、Rollback、停止、Health Checkを定義する。
- SwarmのServiceやTaskへ展開する場合は、StandaloneのContainerと差異を明示する。

### 完了条件

- Applicationを選択したDeployment Targetへ配置できる。
- Registryを使わない場合のビルド成果物と、Registryを使う場合のイメージ参照を分離できる。
- Secret、ロールバック、Health Checkの仕様を確定し、承認された範囲だけ実装する。

---

## Phase 5：運用機能

目的は、デプロイ済みアプリケーションを継続運用できる機能を段階的に追加することです。

確定した切片は次です。

- 配置先 `local` の配信 URL と管理画面の SSL ホスト名。正本は [ドメインとプロキシ](../docs/03-specifications/domain-and-proxy.md) です。
- CPU とメモリの上限。正本は [リソース制限](../docs/03-specifications/resource-limits.md) です。
- Network と Volume。汎用 CRUD は置きません。正本は [Network](../docs/03-specifications/networking.md) と [Volume](../docs/03-specifications/storage.md) です。
- この切片に必要な拡張。Compose の追加方式、環境変数と Secret、監査ログ。正本は [Compose ランタイム](../docs/03-specifications/compose-runtime.md)、[環境変数と Secret](../docs/03-specifications/config-and-secrets.md)、[監査ログ](../docs/03-specifications/audit-log.md) です。

ヘルスチェックの受動観測とログ末尾は、それより前の確定仕様のままです。メトリクスと障害通知、Application テンプレートは、まだ確定していません。

Backup と Restore は [バックアップと Restore](../docs/03-specifications/backup-and-restore.md) に確定しました。

CrowdSec とサーバー保護は [セキュリティ](../docs/02-architecture/security-architecture.md) に確定しました。Phase 5全体の確定範囲は [Phase 5 セキュリティとバックアップ](../docs/03-specifications/phase-5-operational-security.md) にまとめます。

優先順は次のとおりです。

1. ヘルスチェックとログ
2. リソース制限
3. NetworkとVolumeの管理
4. ドメインとHTTPS
5. メトリクスと障害通知
6. BackupとRestore
7. CrowdSec
8. Applicationテンプレート

### 作業

- 確定した切片を、関連する確定仕様と実装の差分が無い状態まで実装する。
- 確定した Backup/Restore仕様を、システムバックアップ、アプリディレクトリ、DBホットバックアップ、DBコールドバックアップ、個別Restoreへ実装する。
- CrowdSec Agent、Traefik bouncer、SSHログ収集、ホストFirewall Bouncerを実装し、インストーラーへ組み込む。
- テンプレートの入力、実行可能コマンド、Secret露出リスクを検証する。
- メトリクスと障害通知の対象、保存、通知先を仕様化する。

### 前提

ドメインと HTTPS の確定では、次を仕様に含めた。

- アプリケーションの公開は Traefik 経由にする。
- 管理画面は、HTTPS が使えないときの非常用として、HTTP の待受を残す。
- 管理画面とアプリケーションへの到達可否は、レンタルサーバーなどのパケットフィルターで制御する。docker-paas はポートの開閉をしない。
- Secure Cookie は、非常用の HTTP でログインできることと一緒に決めた。公開時の Agent 通信の保護は、この切片では扱わない。

### 完了条件

- 各機能について、対象Runtime、失敗時の状態、セキュリティ要件が確定している。
- ロールバック、復元、テンプレート実行は、事前確認と監査可能な操作記録を持つ。テンプレートは、まだ確定していない。
- CrowdSecは、Traefik、SSH、ホストFirewall連携、ホワイトリスト、隔離解除の境界が確定している。
- システムバックアップ、Applicationバックアップ、ホット/コールドバックアップ、個別Restoreの保存先・対象・失敗時状態が確定している。
- 確定仕様外の機能を暗黙的に有効化しない。

## Phase 6：将来拡張

次の項目は、この計画の必須フェーズに含めません。

- Swarmのinit/join/leave自動化
- 完全な高可用性
- 複雑な分散ストレージ
- Organization / Project / Application Environment
- Kubernetes対応
- 外部API、CLI
- Agentの冗長化、Control Planeの冗長化
- Git Webhook、テンプレート、Backup/Restoreの自動化

これらは、関連する確定仕様を更新し、移行・認証・セキュリティ・データモデルを承認した後に個別のフェーズへ分解します。

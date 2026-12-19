# Docker Standalone / Swarm 統合管理プラットフォーム仕様書

- 文書種別: 基本設計・機能仕様
- ステータス: 設計案
- 更新日: 2026-12-08

## 1. 概要

本システムは、Docker Engine を利用した複数の実行環境を一元管理するセルフホスティング向けコンテナ管理プラットフォームである。

Docker Swarm クラスタだけでなく、Swarm を有効化していない単独の Docker Engine も管理対象とする。利用者は管理画面から Docker Platform Environment を登録し、その実行方式に応じてアプリケーションのデプロイ、状態確認、ログ確認、ネットワーク・ボリューム管理などを行う。

管理対象の実行方式は次の2種類とする。

- **Docker Standalone**: 1台の Docker Engine を対象とする。単一コンテナおよび Docker Compose V2 による複数コンテナ構成を管理する。
- **Docker Swarm**: 1つの Swarm クラスタを対象とする。Service、Task、Stack、Node などクラスタ機能を管理する。

両方式を共通の管理基盤で扱う一方、実行方式ごとに異なる機能や制約は明確に分離する。Standalone に Swarm 固有の機能を擬似的に提供することはしない。

## 2. 設計方針

### 2.1 基本方針

1. 複数の独立した Docker Platform Environment を一元管理する。
2. Docker Platform Environment ごとに `standalone` または `swarm` の Runtime Mode を持たせる。
3. Standalone と Swarm を同一の管理画面・API・データモデルの基本枠組みで扱う。
4. 実行方式固有の操作は Runtime Adapter に分離する。
5. Docker Engine API や Docker Socket をインターネットへ直接公開しない。
6. Docker 操作は原則として対象ホスト上の Go Agent 経由で行う。
7. Desired State（管理システムが指定した状態）と Observed State（Docker Engine で実際に確認した状態）を分離する。
8. デプロイや状態変更は非同期 Job として実行し、実行履歴を保存する。
9. 各 Platform Environment の障害が他の Platform Environment に波及しない構成とする。
10. 初期段階では Docker に集中し、Kubernetes など別のコンテナ基盤への過度な汎用化は行わない。

### 2.2 Docker Platform Environment の定義

Docker Platform Environment は、本システムが管理する Docker の実行単位である。

- Standalone の場合: 1台の Docker Engine が1つの Platform Environment となる。
- Swarm の場合: 1つの Swarm Cluster が1つの Platform Environment となる。
- 複数の Swarm Cluster は、それぞれ独立した Platform Environment として登録する。
- 1つの Platform Environment に異なる Swarm Cluster を混在させない。

従来の Cluster という管理単位を Standalone にも適用できるよう、上位概念として Docker Platform Environment を採用する。

### 2.3 Runtime Mode

Docker Platform Environment の Runtime Mode には次の値を設定する。

| 値 | 意味 |
|---|---|
| `standalone` | Swarm を使用しない単独 Docker Engine |
| `swarm` | Swarm Cluster |

Runtime Mode は、Agent が Docker Engine の実状態を検査した結果と照合する。管理画面上の設定値だけで実行方式を決定してはならない。

## 3. システム構成

### 3.1 構成要素

| 構成要素 | 技術 | 主な役割 |
|---|---|---|
| 管理 UI | Astro SSR / Node.js | 管理画面、画面遷移、利用者向け UI |
| Control Plane | Go | API、認証認可、Platform Environment 管理、Job 管理、状態同期 |
| Database | PostgreSQL | ユーザー、設定、アプリケーション、デプロイ履歴等の永続化 |
| Queue / Cache | Redis | 非同期 Job のキュー、必要に応じたキャッシュ |
| Agent | Go | Docker Engine の検査・操作、イベント・状態の収集 |
| Build Worker | Go または専用 Worker | Git からのイメージビルド |
| Build Engine | BuildKit | コンテナイメージのビルド |
| Container Registry | OCI Registry | ビルド済みイメージの保管 |
| Reverse Proxy | Traefik | ドメイン、HTTPS、アプリケーションへのルーティング |

### 3.2 通信構成

- 管理 UI は Control Plane の API を利用する。
- Control Plane と Agent 間は認証された暗号化通信を使用する。
- Agent から Control Plane へのアウトバウンド接続を基本とし、管理側から対象ホストへの着信ポート公開を最小限にする。
- Agent の識別と通信には mTLS を採用する。
- Docker Socket は対象ホスト内でのみ利用し、外部ネットワークに公開しない。
- Build Worker は Docker Platform Environment の実行ノードから分離することを基本とする。

### 3.3 Agent の配置

- Standalone: 管理対象の Docker Engine が動作するホストに Agent を配置する。
- Swarm: 原則として Manager Node に Agent を配置する。
- Swarm の Node 情報や Task 配置など、Manager で取得可能なクラスタ情報は Manager 側 Agent を通じて収集する。
- Node 単位のログ・メトリクス収集が必要な場合は、各 Node に追加 Agent を配置できる構成を検討する。

### 3.4 ビルドの分離

ビルド処理は Docker Platform Environment の通常のデプロイ処理から分離する。

- Build Worker が Git リポジトリ等からソースを取得する。
- BuildKit でイメージをビルドする。
- ビルド済みイメージを Container Registry に Push する。
- Agent は Registry からイメージを Pull し、対象 Runtime にデプロイする。

Swarm Manager 上で重いビルド処理を直接実行する構成は避ける。

## 4. Runtime Adapter

### 4.1 目的

Control Plane および Agent の上位処理から Docker Standalone と Swarm の実装差を分離する。共通機能は共通インターフェースで扱い、方式固有機能は専用インターフェースとして提供する。

### 4.2 インターフェース案

```go
type Runtime interface {
    InspectEnvironment(ctx context.Context) (*EnvironmentInfo, error)
    ListContainers(ctx context.Context) ([]Container, error)
    CreateContainer(ctx context.Context, spec ContainerSpec) error
    RemoveContainer(ctx context.Context, id string) error
}

type ComposeRuntime interface {
    DeployComposeProject(ctx context.Context, spec ComposeProjectSpec) error
    RemoveComposeProject(ctx context.Context, name string) error
}

type SwarmRuntime interface {
    ListNodes(ctx context.Context) ([]Node, error)
    ListServices(ctx context.Context) ([]Service, error)
    ListTasks(ctx context.Context) ([]Task, error)
    CreateService(ctx context.Context, spec ServiceSpec) error
    UpdateService(ctx context.Context, id string, spec ServiceSpec) error
    DeployStack(ctx context.Context, spec StackSpec) error
}
```

上記は責務を示す設計例であり、実装時には戻り値、ページング、タイムアウト、エラー型、操作の冪等性などを詳細化する。

### 4.3 実装構成案

```text
internal/
  runtime/
    runtime.go
    capability.go
    standalone/
      runtime.go
      container.go
      compose.go
    swarm/
      runtime.go
      node.go
      service.go
      task.go
      stack.go
```

- `standalone`: Docker Engine API と Docker Compose V2 を利用する。
- `swarm`: Docker Engine API の Swarm 機能を利用する。
- Agent は Platform Environment の Runtime Mode に応じた Adapter を選択する。

### 4.4 Capability

Runtime Adapter は、その Platform Environment で利用可能な機能を Capability として返す。

例:

- Container 管理
- Compose Project 管理
- Swarm Service 管理
- Stack 管理
- Node 管理
- Overlay Network 管理
- Replica 数・Placement 設定

UI と API は Capability を参照して機能を表示・許可する。未対応機能を単に非表示にするだけでなく、API 側でも実行を拒否する。

## 5. 実行方式ごとの機能

| 機能 | Standalone | Swarm |
|---|---:|---:|
| Docker Engine の状態確認 | ○ | ○ |
| Container 管理 | ○ | ○（Task/Container の関係に注意） |
| Docker Compose V2 | ○ | Stack とは別扱い |
| Compose Project 管理 | ○ | — |
| Service 管理 | — | ○ |
| Task 管理 | — | ○ |
| Stack 管理 | — | ○ |
| Replica 数の指定 | — | ○ |
| Placement 制約 | — | ○ |
| Node 管理 | — | ○ |
| Bridge Network | ○ | ○（用途・制約に注意） |
| Overlay Network | — | ○ |
| Docker Events | ○ | ○ |
| Host Metrics | ○ | ○ |

### 5.1 Standalone

Standalone では、単一 Container または Docker Compose V2 によるアプリケーション構成を管理する。

- コンテナの作成、起動、停止、再起動、削除
- イメージの Pull、更新
- ログ、状態、ポート、環境変数等の確認
- Compose Project のデプロイ・更新・削除
- Network と Volume の管理
- ホストの CPU、メモリ、ディスク等の情報収集

Standalone は単一 Docker Engine 上で動作するため、Swarm のような Node 間再配置やクラスタレベルのレプリカ管理を提供しない。

複数コンテナで構成されるアプリケーションは Compose V2 を基本とする。Compose の実行は Agent から安全に行い、CLI を利用する場合はユーザー入力をシェル文字列へ連結せず、引数配列等を用いてコマンドインジェクションを防止する。

### 5.2 Swarm

Swarm では、クラスタを構成する Node、Service、Task、Stack を管理する。

- Node の一覧、状態、Availability、Role の確認
- Service の作成、更新、削除
- Task の状態、配置先、失敗理由の確認
- Replica 数、Placement Constraint、Update Strategy 等の設定
- Stack のデプロイ・更新・削除
- Overlay Network の管理
- クラスタイベントの収集

Swarm の操作は Manager Node で実行する。Worker Node への配置は Swarm のスケジューラに委ねる。

Docker Compose と Swarm Stack は互換ではない。Stack で利用できない Compose 設定や挙動があるため、デプロイ前に検証し、非対応項目を明示する。

## 6. Swarm の有効化・無効化と Runtime Mode の変更

### 6.1 基本方針

Swarm の有効・無効は Docker Engine の実際の状態である。管理 UI 上のフラグだけで Swarm を有効化・無効化したことにしてはならない。

初期リリースでは、Swarm の `init`、`join`、`leave` を本システムが自動実行することを必須としない。管理者が Docker 側で Swarm の状態を変更した後、Agent が再検出して Platform Environment の状態を更新する方式を基本とする。

### 6.2 検出と照合

Agent は定期的な同期および接続時に Docker Engine の Swarm 状態を検査する。

- Swarm inactive: Standalone として検出
- Swarm active: Swarm として検出
- 登録済み Runtime Mode と実状態が一致: 通常状態
- 登録済み Runtime Mode と実状態が不一致: `mode_mismatch` 等の警告状態

不一致がある場合、危険なデプロイ操作を停止し、管理者に再確認を求める。

### 6.3 Platform Environment の変更

Standalone と Swarm の切り替えは、既存リソースを単純に変換する操作ではない。

- 変更前に稼働中アプリケーション、Volume、Network、公開ポートを調査する。
- 必要なデータをバックアップする。
- 新しい Runtime Mode で再デプロイすることを基本とする。
- Swarm の Service/Stack と Standalone の Container/Compose Project の間で、設定や配置方式に差があることを明示する。
- 変更処理の前後で Platform Environment の識別情報を検証する。

### 6.4 Swarm Cluster の識別

Swarm Platform Environment では Swarm Cluster の識別情報（Swarm ID 等）を保存し、再接続時に照合する。異なる Swarm Cluster を同一 Platform Environment と誤認しないようにする。

## 7. データモデル

以下は初期設計の論理モデル案である。実際のテーブル名、正規化、制約、インデックスは詳細設計で確定する。

### 7.1 管理・認証

- `users`
- `roles`
- `user_roles`
- `organizations`

### 7.2 プロジェクト・環境

- `projects`
- `application_environments`
- `platform_environments`
- `platform_environment_agents`
- `swarm_nodes`

Docker Platform Environment の主な項目:

| 項目 | 内容 |
|---|---|
| `id` | Environment ID |
| `name` | 表示名 |
| `platform_type` | `docker_standalone` / `docker_swarm` |
| `runtime_mode` | `standalone` / `swarm` |
| `status` | 接続・同期・異常状態 |
| `agent_id` | 初期実装では代表Agentの識別子。将来の複数Agent対応時も主接続を表す互換項目とする |
| `engine_version` | Docker Engine バージョン |
| `swarm_id` | Swarm の場合の識別子 |
| `last_seen_at` | 最終接続時刻 |

`swarm_nodes` は Swarm Platform Environment のみで使用する。

既存の Stage 1 実装にある `docker_environments` は移行時に Docker Platform Environmentへ対応付ける。移行期間中は互換APIや互換ビューを残してもよいが、新しい共通階層では曖昧な `environments` テーブルを正本として利用しない。

### 7.3 アプリケーション・デプロイ

- `applications`
- `application_components`
- `deployment_targets`
- `deployments`
- `deployment_steps`
- `jobs`

Application と Docker Platform Environment は直接固定結合せず、`deployment_targets` により配置先を管理する。これにより同一 Application を複数 Platform Environment にデプロイできる。

論理 Component と Docker 固有リソースを分けて保存する。

- `application_components`: Web、API、Workerなどの論理構成要素
- `platform_resources`: Container、Compose Project、Swarm Service、Task、Stack、Network、Volume等のプラットフォーム固有参照

### 7.4 イメージ・設定・ストレージ

- `registries`
- `domains`
- `environment_variables`
- `secrets`
- `configs`
- `networks`
- `volumes`

- `shared_services`
- `shared_service_access`

Shared Service は Application の Componentとしてではなく、独立したライフサイクルを持つ管理対象として扱う。初期実装では Project Shared Service を優先し、Deployment Target経由で Platform Environmentへ配置する。

Secret は暗号化して保存し、通常の API 応答やログに平文を出力しない。

### 7.5 監査

- `audit_logs`

デプロイ、削除、設定変更、権限変更、Runtime Mode の不一致解消など、重要操作を記録する。実行者、対象、操作、結果、時刻を記録する。

## 8. 管理階層

管理対象の論理階層は次の構成を基本とする。

```text
Organization
  ├─ Projects
  │   ├─ Application Environments
  │   │   └─ Applications
  │   │       └─ Components
  │   └─ Project Shared Services
  └─ Platform Environments
      ├─ Docker Standalone
      └─ Docker Swarm

Deployment Targets:
  - Application / Shared Service
  - Platform Environment
```

Docker Platform Environment はインフラストラクチャ上の配置先であり、Project の子要素として固定しない。Application Environment は Project に所属する論理的なライフサイクル区分であり、Docker Platform Environment と混同しない。Application の `deployment_targets` が対象 Platform Environment を参照する。

これにより、1つの Project 内の Application を複数の Docker Platform Environment に展開したり、複数 Project から共通の Docker Platform Environment を利用したりできる。

## 9. デプロイ方式

### 9.1 共通フロー

1. 利用者がデプロイを要求する。
2. Control Plane が権限、設定、Runtime Mode、Capability を検証する。
3. Job を作成し、キューへ登録する。
4. 必要に応じて Build Worker がイメージをビルドする。
5. イメージを Registry に Push する。
6. Agent が対象 Platform Environment の Runtime Adapter を通じてデプロイする。
7. Agent が実状態を確認する。
8. Control Plane が Deployment と Job の結果を保存する。

### 9.2 Standalone のデプロイ

- 単一コンテナ: Docker Engine API で Container を作成・更新する。
- 複数コンテナ: Docker Compose V2 で Compose Project をデプロイする。
- 更新時は設定差分を確認し、必要に応じて再作成する。
- 永続データを保持する Volume の扱いを明確にし、安易な削除を防止する。

### 9.3 Swarm のデプロイ

- 単一サービス: Service を作成・更新する。
- 複数サービス構成: Stack としてデプロイする。
- Replica、Placement、Update Strategy、Rollback 設定を管理する。
- デプロイ後は Service と Task の状態を確認する。

### 9.4 Job と冪等性

Docker 操作はネットワーク障害等で結果が不明になる可能性がある。各 Job は重複実行に耐えるように設計し、操作前後の状態確認、Job ID、冪等キー、タイムアウト、再試行方針を定義する。

破壊的操作は無条件に再試行しない。再試行可能なエラーと人手による確認が必要なエラーを区別する。

## 10. API 設計

REST API と OpenAPI を基本とする。長時間処理は Job ID を返し、利用者は Job の状態を取得する。

API の例:

```text
/api/v1/organizations
/api/v1/projects
/api/v1/application-environments
/api/v1/platform-environments
/api/v1/platform-environments/{id}
/api/v1/platform-environments/{id}/capabilities
/api/v1/applications
/api/v1/deployment-targets
/api/v1/deployments
/api/v1/jobs
```

Swarm 専用操作の例:

```text
/api/v1/platform-environments/{id}/nodes
/api/v1/platform-environments/{id}/services
/api/v1/platform-environments/{id}/tasks
/api/v1/platform-environments/{id}/stacks
```

Stage 1 で既に公開されている `/api/v1/docker-environments` は移行期間中の互換APIとして残してもよい。互換APIは新しい Platform Environmentを参照し、共通レスポンスとDocker固有のRuntime Modeを混同しない。

Swarm 専用 API は、対象 Platform Environment の Runtime Mode と Capability が一致する場合のみ実行を許可する。API の認可は UI の表示制御とは独立して必ず実施する。

## 11. Traefik とドメイン管理

Traefik は Docker Platform Environment ごとに配置する方式を基本とする。

- Standalone: Docker Provider を使用し、Container Label を参照する。
- Swarm: Swarm Provider を使用し、Service Label を参照する。
- ドメイン、Router、Service、TLS 証明書等の設定は管理基盤から生成・管理する。
- Docker Socket へのアクセスは必要最小限に制限する。
- Proxy の設定変更は検証後に反映し、誤設定による全サイト停止を防ぐ。

Traefik の Provider 設定や Label の適用対象は Runtime Mode ごとに異なるため、共通化しすぎない。

## 12. Network と Volume

### 12.1 Network

Standalone と Swarm では利用可能な Network Driver やスコープが異なる。Runtime Adapter の Capability に基づいて選択可能なネットワークを表示する。

- Standalone: Bridge 等を基本とする。
- Swarm: Overlay Network 等を利用できる。
- 異なる Platform Environment 間の Network を同一ネットワークとして扱わない。

### 12.2 Volume と永続データ

Standalone のローカル Volume は対象ホストに属し、ホスト障害時に別ホストへ自動移動できない。

Swarm でもローカル Volume は別 Node に自動移動しない。Task が別 Node に再配置される場合、同じデータが利用できるとは限らない。

Stateful なアプリケーションでは、次のいずれかを明示的に選択する。

- Node 固定配置
- 共有ストレージ
- 分散ストレージ
- アプリケーション／DB 自身のレプリケーション
- バックアップとリストアによる復旧

初期リリースではローカルストレージを基本とし、バックアップ方針と配置上の注意を UI で明示する。

## 13. 認証・認可・セキュリティ

### 13.1 ロール

初期ロール案:

| ロール | 主な権限 |
|---|---|
| `admin` | 全体設定、ユーザー・権限管理、Platform Environment 管理 |
| `operator` | Platform Environment 運用、デプロイ、障害対応 |
| `developer` | 許可された Application の設定・デプロイ |
| `viewer` | 閲覧のみ |

ロールの具体的な権限範囲は Organization、Project、Application Environment、Platform Environment 等のスコープと組み合わせて定義する。

### 13.2 セキュリティ要件

- Control Plane と Agent の通信を TLS/mTLS で保護する。
- Agent ごとに固有の認証情報を発行し、失効・ローテーションできるようにする。
- Docker Socket を外部公開しない。
- API と Agent の双方で認証・認可を行う。
- Secret を暗号化して保存する。
- Secret、トークン、認証情報をログへ出力しない。
- デプロイ定義や Compose ファイル等の入力を検証する。
- コマンド実行時にシェルインジェクションを防ぐ。
- 破壊的操作には権限確認と監査ログを適用する。
- Agent の接続断、証明書期限切れ、異常な状態変化を検出する。

## 14. 状態同期と監視

### 14.1 Desired State / Observed State

- Desired State: 管理画面・APIを通じて利用者が指定した設定や状態。
- Observed State: Agent が Docker Engine から取得した実際の状態。

両者を分けて保存・表示し、差異がある場合は Drift（状態の不一致）として検出する。

### 14.2 状態収集

- 定期的な同期
- Docker Events によるイベント収集
- Agent の Heartbeat
- Host Metrics の収集
- Deployment 後の状態確認

一時的な接続障害と Docker Engine 自体の異常を区別する。最終同期時刻を UI に表示する。

### 14.3 ログ・メトリクス

初期段階では、Container / Service / Task のログと基本的なホストメトリクスを確認できることを目標とする。ログの保存期間、容量制限、マスキング、閲覧権限を定義する。

## 15. エラー処理と障害分離

- Platform Environment ごとに Agent 接続状態を管理する。
- ある Platform Environment の障害で他 Platform Environment の操作を停止させない。
- Agent 切断時は Docker 操作を失敗または保留として扱い、成功と誤認しない。
- Job のタイムアウト、再試行、キャンセルの扱いを定義する。
- Docker Engine の応答と Control Plane の保存処理の不整合を検出・回復できるようにする。
- 重大な操作は監査ログと Job 履歴から追跡可能にする。

## 16. 開発フェーズ

### Phase 1: Management 基盤

- Astro SSR 管理 UI
- Go Control Plane API
- PostgreSQL / Redis
- 認証・認可
- Docker Platform Environment 登録
- Go Agent の登録と通信
- Runtime Mode の検出・照合
- Audit Log
- Platform Environment の接続状態表示

### Phase 2: Runtime 基盤

- Runtime Adapter
- Standalone の接続と Container 一覧・詳細
- Swarm の Cluster 状態、Node、Service、Task 一覧
- Capability の取得と UI 反映
- Docker Events と基本状態同期

### Phase 3: Application 管理

- Organization / Project / Application Environment
- Platform Environment と Deployment Target
- Application と Deployment Target
- Registry 管理
- Application Environment / Environment Variables / Secrets / Configs
- Network / Volume 管理
- Runtime Mode 別の設定検証
- Application Template の基本機能
- CPU / Memory 等のリソース制限設定

### Phase 4: Deployment

- Git リポジトリ連携
- Build Worker / BuildKit
- Registry Push / Pull
- Standalone Container デプロイ
- Standalone Compose デプロイ
- Swarm Service デプロイ
- Swarm Stack デプロイ
- Git Webhook による自動ビルド・デプロイ
- Job 管理、履歴、Rollback
- Runtime Mode ごとのスケーリング操作

### Phase 5: 運用機能

- Traefik 連携
- Domain / HTTPS 管理
- Logs
- Host Metrics
- Application Health Check
- Backup / Restore の実装
- 通知・障害検知
- Secret 管理の強化

### Phase 6: 拡張

- Agent の冗長化
- Control Plane の高可用性
- CLI
- 外部 API
- より高度な監視・通知
- 必要性に応じた追加 Runtime の検討

## 17. 初期リリースの範囲

初期リリースでは、次を優先する。

1. Standalone と Swarm の両方を Docker Platform Environment として登録できる。
2. Agent が Docker Engine の実際の Runtime Mode を検出できる。
3. 登録情報と実際の Runtime Mode の不一致を検出できる。
4. Standalone で Container と Compose Project を管理できる。
5. Swarm で Node、Service、Task、Stack を確認・管理できる。
6. Application を Deployment Target 経由で Platform Environment に配置できる。
7. デプロイを非同期 Job として実行・追跡できる。
8. Secret、権限、監査ログの基本機能を備える。
9. Standalone に Swarm 専用機能を誤って適用しない。
10. Volume 等の永続データに関する制約を明示する。
11. Application Template、基本的な Resource Limits、Health Check の基礎を提供する。
12. Git Webhook による Auto Deployment と Backup / Restore は段階的に実装する。

Swarm の init/join/leave の自動化、完全な高可用性、複雑な分散ストレージ、Kubernetes 対応は初期リリースの必須要件に含めない。

## 18. PaaS アプリケーション機能

本システムは Docker のインフラ管理だけでなく、利用者がアプリケーションを作成・デプロイ・運用するためのセルフホスティング型 PaaS として設計する。本章では、PaaS として提供するアプリケーション中心の機能を定義する。

### 18.1 Application Templates

利用者が一般的なアプリケーション構成をテンプレートから作成できるようにする。

- Web アプリケーション、データベース、キャッシュ、一般的なサービス等のテンプレートを提供する。
- テンプレートにはイメージ、Compose 定義または Stack 定義、必要な環境変数、Volume、Network、Health Check、公開ポート等を含められる。
- テンプレートごとに必須入力、任意入力、Secret 入力、既定値、対応 Runtime Mode を定義する。
- Standalone と Swarm で定義や利用可能機能が異なる場合は、Runtime Mode 別のテンプレートまたは明示的な互換性情報を用意する。
- テンプレートはバージョン管理し、更新によって既存アプリケーションの設定を意図せず変更しない。
- 利用者が独自テンプレートを登録できる仕組みは、初期機能または将来拡張として検討する。
- テンプレートの定義を実行する前に検証し、信頼できないテンプレートによる任意コマンド実行や Secret の漏えいを防止する。

### 18.2 Resource Limits

アプリケーションやサービスごとに利用可能なリソースの上限を設定できるようにする。

- CPU の上限・割当
- Memory の上限・予約（Runtime が対応する範囲）
- 必要に応じたプロセス数等の制限
- ホスト全体の CPU、Memory、Disk 使用状況の表示
- アプリケーション単位の設定値と実際の使用量の表示

Runtime Mode ごとの扱い:

- Standalone: Docker Engine の Container Resource Constraints を利用する。Compose 定義から適用できる設定を検証する。
- Swarm: Service の Limits / Reservations 等、Swarm が提供するリソース設定を利用する。
- Standalone と Swarm で意味や実装が異なる設定は、共通項目として表示する場合も実際の適用内容を明示する。
- ストレージ容量の上限は、ファイルシステムや Storage Driver の対応状況に依存するため、CPU / Memory と同じように一律に保証しない。対応するストレージ構成でのみ有効化する。

### 18.3 Git 連携と Auto Deployment

Git リポジトリの更新を契機に、自動でビルド・デプロイを実行できるようにする。

- Git リポジトリ、ブランチまたはタグを Application に関連付ける。
- Git Provider の Webhook を受け取り、対象ブランチ等の条件に一致した場合に Deployment Job を作成する。
- Webhook の署名・トークンを検証し、不正なリクエストによるビルドを防止する。
- 自動デプロイの有効・無効を Application または Deployment Target ごとに設定できるようにする。
- Pull Request / Preview Deployment は将来拡張として扱い、初期リリースで対応する場合は通常環境への誤デプロイを防ぐ分離策を設ける。
- ビルド対象の Commit SHA、ブランチ、ビルドログ、生成イメージ、デプロイ結果を履歴として保存する。
- 同一コミットや重複 Webhook による不要な重複デプロイを抑止する。
- デプロイ失敗時の自動 Rollback は、Health Check と前バージョンの保持など安全条件を満たす場合に限って実施する。

### 18.4 Scaling Management

アプリケーションのインスタンス数を管理する。スケーリングの意味と実現方法は Runtime Mode ごとに異なる。

- Swarm: Service の Replica 数を変更し、Swarm Scheduler による配置を利用する。
- Standalone: Docker Engine 単体には Swarm のようなクラスタスケジューラがないため、複数インスタンスの作成・配置・復旧はプラットフォーム側で管理する必要がある。
- Standalone で複数インスタンスを提供する場合は、インスタンスごとの識別、ポート競合回避、共有設定、Proxy のロードバランシング、起動・停止・更新順序を管理する。
- Standalone の複数インスタンスは同一ホスト上での実行を基本とし、ホスト障害に対する可用性や別ホストへの自動再配置を保証しない。
- Compose の `deploy.replicas` 等、Swarm でのみ有効または意味が異なる設定を Standalone にそのまま適用しない。
- 初期リリースでは Swarm の Replica 数変更を優先し、Standalone の複数インスタンス管理は機能範囲を限定して段階的に実装する。
- CPU 使用率等に基づく Auto Scaling は初期必須要件に含めず、将来拡張として扱う。

### 18.5 Health Checks

アプリケーションの稼働状態を検査し、単に Container が起動している状態と、アプリケーションが正常にサービスを提供できる状態を区別する。

- Docker Image の `HEALTHCHECK` または Compose / Swarm 定義の Health Check を利用する。
- 必要に応じて HTTP、TCP 等の外部 Health Check を設定できるようにする。
- 検査間隔、タイムアウト、失敗回数、初回起動猶予時間を設定できるようにする。
- Health Check の結果と最終確認時刻を UI に表示する。
- Health Check の異常を通知・監視に連携する。
- Swarm では Task の再起動・置換等の挙動と Health Check の関係を明示する。
- Standalone では Health Check の異常を検出しても、再起動ポリシー等の Docker 設定とプラットフォーム側の対応を区別する。
- Health Check が未設定の場合、起動中であることをアプリケーション正常の保証として表示しない。

### 18.6 Backup / Restore

アプリケーションの再作成に必要な設定と永続データをバックアップ・復元できるようにする。確定仕様は [バックアップと Restore](../docs/03-specifications/backup-and-restore.md) に移行済みである。

バックアップ対象:

- Application / Deployment Target の設定
- Compose / Stack 等のデプロイ定義
- 環境変数および Secret（Secret は暗号化したバックアップ、または再登録方式を選択）
- 永続 Volume のデータ
- 必要に応じてデータベース固有の論理バックアップ

要件:

- バックアップ対象、保存先、実行頻度、保持世代を設定できるようにする。
- バックアップの成功・失敗、実行時刻、対象、保存先を記録する。
- Volume のファイルコピーだけではデータベース等の整合性を保証できないため、アプリケーション停止、スナップショット、DB のオンラインバックアップ等、対象に応じた整合性確保方式を選択する。
- Restore は対象 Platform Environment、Volume、アプリケーションへの影響を事前に表示し、明示的な確認を要求する。
- 復元前の状態を保全できる場合は、復元前バックアップを取得する。
- Standalone のホストローカル Volume は、ホスト障害時にバックアップから別ホストへ復元する手順を用意する。
- Swarm でもローカル Volume は Node に依存するため、別 Node で復元・再配置する場合の手順を明示する。
- バックアップの暗号化、アクセス制御、保存期間、削除ポリシーを定義する。
- 定期的に Restore テストを行い、バックアップファイルが存在するだけで復旧可能と判断しない。

### 18.7 PaaS としての利用体験

- 利用者が Application を作成し、Git またはイメージを指定してデプロイできる導線を用意する。
- Runtime Mode や Docker の内部構造を常に意識しなくても基本操作できる UI を提供する。
- Runtime 固有の設定が必要な場合は、利用可能な機能と制約を画面上で説明する。
- Application ごとにデプロイ履歴、ログ、Health Check、ドメイン、環境変数、リソース設定を集約して表示する。
- インフラ管理者向けの Docker Platform Environment 管理画面と、アプリケーション利用者向けの Application 管理画面を整理する。

## 19. 未確定事項・詳細設計で決定する項目

- Agent と Control Plane の具体的な通信プロトコル（HTTP/gRPC/WebSocket 等）
- Agent の配布・更新・ロールバック方式
- Compose V2 の実行方法（CLI またはライブラリ）
- Build Worker の配置・スケーリング方式
- Registry の選定と認証情報管理
- ログ・メトリクスの保存先と保持期間
- Traefik の配置、証明書発行、Provider の具体的設定
- Secret 暗号化鍵の保管・ローテーション方式
- Job のキャンセル、再試行、重複実行制御
- Standalone / Swarm 間の移行支援範囲
- Backup / Restore の対象と復旧手順
- Application Template の配布・バージョン管理・信頼性確認
- Standalone における複数インスタンス管理とロードバランシングの実装範囲
- Auto Scaling を将来対応する場合の指標・閾値・安全条件
- Health Check 異常時の通知・再起動・Rollback の責務分担
- マルチテナント境界とロールの詳細な権限表

## 20. 用語

| 用語 | 説明 |
|---|---|
| Control Plane | Platform Environment、Application Environment、デプロイを統括する管理側システム |
| Agent | Docker Engine の状態確認・操作を行う対象ホスト側プログラム |
| Platform Environment | Docker Engine、Swarm Cluster、将来のKubernetes Clusterなどの実行基盤 |
| Docker Platform Environment | Standalone Engine または Swarm Cluster の管理単位 |
| Application Environment | Project内のDevelopment、Staging、Production等の論理環境 |
| Runtime Mode | Docker Platform Environment の実行方式。Standalone または Swarm |
| Runtime Adapter | 実行方式ごとの Docker 操作差を吸収する実装 |
| Capability | Platform Environment で利用できる機能の一覧 |
| Desired State | 管理システムが指定した目標状態 |
| Observed State | Docker Engine から取得した実際の状態 |
| Deployment Target | ApplicationまたはShared ServiceとPlatform Environmentを結ぶ配置関係 |
| Job | 非同期で実行される操作単位 |
| Build Worker | アプリケーションイメージのビルドを担当する実行プロセス |

---

この文書は基本仕様である。各機能の詳細な API スキーマ、DB 制約、画面仕様、エラーコード、運用手順は、実装フェーズごとに個別仕様として定義する。

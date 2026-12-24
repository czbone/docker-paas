# Docker Standalone / Docker Swarm 実行基盤仕様書

- ファイル名: `docker-standalone-swarm-platform-spec.md`
- 文書種別: Planning / Architecture Specification
- 対象: Docker Standalone、Docker Swarm
- 関連文書: `platform-management-model.md`、`platform-adapter-architecture.md`、`kubernetes-future-support.md`

## 1. 目的

本書は、Docker StandaloneおよびDocker Swarmを管理するPaaS基盤の実行アーキテクチャと機能仕様を定義する。

本プロジェクトの長期目標は、次のとおりとする。

**Docker / Swarm / Kubernetesの複数実行基盤を統合管理するための共通アーキテクチャ**

初期段階ではDocker Standaloneを優先し、その後Docker Swarm、将来的にKubernetesへ対応する。

実行基盤ごとの操作やリソース構造を無理に統一するのではなく、共通管理モデルとPlatform Adapterによって差異を吸収する。

## 2. 基本設計方針

1. Docker StandaloneとDocker Swarmを別のPlatform Typeとして扱う。
2. 1つのPlatform Environmentは、1つの独立した実行基盤を表す。
3. 複数の独立したSwarmクラスタを管理できるようにする。
4. Swarmを使用しないStandalone運用を正式にサポートする。
5. Docker Engineへの操作は、原則としてGo Agentを経由する。
6. Docker Socketを外部ネットワークに直接公開しない。
7. Desired StateとObserved Stateを分離する。
8. デプロイなどの時間がかかる処理は非同期Jobとして実行する。
9. 実行基盤ごとの障害を分離し、他のPlatform Environmentへの影響を抑える。
10. 将来のKubernetes対応を妨げない共通モデルを採用する。

## 3. システム構成

主要な構成要素は以下とする。

| コンポーネント | 役割 |
|---|---|
| Astro SSR Web UI | 管理画面 |
| Go Control Plane | API、認証認可、管理情報、Job制御 |
| PostgreSQL | 管理情報、設定、状態、履歴 |
| Redis | Jobキュー、キャッシュ、通知等 |
| Go Agent | Docker Engineとの通信、操作 |
| Build Worker | アプリケーションのビルド |
| BuildKit | コンテナイメージのビルド |
| OCI Registry | コンテナイメージの保管 |
| Traefik | HTTP/HTTPSルーティング |

Control PlaneとAgentは、認証された通信経路を使用する。AgentからControl PlaneへのOutbound接続を基本方式とし、mTLS等によって相互認証する。

Docker Standaloneでは対象Docker Engineを管理するホストにAgentを配置する。Swarmでは、クラスタ操作が可能なManager Node側にAgentを配置する方式を基本とする。

## 4. Platform Environment

Platform Environmentは、実行基盤の管理単位である。

| Platform Type | 管理対象 |
|---|---|
| `docker_standalone` | 1つのDocker Engine |
| `docker_swarm` | 1つの独立したDocker Swarm Cluster |
| `kubernetes` | 1つのKubernetes Cluster（将来対応） |

Swarmクラスタはそれぞれ独立して管理する。異なるSwarmクラスタを1つのクラスタとして扱わない。

Platform Environmentには、接続情報、認証情報、実行基盤の種類、バージョン、Capability、Health、Observed Stateなどを保持する。

## 5. Docker Runtime Adapter

Docker操作はRuntime Adapterを通じて実行する。

概念的なインターフェースは次のとおり。

```go
type PlatformAdapter interface {
    InspectEnvironment(ctx context.Context) error
    GetCapabilities(ctx context.Context) (Capabilities, error)
    GetHealth(ctx context.Context) (HealthStatus, error)
}

type WorkloadReader interface {
    ListWorkloads(ctx context.Context) ([]Workload, error)
    GetWorkload(ctx context.Context, id string) (*Workload, error)
}

type DeploymentOperator interface {
    Deploy(ctx context.Context, request DeployRequest) error
    Update(ctx context.Context, request UpdateRequest) error
    Delete(ctx context.Context, id string) error
    Rollback(ctx context.Context, request RollbackRequest) error
}
```

実際の実装では、共通インターフェースと実行基盤固有インターフェースを分離する。

Docker固有の操作を共通インターフェースへ無理に押し込まない。

## 6. StandaloneとSwarmの機能差

| 機能 | Docker Standalone | Docker Swarm |
|---|---|---|
| Container | 対応 | Taskとして実行 |
| Compose | 対応 | Stackとして利用可能 |
| Service | 非対応 | 対応 |
| Node管理 | 単一Engine | 対応 |
| Replica管理 | 外部制御等 | 対応 |
| Placement | 非対応 | 対応 |
| Overlay Network | 通常のStandalone管理とは異なる | 対応 |
| ローリングアップデート | 独自制御 | Service機能を利用 |
| クラスタスケジューリング | 非対応 | 対応 |

共通UIでは、実行基盤で利用できない機能を表示上区別する。利用できない機能を疑似的に提供してはならない。

## 7. Swarm有効・無効の判定

Swarmの有効・無効は、管理画面の設定値だけで判断しない。

Docker Engineから取得した実際の状態を基準にする。

- `inactive`: Swarm未参加
- `active`: Swarm参加済み
- `pending`等: 状態確認が必要
- `unknown`: Agent切断等で状態を確認できない

管理情報と実際の状態が一致しない場合はRuntime Mode Mismatchとして警告する。

Swarmの初期化、NodeのJoin、Leaveは、初期リリースでは必須機能としない。必要に応じて管理者がDocker側で構築したクラスタを登録する方式を採用する。

Swarm Managerとしての操作が必要な場合は、対象AgentがManager Node上にあることを確認する。

## 8. StandaloneとSwarmの切り替え

StandaloneとSwarmは、単純な設定変更で相互変換できるものとして扱わない。

切り替え時は、次の手順を基本とする。

1. 現在の実行基盤の状態を確認する。
2. 対象アプリケーションとデータをバックアップする。
3. 移行先Platform Environmentを準備する。
4. アプリケーション設定とDeployment Descriptorを確認する。
5. 移行先へ再デプロイする。
6. データと通信経路を確認する。
7. DNSやルーティングを切り替える。
8. 移行元を停止または削除する。

実行基盤の切り替えは移行処理として管理し、通常のUpdate操作と区別する。

## 9. 管理階層との関係

管理階層は以下を基本とする。

```text
Organization
├── Projects
│   ├── Application Environments
│   ├── Applications
│   │   └── Components
│   └── Project Shared Services
│
└── Platform Environments
    ├── Docker Standalone
    └── Docker Swarm
```

ProjectとPlatform Environmentは親子関係ではない。

Deployment Targetによって、ApplicationまたはShared Serviceを実行先Platform Environmentへ関連付ける。

これにより、複数Projectから共通Platform Environmentを利用できる。また、1つのProjectのアプリケーションを複数のPlatform Environmentへ配置できる。

## 10. Shared Service

DBなどの共有サービスは、アプリケーションのComponentと同一のライフサイクルにしない。

Shared Serviceは独立したリソースとして管理する。

例：

- MariaDB
- PostgreSQL
- Redis
- Object Storage
- Message Broker

Shared Serviceには、Project単位のものとOrganization単位のものを設ける。

DBサーバーを複数アプリケーションで共有する場合も、データベース、DBユーザー、認証情報はアプリケーションごとに分離することを基本とする。

## 11. デプロイ

デプロイは共通のJobとして管理する。

基本フロー：

1. デプロイ要求の受付
2. 認証認可
3. Deployment Targetの確認
4. Capabilityの確認
5. イメージのビルドまたは取得
6. Deployment Descriptorの検証
7. Runtime Adapterによるデプロイ
8. Observed Stateの取得
9. 結果の記録
10. Job完了通知

StandaloneではContainerまたはComposeを利用する。SwarmではServiceまたはStackを利用する。

Jobには、状態、開始・終了時刻、実行ログ、エラー、再試行回数、要求者を記録する。

## 12. API

REST APIを基本とし、OpenAPIで仕様を管理する。

APIの例：

```text
/api/v1/organizations
/api/v1/projects
/api/v1/platform-environments
/api/v1/applications
/api/v1/deployment-targets
/api/v1/deployments
/api/v1/jobs
```

Docker固有の操作は、共通APIと分離した専用APIとして提供してよい。

既存の`/api/v1/docker-environments`等が存在する場合は、現行実装との互換性を調査してから移行方針を決める。

長時間処理はJob IDを返し、別APIで状態を取得する。

## 13. NetworkとStorage

StandaloneとSwarmではNetworkの性質が異なる。

- Standalone: Bridge Network等を利用する。
- Swarm: Overlay Network等を利用する。

Platform EnvironmentをまたぐNetwork共有を暗黙に許可しない。

Volumeは実行基盤の配置特性を考慮する。特にSwarmのローカルVolumeはNodeに依存するため、再配置時のデータ可用性を保証しない。

必要に応じて共有ストレージ、分散ストレージ、バックアップ・リストアを検討する。

## 14. セキュリティ

- Docker Socketを外部公開しない。
- AgentとControl Plane間の通信を認証・暗号化する。
- Agentごとに固有の認証情報を発行する。
- Secretを平文でDBへ保存しない。
- APIごとに認可を実施する。
- Job実行時の入力値を検証する。
- シェルインジェクションを防止する。
- 重要操作を監査ログへ記録する。
- Agentの登録解除・Credential Rotationを可能にする。

## 15. Desired StateとObserved State

管理側が要求する状態をDesired State、実行基盤から取得した実際の状態をObserved Stateとする。

両者の差異をDriftとして検出する。

状態同期は定期取得とイベント通知を組み合わせる。Agent切断時には最終確認時刻を保持し、古い状態を現在の状態として扱わない。

## 16. 障害処理

Platform Environmentごとに障害を分離する。

Agent切断、Docker Engine停止、Swarm Manager障害、Registry接続障害、デプロイ失敗などを区別する。

Jobのタイムアウト、再試行、キャンセル、手動再実行を管理する。ただし、破壊的操作を無条件に再試行してはならない。

## 17. 初期リリース範囲

初期リリースでは以下を優先する。

- Docker Standaloneの登録と接続確認
- Docker Engine情報の取得
- Container一覧・詳細表示
- Composeを利用したデプロイ
- Image管理
- Network・Volumeの基本情報
- Job管理
- ログ取得
- Secret管理
- 監査ログ

Swarm対応ではNode、Service、Task、Stackの情報取得と基本操作を追加する。

Swarmクラスタ構築の自動化、HA、分散ストレージ、Kubernetes対応は初期必須要件としない。

## 18. 実装フェーズ

| フェーズ | 内容 |
|---|---|
| Phase 1 | Control PlaneとDocker Standalone |
| Phase 2 | AgentとRuntime Adapter |
| Phase 3 | ApplicationとDeployment管理 |
| Phase 4 | Swarm対応 |
| Phase 5 | Shared Serviceと運用機能 |
| Phase 6 | Kubernetes対応に向けた共通化 |

## 19. 未確定事項

- Agentの自動更新方式
- Build Workerの配置とスケーリング
- Registryの内蔵・外部利用方針
- Swarm Manager複数台構成の管理
- Volumeバックアップの標準方式
- Traefik設定の管理範囲
- Deployment Descriptorのバージョニング
- 既存DBスキーマからの移行方法

## 20. 用語

| 用語 | 意味 |
|---|---|
| Control Plane | 管理API、状態、Jobを制御する部分 |
| Agent | 実行基盤に接続して操作するプログラム |
| Platform Environment | 1つの実行基盤を表す管理単位 |
| Platform Type | 実行基盤の種類 |
| Runtime Adapter | 実行基盤固有の操作を抽象化する層 |
| Capability | 実行基盤が提供する機能 |
| Deployment Target | アプリケーション等の配置先 |
| Desired State | 管理側が要求する状態 |
| Observed State | 実行基盤から取得した実状態 |
| Shared Service | 複数アプリケーションから利用できる独立サービス |
| Job | 非同期で実行する処理単位 |

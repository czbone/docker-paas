# Platform Management Model 仕様書

- ファイル名: `platform-management-model.md`
- 文書種別: Planning / Architecture Specification
- 対象: Docker Standalone、Docker Swarm、Kubernetes
- 関連文書: `docker-standalone-swarm-platform-spec.md`、`platform-adapter-architecture.md`、`kubernetes-future-support.md`

## 1. 目的

本書は、複数の実行基盤を統合管理するための共通管理モデルを定義する。

特定のコンテナ実行方式に依存せず、Organization、Project、Application、Platform Environmentなどの管理対象を共通化する。

長期目標は、Docker / Swarm / Kubernetesの複数実行基盤を統合管理するための共通アーキテクチャを構築することである。

## 2. 設計原則

1. 組織・プロジェクトの管理構造と実行基盤の構造を分離する。
2. ProjectとPlatform Environmentを親子関係にしない。
3. Deployment Targetによってアプリケーションと実行基盤を関連付ける。
4. 実行基盤固有の情報を共通モデルへ無理に取り込まない。
5. Shared Serviceをアプリケーションから独立して管理する。
6. 将来のKubernetes対応を前提として拡張可能なモデルにする。
7. 現行DBスキーマと将来の論理モデルを区別する。

## 3. 管理階層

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
    ├── Docker Swarm
    └── Kubernetes
```

OrganizationはProjectとPlatform Environmentをそれぞれ所有する。

ProjectとPlatform Environmentは独立した管理対象であり、Deployment Targetを介して関連付ける。

## 4. Organization

Organizationは最上位の管理単位である。

主な責務：

- ユーザー・メンバー管理
- Project管理
- Platform Environment管理
- Organization Shared Service管理
- 共通ポリシー管理
- 権限管理
- 監査ログ管理

複数Organization間でリソースを共有する場合は、明示的な共有・権限付与を必要とする。

## 5. Project

Projectは、アプリケーションと関連サービスをまとめる論理的な管理単位である。

Projectには次の要素を配置する。

- Application Environments
- Applications
- Components
- Project Shared Services
- Deployment設定
- 環境変数・Secretの参照設定

Projectは実行基盤そのものを所有しない。

同じProjectのApplicationをDevelopment用とProduction用の異なるPlatform Environmentに配置できる。

## 6. Application Environment

Application Environmentはアプリケーションの論理的な環境を表す。

例：

- Development
- Staging
- Production
- Testing

これは実行基盤の種類やClusterを表すものではない。

たとえば、ProductionというApplication EnvironmentをDocker Standalone上にもKubernetes上にも配置できる。

Application EnvironmentとPlatform Environmentを1対1に固定しない。

## 7. ApplicationとComponent

Applicationは、デプロイ可能なアプリケーションの管理単位である。

ComponentはApplicationを構成する個々の実行要素を表す。

例：

```text
Application: example-web
├── web
├── api
├── worker
└── scheduler
```

Componentは論理的な構成要素であり、実行基盤の物理リソースと同一ではない。

DockerではContainerやService、KubernetesではDeployment、StatefulSet等に対応する場合がある。対応関係は必ずしも1対1ではない。

## 8. Platform Environment

Platform Environmentは、実際にワークロードを配置する実行基盤の管理単位である。

| Platform Type | 意味 |
|---|---|
| `docker_standalone` | 単一Docker Engine |
| `docker_swarm` | 1つの独立したSwarm Cluster |
| `kubernetes` | 1つのKubernetes Cluster |

Platform EnvironmentはOrganizationに所属し、Projectから独立する。

保持する情報の例：

- 名前
- Platform Type
- 接続方式
- 接続先情報
- Credential参照
- 実行基盤バージョン
- Health Status
- Capability
- AgentまたはAPI接続状態
- 最終同期時刻
- Platform Metadata

## 9. Platform TypeとRuntime Mode

共通管理モデルでは、実行基盤の識別に`platform_type`を使用する。

```yaml
platform_type: docker_swarm
```

値の例：

```text
docker_standalone
docker_swarm
kubernetes
```

`runtime_mode`を共通モデルの主識別子として重複保持しない。

Docker固有の情報として必要な場合に限り、Platform Metadata内へ格納する。

例：

```yaml
platform_type: docker_swarm

platform_metadata:
  docker:
    runtime_mode: swarm
    swarm_cluster_id: "..."
```

この方式により、KubernetesにもDockerのRuntime Modeを持たせるような不自然な設計を防止する。

## 10. Connection Type

Connection Typeは、実行基盤の種類とは独立した接続方式の識別子とする。

例：

```text
docker_agent
kubernetes_api
kubernetes_agent
```

同じPlatform Typeでも接続方式を変更できるようにする。

Connection TypeとPlatform Typeを同一の概念として扱わない。

## 11. Deployment Target

Deployment Targetは、ApplicationまたはShared ServiceとPlatform Environmentを結びつける管理単位である。

概念例：

```text
Application
  └── Deployment Target
        ├── Platform Environment
        ├── Platform Scope
        └── Deployment Configuration
```

保持情報の例：

- ApplicationまたはShared ServiceのID
- Platform EnvironmentのID
- 配置対象のApplication Environment
- Namespace等のPlatform Scope
- デプロイ設定
- 使用するDescriptor
- Resource Limit
- Routing設定
- 配置状態

1つのApplicationに複数のDeployment Targetを設定できる。

これにより、同じApplicationを複数の実行基盤へ配置できる。

## 12. Shared Service

Shared ServiceはApplicationから独立したライフサイクルを持つサービスである。

例：

- MariaDB
- PostgreSQL
- Redis
- Object Storage
- Message Broker

管理範囲を次の2種類に分ける。

| 種類 | 管理範囲 |
|---|---|
| Project Shared Service | 特定Project内で共有 |
| Organization Shared Service | Organization内で共有 |

Shared ServiceもDeployment Targetを持ち、Platform Environmentへ配置する。

DBサーバーを共有する場合でも、ApplicationごとのDatabase、DB User、Credentialを分離する。

アプリケーションはShared Serviceを直接操作するのではなく、参照設定を通じて接続情報を取得する。

## 13. Environment VariablesとSecrets

環境変数とSecretは区別して管理する。

- Environment Variable: 一般的な設定値
- Secret: パスワード、API Token、秘密鍵等

Secretは暗号化して保存し、画面・API・ログへの不用意な露出を防止する。

Secretの参照範囲は、Organization、Project、Application Environment、Application、Deployment Targetなどのスコープで管理する。

実行基盤へ渡す際は、対象Adapterが適切な形式へ変換する。

## 14. NetworkとStorage

NetworkとStorageは実行基盤ごとに性質が異なる。

共通管理モデルでは論理的な要求や参照を管理し、実際の生成・接続方法はPlatform Adapterに委ねる。

例：

| 概念 | Docker | Kubernetes |
|---|---|---|
| Network | Bridge / Overlay | CNI / Service |
| Persistent Storage | Volume | PersistentVolumeClaim |
| Routing | Proxy / Label | Ingress / Gateway等 |
| Secret | Docker Secret等 | Kubernetes Secret |

同名のリソースでも、動作や制約が同一とは限らない。

## 15. Platform Resource

Platform Resourceは、実行基盤上に実在するリソースを表す。

例：

- Docker Container
- Docker Service
- Docker Network
- Docker Volume
- Kubernetes Deployment
- Kubernetes Pod
- Kubernetes Service
- Kubernetes PersistentVolumeClaim

論理ComponentとPlatform Resourceを分離する。

Platform Resourceには、実行基盤固有のResource ID、Resource Type、Native Reference、Observed Stateを保持する。

## 16. Desired StateとObserved State

管理モデルは、管理側が要求する状態と実際の状態を分離する。

- Desired State: 管理システムが要求する状態
- Observed State: 実行基盤から取得した状態

差異をDriftとして検出する。

実行基盤との通信が途絶えた場合、Observed Stateを最新状態と誤認しないよう、最終同期時刻と状態の鮮度を管理する。

## 17. JobとDeployment履歴

デプロイ、削除、更新、バックアップ等の長時間処理はJobとして管理する。

Jobには以下を保持する。

- Job ID
- 対象Organization / Project
- 対象Platform Environment
- 操作者
- 操作種別
- 状態
- 開始・終了時刻
- 実行ログ
- エラー情報
- 再試行情報

Deployment履歴はJobとは別に、アプリケーションのデプロイ履歴として参照できるようにする。

## 18. 権限モデル

権限はOrganization、Project、Platform Environment、Application等のスコープで管理する。

ロールの例：

| ロール | 主な責務 |
|---|---|
| admin | Organization全体の管理 |
| operator | Platform Environmentの運用 |
| developer | Applicationの開発・デプロイ |
| viewer | 閲覧 |

ロール名は初期案であり、最終的な権限表は実装時に確定する。

重要操作では、画面上の表示制御だけでなくAPI側でも認可する。

## 19. データベースへの適用方針

本書の構造は将来の論理モデルであり、現行DBスキーマがすでにこの構造になっていることを意味しない。

既存の`docker_environments`等のテーブルについては、実装状況、参照関係、API互換性を調査してから移行する。

移行時には以下を確認する。

1. 既存データの意味
2. 外部キーと依存関係
3. APIとの互換性
4. Platform Environmentへの対応付け
5. 既存ユーザー・権限との関係
6. ロールバック方法

論理モデルを先に確定し、DB変更は段階的に実施する。

## 20. 実装順序

1. OrganizationとProjectの管理構造を整理する。
2. Application EnvironmentとApplicationを分離する。
3. Platform Environmentを共通概念として導入する。
4. Deployment Targetを導入する。
5. Shared Serviceの独立管理を実装する。
6. Platform Resourceと論理Componentを分離する。
7. Desired State / Observed Stateを導入する。
8. Platform Adapterとの接続を実装する。
9. Kubernetes固有のScopeやResourceを追加する。

## 21. 用語

| 用語 | 意味 |
|---|---|
| Organization | 最上位の管理単位 |
| Project | アプリケーションをまとめる単位 |
| Application Environment | 開発・本番等の論理環境 |
| Application | デプロイ対象のアプリケーション |
| Component | アプリケーションを構成する論理要素 |
| Platform Environment | 実行基盤の管理単位 |
| Platform Type | Docker、Swarm、Kubernetes等の種類 |
| Connection Type | 実行基盤への接続方式 |
| Deployment Target | 実行基盤への配置先設定 |
| Shared Service | 独立して管理する共有サービス |
| Platform Resource | 実行基盤上の実リソース |
| Platform Scope | Namespace等の実行基盤内のスコープ |

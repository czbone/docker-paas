# Platform Adapter Architecture 仕様書

- ファイル名: `platform-adapter-architecture.md`
- 文書種別: Planning / Architecture Specification
- 対象: Docker Standalone、Docker Swarm、Kubernetes
- 関連文書: `platform-management-model.md`、`docker-standalone-swarm-platform-spec.md`、`kubernetes-future-support.md`

## 1. 目的

本書は、Docker、Docker Swarm、Kubernetesなど、異なる実行基盤を統合管理するためのPlatform Adapterアーキテクチャを定義する。

本プロジェクトの長期目標は、次のとおりである。

**Docker / Swarm / Kubernetesの複数実行基盤を統合管理するための共通アーキテクチャ**

Control Planeは共通の管理モデルとAPIを提供し、実行基盤固有の操作はPlatform Adapterに委ねる。

## 2. 設計目標

- 複数種類の実行基盤を同じ管理画面から扱う。
- 共通管理モデルを維持する。
- 実行基盤固有の機能や制約を保持する。
- 実行基盤の追加によるControl Planeへの変更を最小限にする。
- Capabilityによって利用可能な機能を動的に判断する。
- 実行基盤の障害をPlatform Environment単位で分離する。
- 将来の実行基盤追加を容易にする。

## 3. 非目標

以下を初期段階の必須目標としない。

- Docker ComposeからKubernetes Manifestへの完全自動変換
- すべての実行基盤で同一の機能を提供すること
- DockerとKubernetesの内部リソース構造を完全に統一すること
- Kubernetes Clusterのプロビジョニング
- すべてのPlatform Adapterを同時に実装すること

共通化は、実際に意味が共通する操作や概念に限定する。

## 4. 全体構成

```text
                Management UI
                      |
                Go Control Plane
                      |
          Common Management Model
                      |
              Adapter Manager
                      |
        +-------------+-------------+
        |             |             |
   Docker Adapter  Swarm Adapter  Kubernetes Adapter
        |             |             |
     Go Agent      Go Agent      Kubernetes API
        |             |             |
   Docker Engine   Swarm Cluster  Kubernetes Cluster
```

Adapter ManagerはPlatform EnvironmentのPlatform TypeとConnection Typeを基に、適切なAdapterを選択する。

## 5. Platform Type

実行基盤の種類は`platform_type`で表現する。

```text
docker_standalone
docker_swarm
kubernetes
```

Platform Typeは管理対象となる実行基盤の種類を示す。

接続方法や認証方式を表すものではない。

## 6. Connection Type

接続方式は`connection_type`で表現する。

候補：

| Connection Type | 用途 |
|---|---|
| `docker_agent` | Docker Agent経由 |
| `kubernetes_api` | Kubernetes API直接接続 |
| `kubernetes_agent` | Kubernetes側Agent経由。将来候補 |

Platform TypeとConnection Typeは独立して管理する。

## 7. Adapterの責務

Platform Adapterは、次の責務を持つ。

- 実行基盤への接続
- 実行基盤の情報取得
- Health確認
- Capability取得
- Workloadの参照
- Deployment操作
- Resource操作
- 実行基盤固有エラーの変換
- Observed Stateの取得
- Native Resource情報の提供

ユーザー管理、Organization管理、Project管理、共通認証認可、監査ログなどはControl Planeの責務とする。

## 8. 共通インターフェース

概念的なインターフェース例：

```go
type PlatformAdapter interface {
    InspectEnvironment(ctx context.Context) (*EnvironmentInfo, error)
    GetCapabilities(ctx context.Context) (*Capabilities, error)
    GetHealth(ctx context.Context) (*HealthStatus, error)
}

type WorkloadReader interface {
    ListWorkloads(ctx context.Context, req ListWorkloadsRequest) ([]Workload, error)
    GetWorkload(ctx context.Context, id string) (*Workload, error)
    GetWorkloadLogs(ctx context.Context, req LogsRequest) (LogStream, error)
}

type DeploymentOperator interface {
    Deploy(ctx context.Context, req DeployRequest) (*OperationResult, error)
    Update(ctx context.Context, req UpdateRequest) (*OperationResult, error)
    Delete(ctx context.Context, req DeleteRequest) (*OperationResult, error)
    Rollback(ctx context.Context, req RollbackRequest) (*OperationResult, error)
}
```

実際のインターフェースは、各操作の同期・非同期特性やストリーム処理を考慮して設計する。

すべてのAdapterにすべてのインターフェースを実装させない。必要な機能だけを実装できる構造にする。

## 9. 実行基盤固有インターフェース

共通インターフェースに含めにくい機能は、固有インターフェースとして提供する。

例：

```go
type DockerSwarmOperations interface {
    ListNodes(ctx context.Context) ([]SwarmNode, error)
    ListServices(ctx context.Context) ([]SwarmService, error)
    ListTasks(ctx context.Context, serviceID string) ([]SwarmTask, error)
}

type KubernetesOperations interface {
    ListNamespaces(ctx context.Context) ([]Namespace, error)
    ListPods(ctx context.Context, namespace string) ([]Pod, error)
    ListDeployments(ctx context.Context, namespace string) ([]Deployment, error)
}
```

Control Planeは、対象Adapterが該当インターフェースを提供するか確認してから操作する。

## 10. Capabilityモデル

Capabilityは、Platform Environmentが提供する機能を表す。

例：

```text
workload.read
workload.logs.read
deployment.create
deployment.update
deployment.rollback
scaling.replicas
rolling_update
persistent_storage
network.manage
routing.ingress
secret.manage
node.read
events.read
metrics.read
```

Capabilityは単純なBooleanだけで表現しない。

次の状態を扱う。

- `supported`: 対応している
- `unsupported`: 対応していない
- `unknown`: 未確認

必要に応じて以下の情報を持たせる。

- 制約条件
- 対応バージョン
- 利用可能なResource Type
- ネイティブ機能かどうか
- エミュレーションによる提供か
- 外部サービスに依存するか

CapabilityはAdapterの実装だけでなく、実際のPlatform Environmentのバージョンや設定を考慮して決定する。

## 11. 共通モデルとNative Resource

共通モデルでは、Workload、Deployment、Network、Storageなどの概念を提供する。

ただし、実行基盤のリソースが完全に一致するとは限らない。

例：

| 共通概念 | Docker | Kubernetes |
|---|---|---|
| Workload | Container / Service | Pod / Deployment等 |
| Replica | ServiceのReplica | DeploymentのReplicas |
| Persistent Storage | Volume | PVC等 |
| Routing | Proxy Label等 | Ingress / Gateway等 |
| Secret | Docker Secret等 | Kubernetes Secret |

共通モデルから元の実行基盤のResourceを特定できるよう、Native Referenceを保持する。

共通Componentと実リソースの対応は1対1とは限らない。

## 12. ArtifactとDeployment Descriptor

OCI Imageは共通のArtifactとして扱う。

一方、実行基盤への配置方法はDeployment Descriptorとして分離する。

例：

```text
Application
├── OCI Image
│
└── Deployment Descriptor
    ├── Docker Compose
    ├── Swarm Stack
    └── Kubernetes Manifest / Helm
```

同じOCI Imageを利用できても、ComposeやStackがそのままKubernetesで動作するとは限らない。

Deployment DescriptorはPlatform Typeに応じて選択する。

## 13. Docker Adapter

Docker AdapterはGo Agentを通じてDocker Engineと通信する。

基本方針：

- Docker Socketを外部公開しない。
- AgentはControl PlaneへのOutbound接続を基本とする。
- AgentとControl Plane間はmTLS等で認証する。
- Agentの権限を必要最小限にする。
- Docker EngineのバージョンとAPI互換性を確認する。
- Swarm操作はManager Node側で実行する。

StandaloneとSwarmの差異はDocker Adapter内部、または機能別のAdapter実装で扱う。

## 14. Kubernetes Adapter

Kubernetes Adapterは、Kubernetes APIを通じてClusterへ接続する方式を基本候補とする。

接続情報はKubeconfigまたはScoped ServiceAccountを利用する。

- TLSによる接続
- RBACによる最小権限
- Credentialの暗号化保存
- Credential Rotation
- Namespace等のScope制御
- APIバージョン互換性の確認

Kubernetes Agentは初期必須とせず、ネットワーク制約や運用上の必要性が明確になった段階で検討する。

## 15. エラー処理

Adapter内部のエラーは共通エラー形式に変換する。

例：

```text
connection_failed
authentication_failed
authorization_denied
resource_not_found
unsupported_operation
invalid_configuration
operation_timeout
rate_limited
platform_unavailable
conflict
```

共通エラーには、元の実行基盤のエラー情報を診断用メタデータとして保持してよい。

Secret等の機密情報をエラーやログへ含めてはならない。

## 16. Jobと冪等性

デプロイや削除等の操作は、Job管理機構と連携する。

Adapterは、可能な限り同じ要求を再実行しても安全な冪等性を考慮する。

非同期操作では、Job ID、Operation ID、対象Resource、実行状態を関連付ける。

タイムアウト後に操作が完了している可能性も考慮し、再実行前にObserved Stateを確認する。

## 17. 状態同期

Adapterは実行基盤からObserved Stateを取得する。

Control PlaneはDesired Stateとの差異を検出し、Driftとして記録する。

同期方式は次の組み合わせとする。

- 定期ポーリング
- Agentからのイベント通知
- Kubernetes Watch等のイベント取得
- 手動同期

各Adapterの取得可能な情報と同期方式の違いはCapabilityとして扱う。

## 18. セキュリティ

- Adapterごとに接続Credentialを分離する。
- Credentialを暗号化して保管する。
- 接続先証明書を検証する。
- API側で操作権限を確認する。
- Adapterに過剰な権限を与えない。
- 操作ログを監査記録へ残す。
- ログにSecretを出力しない。
- Platform Environment単位でアクセス制御する。

## 19. Goパッケージ構成案

```text
internal/
├── platform/
│   ├── model/
│   ├── registry/
│   ├── capability/
│   ├── adapter/
│   └── service/
│
├── adapters/
│   ├── docker/
│   │   ├── standalone/
│   │   ├── swarm/
│   │   └── agent/
│   │
│   └── kubernetes/
│       ├── client/
│       ├── discovery/
│       └── adapter/
│
├── deployment/
├── workload/
├── jobs/
└── security/
```

これは論理的な分割案であり、既存リポジトリの構造を調査せずにそのまま適用することを意味しない。

## 20. バージョン管理とテスト

Adapterには対応する実行基盤のバージョン情報を持たせる。

テストでは以下を確認する。

- Adapter共通契約テスト
- Platform Type別の統合テスト
- Capabilityの正確性
- 認証・認可
- タイムアウト
- Agent切断
- 再試行と冪等性
- Resourceの作成・更新・削除
- バージョン互換性

Docker、Swarm、Kubernetesそれぞれの実環境を利用したテストを段階的に追加する。

## 21. 段階的導入

| フェーズ | 内容 |
|---|---|
| A | Docker Standalone Adapter |
| B | 共通Adapter境界とCapability |
| C | Docker Swarm Adapter |
| D | Kubernetes Cluster接続・情報取得 |
| E | Kubernetes Workload閲覧 |
| F | Kubernetes Deployment |
| G | Kubernetes運用機能 |

最初から全機能を共通化するのではなく、実装の進展に応じて共通インターフェースを確定する。

## 22. 未確定事項

- Adapterの動的登録方式
- Adapterのバージョン管理方式
- 共通Workloadモデルの詳細
- Deployment Descriptorの保存・検証方式
- Kubernetes API直接接続とAgent接続の最終選択
- Capabilityのキャッシュと更新周期
- Adapterプラグイン化の必要性

## 23. 用語

| 用語 | 意味 |
|---|---|
| Platform Adapter | 実行基盤固有の操作を提供する層 |
| Adapter Manager | 適切なAdapterを選択する仕組み |
| Capability | 実行基盤が提供する機能 |
| Native Resource | 実行基盤に固有のリソース |
| Native Reference | Native Resourceを特定する情報 |
| OCI Artifact | OCI形式のコンテナイメージ等 |
| Deployment Descriptor | 実行基盤への配置定義 |
| Control Plane | 共通管理・制御機能 |

# Kubernetes Future Support 仕様書

- ファイル名: `kubernetes-future-support.md`
- 文書種別: Planning / Future Architecture Specification
- 対象: Kubernetes
- 関連文書: `docker-standalone-swarm-platform-spec.md`、`platform-management-model.md`、`platform-adapter-architecture.md`

## 1. 目的

本書は、現在開発中のDockerベースのPaaS管理システムに、将来的にKubernetesを統合するための設計方針を定義する。

Kubernetes対応は初期リリースの必須要件とせず、Docker Standalone、Docker Swarmの実装を優先する。

ただし、将来の追加時に管理モデルやControl Planeを大幅に作り直すことがないよう、初期設計から実行基盤の分離を考慮する。

## 2. 基本方針

長期目標は次のとおりとする。

**Docker / Swarm / Kubernetesの複数実行基盤を統合管理するための共通アーキテクチャ**

基本方針：

1. DockerとKubernetesを異なるPlatform Typeとして扱う。
2. 共通のControl Planeと管理モデルを使用する。
3. 実行基盤固有の操作はPlatform Adapterに分離する。
4. 共通化できない機能は無理に統一しない。
5. OCI Imageは共通Artifactとして扱う。
6. Deployment Descriptorは実行基盤ごとに分ける。
7. Kubernetes固有のNamespace、RBAC、Storage等を保持する。
8. Kubernetes対応は段階的に進める。

## 3. DockerとKubernetesの関係

DockerとKubernetesは同じ役割の製品ではない。

Dockerはコンテナの作成・実行・管理に利用される技術群であり、Docker EngineやDocker Swarmなどの機能を提供する。

Kubernetesはコンテナ化されたワークロードをクラスタ全体で管理・スケジューリングするオーケストレーション基盤である。

Kubernetesの実行環境はcontainerdやCRI-O等を利用でき、Docker Engineを直接必要としない。

一方、OCI準拠のコンテナイメージはDockerでビルドしたものをKubernetesでも利用できる。

したがって、次のように分離する。

- コンテナイメージ: 共通Artifact
- コンテナ実行・管理: 実行基盤固有
- デプロイ定義: 実行基盤固有
- アプリケーション管理: 共通モデル

## 4. 全体アーキテクチャ

```text
                 Management UI
                       |
                 Go Control Plane
                       |
              Common Management Model
                       |
                 Adapter Manager
                       |
          +------------+------------+
          |            |            |
     Docker Adapter  Swarm Adapter  Kubernetes Adapter
          |            |            |
       Go Agent     Go Agent      Kubernetes API
          |            |            |
     Docker Engine  Swarm Cluster  K8s Cluster
```

Control Planeは、Platform Environmentの種類に応じてAdapterを選択する。

Kubernetesを追加しても、Organization、Project、Application等の基本管理構造は維持する。

## 5. Platform Environment

Kubernetes Clusterは1つのPlatform Environmentとして登録する。

例：

```yaml
name: production-k8s
platform_type: kubernetes
connection_type: kubernetes_api

platform_metadata:
  kubernetes:
    context: production
    default_namespace: default
```

`platform_type`は`kubernetes`とし、DockerのRuntime Modeとは独立して扱う。

Clusterの接続情報、バージョン、Health、Capability、Credential参照、最終同期時刻を保持する。

## 6. 管理階層との関係

Kubernetes対応後も、共通管理モデルを維持する。

```text
Organization
├── Projects
│   ├── Application Environments
│   ├── Applications
│   └── Shared Services
│
└── Platform Environments
    ├── Docker Standalone
    ├── Docker Swarm
    └── Kubernetes
```

ProjectとPlatform Environmentは独立している。

Applicationの配置先はDeployment Targetによって指定する。

1つのProjectから複数Kubernetes Clusterへ配置することも、DockerとKubernetesの両方へ配置することも可能なモデルとする。

## 7. Namespaceの扱い

Kubernetes Namespaceは、Kubernetes内部のリソース管理スコープである。

Application EnvironmentとNamespaceは同じ概念ではない。

たとえば、ProductionというApplication Environmentに対して、複数Namespaceを利用する構成も考えられる。

逆に、1つのNamespaceに複数Applicationを配置する構成も可能である。

したがって、Application EnvironmentとNamespaceを1対1に固定しない。

Deployment Targetには、必要に応じてPlatform ScopeとしてNamespace等を指定する。

例：

```yaml
platform_scope:
  kind: kubernetes_namespace
  name: production-web
```

Namespaceの作成・削除をPaaSが管理するか、既存Namespaceを参照するかは別途ポリシーとして定義する。

## 8. Kubernetes Adapter

Kubernetes操作はKubernetes Adapterを通じて行う。

主な責務：

- Cluster接続確認
- Cluster情報取得
- Namespace取得
- Node情報取得
- Workload取得
- Pod情報取得
- Event取得
- Log取得
- Deployment操作
- Service管理
- Storage管理
- Secret管理
- Rollback
- Capability取得

Kubernetes APIのバージョン差異やResource Typeの違いをAdapter内で扱う。

## 9. Workload管理

共通管理モデルではWorkloadという概念を提供する。

Kubernetesでは、以下のResourceをWorkloadとして扱う候補とする。

- Deployment
- StatefulSet
- DaemonSet
- Job
- CronJob
- Pod

ただし、すべてを同じ操作モデルに統一しない。

DeploymentとStatefulSetでは更新やStorageの特性が異なるため、必要に応じて固有の操作を提供する。

Podは上位Workloadから生成される実行単位として扱う。

## 10. Deployment Descriptor

Kubernetesのデプロイ定義は、Docker ComposeやSwarm Stackと分離する。

候補：

- Kubernetes Manifest
- Helm Chart
- Kustomize

初期のKubernetes対応では、Manifestの適用を基本機能の候補とする。

Helm等は段階的に追加する。

ComposeファイルからKubernetes Manifestへの完全自動変換は前提としない。

変換可能な設定があっても、Network、Volume、Secret、Routing、Health Check等の意味が異なる場合があるため、明示的な検証が必要である。

## 11. OCI Registry

DockerとKubernetesで共通のOCI Registryを利用できる。

ビルド処理はBuild WorkerとBuildKitを利用する構成を基本候補とする。

Kubernetes側では、Registryへの認証情報を適切に管理し、Image Pullに必要なCredentialをNamespace等のスコープへ関連付ける。

Image Tagだけに依存せず、必要に応じてDigestによるイメージの固定を行う。

## 12. NetworkとRouting

DockerとKubernetesではNetworkの仕組みが異なる。

| 共通概念 | Docker | Kubernetes |
|---|---|---|
| コンテナ間通信 | Docker Network | Pod Network |
| サービス接続 | Container / Service | Kubernetes Service |
| 外部公開 | Traefik等 | Ingress / Gateway等 |
| Network制御 | Docker Network | NetworkPolicy等 |

KubernetesではCNIプラグイン等によってNetwork機能が提供される。

PaaS側では、共通のRouting要求を管理しつつ、具体的な設定はKubernetes Adapterまたは外部Ingress Controller等へ委ねる。

## 13. Storage

KubernetesではPersistentVolumeClaim等を通じて永続ストレージを利用する。

Docker VolumeとKubernetes PersistentVolumeClaimは同一のリソースではない。

共通管理モデルではPersistent Storageという概念を提供し、実際のStorage ClassやVolumeの管理はAdapterで行う。

以下を考慮する。

- Storage Class
- Access Mode
- Volume Size
- Expansion
- Snapshot
- Backup / Restore
- Availability Zone等の配置制約

DBなどのStateful Serviceは、アプリケーション本体と異なる運用・バックアップ方針を必要とする。

## 14. Capability

Kubernetes AdapterはClusterのバージョン、権限、設定に応じてCapabilityを返す。

例：

```text
workload.read
workload.logs.read
deployment.create
deployment.update
deployment.rollback
scaling.replicas
persistent_storage
routing.ingress
secret.manage
node.read
events.read
metrics.read
```

Capabilityが利用できない場合、UIは該当操作を無効化または非表示にする。

ただし、Capabilityによる表示制御とは別に、API側でも権限と利用可能性を確認する。

## 15. 認証・認可

Kubernetesへの接続はKubeconfigまたはServiceAccountを利用する。

基本方針：

- TLSによるAPI接続
- RBACによる最小権限
- Scoped ServiceAccount
- Credentialの暗号化保存
- Credential Rotation
- Namespace単位の権限制御
- 操作ログの記録
- 不要なCluster Admin権限の禁止

初期段階ではCluster全体の管理権限をPaaSへ与えず、必要な操作だけを許可する構成を優先する。

## 16. 監視・状態同期

Kubernetesから取得する状態情報の候補：

- Cluster Health
- Node Status
- Pod Status
- Deployment Status
- Replica数
- Event
- Container Log
- Resource Usage

Metricsの収集には、Metrics ServerやPrometheus等の外部コンポーネントが必要になる場合がある。

外部コンポーネントへの依存はCapabilityとして表現する。

Desired StateとObserved Stateを比較し、DeploymentのDriftや異常状態を検出する。

## 17. Cluster Provisioning

Kubernetes Clusterの構築・削除は、初期のKubernetes統合スコープから除外することを基本候補とする。

まずは既存Clusterを登録し、接続・監視・デプロイできる機能を実装する。

Cluster Provisioningは、必要性が明確になった段階で別の管理機能として検討する。

## 18. 段階的な導入計画

| フェーズ | 内容 |
|---|---|
| Phase 1 | Kubernetes Cluster登録 |
| Phase 2 | Cluster・Node・Namespace情報取得 |
| Phase 3 | Workload・Pod・Event・Log閲覧 |
| Phase 4 | Manifestによるデプロイ |
| Phase 5 | Helm / Kustomize対応 |
| Phase 6 | Scaling・Rollback |
| Phase 7 | Storage・Routing管理 |
| Phase 8 | Metrics・Backup・運用機能 |

各フェーズは独立して実装・検証できるようにする。

## 19. Docker側で先に整備する事項

Kubernetes対応を将来追加しやすくするため、Docker対応の段階で以下を整備する。

1. Platform Environmentを共通管理単位として導入する。
2. Platform TypeとConnection Typeを分離する。
3. Runtime Adapterの境界を明確にする。
4. Capabilityモデルを用意する。
5. Deployment Descriptorを実行基盤ごとに分離する。
6. OCI Imageと実行基盤固有の配置定義を分ける。
7. Desired StateとObserved Stateを分離する。
8. JobとDeployment履歴を共通化する。
9. Shared Serviceを独立管理する。
10. Native Resourceへの参照を保持する。

これらはKubernetes実装を先行させるためではなく、Docker側の設計が将来の拡張を妨げないようにするための準備である。

## 20. 確認事項・未確定事項

- Kubernetes対応時の最低サポートバージョン
- KubeconfigとServiceAccountの管理方式
- Namespaceの作成・削除権限
- Helm対応の優先順位
- IngressとGateway APIの対応方針
- Storage Classの管理範囲
- Metrics取得の外部依存
- Cluster Provisioningの必要性
- Kubernetes向けAgentの必要性
- マルチテナント境界とRBAC設計

## 21. 関連文書

| 文書 | 役割 |
|---|---|
| `docker-standalone-swarm-platform-spec.md` | Docker Standalone / Swarm仕様 |
| `platform-management-model.md` | 共通管理モデル |
| `platform-adapter-architecture.md` | Platform Adapter設計 |
| `kubernetes-future-support.md` | Kubernetes将来対応方針 |

## 22. 用語

| 用語 | 意味 |
|---|---|
| Kubernetes Cluster | Kubernetesの実行基盤 |
| Namespace | Kubernetes内のリソース管理スコープ |
| Workload | アプリケーションの実行単位 |
| Pod | Kubernetesの最小実行単位 |
| Deployment | Podの宣言的な管理リソース |
| StatefulSet | StatefulなWorkloadの管理リソース |
| Service | Podへのネットワーク接続を提供するリソース |
| Ingress | HTTP/HTTPSの外部公開を管理するリソース |
| PersistentVolumeClaim | 永続ストレージの要求 |
| RBAC | ロールベースのアクセス制御 |
| Helm | Kubernetesアプリケーションのパッケージ管理 |
| CNI | Kubernetes等のコンテナネットワークインターフェース |

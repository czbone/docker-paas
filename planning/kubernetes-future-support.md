# 将来のKubernetes対応に関する検討資料

## 1. 目的

本資料は、`docker-paas` に将来的にKubernetesの管理機能を追加する可能性を検討し、現在の設計で考慮しておくべき方針と拡張ポイントを整理するものである。

本資料は検討資料であり、確定仕様ではない。初期リリースの実装範囲をKubernetesまで拡大するものではない。

## 2. 現在の前提

初期段階では、次のDocker環境を管理対象とする。

- Docker Standalone
- Docker Swarm
- 複数の独立したDocker EngineおよびSwarm Cluster

Docker StandaloneとDocker Swarmは、管理対象や操作方法が異なるため、Platform Adapter（またはRuntime Adapter）によって差異を分離する方針である。

将来的なKubernetes対応では、この考え方を拡張し、DockerとKubernetesを同じControl Planeから管理できる構造を検討する。

## 3. 将来像

将来的には、1つの管理基盤から複数種類のコンテナ実行環境を登録・管理できる構成を目指す。

```text
Docker PaaS Control Plane
  |
  +-- Platform Environment Manager
  |
  +-- Platform Adapter
        |
        +-- Docker Standalone Adapter
        |
        +-- Docker Swarm Adapter
        |
        +-- Kubernetes Adapter
  |
  +-- Managed Platform Environments
        |
        +-- Docker Standalone Platform Environment
        +-- Docker Swarm Platform Environment A
        +-- Docker Swarm Platform Environment B
        +-- Kubernetes Platform Environment A
        +-- Kubernetes Platform Environment B
```

各Docker Engineまたは独立したクラスタを、それぞれ独立したPlatform Environmentとして扱う考え方を基本とする。Kubernetesについても、1つのKubernetes Clusterを1つのPlatform Environmentとして登録する。

## 4. KubernetesとDockerの主な違い

KubernetesはDocker Swarmの単なる別モードではない。API、管理対象、スケジューリング、ネットワーク、ストレージなどの仕組みが異なる。

| 管理対象 | 主な管理単位 | 主な操作方式 |
|---|---|---|
| Docker Standalone | Container、Network、Volume | Docker Engine API、Docker Compose |
| Docker Swarm | Service、Task、Node、Stack | Docker Engine API、Swarm Service、Stack |
| Kubernetes | Pod、Deployment、Service、Node、Namespace | Kubernetes API、Manifest、Helmなど |

KubernetesではDocker Engineを直接操作するのではなく、Kubernetes API Serverを通じてクラスタを管理する。KubernetesのコンテナランタイムはDocker Engineに限定されない。

したがって、KubernetesをDockerのRuntime Modeとして追加するのではなく、独立したPlatform Typeとして扱う必要がある。

## 5. アーキテクチャの拡張方針

### 5.1 Platform Adapter

将来の拡張を考慮し、プラットフォーム固有の操作をAdapterに分離する。

```text
Control Plane
  |
  +-- Platform Environment Manager
  |
  +-- Platform Adapter
        |
        +-- Docker Standalone Adapter
        +-- Docker Swarm Adapter
        +-- Kubernetes Adapter
```

Adapterは、共通インターフェースを提供しつつ、プラットフォーム固有の機能や制約を隠蔽しすぎない設計とする。

共通化できない機能は、プラットフォーム固有の機能として公開する。

### 5.2 Platform Environmentの拡張

Platform Environmentは、特定のDocker実行方式に依存しない管理単位として設計する。

将来のPlatform Type候補：

- `docker_standalone`
- `docker_swarm`
- `kubernetes`

Platform EnvironmentのPlatform Typeと接続方式は分離する。例えば、Kubernetesへの接続は当初Kubernetes APIへの直接接続を基本とし、将来的に専用Agent方式を追加できるようにする。`Application Environment`はPlatform Environmentとは別の、Project内のライフサイクル区分である。

概念的なデータモデル案：

```text
Platform Environment
  ├── id
  ├── name
  ├── platform_type
  ├── connection_type
  ├── connection_config
  ├── status
  └── capabilities
```

これは概念案であり、実際のテーブル構造、認証情報の保存方法、接続設定の詳細は別途設計する。

### 5.3 Capability

各Adapterは、利用可能な機能をCapabilityとしてControl Planeに返す方式を継続する。

UIとAPIはCapabilityを参照し、対象Platform Environmentで利用できる機能だけを表示・実行する。

Capabilityは単純なプラットフォーム名の判定に置き換えず、機能単位で表現する。例えば、Scaling、Rolling Update、Persistent Storage、Ingressなどを個別に扱うことを検討する。

## 6. 共通化する機能とプラットフォーム固有の機能

すべての機能を共通化することは適切ではない。管理画面や上位概念を共通化し、実際の操作はAdapterに委ねる。

| 機能 | 共通化の見込み | 留意点 |
|---|---|---|
| Organization / Project / Application | 高い | 共通の管理概念として設計可能 |
| Platform Environment管理 | 高い | Platform Typeと接続方式を分離 |
| Git連携・Webhook | 高い | ソース取得とイベント処理を共通化可能 |
| イメージビルド | 高い | OCIイメージを共通成果物とする |
| Registry | 高い | 複数環境から利用できる構成を検討 |
| 環境変数・Secret | 一部 | UI・管理モデルは共通化できるが注入方法は異なる |
| デプロイ履歴 | 高い | 共通イベント・履歴モデルを検討 |
| Rollback | 一部 | 各プラットフォームのデプロイ方式に依存 |
| Scaling | 一部 | Standalone、Swarm、Kubernetesで意味と実現方法が異なる |
| Health Check | 一部 | 共通の状態表現と固有設定を分ける |
| Network | 低い | 各プラットフォーム固有のモデルを維持 |
| Storage / Volume | 低い | 永続化・共有・移動の特性が異なる |
| Domain / Routing | 一部 | 共通ドメイン管理と固有のProxy / Ingress設定を分離 |
| Logs / Monitoring | 一部 | 共通表示と収集方式を分離 |
| Node管理 | 低い | KubernetesとSwarmで管理責務が異なる |

共通モデルは、各プラットフォームの機能を無理に同一化しないことを原則とする。

## 7. Agentと接続方式

### 7.1 Docker環境

現在のDocker環境では、AgentがDocker Engine APIを利用して対象ホストのDocker環境を操作する方式を想定している。

### 7.2 Kubernetes環境

Kubernetesでは、次の接続方式が考えられる。

| 方式 | 概要 | 特徴 |
|---|---|---|
| Kubernetes APIへ直接接続 | Control PlaneからKubernetes API Serverへ接続 | 構成が比較的シンプル |
| Kubernetes専用Agent | クラスタ内にAgentを配置し、Agent経由で操作 | 独自の監視・通信処理を追加しやすい |

初期のKubernetes連携では、Kubernetes APIへの直接接続を基本候補とする。

- kubeconfigまたはServiceAccountを利用した認証を検討する。
- ServiceAccountには必要最小限のRBAC権限を付与する。
- 認証情報は安全に保管し、ログや画面に漏えいさせない。
- API Serverへの通信経路、TLS検証、認証情報の更新・失効を設計する。
- Kubernetes専用Agentは、直接接続方式で不足する要件が明確になった段階で検討する。

Kubernetes Cluster自体の構築・Node追加・Control Plane管理と、既存Clusterへの接続・アプリケーションデプロイは、別の機能範囲として扱う。

## 8. Applicationとデプロイモデル

Application、Git連携、ビルド、Registry、環境変数、Secret、デプロイ履歴などは、可能な範囲で共通の上位概念として扱う。

一方、実際のデプロイ対象はプラットフォームごとに異なる。

- Docker Standalone：Container、Docker Compose
- Docker Swarm：Service、Stack
- Kubernetes：Deployment、StatefulSet、DaemonSet、Serviceなど

Kubernetes対応では、ManifestやHelm Chartなどをどのように扱うかを別途検討する。Docker向けのCompose定義をそのままKubernetesに適用できるとはみなさない。

ビルド成果物はOCIイメージを共通形式とする方向が望ましい。ビルド処理とデプロイ処理を分離し、各Platform EnvironmentがRegistryからイメージを取得する構成を検討する。

## 9. セキュリティ上の検討事項

Kubernetes対応時には、少なくとも次の項目を設計する。

- Clusterごとの接続認証情報の保管と暗号化
- ServiceAccountおよびRBACによる最小権限
- Namespace単位などの管理境界
- Secretの登録・参照・更新・削除の権限
- Kubernetes API ServerとのTLS通信
- 接続情報やSecretをログに出力しない仕組み
- 操作主体、対象Cluster、Namespace、実行内容の監査ログ
- 危険な操作（Namespace削除、Workload削除、Secret変更など）の権限制御
- Cluster接続の失効、再認証、認証情報ローテーション

Kubernetes管理権限を無条件に付与する設計は避ける。必要な機能ごとにRBAC権限を定義する。

## 10. 段階的な導入案

Kubernetes対応は、Docker Standalone / Swarmの初期機能が安定した後の独立した開発フェーズとする。

### Phase K1：接続と情報取得

- 既存Kubernetes ClusterのPlatform Environment登録
- 接続認証と疎通確認
- ClusterおよびNode情報の取得
- Namespace一覧の取得
- 接続状態とエラー状態の表示

### Phase K2：Workloadの参照

- Pod、Deployment、StatefulSetなどの一覧・詳細表示
- Service、Ingressなどの参照
- Workloadの状態・イベント表示
- ログの参照

### Phase K3：アプリケーションデプロイ

- Kubernetes向けデプロイモデルの決定
- ManifestまたはHelmのサポート
- OCI Registryとの連携
- 環境変数・Secretの設定
- デプロイ履歴と状態確認

### Phase K4：運用機能

- Scaling
- Rollback
- Health Check
- Resource Requests / Limits
- Storage管理
- Domain / Ingress連携
- Backup / Restore
- 監査ログと運用監視の拡張

上記は検討用の段階案であり、実施順序と対象機能はDocker版の開発状況を踏まえて決定する。

## 11. 現時点で決定しない事項

以下は、Kubernetes対応の具体化時に決定する。

1. Kubernetes APIへの直接接続と専用Agent方式の最終選択
2. kubeconfigとServiceAccountの対応範囲
3. NamespaceをPlatform Environment内の管理単位としてどう扱うか
4. Manifest、Helm Chart、その他のデプロイ方式の優先順位
5. Kubernetes固有機能を共通Applicationモデルにどこまで反映するか
6. Ingress ControllerやLoad Balancerとの連携方式
7. Persistent Volume、StorageClass、Volume Snapshotの対応範囲
8. Kubernetesのログ・メトリクス・イベント収集方式
9. Kubernetes Clusterの構築・ライフサイクル管理を将来対象に含めるか
10. Kubernetes対応に必要なデータモデル・APIの変更範囲

## 12. 現在の開発への反映方針

Kubernetes対応を理由に、初期リリースの開発範囲を拡大しない。

現段階では、次の設計上の配慮に留める。

- Platform EnvironmentをDocker固有の概念に過度に依存させない。
- Platform Typeと接続方式を分離できる構造を検討する。
- Docker固有の型やAPIを上位のApplication管理ロジックへ直接漏らさない。
- AdapterとCapabilityによってプラットフォーム差異を表現する。
- ビルド成果物はOCIイメージを基本とする。
- 共通化できない機能は、プラットフォーム固有機能として扱う。
- 将来の拡張性を理由に、未使用の抽象化や複雑な仕組みを先行実装しない。

実装に影響する設計変更は、既存の確定仕様とStage 1の実装状況を確認したうえで、必要性を判断する。

## 13. まとめ

`docker-paas` は、初期段階ではDocker StandaloneとDocker Swarmを対象とする。

将来的にはKubernetesを追加し、複数のコンテナ実行基盤を統合管理するPaaSへ発展させる可能性がある。

そのために、Platform Environment、Application Environment、Platform Adapter、Capability、Application、Build、Registryなどの上位概念は拡張可能な設計を検討する。ただし、各プラットフォームの違いを無理に共通化せず、Kubernetes対応はDocker版の安定後に独立したフェーズとして進める。

本資料は将来検討用であり、確定仕様ではない。採用する方針は、具体的なKubernetes対応を開始する前に、調査・設計・レビューを経て確定仕様へ反映する。

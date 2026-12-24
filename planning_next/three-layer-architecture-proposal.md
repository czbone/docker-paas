# 3層アーキテクチャ設計案

## 1. 文書の位置付け

本書は、`docker-paas` の既存仕様に追加するためのアーキテクチャ提案である。

本書で定義する3層アーキテクチャは、Docker Standalone、Docker Swarm、Kubernetesなど、複数の実行基盤を共通の管理モデルから扱うための長期的な構造を示す。

ただし、3層すべてを初期リリースで実装することは要求しない。初期段階ではControl PlaneとPlatform Adapter Layerを中心に実装し、Controller Layerは将来追加できるように設計する。

本書は設計案であり、既存コードに実装済みであることを意味しない。既存の確定仕様や実装との整合性を確認したうえで採用する。

## 2. 設計目標

長期目標は、次のとおりとする。

**Docker / Swarm / Kubernetesの複数実行基盤を統合管理するための共通アーキテクチャ**

この目標に向けて、以下を実現する。

- 管理モデルと実行基盤固有のAPI・操作を分離する。
- 実行基盤ごとの差異をPlatform Adapterに集約する。
- 将来的な自動デプロイ、自動復旧、オートスケールなどをControllerとして追加できるようにする。
- 初期実装の複雑さを抑え、段階的に機能を拡張する。
- 実行基盤固有の機能を無理に共通化せず、CapabilityやNative Interfaceで扱う。

## 3. 3層アーキテクチャの概要

システムを次の3層に分離する。

1. **Control Plane**：管理モデル、API、認証認可、ポリシーなどを管理する。
2. **Controller Layer**：状態を監視し、Desired StateとObserved Stateの差を調整する。
3. **Platform Adapter Layer**：各実行基盤のAPIやリソース操作を共通インターフェースの背後に隠蔽する。

```text
+--------------------------------------------------+
| Layer 1: Control Plane                           |
|                                                  |
| Organization / Project / Application            |
| Platform Environment / Deployment Target        |
| API / Web UI / Authentication / Authorization    |
| Desired State / Policy Management                |
+--------------------------------------------------+
                       |
                       v
+--------------------------------------------------+
| Layer 2: Controller Layer                        |
|                                                  |
| Deployment Controller                            |
| Health Controller                                |
| Reconciliation Controller                        |
| Scaling Controller                               |
| Resource Controller                              |
+--------------------------------------------------+
                       |
                       v
+--------------------------------------------------+
| Layer 3: Platform Adapter Layer                  |
|                                                  |
| Docker Adapter | Swarm Adapter | Kubernetes Adapter
+--------------------------------------------------+
          |               |               |
          v               v               v
     Docker Engine   Swarm Cluster   Kubernetes API
```

初期実装ではController Layerを省略し、Control PlaneからPlatform Adapter Interfaceを直接利用する。

```text
+------------------------------------------+
| Layer 1: Control Plane                   |
| Management / API / Desired State         |
+------------------------------------------+
                    |
                    v
+------------------------------------------+
| Platform Adapter Interface               |
+------------------------------------------+
                    |
                    v
+------------------------------------------+
| Docker Adapter                           |
+------------------------------------------+
                    |
                    v
               Docker Engine
```

将来Controller Layerを追加する際も、Platform Adapterの責務とインターフェースを維持し、Control PlaneとAdapterの間にControllerを配置することを基本とする。

## 4. Layer 1：Control Plane

### 4.1 責務

Control PlaneはPaaS全体の管理機能を担当する。実行基盤の種類やAPIの違いを意識せず、共通の管理モデルを提供する。

主な責務は以下のとおり。

- Organization、Project、Applicationの管理
- Application Environmentの管理
- Platform Environmentの登録・管理
- Deployment Targetの管理
- Shared Serviceの管理
- ユーザー、ロール、権限の管理
- APIおよびWeb UIの提供
- Desired Stateおよび各種Policyの管理
- デプロイ履歴、操作履歴、監査情報の管理

### 4.2 管理モデルとの関係

既存の管理モデル設計を基本とし、ProjectとPlatform Environmentを独立した管理対象として扱う。

- OrganizationはProjectとPlatform Environmentをそれぞれ所有する。
- ProjectはApplicationやApplication Environmentなどを管理する。
- Platform Environmentは実行基盤の管理単位である。
- Deployment TargetがApplicationまたはShared ServiceとPlatform Environmentを関連付ける。
- 1つのPlatform Environmentを複数Projectから利用できる構成を許容する。

### 4.3 Desired State

Control Planeは、ユーザーが希望する状態をDesired Stateとして管理する。

例：

```yaml
application: web-app
deployment:
  image: example/web-app:v1.2.0
  replicas: 3
  resources:
    cpu: "1"
    memory: "512Mi"
```

これは共通モデルの概念例である。実際のリソース定義や値の表現は、共通モデルと各Adapterの変換規則に従う。

Control Planeは実行基盤固有のAPIを直接呼び出さず、初期段階ではAdapter Interfaceを利用する。Controller Layer導入後は、原則としてControllerに操作を依頼する。

## 5. Layer 2：Controller Layer

### 5.1 責務

Controller Layerは、Control Planeが管理するDesired Stateと、実行基盤から取得したObserved Stateを比較し、必要な操作を判断・調整する。

Controllerは特定の実行基盤に依存せず、Platform Adapter Interfaceを通じて情報取得と操作を行う。

### 5.2 Controllerの種類

| Controller | 主な責務 |
|---|---|
| Deployment Controller | デプロイ、更新、削除、ロールバックの調整 |
| Health Controller | 稼働状態やヘルスチェック結果の監視 |
| Reconciliation Controller | Desired StateとObserved Stateの差の継続的な解消 |
| Scaling Controller | スケーリングポリシーに基づくレプリカ数などの調整 |
| Resource Controller | CPU、メモリ、ストレージなどのリソース関連処理 |

初期段階ですべてを実装する必要はない。必要性に応じてControllerを追加する。

### 5.3 Desired StateとObserved State

Desired StateはControl Planeが管理する希望状態、Observed StateはAdapterを通じて取得した実際の状態とする。

Controllerは両者の差を検出し、必要な操作を行う。

例：

1. Desired Stateのレプリカ数は5。
2. Observed Stateのレプリカ数は3。
3. Scaling ControllerまたはReconciliation Controllerが差を検出する。
4. Adapterにレプリカ数の変更を依頼する。
5. 実行基盤で変更が行われる。
6. Adapterを通じて実際の状態を再取得する。
7. Desired StateとObserved Stateの一致、または未解決状態を記録する。

実行結果は、成功・失敗だけでなく、処理中、待機中、部分的成功などを表現できる設計とする。

### 5.4 オートスケール

Scaling Controllerは、メトリクスとスケーリングポリシーに基づいてDesired Stateのスケーリング値を調整する。

利用するメトリクスの例：

- CPU使用率
- メモリ使用率
- HTTPリクエスト数
- レスポンス時間
- Workerのキュー長

スケーリングポリシーでは、最小・最大レプリカ数、スケールアウト／スケールインの閾値、継続時間、安定化時間、変更頻度などを扱う。

各実行基盤での実現方式は異なる。Docker StandaloneではPaaS側の制御、SwarmではServiceのReplica数変更、KubernetesではHPAなどのネイティブ機能との連携を基本候補とする。

アプリケーションの水平スケーリングと、ホストやクラスタのノード数を増減する基盤スケーリングは別の機能として扱う。

### 5.5 Controllerの実行モデル

Controllerは、イベントを契機とする処理と、定期的な状態確認を組み合わせられる設計とする。

- 操作の重複実行に耐える冪等性
- リトライ、タイムアウト、バックオフ
- 同一リソースへの競合制御
- 非同期Jobの追跡
- 操作履歴と監査ログ
- Controllerの停止・再起動後の処理再開
- 障害が他のPlatform Environmentへ波及しない分離

## 6. Layer 3：Platform Adapter Layer

### 6.1 責務

Platform Adapter Layerは、実行基盤ごとのAPI、リソースモデル、接続方式、操作方法の違いを吸収する。

ControllerやControl PlaneにDocker API、Swarm API、Kubernetes APIの詳細を直接持ち込まない。

### 6.2 Adapterの種類

| Adapter | 接続先 | 主な操作対象 |
|---|---|---|
| Docker Adapter | Docker Engine | Container、Image、Volume、Network |
| Swarm Adapter | Docker Swarm Manager | Service、Task、Node、Network |
| Kubernetes Adapter | Kubernetes API | Pod、Deployment、Service、PVCなど |

KubernetesはDocker Engineを必要とする実行基盤ではないため、Docker Adapterとは独立したAdapterとして扱う。

### 6.3 共通インターフェース

共通インターフェースは、実行基盤に共通する操作を表現する。

概念例：

```go
type PlatformAdapter interface {
    InspectEnvironment(ctx context.Context) error
    GetCapabilities(ctx context.Context) (Capabilities, error)
    GetHealth(ctx context.Context) (HealthStatus, error)
}

type DeploymentOperator interface {
    Deploy(ctx context.Context, req DeployRequest) error
    Update(ctx context.Context, req UpdateRequest) error
    Delete(ctx context.Context, id string) error
}

type ScalingOperator interface {
    Scale(ctx context.Context, req ScaleRequest) error
}
```

実際のインターフェースでは、非同期Job、操作結果、エラー分類、冪等性、キャンセル、タイムアウトなどを考慮する。上記コードは最終仕様ではなく概念例である。

### 6.4 Capability

実行基盤やバージョンによって利用可能な機能が異なるため、AdapterはCapabilityを公開する。

例：

- `workload.read`
- `workload.logs.read`
- `deployment.create`
- `deployment.update`
- `deployment.rollback`
- `scaling.replicas`
- `rolling_update`
- `persistent_storage`
- `network.manage`
- `routing.ingress`
- `secret.manage`
- `node.read`
- `events.read`
- `metrics.read`

Capabilityは少なくとも、対応・非対応・不明を区別する。必要に応じて制約、バージョン依存、ネイティブ実装・エミュレーション・外部サービス依存も表現する。

### 6.5 Native Interface

共通インターフェースに適合しない実行基盤固有機能は、Native Interfaceとして提供できるようにする。

共通化のために実行基盤固有の重要機能を隠したり、無理に同じ意味へ変換したりしない。

## 7. 層間の依存関係と通信

基本的な依存方向は次のとおりとする。

`Control Plane → Controller Layer → Platform Adapter Layer`

ただし、初期実装では次の構成を許容する。

`Control Plane → Platform Adapter Layer`

Controller Layer導入後は、Control Planeから実行基盤への操作要求をControllerに集約していく。

状態報告やイベント通知などの逆方向の情報伝達は、明確に定義されたインターフェース、イベント、または状態保存機構を通じて行う。各層が相手の内部実装に直接依存しないようにする。

## 8. 初期実装と将来拡張

### 8.1 初期実装方針

初期リリースでは、3層すべてを完成させることを要求しない。

- Control Planeの管理モデルとAPIを整備する。
- Platform Adapter Interfaceを定義する。
- Docker Standalone Adapterを実装する。
- 必要な範囲でSwarm Adapterを実装する。
- Controller Layerは初期必須要件にしない。
- Control PlaneからAdapterを直接利用する経路を許容する。

### 8.2 初期段階で確保する拡張性

将来Controller Layerを追加しやすくするため、初期段階から以下を考慮する。

- Adapter Interfaceと基盤固有実装の分離
- Desired StateとObserved Stateの概念的な分離
- Capabilityによる機能判定
- 操作要求と操作結果の明確な型定義
- 非同期処理を導入できる操作モデル
- エラー分類とリトライ可能性の区別
- 操作履歴・監査情報の保存
- Adapterの操作が冪等になるような設計

ただし、初期段階で将来のController基盤を過剰に先行実装しない。必要な拡張ポイントを確保し、実際の要求に応じて導入する。

### 8.3 将来の実装フェーズ

| フェーズ | 実装内容 |
|---|---|
| Phase 1 | Control Plane + Docker Standalone Adapter |
| Phase 2 | Deployment Controller / Health Controller |
| Phase 3 | Reconciliation Controller |
| Phase 4 | Swarm Adapter + Scaling Controller |
| Phase 5 | Monitoring / Metrics / Auto Scaling |
| Phase 6 | Kubernetes Adapter |
| Phase 7 | Kubernetesネイティブ機能との連携 |

これは推奨順序であり、既存実装の状態や優先順位に応じて調整する。

## 9. 設計上の制約と注意事項

### 9.1 Adapterに判断ロジックを持たせない

Adapterは情報取得と基盤固有操作を担当する。スケーリングするか、自動復旧するかといった判断はControl PlaneのポリシーまたはControllerが担当する。

### 9.2 Controllerに基盤固有APIを持たせない

Controllerは共通インターフェースを通じて操作する。基盤固有の差異はAdapterとCapabilityで扱う。

### 9.3 完全な共通化を目指さない

実行基盤ごとに意味や制約が異なる機能は、共通モデルとNative Interfaceを併用する。

### 9.4 スケーリング対象を区別する

アプリケーションのレプリカ数変更と、ホスト・クラスタのノード数変更は異なるライフサイクルと権限を持つ。初期のAuto Scaling対象は原則としてアプリケーションワークロードとし、ノードオートスケールは別途設計する。

### 9.5 Shared Serviceへの適用

データベースなどのShared Serviceは、一般的なWebアプリケーションと同じ方法でレプリカ数を増減できるとは限らない。データ整合性、レプリケーション、フェイルオーバーなどを考慮し、サービス種別ごとに対応方針を定める。

## 10. 既存仕様書との関係

本書は、既存の以下の設計資料を横断する上位アーキテクチャ案として位置付ける。

- `docker-standalone-swarm-platform-spec.md`
- `platform-management-model.md`
- `platform-adapter-architecture.md`
- `kubernetes-future-support.md`

各文書の責務は次のとおりとする。

| 文書 | 主な責務 |
|---|---|
| 本書 | 3層の責務、依存関係、段階的導入方針 |
| `platform-management-model.md` | Organization、Project、Application、Platform Environmentなどの管理モデル |
| `platform-adapter-architecture.md` | Adapter Interface、Capability、接続・操作方式 |
| `docker-standalone-swarm-platform-spec.md` | Docker Standalone / Swarmの具体的な仕様 |
| `kubernetes-future-support.md` | Kubernetes対応の段階、API・リソース・ネイティブ機能との連携 |

既存仕様と本書の内容が異なる場合は、直ちに実装を変更せず、確定仕様・実装・Planning資料の優先関係を確認して整合させる。

## 11. 採用方針案

次の方針を本プロジェクトのアーキテクチャ案として採用することを提案する。

1. 長期構造としてControl Plane、Controller Layer、Platform Adapter Layerの3層アーキテクチャを採用する。
2. 初期実装ではControl PlaneとPlatform Adapter Layerを中心とする2層構成から開始する。
3. 初期段階からAdapter Interface、Capability、Desired / Observed State、操作結果の設計を考慮する。
4. Controller Layerは必要な機能から段階的に追加する。
5. Controllerは共通のAdapter Interfaceを利用し、実行基盤固有APIに直接依存しない。
6. 実行基盤固有機能はCapabilityとNative Interfaceで扱い、過度な共通化を避ける。
7. オートスケール、自動復旧、継続的な状態調整は、将来のController Layerの主要な機能として位置付ける。

この方針により、初期開発の複雑さを抑えながら、将来の複数実行基盤統合と自動運用機能に対応できる構造を目指す。

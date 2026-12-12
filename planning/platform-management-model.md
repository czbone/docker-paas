# Platform Management Model

- 文書種別: 共通管理モデル設計
- ステータス: 設計方針案
- 対象プロジェクト: `docker-paas`
- 最終更新日: 2026-12-12

## 1. 目的

本資料は、`docker-paas` における組織、プロジェクト、アプリケーション、共通サービス、およびコンテナ実行基盤の管理モデルを定義する。

現在の Docker Standalone / Docker Swarm 対応と、将来の Kubernetes 対応の双方で利用できる共通の論理モデルを定めることを目的とする。

本資料は、次の資料と合わせて参照する。

- `docker-standalone-swarm-platform-spec.md`
- `kubernetes-future-support.md`

本資料は管理概念と責務の境界を定めるものであり、各プラットフォームの詳細な操作仕様を置き換えるものではない。

## 2. 基本設計方針

1. Organization を最上位の管理境界とする。
2. Project と Platform Environment は Organization 配下の独立した管理対象とする。
3. Project と Platform Environment を親子関係にしない。
4. Application の論理構造と、実際に稼働するプラットフォームのリソース構造を分離する。
5. Application と Shared Service は、Deployment Target を通じて Platform Environment に配置する。
6. Docker Standalone、Docker Swarm、Kubernetes の差異は Platform Adapter に分離する。
7. 共通化できる概念と、プラットフォーム固有の概念を明確に区別する。
8. 初期実装では Docker Standalone / Swarm を対象とし、Kubernetes 固有機能は将来拡張として扱う。

## 3. 用語と管理階層

### 3.1 Organization

Organization は、ユーザー、権限、リソース所有権、課金・利用制限などを管理する最上位の境界である。

Organization は、Project と Platform Environment の両方を所有・管理する。

```text
Organization
  ├── Projects
  ├── Platform Environments
  └── Organization Shared Services
```

Platform Environment を特定の Project の配下に置かない。これにより、同じ実行基盤を複数の Project から利用できる。

### 3.2 Project

Project は、関連するアプリケーションとProject共通サービスをまとめる論理的なグループである。

例:

- 公式サイト
- ブログシステム
- 業務システム

Project は Organization に所属する。Project は Docker Engine、Swarm Cluster、Kubernetes Cluster のいずれかに直接依存しない。

Project が管理する対象:

- Application Environments
- Applications
- Project Shared Services
- Project に属する設定やデプロイ履歴

### 3.3 Application Environment

Application Environment は、アプリケーションの用途・ライフサイクル上の環境を表す論理的な区分である。

例:

- Development
- Staging
- Production

Application Environment は Project に所属する。これは Docker や Kubernetes の実行基盤を表すものではない。

Application Environment と Platform Environment は別の概念であり、同じ名前を使っていても同一視しない。

例えば、Project の Production Application Environment に属する Application を、Docker Swarm と Kubernetes の両方へ配置する構成も設計上可能とする。

### 3.4 Application

Application は、デプロイ、更新、停止、ロールバックなどの運用操作を行う論理的な単位である。

Application は Application Environment に所属し、複数の Component から構成できる。

例:

```text
Project: official-site
  Application Environment: Production
    Application: website
      Components:
        - web
        - api
        - worker
```

Application は実行基盤固有のリソース名や構造を直接保持しない。実行基盤への配置は Deployment Target で表現する。

### 3.5 Component

Component は、Application を構成する論理的な実行要素である。

例:

- Web
- API
- Worker
- Scheduler
- Database（Application専用DBとして構成する場合）

Component は PaaS 共通の概念とし、Docker Swarm の Service や Kubernetes の Service リソースと混同しない。

各 Platform Adapter は Component の定義を、対象プラットフォームで適切なリソースへ対応付ける。対応は必ずしも一対一ではない。

例:

| 論理 Component | Docker Standalone | Docker Swarm | Kubernetes |
|---|---|---|---|
| Web | Container / Compose Service | Swarm Service | Deployment 等 |
| API | Container / Compose Service | Swarm Service | Deployment 等 |
| Worker | Container / Compose Service | Swarm Service | Deployment 等 |
| Database | Container / Compose Service | Swarm Service | StatefulSet 等 |

上記は代表例であり、具体的なリソース構成は Component の種類、永続化要件、Platform Capability によって決定する。

## 4. Platform Environment

### 4.1 定義

Platform Environment は、PaaS が接続・管理するコンテナ実行基盤の単位である。

Organization に所属し、Project には所属しない。

初期および将来の Platform Type:

- `docker_standalone`
- `docker_swarm`
- `kubernetes`

管理単位:

| Platform Type | Platform Environment の単位 |
|---|---|
| Docker Standalone | 1台の Docker Engine |
| Docker Swarm | 1つの独立した Swarm Cluster |
| Kubernetes | 1つの Kubernetes Cluster |

異なる Cluster を1つの Platform Environment に混在させない。複数の Swarm Cluster や Kubernetes Cluster は、それぞれ独立した Platform Environment として登録する。

#### 4.1.1 Platform Type と Docker Runtime Mode の正規化

`platform_type` と Docker の `runtime_mode` は別の粒度で扱う。

| 項目 | 管理対象 | 初期値 |
|---|---|---|
| `platform_type` | 実行基盤の種類 | `docker_standalone`、`docker_swarm`、`kubernetes` |
| Docker `runtime_mode` | Docker Platform Environment の実行方式 | `standalone`、`swarm` |

Docker Platform Environment では、登録されている Platform Type と Agent が検出した Runtime Mode を区別し、相互に矛盾する操作を拒否する。

- `platform_type=docker_standalone` は、Docker 1台を対象とする環境を表す。
- `platform_type=docker_swarm` は、Swarm Cluster を対象とする環境を表す。
- Standalone と Swarm の切り替えは、既存リソースの暗黙変換ではなく、Platform Environment の再定義または新しい Platform Environmentへの再配置として扱う。
- `runtime_mode` は実状態の検出結果であり、画面上のフラグを正として実行方式を決定しない。
- Kubernetes は Docker の Runtime Mode としない。将来は独立した `platform_type=kubernetes` とする。

### 4.2 主な管理情報

概念的な属性:

```text
platform_environments
  - id
  - organization_id
  - name
  - platform_type
  - connection_type
  - connection_config_reference
  - status
  - capabilities
  - last_seen_at
  - created_at
  - updated_at
```

接続設定や認証情報の実際の保存方法は別途セキュリティ設計で定める。Secret や kubeconfig 等の機密情報を平文で保持したり、ログへ出力したりしない。

### 4.3 Platform Adapter

Platform Environment ごとの操作は、Platform Adapter を通じて行う。

- Docker Standalone Adapter
- Docker Swarm Adapter
- Kubernetes Adapter（将来）

共通管理画面・Control Plane は、共通化できる操作を共通モデルで扱う。一方、Network、Volume、Namespace、Ingress など、差異の大きい機能を無理に同一化しない。

Adapter は Platform Capability を返し、UI/API は対象 Platform Environment で利用可能な機能を確認して操作を提供する。

初期実装では、1つの Docker Platform Environmentに1つの代表Agentを関連付ける。Swarmでは原則としてManager Node上のAgentを代表Agentとし、Node別の追加Agentは将来拡張として扱う。将来複数Agentを許容する場合は、`platform_environment_agents`等の関連テーブルへ移行し、Agentごとの資格情報と役割を分離する。

## 5. Project と Platform Environment の関連付け

### 5.1 基本方針

Project と Platform Environment は多対多の関係を許容する。

- 1つの Platform Environment に複数の Project を配置できる。
- 1つの Project の Application を複数の Platform Environment に配置できる。
- Project は Platform Environment の所有者ではない。
- Platform Environment は Organization の管理対象である。

例:

| Project | 配置先 |
|---|---|
| 公式サイト | VPS-01（Standalone） |
| ブログシステム | VPS-01（Standalone） |
| 業務システム | Swarm-01 |
| 業務システム | Kubernetes-01（将来） |

### 5.2 Deployment Target

Deployment Target は、Application または Shared Service と Platform Environment の配置関係を表す。

Deployment Target は単なる Project と Platform Environment の関連付けではなく、具体的なデプロイ対象と配置先を結び付ける単位とする。

概念的な属性:

```text
deployment_targets
  - id
  - organization_id
  - target_type
  - application_id (nullable)
  - shared_service_id (nullable)
  - platform_environment_id
  - platform_scope_reference (nullable)
  - configuration
  - status
  - created_at
  - updated_at
```

`target_type` は `application` または `shared_service` などを想定する。Application と Shared Service の参照方法は、実装時に外部キー制約を含めて詳細化する。

`Deployment Target` は多態参照ではなく、同時に複数種別を参照するリレーションとして扱わない。実装時は次のいずれかで整合性を保証する。

- Application 用と Shared Service 用の別テーブル
- 一意制約付きの参照テーブルと検証制約
- ポリモーフィック参照を避け、対象種別ごとの外部キーと排他制約を明示したテーブル

Kubernetes の Namespace、Docker の Compose Project 名や Stack 名など、プラットフォーム固有の配置スコープは `platform_scope_reference` または Adapter 固有設定で管理する。共通モデルに Kubernetes Namespace を必須項目として持たせない。

## 6. Shared Services

### 6.1 目的

Shared Services は、Application から独立して稼働し、複数の Application から利用できる共通サービスを管理する概念である。

代表例:

- MariaDB / MySQL
- PostgreSQL
- Redis
- MinIO
- Elasticsearch 等

Shared Service は Application の Component として必ずしも扱わない。独立したライフサイクル、アクセス制御、バックアップ、更新、削除保護を持つ管理対象とする。

### 6.2 所有スコープ

次の2つのスコープを設計上区別する。

| 種別 | 所有者 | 利用範囲 |
|---|---|---|
| Project Shared Service | Project | 同一 Project 内の許可された Application |
| Organization Shared Service | Organization | 同一 Organization 内の許可された Project / Application |

初期実装では Project Shared Service を優先し、Organization Shared Service は将来拡張として扱ってよい。

Organization Shared Service を導入する場合も、Organization 内の全 Application に自動公開するのではなく、明示的な利用許可を必要とする。

### 6.3 DB共有の例

```text
Organization
  └── Project: web-platform
       ├── Application Environment: Production
       │    ├── Application: website
       │    └── Application: blog
       │
       └── Project Shared Services
            └── MariaDB: mariadb-production
```

`website` と `blog` は同じ MariaDB サーバーを利用できる。ただし、原則として Application ごとに Database、DB User、認証情報を分離する。

| 項目 | website | blog |
|---|---|---|
| DB Server | mariadb-production | mariadb-production |
| Database | website_db | blog_db |
| DB User | website_user | blog_user |
| Secret | 個別管理 | 個別管理 |

DB サーバーの共有は、データベースやユーザー権限まで共有することを意味しない。

### 6.4 Shared Service の配置

Shared Service も Application と同様に Deployment Target を通じて Platform Environment に配置する。

Shared Service の所有スコープ（Project / Organization）と、実際の配置先 Platform Environment は別の属性である。

## 7. 環境変数と Secret の管理

設定値は用途と適用範囲に応じて管理する。

| スコープ | 用途 |
|---|---|
| Organization | Organization 共通設定（必要な場合） |
| Project | Project 共通設定 |
| Application Environment | Development / Staging / Production ごとの設定 |
| Application | Application 共通設定 |
| Component | Component 固有設定 |
| Shared Service | サービス自身の設定・認証情報 |
| Deployment Target | 配置先固有の設定 |

初期実装では、暗黙的な多段継承を避ける。上位スコープの設定を下位へ適用する場合は、参照・適用元と優先順位を明示できる設計とする。

基本方針:

1. Component 固有設定は対象 Component に適用する。
2. Application Environment の設定は対象環境に限定する。
3. Secret と通常の環境変数を区別する。
4. Secret の値は画面、ログ、デプロイ履歴に不用意に表示しない。
5. Shared Service の接続情報は利用を許可された Application にのみ提供する。
6. 最終的に実行基盤へ渡される設定の出所と適用結果を確認できるようにする。

## 8. Network とプラットフォーム固有リソース

Network、Volume、Storage、Namespace、Ingress 等はプラットフォームごとの差異が大きいため、共通の論理管理モデルと Adapter 固有モデルを分ける。

例:

| 項目 | Docker Standalone | Docker Swarm | Kubernetes |
|---|---|---|---|
| Network | Docker Network | Overlay Network 等 | CNI / NetworkPolicy 等 |
| 永続化 | Docker Volume / Bind Mount | Volume Driver 等 | PV / PVC / StorageClass |
| 分離スコープ | Compose Project 等 | Stack / Network 等 | Namespace |
| 外部公開 | Port / Reverse Proxy | Routing Mesh / Proxy 等 | Service / Ingress 等 |

Project や Application の名前を、そのまま Docker Network 名や Kubernetes Namespace 名として扱うことを必須にしない。各 Adapter がプラットフォームの命名規則・制約に合わせて対応付ける。

Kubernetes Namespace は Kubernetes 固有の管理概念であり、Application Environment と同義ではない。1つの Application Environment が複数 Namespace にまたがる構成や、複数 Application が同一 Namespace に配置される構成もあり得るため、必要な関連付けは Kubernetes Adapter 側で扱う。

## 9. 権限とアクセス制御

権限は Organization を最上位の境界として評価する。

- Organization のメンバーシップと基本権限を確認する。
- Project 単位の操作権限を設定できるようにする。
- Platform Environment の登録・接続設定・削除などは、Organization 側の権限で制御する。
- Project が Platform Environment を利用するには、配置を許可されている必要がある。
- Shared Service の利用は、所有スコープに加えて明示的な利用許可で制御する。
- Platform Environment の管理権限と、そこへ Application をデプロイする権限を分離できるようにする。

異なる Organization 間での共有は初期対象外とし、将来必要になった場合に明示的な共有・委任モデルを設計する。

## 10. ライフサイクルと削除保護

管理対象の削除は、関連リソースと利用状況を確認してから実行する。

### 10.1 Platform Environment

削除前に以下を確認する。

- 配置中の Application / Shared Service が存在するか。
- Deployment Target が残っていないか。
- 接続情報や Agent 登録が利用中でないか。
- 実行基盤側のリソースを削除するのか、PaaS からの登録だけを解除するのか。

PaaS から登録を解除する操作と、実行基盤上のリソースを破棄する操作は明確に分ける。

### 10.2 Shared Service

削除前に以下を確認する。

- 利用中の Application が存在するか。
- 接続許可が残っていないか。
- バックアップが取得されているか。
- データを保持するか、破棄するか。

利用中の Shared Service は、原則として警告または削除拒否の対象とする。

### 10.3 Application

Application の削除は Shared Service 自体の削除を意味しない。Application 専用リソースと共有リソースを区別し、共有サービスや共有データを誤って削除しない。

## 11. データモデル案

以下は概念上の主要テーブル案であり、最終的な正規化、外部キー、インデックス、監査項目は実装設計で確定する。

| テーブル | 役割 |
|---|---|
| `organizations` | 組織 |
| `projects` | 論理プロジェクト |
| `application_environments` | Development / Staging / Production 等 |
| `applications` | デプロイ・運用単位 |
| `application_components` | Application の構成要素 |
| `platform_environments` | Docker / Swarm / Kubernetes の実行基盤 |
| `deployment_targets` | Application / Shared Service と配置先の関連 |
| `shared_services` | 共通サービスの定義・所有スコープ |
| `shared_service_access` | Shared Service の利用許可 |
| `environment_variables` | 通常の環境変数 |
| `secrets` | 秘密情報への参照・管理情報 |
| `deployments` | デプロイ履歴 |
| `platform_resources` | 必要に応じたプラットフォーム固有リソースの参照 |

既存の Docker 実装にある `docker_environments` は初期移行時に `Platform Environment`へ対応付ける。移行期間中は互換APIや互換ビューを設けてもよいが、論理階層の正本を二重化しない。

| 既存または旧用語 | 共通モデル上の意味 | 備考 |
|---|---|---|
| `environments` | 新規追加時は `application_environments` または `platform_environments`のいずれかに置換 | 新しいデータでは曖昧な `Environment`を使わない |
| `docker_environments` | `platform_environments`（Docker Platform Environment） | `runtime_mode` は Docker Adapter固有属性として保持 |
| `environment_agents` | Agentまたは接続方式とPlatform Environmentの関連 | 初期は1 Platform Environment 1 Agentでもよい |

### 11.1 主な関連

```text
organizations
  ├── projects
  │    ├── application_environments
  │    │    └── applications
  │    │         └── application_components
  │    │
  │    └── project shared_services
  │
  ├── platform_environments
  │
  └── organization shared_services

deployment_targets
  ├── application または shared_service
  └── platform_environment

shared_service_access
  └── shared_service と利用を許可された Application / Project
```

Organization Shared Service と Project Shared Service は、実装時に単一テーブルの所有スコープで表すか、別テーブルで表すかを検討する。

`deployment_targets` で複数の対象型を参照する場合は、単純な nullable 外部キーの組み合わせだけに依存せず、整合性を保証する方法を選定する。

## 12. 管理画面の情報構造

管理画面は、利用者の目的に合わせて次の2つの入口を設ける。

### 12.1 Project 中心の管理

```text
Projects
  └── Project
       ├── Application Environments
       │    ├── Development
       │    ├── Staging
       │    └── Production
       │         └── Applications
       │              └── Components
       │
       └── Shared Services
```

Project の画面では、アプリケーションと共通サービスの設定・デプロイ・利用状況を管理する。

### 12.2 Platform Environment 中心の管理

```text
Platform Environments
  ├── VPS-01 (Docker Standalone)
  ├── Swarm-01 (Docker Swarm)
  └── Kubernetes-01 (Future)
```

Platform Environment の画面では、実行基盤の接続状態、Capability、ノードや実行リソース、配置中の Application / Shared Service を横断的に確認する。

Project 画面と Platform Environment 画面は、同じリソースを異なる観点から表示するものであり、別々のリソース実体を作るものではない。

## 13. 具体例

Organization `example-org` が、公式サイトとブログを運用する例:

```text
Organization: example-org
  Projects:
    Project: web-platform
      Application Environments:
        Production:
          Application: website
            Components:
              - web
              - api
          Application: blog
            Components:
              - web

      Project Shared Services:
        - mariadb-production
        - redis-production

  Platform Environments:
    - VPS-01 (docker_standalone)
    - Swarm-01 (docker_swarm)

  Deployment Targets:
    - website -> VPS-01
    - blog -> VPS-01
    - mariadb-production -> VPS-01
    - redis-production -> VPS-01
```

この例では、`website` と `blog` が同じ MariaDB サーバーを利用できる。ただし、各 Application の Database、DB User、Secret は分離する。

将来は同じ Organization に Kubernetes Cluster を追加し、Application または Shared Service の Deployment Target を追加することで、既存の Project 構造を維持したまま配置先を拡張できる。

## 14. 初期実装と将来拡張の境界

### 初期実装で対応する範囲

- Organization を最上位の管理境界とする。
- Organization 配下に Project と Platform Environment を独立して管理する。
- Application Environment / Application / Component の論理階層を設ける。
- Docker Standalone / Docker Swarm を Platform Environment として管理する。
- Deployment Target により Application と Platform Environment を関連付ける。
- Project Shared Services を管理できる構造を用意する。
- Shared Service の利用先と接続情報を管理する。
- Platform 固有の Network / Volume 等は Adapter 側で扱う。

### 将来拡張として扱う範囲

- Kubernetes Adapter と Kubernetes Cluster 管理
- Namespace、Deployment、StatefulSet、Ingress、PV / PVC 等の Kubernetes 固有リソース
- Organization Shared Services
- Organization をまたぐ共有・委任
- 高度な Secret 配布・ローテーション
- 複数 Platform Environment 間の移行・複製・フェイルオーバー
- Project / Organization 単位の利用量・課金管理

初期段階で将来機能をすべて実装する必要はない。ただし、基本データモデルと責務の分離は将来拡張を妨げないようにする。

## 15. 関連仕様との整合性

### Docker Standalone / Swarm 仕様

- 既存の Docker Environment は、本資料の Platform Environment に相当する概念として整理する。
- `standalone` / `swarm` の Runtime Mode は Docker Platform Adapter 内の区分として維持する。
- Docker 固有の Stack、Service、Task、Container、Network、Volume 等は、論理 Component と区別する。
- 既存仕様のテーブル名や API 名を変更する場合は、移行方針を別途定める。

### Kubernetes 将来対応仕様

- Kubernetes Cluster は独立した Platform Environment とする。
- Kubernetes は Docker の Runtime Mode ではなく独立した Platform Type とする。
- Namespace は Kubernetes 固有のスコープとして扱う。
- Organization / Project / Application の共通管理モデルを維持する。
- 共通化できない機能は Kubernetes Adapter 固有機能として公開する。

## 16. 設計上の結論

本プロジェクトでは、次の構造を共通管理モデルとして採用する。

```text
Organization
  ├── Projects
  │    ├── Application Environments
  │    │    └── Applications
  │    │         └── Components
  │    └── Project Shared Services
  │
  ├── Platform Environments
  │    ├── Docker Standalone
  │    ├── Docker Swarm
  │    └── Kubernetes (Future)
  │
  └── Organization Shared Services (Future)

Deployment Targets:
  - Application / Shared Service
  - Platform Environment
```

最も重要な原則は、**Organization が管理境界、Project が論理的なグループ、Application がデプロイ・運用単位、Platform Environment が実行基盤**であることを明確に分離することである。

この分離により、Docker Standalone / Swarm を対象とする初期実装を維持しながら、将来的な Kubernetes 対応や Shared Services の拡張を可能にする。

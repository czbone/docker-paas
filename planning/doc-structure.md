# ドキュメントの作成

## 作成指針

- 最初から実装を指示するのではなく、仕様書を段階的に作成・確定させ、その仕様書を正本として実装させる。
- docs/ を確定仕様の正本、planning/ を検討中の資料、docs/reviews/ を調査・レビュー記録とする。
- 全体仕様・機能仕様・技術仕様・実装計画を分ける。

## 作成手順

次の3段階で資料を整備します。
1. 基本設計の確定
   
   現在の仕様書を基に、システムの目的、構成、Standalone / Swarm の管理方針、主要機能を確定する。
2. 詳細仕様の作成
   
   各機能の入力、出力、状態遷移、権限、エラー処理、API、DB構造を定義する。
3. 実装計画の作成
   
   依存関係を整理し、実装単位、テスト、完了条件を決める。

## ドキュメント管理ディレクトリ構成例

docker-paas/
│
├── AGENTS.md
│
├── docs/
│   ├── README.md
│   │
│   ├── 01-product/
│   │   ├── overview.md
│   │   ├── requirements.md
│   │   └── terminology.md
│   │
│   ├── 02-architecture/
│   │   ├── system-architecture.md
│   │   ├── component-design.md
│   │   ├── runtime-architecture.md
│   │   ├── security-architecture.md
│   │   └── deployment-architecture.md
│   │
│   ├── 03-specifications/
│   │   ├── docker-environment.md
│   │   ├── standalone-runtime.md
│   │   ├── swarm-runtime.md
│   │   ├── application-management.md
│   │   ├── deployment.md
│   │   ├── build-system.md
│   │   ├── networking.md
│   │   ├── storage.md
│   │   ├── domain-and-proxy.md
│   │   ├── monitoring-and-logs.md
│   │   ├── backup-and-restore.md
│   │   ├── phase-5-operational-security.md
│   │   └── user-and-permissions.md
│   │
│   ├── 04-technical/
│   │   ├── database-schema.md
│   │   ├── api-specification.md
│   │   ├── agent-protocol.md
│   │   ├── job-system.md
│   │   ├── error-handling.md
│   │   └── configuration.md
│   │
│   ├── 05-quality/
│   │   ├── testing-strategy.md
│   │   ├── security-requirements.md
│   │   └── acceptance-criteria.md
│   │
│   ├── decisions/
│   │
│   └── reviews/
│
├── planning/
│   ├── README.md
│   ├── roadmap.md
│   ├── implementation-phases.md
│   ├── backlog.md
│   └── open-questions.md
│
├── .github/
│   ├── copilot-instructions.md
│   └── instructions/
│       ├── go.instructions.md
│       ├── astro.instructions.md
│       ├── database.instructions.md
│       └── testing.instructions.md
│
└── src/

- decisions - Architecture Decision Records
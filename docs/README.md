# 確定資料

このディレクトリが、実装の正本です。全体の設計案は [planning/docker-standalone-swarm-platform-spec.md](../planning/docker-standalone-swarm-platform-spec.md) にあり、ここより優先されません。

導入手順は [stage-1-install-and-run.md](stage-1-install-and-run.md) です。振る舞いの規則は、次の資料です。

## 基本設計

| 資料 | 内容 |
|---|---|
| [01-product/overview.md](01-product/overview.md) | 目的と、この確定範囲で行うこと |
| [01-product/requirements.md](01-product/requirements.md) | 導入、ログイン、Environment、アプリケーションの要件 |
| [01-product/terminology.md](01-product/terminology.md) | 用語 |
| [02-architecture/system-architecture.md](02-architecture/system-architecture.md) | プロセスの境界と公開範囲 |
| [02-architecture/component-design.md](02-architecture/component-design.md) | 各要素の責務 |
| [02-architecture/runtime-architecture.md](02-architecture/runtime-architecture.md) | 単一の Standalone と、Swarm 検出時の拒否 |
| [02-architecture/security-architecture.md](02-architecture/security-architecture.md) | セッション、Agent トークン、ビルドの権限 |
| [02-architecture/deployment-architecture.md](02-architecture/deployment-architecture.md) | インストーラと Compose |

## 詳細仕様

| 資料 | 内容 |
|---|---|
| [03-specifications/docker-environment.md](03-specifications/docker-environment.md) | Environment の登録と接続状態 |
| [03-specifications/runtime-adapter.md](03-specifications/runtime-adapter.md) | 読み取りと Standalone の変更、Capability |
| [03-specifications/standalone-runtime.md](03-specifications/standalone-runtime.md) | コンテナ、所有確認、観測 |
| [03-specifications/compose-runtime.md](03-specifications/compose-runtime.md) | Compose 方式の入力、検証、観測、Rollback |
| [03-specifications/deployment-target.md](03-specifications/deployment-target.md) | 配置先、ポートの一意範囲、アクセス URL |
| [03-specifications/domain-and-proxy.md](03-specifications/domain-and-proxy.md) | `local` の配信 URL、管理画面の SSL ホスト名、ACME |
| [03-specifications/application-management.md](03-specifications/application-management.md) | 入力、一覧、権限 |
| [03-specifications/deployment.md](03-specifications/deployment.md) | デプロイと停止が残す状態 |
| [03-specifications/build-system.md](03-specifications/build-system.md) | clone、ビルド、上限 |
| [03-specifications/resource-limits.md](03-specifications/resource-limits.md) | CPU とメモリの上限 |
| [03-specifications/networking.md](03-specifications/networking.md) | `docker-paas` と Compose の内部ネットワーク |
| [03-specifications/storage.md](03-specifications/storage.md) | named Volume の付け外しと明示削除 |
| [03-specifications/config-and-secrets.md](03-specifications/config-and-secrets.md) | 環境変数と Secret |
| [03-specifications/phase-5-operational-security.md](03-specifications/phase-5-operational-security.md) | Phase 5のセキュリティ、バックアップ、Restore確定範囲 |
| [03-specifications/backup-and-restore.md](03-specifications/backup-and-restore.md) | Restic、S3、システム／アプリのバックアップ、個別 Restore |
| [03-specifications/server-protection.md](03-specifications/server-protection.md) | CrowdSec、保護状態、ホワイトリスト、隔離解除 |
| [03-specifications/audit-log.md](03-specifications/audit-log.md) | 管理者の変更操作の記録 |
| [03-specifications/user-and-permissions.md](03-specifications/user-and-permissions.md) | 初期管理者とセッション |

## 技術仕様

| 資料 | 内容 |
|---|---|
| [04-technical/database-schema.md](04-technical/database-schema.md) | 表と制約 |
| [04-technical/database-writes.md](04-technical/database-writes.md) | 登録、更新、削除の前に既存の値を確認する |
| [04-technical/api-specification.md](04-technical/api-specification.md) | HTTP API の読み方 |
| [openapi.yaml](openapi.yaml) | HTTP API のスキーマ |
| [04-technical/agent-protocol.md](04-technical/agent-protocol.md) | Hello、Heartbeat、Job |
| [04-technical/job-system.md](04-technical/job-system.md) | 排他と時間超過 |
| [04-technical/error-handling.md](04-technical/error-handling.md) | 失敗したあとに残す状態 |
| [04-technical/configuration.md](04-technical/configuration.md) | 環境変数 |

## 品質

| 資料 | 内容 |
|---|---|
| [05-quality/local-postgresql.md](05-quality/local-postgresql.md) | ローカル PostgreSQL で Store のテストを実行する手順 |

## 記録

調査と開発状況の記録です。ここより上の確定資料を変更するものではありません。

| 資料 | 内容 |
|---|---|
| [reviews/2026-12-16-phase-4.md](reviews/2026-12-16-phase-4.md) | Phase 4 の配置先、Rollback、Health 観測。管理画面、追加 Environment のコンテナ起動、削除を確認済み |
| [reviews/2026-12-16-phase-3.md](reviews/2026-12-16-phase-3.md) | Phase 3 の複数 Environment と、この環境で未確認の範囲 |
| [reviews/2026-12-21-phase-5.md](reviews/2026-12-21-phase-5.md) | Phase 5 の WSL 確認。S3、バックアップ、Restore、CrowdSec と、残っている未確認範囲 |
| [reviews/2026-12-20-phase-5.md](reviews/2026-12-20-phase-5.md) | Phase 5 の Backup、Restore、CrowdSec。同一 Environment の Restore と、この環境で未確認の範囲 |
| [reviews/2026-12-19-phase-5.md](reviews/2026-12-19-phase-5.md) | Phase 5 の静的レビュー。リソース制限、Volume、ドメイン、Secret、監査ログの確認と残課題 |
| [reviews/2026-12-14-phase-1.md](reviews/2026-12-14-phase-1.md) | Phase 1 の契約確認と、WSL での Store テスト |
| [reviews/2026-12-14-phase-0.md](reviews/2026-12-14-phase-0.md) | Phase 0 のテスト追加と、この環境で未確認の範囲 |
| [reviews/2026-12-10-stage-1-status.md](reviews/2026-12-10-stage-1-status.md) | Stage 1 の受入確認まで完了した時点の開発状況 |
| [reviews/2026-12-09-current-implementation-review.md](reviews/2026-12-09-current-implementation-review.md) | 受入確認前の実装調査 |

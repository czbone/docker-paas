# 設定

- ステータス: 確定
- 更新日: 2026-12-20

導入時のファイル配置は [導入構成](../02-architecture/deployment-architecture.md) です。

## Control Plane

| 変数 | 必須 | 意味 |
|---|---|---|
| `DATABASE_URL` | はい | PostgreSQL の接続文字列 |
| `AGENT_TOKEN` | はい | インストール先 `local` の Agent トークン。空は認証を通さない。`local` の Agent 行がハッシュ未設定のとき、起動時に SHA-256 を書き込む。他の Environment の認証には使わない |
| `ADMIN_EMAIL` | いいえ | 初期管理者のメール。空または未設定の既定は `admin@localhost` |
| `ADMIN_INITIAL_PASSWORD` | 利用者がゼロのとき | 初期パスワード。利用者がいれば未使用 |
| `HTTP_ADDR` | いいえ | 待受アドレス。Compose では `:8080` |
| `ACME_EMAIL` | いいえ | Traefik の ACME 連絡用メール。空または未設定のときは証明書を請求しない |
| `TRAEFIK_DYNAMIC_DIR` | いいえ | 管理画面ホスト名の Traefik ファイルを書くディレクトリ。Compose では `/etc/traefik/dynamic` |
| `ADMIN_UI_URL` | いいえ | Traefik が管理 UI へ渡す URL。Compose では `http://ui:8000` |
| `CONFIG_KEY` | Secret を保存するとき | アプリケーションの Secret を暗号化する鍵。空のときは Secret の保存を拒否する |
| `PROTECTION_STATUS_PATH` | いいえ | CrowdSec の保護状態ファイル。Compose では `/var/lib/docker-paas/protection.json` |

バックアップのS3設定、S3認証情報、Resticリポジトリパスワードは、環境変数ではなく管理画面から暗号化して保存する。画面、APIレスポンス、ログ、監査、Jobのpayloadへ値を出さない。

Compose の PostgreSQL は、ユーザー `dockerpaas`、データベース `dockerpaas`、パスワード `POSTGRES_PASSWORD` です。

## Agent

| 変数 | 意味 |
|---|---|
| `CONTROL_PLANE_URL` | Control Plane のベース URL。Compose の Agent では `http://control-plane:8080` |
| `AGENT_TOKEN` | その Agent の Bearer token。Compose の Agent は Control Plane と同じ `local` 用トークン。追加 Environment では、登録時に一度だけ表示した値 |
| `DOCKER_SOCKET` | 未設定時は `/var/run/docker.sock` |
| `WORK_DIR` | clone の親ディレクトリ。Compose では `/var/lib/docker-paas/builds` |
| `SYSTEM_DATA_DIR` | システムバックアップが読むインストーラの配置。`local` の Agent では `/var/lib/docker-paas/host-data` |
| `ACME_DIR` | システムバックアップが読む ACME のディレクトリ。`local` の Agent では `/letsencrypt` |
| `POSTGRES_CONTAINER` | システムバックアップが論理バックアップを取る PostgreSQL コンテナ名。空のときは Compose のサービス `postgres` から解決する |

## 管理 UI

| 変数 | 意味 |
|---|---|
| `CONTROL_PLANE_URL` | 中継先。Compose では `http://control-plane:8080` |
| `HOST` | 待受。Compose では `0.0.0.0` |
| `PORT` | 待受ポート。Compose では `8000` |

## インストーラ

| 変数 | 意味 |
|---|---|
| `DOCKER_PAAS_REPO` | `curl` 導入で取得する Git リポジトリ。既定は `https://github.com/czbone/docker-paas.git` |
| `DOCKER_PAAS_REF` | 取得する ref。既定は `main` |
| `ADMIN_EMAIL` | 秘密情報を書くときの管理者メール。既定は `admin@localhost` |

開発用の例は [deploy/env.example](../../deploy/env.example) です。サーバーでは使いません。

Store の自動テストが読む `DOCKER_PAAS_TEST_DATABASE` は、起動用の設定ではありません。手順は [ローカル PostgreSQL でのテスト](../05-quality/local-postgresql.md) です。

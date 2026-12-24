# 導入構成

- ステータス: 確定
- 更新日: 2026-12-24

サーバーへの導入と手元での起動手順は [stage-1-install-and-run.md](../stage-1-install-and-run.md) です。

## サーバー

導入はプレインストーラーのあとにインストーラーを実行します。プレインストーラーは root、Linux、Debian または Ubuntu、待受ポート、Docker と Compose を確認し、足りない Docker とホストの Firewall Bouncer パッケージを入れます。対象ポートは `80`、`443`、`8000`、`127.0.0.1:8081` です。インストーラーは同じ確認を再実行し、Docker と Compose を使える状態にしたあと、`/data/docker-paas` に次を置きます。

| パス | 内容 |
|---|---|
| `secrets/postgres_password` | PostgreSQL のパスワード |
| `secrets/agent_token` | Agent の Bearer token |
| `secrets/admin_password` | 初期管理者のパスワード |
| `secrets/config_key` | アプリケーションの Secret を暗号化する鍵 |
| `.env` | Compose が読む環境変数 |

空でない秘密情報ファイルがあるときは再利用します。シンボリックリンクの秘密情報は拒否します。

その後、`docker compose up -d --build` で PostgreSQL、Control Plane、Agent、管理 UI、Traefik、CrowdSec Agent、Traefik bouncer を起動します。PostgreSQL のデータは named volume `postgres-data` です。ACME の状態は named volume の `acme.json` で、再実行でも上書きしません。CrowdSec の設定も named volume に置き、再実行でも上書きしません。管理 UI は `8000:8000`、Traefik は `80` と `443` で待ちます。これらは同じ Docker ネットワーク `docker-paas` に接続します。管理画面のホスト名用の Traefik ファイルは、Control Plane と Traefik が共有するディレクトリに置きます。SSH 認証ログは読み取り専用で CrowdSec へ渡します。

`curl` 経由のインストーラは `https://github.com/czbone/docker-paas.git` の `main` を取得してビルドします。`DOCKER_PAAS_REPO` と `DOCKER_PAAS_REF` で取得先を変更できます。手元の `deploy/install.sh` から実行したときは、そのディレクトリのソースをビルドし、リモートは取得しません。

Phase 5では、Docker ComposeにCrowdSec AgentとTraefik bouncerを追加できる構成を含める。プレインストーラーはホストの Firewall Bouncer パッケージを入れる。インストーラーはホストのSSH認証ログを読み取り専用で接続し、ホストFirewall Bouncerまたは利用者が用意するFirewall連携を設定できる。

Resticのバックアップコンテナまたはバックアップジョブは、ComposeまたはAgentの実行方式で配置する。バックアップ設定のS3認証情報とResticリポジトリパスワードは秘密情報として保存する。

## 手元

Docker と Compose プラグインがあるマシンでは、`.local-data/protection.json` を用意し、`deploy/env.example` を `.env` にコピーして、`deploy/compose.yaml` で起動できます。`.local-data` は手元の実行時データで、リポジトリには含めません。example のパスワードは開発用です。サーバーではインストーラが生成した秘密情報を使います。

## プロセスの設定

| 変数 | 役割 |
|---|---|
| `DATABASE_URL` | Control Plane の PostgreSQL 接続 |
| `AGENT_TOKEN` | インストール先 `local` の Agent トークン。Control Plane はハッシュの埋め戻しと、`local` が無いときの作成に使う |
| `ADMIN_EMAIL` | 初期管理者のメール。既定は `admin@localhost` |
| `ADMIN_INITIAL_PASSWORD` | 利用者がいないときの初期パスワード |
| `HTTP_ADDR` | Control Plane の待受。Compose 内では `:8080` |
| `CONTROL_PLANE_URL` | Agent と管理 UI が呼ぶ Control Plane |
| `DOCKER_SOCKET` | Agent が使う Docker Socket。既定は `/var/run/docker.sock` |
| `WORK_DIR` | Agent の clone 先。Compose では `/var/lib/docker-paas/builds` |
| `ACME_EMAIL` | Traefik の ACME 連絡用メール。空のときは証明書を請求しない |
| `CONFIG_KEY` | アプリケーションの Secret を暗号化する鍵 |

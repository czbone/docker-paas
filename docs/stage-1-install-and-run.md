# Stage 1: 単一サーバーへの導入

- ステータス: 確定
- 更新日: 2026-12-20

この文書は、最初に動かす範囲の導入手順です。目的、構成、アプリケーションの規則、API は [確定資料の索引](README.md) にあります。Docker Standalone と Swarm を同じ基盤で扱う全体像は設計案のままで、[planning/docker-standalone-swarm-platform-spec.md](../planning/docker-standalone-swarm-platform-spec.md) にあります。

## この段階の範囲

Linux サーバーへこのシステムを入れ、管理画面から公開 GitHub リポジトリを指定してコンテナを起動します。方式は Dockerfile の単一コンテナ、または Compose です。管理画面はホストの `8000` 番で待ちます。Traefik は `80` と `443` で待ちます。SSL ホスト名の規則は [ドメインとプロキシ](03-specifications/domain-and-proxy.md) です。上限、Volume、環境変数と Secret の規則は、それぞれの詳細仕様です。

Redis、別の Container Registry、Swarm へのデプロイ、Organization / Project、非公開リポジトリ、Webhook、テンプレートはこの段階に含めません。バックアップと Restore は [バックアップと Restore](03-specifications/backup-and-restore.md)、サーバー保護は [サーバー保護](03-specifications/server-protection.md) です。

## サーバーへの導入

リポジトリを公開したあとの導入コマンドは次です。

```bash
curl -fsSL https://raw.githubusercontent.com/czbone/docker-paas/main/deploy/install.sh | sudo bash
```

公開前、または手元のツリーを使うときは、そのツリーで次を実行します。

```bash
sudo bash deploy/install.sh
```

`curl` 経由の実行は `https://github.com/czbone/docker-paas.git` の `main` を取得してビルドします。`DOCKER_PAAS_REPO` と `DOCKER_PAAS_REF` で取得先を変更できます。手元の `deploy/install.sh` から実行したときは、そのディレクトリのソースをビルドし、リモートは取得しません。

インストーラは次を行います。

1. root と Linux を確認する。
2. `docker info` と `docker compose version` が成功すれば、その Docker を使う。
3. Docker が無い、または Compose プラグインが無い場合は、Debian または Ubuntu に Docker Engine と Compose プラグインを公式の apt リポジトリから入れる。それ以外のディストリビューションでは停止し、導入手順を表示する。デーモンが止まっているだけのときは起動を試みる。
4. `/data/docker-paas` に秘密情報と `.env` を作る。秘密情報は `0600`、ディレクトリは `0700` です。再実行しても既存の秘密情報は上書きしません。
5. `docker compose up -d --build` で PostgreSQL、Control Plane、Agent、管理 UI、Traefik、CrowdSec Agent、Traefik bouncer を起動する。
6. ホスト Firewall Bouncer の導入を試みる。失敗しても起動は続ける。
7. 管理画面の URL と、HTTP/HTTPS、SSH、ホストファイアウォールの保護状態を表示する。初期パスワードは、その実行で新しく作ったときだけ表示する。

ファイルの配置と環境変数は [導入構成](02-architecture/deployment-architecture.md) と [設定](04-technical/configuration.md) です。

## ローカルでの起動

Docker と Compose プラグインがあるマシンでは、インストーラを使わずに起動できます。

```bash
mkdir -p .local-data
test -f .local-data/protection.json || printf '%s\n' '{"http_https":"unknown","ssh":"unknown","firewall":"unknown","detail":""}' > .local-data/protection.json
cp deploy/env.example .env
docker compose -f deploy/compose.yaml --env-file .env up --build
```

`.local-data` は手元の実行時データで、リポジトリには含めません。`protection.json` が無いと、Compose の bind mount がディレクトリを作ります。`deploy/env.example` のパスワードは開発用です。サーバーでは `deploy/install.sh` が生成した秘密情報を使います。

管理画面の既定の入口は `http://127.0.0.1:8000` です。`ACME_EMAIL` が空のときは、Traefik は証明書を請求しません。

## サンプル

[examples/hello](../examples/hello) は、コンテナの 8080 番で `hello from docker-paas` を返します。このリポジトリを GitHub に置いたあとは、次の値で作成できます。

| 項目 | 値 |
|---|---|
| リポジトリ | `https://github.com/czbone/docker-paas` |
| 方式 | `dockerfile` |
| Dockerfile | `examples/hello/Dockerfile` |
| コンテナポート | `8080` |
| ホストポート | `18080` など、8000 以外の空きポート。配置先が `local` のときは 80 と 443 も使わない |

[examples/compose-hello](../examples/compose-hello) は、公開するサービス `web` が 8080 番で `hello from docker-paas compose` を返し、`sidecar` は内部ネットワークだけで動きます。

| 項目 | 値 |
|---|---|
| リポジトリ | `https://github.com/czbone/docker-paas` |
| 方式 | `compose` |
| Compose ファイル | `examples/compose-hello/compose.yaml` |
| 公開するサービス | `web` |
| コンテナポート | `8080` |
| ホストポート | `18082` など、空きポート |

[examples/compose-image](../examples/compose-image) は、`image` だけのサービスを Pull して起動します。公開するサービスは `web`、コンテナポートは `80` です。

[examples/compose-pull-timeout](../examples/compose-pull-timeout) は、Pull が終わらないときの打ち切り確認用です。配置先の Docker ホストで、`127.0.0.1:5001` が接続を受けたまま応答しないときに使います。通常の起動確認には使いません。

導入の確認がこのリポジトリの公開より先のときは、ルートに Dockerfile がある公開リポジトリで同じ操作を確認します。

作成、再デプロイ、停止の規則は [アプリケーション](03-specifications/application-management.md) と [デプロイ](03-specifications/deployment.md) です。

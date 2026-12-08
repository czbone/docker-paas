# Stage 1: 単一サーバーへの導入と Dockerfile アプリの起動

- ステータス: 確定
- 更新日: 2026-12-08

この文書は、最初に動かす範囲の正本です。Docker Standalone と Swarm を同じ基盤で扱う全体像は設計案のままで、[planning/docker-standalone-swarm-platform-spec.md](../planning/docker-standalone-swarm-platform-spec.md) にあります。

## 1. 目的

Linux サーバーへこのシステムを入れ、管理画面から公開 GitHub リポジトリを指定して、その Dockerfile でコンテナを起動できること。

リポジトリを公開したあとの導入コマンドは次です。

```bash
curl -fsSL https://raw.githubusercontent.com/czbone/docker-paas/main/deploy/install.sh | sudo bash
```

公開前、または手元のツリーを使うときは、そのツリーで次を実行します。

```bash
sudo bash deploy/install.sh
```

`curl` 経由の実行は `https://github.com/czbone/docker-paas.git` の `main` を取得してビルドします。`DOCKER_PAAS_REPO` と `DOCKER_PAAS_REF` で取得先を変更できます。手元の `deploy/install.sh` から実行したときは、そのディレクトリのソースをビルドし、リモートは取得しません。

## 2. この段階の動作

1. インストーラが root と Linux を確認する。
2. `docker info` と `docker compose version` が成功すれば、その Docker を使う。
3. Docker が無い、または Compose プラグインが無い場合は、Debian または Ubuntu に Docker Engine と Compose プラグインを公式の apt リポジトリから入れる。それ以外のディストリビューションでは停止し、導入手順を表示する。デーモンが止まっているだけのときは起動を試みる。
4. `/data/docker-paas` に秘密情報と `.env` を作る。秘密情報は `0600`、ディレクトリは `0700` です。再実行しても既存の秘密情報は上書きしません。
5. `docker compose up -d --build` で PostgreSQL、Control Plane、Agent、管理 UI を起動する。
6. 管理画面の URL を表示する。初期パスワードは、その実行で新しく作ったときだけ表示する。
7. 管理者がログインし、公開リポジトリ、任意のブランチ、Dockerfile のパス、ホストポート、コンテナポートを指定する。
8. Agent がリポジトリを取得し、Docker Engine API でイメージをビルドしてコンテナを起動する。
9. 管理画面で状態、アクセス URL、ログの末尾、再デプロイ、停止ができる。アクセス URL は、管理画面を開いたホストと、そのアプリケーションのホストポートです。

管理画面だけをホストの `8000` 番で公開します。PostgreSQL、Control Plane、Agent は Compose の内部ネットワークに置きます。

## 3. 構成

| 要素 | 実装 | 役割 |
|---|---|---|
| 管理 UI | Astro SSR | ログイン、環境の状態、アプリケーションの作成と操作。`/api` を Control Plane へ中継する |
| Control Plane | Go | 認証、Environment、アプリケーション、Deployment、Job |
| Database | PostgreSQL 16 | 永続化 |
| Agent | Go | Docker の検査、git clone、ビルド、起動、停止、ログ取得 |
| サンプル | [examples/hello](../examples/hello) | ポート 8080 で応答する最小の Dockerfile アプリ |

Docker Socket は Agent コンテナだけがマウントします。外部へは公開しません。Agent は Control Plane へアウトバウンドで接続し、インストール時に生成したトークンで認証します。mTLS は後の段階です。

Redis、別の Container Registry、Traefik、Swarm の操作、複数 Environment、Organization / Project、非公開リポジトリ、Webhook、Compose による複数コンテナ、テンプレート、バックアップはこの段階に含めません。

Job は PostgreSQL に保存し、Agent が取得します。同一アプリケーションに待機中または実行中の Job があるあいだは、次のデプロイと停止を受け付けません。実行中のまま 30 分を超えた Job は失敗として記録し、再実行できるようにします。

## 4. Docker Environment

インストール先の Docker を、名前 `local`、実行方式 `standalone` の唯一の Environment として Agent の初回接続時に登録します。

Agent は Docker の Swarm 状態を報告します。

| Docker の状態 | 検出した実行方式 |
|---|---|
| 空、または `inactive` | `standalone` |
| `active`、`pending`、`locked`、`error` | `swarm` |
| それ以外 | `unknown` |

登録した実行方式と検出結果が一致し、最終接続から 30 秒以内なら状態は `connected` です。一致しなければ `mode_mismatch` とし、デプロイと停止を拒否します。30 秒を超えて接続が無い場合は未接続として拒否します。この段階では実行方式を `standalone` から変更しません。

## 5. アプリケーション

受け付ける Git URL は `https://github.com/<owner>/<repo>` だけです。`https://github.com/<owner>/<repo>.git` と末尾の `/` は同じリポジトリとして正規化します。認証情報、クエリ、`www`、GitHub 以外のホストは拒否します。

ブランチを空にすると、リモートの既定ブランチを使います。指定する場合は英数字と `.` `_` `/` `-` だけを許可し、`..` と先頭の `-` は拒否します。

Dockerfile のパスはリポジトリ内の相対パスだけです。空なら `Dockerfile` です。絶対パス、`..`、バックスラッシュは拒否します。シンボリックリンクの Dockerfile はビルドしません。ビルドコンテキストは、その Dockerfile があるディレクトリです。`COPY` と `ADD` はそのディレクトリからの相対パスです。

ホストポートとコンテナポートは 1 から 65535 です。`8000` は管理画面が使うためアプリケーションには割り当てません。ホストポートはアプリケーションごとに一つを予約し、停止しても他のアプリケーションへは譲りません。

コンテナ名は `docker-paas-app-<application-id>` です。Agent は、この名前とアプリケーション ID が一致するコンテナだけを停止または削除します。

再デプロイでは、先にイメージをビルドします。ビルドに失敗したときは、稼働中のコンテナを残します。ビルドに成功したあと、同じ名前のコンテナを削除して新しいコンテナを起動します。起動に失敗すると、それまでのコンテナは戻しません。

信頼できない Dockerfile のビルドは、その Docker ホスト上で高い権限の処理になります。管理画面にその注意を表示します。

## 6. 認証

初期管理者は一人です。メールアドレスの既定値は `admin@localhost` で、`ADMIN_EMAIL` により変更できます。パスワードはインストール時に生成し、利用者が既にいる場合は起動のたびにリセットしません。

セッションは HttpOnly かつ SameSite=Lax の Cookie `docker_paas_session` です。データベースにはトークンの SHA-256 だけを保存し、有効期限は 7 日です。この段階の管理画面は HTTP なので、Cookie の Secure 属性は付けません。

## 7. データ

| テーブル | 内容 |
|---|---|
| `users` | 管理者 |
| `sessions` | ログインセッションのハッシュ |
| `docker_environments` | ローカル Docker。実行方式、検出結果、接続時刻 |
| `agents` | 接続している Agent |
| `applications` | リポジトリ、ポート、Desired State、Observed State、ログの末尾 |
| `deployments` | デプロイの要求と結果 |
| `jobs` | Agent が取得する非同期処理 |

Desired State は利用者が要求した `running` または `stopped` です。Observed State は Agent が Docker から確認した `running`、`exited`、`missing`、`unknown` です。

Secret の本格的な暗号化保存、監査ログ、ロール分割は後の段階です。

## 8. API

ブラウザは管理 UI の `/api/v1` を呼びます。UI が Control Plane へ中継します。形式は [openapi.yaml](openapi.yaml) です。

フォームからの操作は成功と失敗を管理画面へリダイレクトします。JSON を送った場合は JSON で応答します。アプリケーション作成でエラーになったときは、送信した入力を作成画面へ戻して再表示します。

## 9. ローカルでの起動

Docker と Compose プラグインがあるマシンでは、インストーラを使わずに起動できます。

```bash
cp deploy/env.example .env
docker compose -f deploy/compose.yaml --env-file .env up --build
```

`deploy/env.example` のパスワードは開発用です。サーバーでは `deploy/install.sh` が生成した秘密情報を使います。

管理画面は `http://127.0.0.1:8000` です。

## 10. サンプル

[examples/hello](../examples/hello) は、コンテナの 8080 番で `hello from docker-paas` を返します。このリポジトリを GitHub に置いたあとは、次の値で作成できます。

| 項目 | 値 |
|---|---|
| リポジトリ | `https://github.com/czbone/docker-paas` |
| Dockerfile | `examples/hello/Dockerfile` |
| コンテナポート | `8080` |
| ホストポート | `18080` など、8000 以外の空きポート |

導入の確認がこのリポジトリの公開より先のときは、ルートに Dockerfile がある公開リポジトリで同じ操作を確認します。

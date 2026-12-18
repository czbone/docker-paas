# Runtime Adapter

- ステータス: 確定
- 更新日: 2026-12-18

コンテナの作成と削除で Docker Engine API を呼ぶのは Agent だけです。Control Plane は Docker を呼ばず、保存済みの Environment から Capability を計算して、デプロイ、Rollback、停止、稼働中の SSL ホスト名の付け替え、稼働中の設定変更、Volume の削除を受け付けるかを決めます。Traefik がインストール先の Socket を読む規則は [ドメインとプロキシ](domain-and-proxy.md) です。

この確定範囲の操作は、方式が `dockerfile` の単一コンテナと、方式が `compose` のアプリケーションです。Swarm の Service、Task、Stack、Node は扱いません。表名 `docker_environments` は維持します。配置先は [Deployment Target](deployment-target.md) です。

## 操作の区分

共通の読み取りは、次です。

- Docker 情報の取得
- 管理対象コンテナの一覧。状態に加え、Docker が返す Health を含みます
- イメージの存在確認。Rollback、`publish`、`configure` が削除する前に使います
- コンテナログの取得

Hello と Heartbeat は、検出結果が `standalone` でなくても読み取りを行います。検出には Docker 情報が必要です。一覧があるときの Observed State の更新は、その Agent の Environment に紐づくアプリケーションだけです。規則は [Docker Environment](docker-environment.md) です。

Standalone の変更は、次です。

- 詳細の Inspect。停止と削除の前の所有確認に使います
- 起動。コンテナを作成して開始します。止まっている任意のコンテナを `start` する操作ではありません
- 削除
- アプリケーション削除で、そのアプリケーションのローカルイメージを消す。無いタグは成功にする
- named Volume と、Compose の内部ネットワークの作成と削除。規則は [Volume](storage.md) と [Network](networking.md)

利用者向けのコンテナ CRUD API は追加しません。イメージビルドは Runtime Adapter の操作ではありません。デプロイは、検出結果が `standalone` のときだけ、[ビルド](build-system.md) の手順を実行します。

Swarm 用の Adapter はありません。Service、Task、Stack、Node の API は呼びません。検出結果が `swarm` または `unknown` のとき、Standalone の作成と削除には読み替えません。

## 実行直前の判定

Agent は `deploy`、`rollback`、`stop`、`publish`、`configure`、`volume_delete` の実行直前に Docker 情報を読みます。検出結果が `standalone` のときだけ、ビルドと変更操作に進みます。`rollback`、`publish`、`configure` はビルドしません。検出の対応は [実行方式](../02-architecture/runtime-architecture.md) です。

それ以外のとき、および Docker 情報を読めないときは、clone や削除の前に Job を失敗させます。Desired State、Observed State、コンテナ ID、Image Ref は変えません。`observed_status` は空です。

| 条件 | Job のエラー |
|---|---|
| 検出結果が `standalone` でない | 検出した実行方式が standalone ではないため実行しませんでした |
| Docker 情報を読めない | Docker の実行方式を確認できないため実行しませんでした |

登録した実行方式との照合と、受付時の HTTP 拒否は Control Plane が行います。

## Capability

Capability は保存しません。`deploy` と `stop` は、同じ判定の結果です。

両方が真になるのは、次をすべて満たすときだけです。

- `fresh` である
- `status` が `connected` である
- 登録した実行方式が `standalone` である
- 検出結果が `standalone` である

行が無いときは、両方偽です。このときのデプロイ、Rollback、停止は 404 `not_found` です。行があり `fresh` でないときは、両方偽です。このときのデプロイ、Rollback、停止は 409 `agent_offline` です。`fresh` でも上記を満たさないときは、両方偽です。このときのデプロイ、Rollback、停止は 409 `mode_mismatch` です。戻すイメージが無いときの `nothing_to_rollback` は、この判定とは別です。

作成、再デプロイ、Rollback、稼働中の SSL ホスト名の追加と削除、稼働中の設定変更、Volume の削除は `deploy`、停止は `stop` を見ます。ホスト名の規則は [ドメインとプロキシ](domain-and-proxy.md) です。管理 UI はこの値でボタンを無効にし、未接続、実行方式の不一致、未確認の理由を表示します。API は画面とは別に、同じ判定で拒否します。

`GET /api/v1/docker-environments` と `GET /api/v1/platform-environments` の各要素は、`capabilities.deploy` と `capabilities.stop` を含みます。

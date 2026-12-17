# Standalone ランタイム

- ステータス: 確定
- 更新日: 2026-12-17

この確定範囲が操作するのは、単一の Docker コンテナだけです。Swarm Service、Task、Stack、Node は作りません。コンテナの Inspect、起動、削除は Standalone Adapter だけが行い、検出結果が `standalone` のときだけです。入口は [Runtime Adapter](runtime-adapter.md) です。

## コンテナ

| 項目 | 規則 |
|---|---|
| 名前 | `docker-paas-app-<application-id>` |
| イメージ | そのデプロイ用のローカルタグ `docker-paas/app-<application-id>:<deployment-id>`。Registry の参照は保存せず、Pull もしない |
| ポート | コンテナポートを、ホストの指定ポートへ公開する |
| ネットワーク | 配置先が `local` のときは `docker-paas`。追加 Environment ではこのネットワークに入れない |
| 再起動 | `unless-stopped` |
| ラベル | `docker-paas.managed=true`、`docker-paas.application-id`、`docker-paas.deployment-id`。配置先が `local` で SSL ホスト名があるときは、そのホスト名ごとの Traefik ラベルを加える |

## 所有確認

Agent が停止または削除するのは、次をすべて満たすコンテナだけです。

- 名前が `docker-paas-app-<application-id>` である。
- ラベル `docker-paas.managed` が `true` である。
- ラベル `docker-paas.application-id` がそのアプリケーション ID と一致する。

削除の前に Docker の Inspect で確認します。コンテナが存在しなければ削除は成功です。名前が一致してもラベルが一致しなければ削除せず、Job を失敗にします。そのとき Observed State とコンテナ ID は変えません。

## 観測

Heartbeat で届いた Docker の状態は、次の Observed State に対応します。

| Docker の状態 | Observed State |
|---|---|
| `running`、`restarting` | `running` |
| `exited`、`dead` | `exited` |
| それ以外 | `unknown` |
| 管理対象の一覧に無い | `missing` |

一覧に無いアプリケーションは `missing` にし、コンテナ ID を空にし、`health_status` を `none` にします。待機中または実行中の Job があるアプリケーションは、この一覧比較では状態を変えません。

## Health

`health_status` は Observed State とは別です。値は `none`、`starting`、`healthy`、`unhealthy` です。

Heartbeat は、Observed State が `running` のときだけ、コンテナ一覧の `Health` を記録します。空または `none` は `none` です。これはイメージの HEALTHCHECK が未設定であるという意味です。`running` であることは、アプリケーションが正常であるという意味にはしません。`starting`、`healthy`、`unhealthy` はそのまま保存します。それ以外の文字列は `none` にします。Observed State が `running` でないときは `none` です。

`unhealthy` でも、コンテナの再起動、削除、Rollback は行いません。プラットフォームが HTTP や TCP の検査を追加することはありません。

## Rollback の起動

Rollback は、保存済みのローカルタグでコンテナを作ります。新しいイメージは作りません。Agent は、削除の前にそのタグが Engine にあることを確認します。無いときは削除しません。あるときは、所有確認のあと削除し、デプロイと同じポートとラベルで起動します。ラベルの `docker-paas.deployment-id` は、その Rollback の Deployment ID です。

## 公開ラベルの付け替え

`publish` は、配置先が `local` で Observed State が `running` のとき、SSL ホスト名の追加と削除が作る Job です。clone もビルドもしません。削除の前に `image_ref` が Engine にあることを確認します。規則は [ドメインとプロキシ](domain-and-proxy.md) です。

## この Engine 上のビルド

イメージのビルドは、配置先の Docker Engine API で行います。分離した Build Worker はありません。上限は [ビルド](build-system.md) です。

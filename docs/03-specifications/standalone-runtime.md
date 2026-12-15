# Standalone ランタイム

- ステータス: 確定
- 更新日: 2026-12-15

この確定範囲が操作するのは、単一の Docker コンテナだけです。Swarm Service、Task、Stack、Node は作りません。コンテナの Inspect、起動、削除は Standalone Adapter だけが行い、検出結果が `standalone` のときだけです。入口は [Runtime Adapter](runtime-adapter.md) です。

## コンテナ

| 項目 | 規則 |
|---|---|
| 名前 | `docker-paas-app-<application-id>` |
| イメージ | そのデプロイ用のローカルタグ。配布用 Registry へは送らない |
| ポート | コンテナポートを、ホストの指定ポートへ公開する |
| 再起動 | `unless-stopped` |
| ラベル | `docker-paas.managed=true`、`docker-paas.application-id`、`docker-paas.deployment-id` |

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

一覧に無いアプリケーションは `missing` にし、コンテナ ID を空にします。待機中または実行中の Job があるアプリケーションは、この一覧比較では状態を変えません。

## この Engine 上のビルド

イメージのビルドは、対象の Docker Engine API で行います。分離した Build Worker はありません。上限は [ビルド](build-system.md) です。

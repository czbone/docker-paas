# 実行方式

- ステータス: 確定
- 更新日: 2026-12-15

この確定範囲の実行単位は、インストール先の Docker Engine 1 台です。Agent の初回接続で、名前 `local`、実行方式 `standalone` の Environment を 1 件登録します。実行方式は変更しません。2 件目の Environment は登録しません。

Agent は Docker の Swarm 状態を報告します。Control Plane は次のように検出します。

| Docker の状態 | 検出した実行方式 |
|---|---|
| 空、または `inactive` | `standalone` |
| `active`、`pending`、`locked`、`error` | `swarm` |
| それ以外 | `unknown` |

Hello または Heartbeat の時点で、登録した実行方式と検出結果が一致すれば `status` は `connected`、一致しなければ `mode_mismatch`、検出結果が `unknown` なら `status` も `unknown` です。`status` は、最終接続から 30 秒を過ぎても書き換えません。行が無い、または `last_seen_at` から 30 秒を超えるときは未接続です。未接続は保存値ではなく、一覧の `fresh` が偽である状態です。

デプロイと停止は、`fresh` であり、`status` が `connected` であり、登録した実行方式と検出結果がどちらも `standalone` のときだけ受け付けます。行が無い、または `fresh` でないときは 409 `agent_offline` です。`fresh` でもこの条件を満たさないときは 409 `mode_mismatch` です。受付の可否は Capability です。詳細は [Runtime Adapter](../03-specifications/runtime-adapter.md) です。

Hello と Heartbeat の読み取りは、検出結果が `standalone` でなくても行います。コンテナの作成、起動、削除は Standalone Adapter だけが行い、検出結果が `standalone` のときだけです。Swarm として検出した Engine に対して Service や Stack は作らず、Standalone の作成と削除にも読み替えません。Job の実行直前に検出結果が `standalone` でなければ、Agent は clone の前にその Job を失敗させます。

アプリケーションは単一コンテナです。コンテナ名は `docker-paas-app-<application-id>` です。イメージのビルドとコンテナの起動は、この同じ Docker Engine 上で行います。

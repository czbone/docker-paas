# 実行方式

- ステータス: 確定
- 更新日: 2026-12-14

この確定範囲の実行単位は、インストール先の Docker Engine 1 台です。Agent の初回接続で、名前 `local`、実行方式 `standalone` の Environment を 1 件登録します。実行方式は変更しません。2 件目の Environment は登録しません。

Agent は Docker の Swarm 状態を報告します。Control Plane は次のように検出します。

| Docker の状態 | 検出した実行方式 |
|---|---|
| 空、または `inactive` | `standalone` |
| `active`、`pending`、`locked`、`error` | `swarm` |
| それ以外 | `unknown` |

Hello または Heartbeat の時点で、登録した実行方式と検出結果が一致すれば `status` は `connected`、一致しなければ `mode_mismatch`、検出結果が `unknown` なら `status` も `unknown` です。`status` は、最終接続から 30 秒を過ぎても書き換えません。行が無い、または `last_seen_at` から 30 秒を超えるときは未接続です。未接続は保存値ではなく、一覧の `fresh` が偽である状態です。

デプロイと停止は、`fresh` であり、`status` が `connected` であり、登録した実行方式が `standalone` のときだけ受け付けます。行が無い、または `fresh` でないときは 409 `agent_offline` です。`fresh` でも `status` が `connected` でない、または登録した実行方式が `standalone` でないときは 409 `mode_mismatch` です。Swarm として検出した Engine に対して Service や Stack は作りません。

アプリケーションは単一コンテナです。コンテナ名は `docker-paas-app-<application-id>` です。イメージのビルドとコンテナの起動は、この同じ Docker Engine 上で行います。

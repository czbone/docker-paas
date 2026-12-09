# 実行方式

- ステータス: 確定
- 更新日: 2026-12-09

この確定範囲の実行単位は、インストール先の Docker Engine 1 台です。Agent の初回接続で、名前 `local`、実行方式 `standalone` の Environment を 1 件登録します。実行方式は変更しません。2 件目の Environment は登録しません。

Agent は Docker の Swarm 状態を報告します。Control Plane は次のように検出します。

| Docker の状態 | 検出した実行方式 |
|---|---|
| 空、または `inactive` | `standalone` |
| `active`、`pending`、`locked`、`error` | `swarm` |
| それ以外 | `unknown` |

登録した実行方式と検出結果が一致し、最終接続から 30 秒以内なら状態は `connected` です。一致しなければ `mode_mismatch` です。検出結果が `unknown` のときは状態も `unknown` です。30 秒を超えて接続が無い場合は未接続です。

`connected` かつ登録が `standalone` かつ接続が 30 秒以内のときだけ、デプロイと停止を受け付けます。それ以外は拒否します。Swarm として検出した Engine に対して Service や Stack は作りません。

アプリケーションは単一コンテナです。コンテナ名は `docker-paas-app-<application-id>` です。イメージのビルドとコンテナの起動は、この同じ Docker Engine 上で行います。

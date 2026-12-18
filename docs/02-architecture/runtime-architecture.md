# 実行方式

- ステータス: 確定
- 更新日: 2026-12-18

実行単位は Docker Engine 1 台で、それが 1 件の Environment です。インストール先は、Agent の初回接続で、名前 `local`、実行方式 `standalone` として登録します。実行方式は変更しません。利用者は、別の Docker Engine を同じ規則で追加できます。追加分の登録する実行方式も `standalone` です。

Agent は、自分の Docker の Swarm 状態を報告します。Control Plane は、その Agent の Environment だけを次のように検出します。

| Docker の状態 | 検出した実行方式 |
|---|---|
| 空、または `inactive` | `standalone` |
| `active`、`pending`、`locked`、`error` | `swarm` |
| それ以外 | `unknown` |

Hello または Heartbeat の時点で、登録した実行方式と検出結果が一致すれば `status` は `connected`、一致しなければ `mode_mismatch`、検出結果が `unknown` なら `status` も `unknown` です。`status` は、最終接続から 30 秒を過ぎても書き換えません。行が無い、`last_seen_at` が無い、または `last_seen_at` から 30 秒を超えるときは未接続です。未接続は保存値ではなく、一覧の `fresh` が偽である状態です。

デプロイ、Rollback、停止は、対象アプリケーションの Environment が `fresh` であり、`status` が `connected` であり、登録した実行方式と検出結果がどちらも `standalone` のときだけ受け付けます。配置先は作成時に選びます。行が無い、または `fresh` でないときは 409 `agent_offline` です。`fresh` でもこの条件を満たさないときは 409 `mode_mismatch` です。他の Environment の状態は、この判定に使いません。受付の可否は Capability です。詳細は [Runtime Adapter](../03-specifications/runtime-adapter.md) です。

Hello と Heartbeat の読み取りは、検出結果が `standalone` でなくても行います。コンテナの作成、起動、削除は Standalone Adapter だけが行い、検出結果が `standalone` のときだけです。Swarm として検出した Engine に対して Service、Stack、Node、Task は読まず、作りません。Standalone の作成と削除にも読み替えません。Job の実行直前に検出結果が `standalone` でなければ、Agent は clone の前にその Job を失敗させます。

方式が `dockerfile` のアプリケーションは単一コンテナです。コンテナ名は `docker-paas-app-<application-id>` です。方式が `compose` のアプリケーションは、公開するサービスを同じ名前のコンテナにし、他のサービスを `docker-paas-app-<application-id>-<service>` にします。イメージのビルドとコンテナの起動は、配置先の Docker Engine 上で行います。他の Environment の Agent は、その Job を取得しません。Swarm の Service や Task は、これらのコンテナの別表現としては作りません。

# Docker Environment

- ステータス: 確定
- 更新日: 2026-12-14

この文書の `Docker Environment` は、共通管理モデル上の `Docker Platform Environment` をStage 1の互換用語として表します。`Application Environment`、`Organization`、`Project`はこの確定範囲には含めません。

関連: [実行方式](../02-architecture/runtime-architecture.md)、[Agent 通信](../04-technical/agent-protocol.md)

## 範囲

管理対象はインストール先の Docker Engine 1 台です。名前は `local`、登録する実行方式は `standalone` です。利用者はこの Environment を追加、改名、削除、実行方式の変更ができません。

登録は Agent の初回 Hello で行います。それ以前の一覧は空です。

## 入力

Agent が報告する値です。

| 項目 | 扱い |
|---|---|
| `engine_version` | 前後の空白を除き、80 文字まで保存する |
| `swarm_state` | 小文字化し、前後の空白を除く |
| `swarm_id` | 前後の空白を除き、128 文字まで保存する |

## 状態

検出規則は [実行方式](../02-architecture/runtime-architecture.md) です。

`status` は Hello または Heartbeat の時点の検出結果です。値は `connected`、`mode_mismatch`、`unknown` です。最終接続から 30 秒を過ぎても、保存済みの `status` は書き換えません。

未接続は保存値ではありません。行が無い、または `last_seen_at` から 30 秒を超える状態です。一覧の `fresh` は偽になります。行があり、`last_seen_at` から 30 秒以内なら `fresh` は真です。

| 条件 | デプロイと停止 |
|---|---|
| `fresh` であり、`status` が `connected` であり、登録した実行方式が `standalone` | 受け付ける |
| 行が無い、または `fresh` でない | 拒否する |
| `fresh` であり、`status` が `connected` でない、または登録した実行方式が `standalone` でない | 拒否する |

Hello と Heartbeat は `last_seen_at` を更新し、その時点の `status` を書き直します。Heartbeat がコンテナ観測を含むときは、アプリケーションの Observed State も更新します。観測の対応は [デプロイ](deployment.md) です。観測配列を省略した Heartbeat は、コンテナの観測値を変えません。空配列は、管理対象コンテナが無いという意味です。

## 権限

Environment の参照はログインした管理者が行います。登録と更新は、正しい Agent トークンを持つ Agent だけが行います。

## エラー

| 条件 | HTTP | code |
|---|---|---|
| Agent トークンが不正 | 401 | `unauthorized` |
| 行が無い、または `fresh` でない状態でのデプロイまたは停止 | 409 | `agent_offline` |
| `fresh` だが `status` が `connected` でない、または登録した実行方式が `standalone` でない | 409 | `mode_mismatch` |

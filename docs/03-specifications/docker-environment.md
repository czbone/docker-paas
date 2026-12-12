# Docker Environment

- ステータス: 確定
- 更新日: 2026-12-09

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

| 条件 | Environment の状態 | デプロイと停止 |
|---|---|---|
| 検出結果が登録と一致し、最終接続から 30 秒以内 | `connected` | 受け付ける |
| 検出結果が `unknown` | `unknown` | 拒否する |
| 検出結果が登録と異なる | `mode_mismatch` | 拒否する |
| 最終接続から 30 秒を超える、または未登録 | 未接続 | 拒否する |

Hello と Heartbeat は `last_seen_at` を更新します。Heartbeat がコンテナ観測を含むときは、アプリケーションの Observed State も更新します。観測の対応は [デプロイ](deployment.md) です。観測配列を省略した Heartbeat は、コンテナの観測値を変えません。空配列は、管理対象コンテナが無いという意味です。

## 権限

Environment の参照はログインした管理者が行います。登録と更新は、正しい Agent トークンを持つ Agent だけが行います。

## エラー

| 条件 | HTTP | code |
|---|---|---|
| Agent トークンが不正 | 401 | `unauthorized` |
| 未接続でデプロイまたは停止 | 409 | `agent_offline` |
| 実行方式が一致しない、または状態が `connected` でない | 409 | `mode_mismatch` |

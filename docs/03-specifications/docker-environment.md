# Docker Environment

- ステータス: 確定
- 更新日: 2026-12-18

この文書の `Docker Environment` は、共通管理モデル上の `Docker Platform Environment` を表します。`Application Environment`、`Organization`、`Project` はこの確定範囲には含めません。配置は [Deployment Target](deployment-target.md) です。

関連: [実行方式](../02-architecture/runtime-architecture.md)、[Agent 通信](../04-technical/agent-protocol.md)

## 範囲

管理対象は、互いに独立した Docker Engine です。1 Environment は Docker Engine 1 台です。Swarm の Service、Stack、Node、Task は閲覧も操作もしません。

インストール先の Environment の名前は `local`、登録する実行方式は `standalone` です。これはインストーラの Agent が、`local` が無いときの Hello で作ります。利用者はこの行を追加、改名、削除、実行方式の変更ができません。

利用者は、それ以外の Environment を登録、参照、削除できます。登録時の実行方式は `standalone` です。名前と実行方式は後から変えません。追加した Environment も、受付条件を満たせばアプリケーションの配置先にできます。

登録前の追加 Environment は存在しません。`local` も、初回 Hello の前は存在しません。

## 入力

利用者が登録する値です。

| 項目 | 扱い |
|---|---|
| `name` | 1〜64 文字。英数字と `.` `_` `-`。先頭と末尾の `.` と `-` は拒否する。前後の空白は除く。`local` は拒否する。同じ名前は、挿入の前に既存の行を読んで拒否する |

Agent が報告する値です。

| 項目 | 扱い |
|---|---|
| `engine_version` | 前後の空白を除き、80 文字まで保存する |
| `swarm_state` | 小文字化し、前後の空白を除く |
| `swarm_id` | 前後の空白を除き、128 文字まで保存する。再接続時に以前の値と一致するかは確認しない |

## 状態

検出規則は [実行方式](../02-architecture/runtime-architecture.md) です。

`status` は Hello または Heartbeat の時点の検出結果です。値は `connected`、`mode_mismatch`、`unknown` です。初回 Hello の前は、登録直後の `unknown` です。最終接続から 30 秒を過ぎても、保存済みの `status` は書き換えません。

未接続は保存値ではありません。行が無い、または `last_seen_at` から 30 秒を超える状態です。`last_seen_at` が無い登録直後も未接続です。一覧の `fresh` は偽になります。行があり、`last_seen_at` から 30 秒以内なら `fresh` は真です。

Hello と Heartbeat は、認証された Agent の Environment だけを更新します。他の Environment の `status`、`last_seen_at`、検出結果は変えません。

| 条件 | デプロイ、Rollback、停止、稼働中の設定変更、Volume の削除 |
|---|---|
| 対象アプリケーションの Environment が `fresh` であり、`status` が `connected` であり、登録した実行方式と検出結果がどちらも `standalone` | 受け付ける。Capability の `deploy` と `stop` は真 |
| その Environment の行が無い、または `fresh` でない | 拒否する。Capability は両方偽 |
| `fresh` であり、上記の受付条件を満たさない | 拒否する。Capability は両方偽 |

別の Environment が未接続でも、`mode_mismatch` でも、対象 Environment の受付は拒否しません。

Capability は保存しません。一覧と詳細の各要素が `capabilities.deploy` と `capabilities.stop` を返します。管理 UI は、作成では選んだ Environment の値で、再デプロイ、Rollback、停止ではそのアプリケーションの配置先の値で、操作を無効にします。判定の詳細は [Runtime Adapter](runtime-adapter.md) です。

Hello と Heartbeat は、その Environment の `last_seen_at` を更新し、その時点の `status` を書き直します。Heartbeat がコンテナ観測を含むときは、その Environment に紐づくアプリケーションの Observed State だけを更新します。観測の対応は [デプロイ](deployment.md) です。観測配列を省略した Heartbeat は、コンテナの観測値を変えません。空配列は、その Environment の管理対象コンテナが無いという意味です。他の Environment のアプリケーションは `missing` にしません。

## 削除

削除は、このシステムからの登録解除です。対象 Docker 上のコンテナ、イメージ、ボリューム、Network は消しません。

| 対象 | 結果 |
|---|---|
| 名前 `local` | 409 `environment_protected`。行は残す |
| アプリケーション、Job、または Volume の行が紐づく Environment | 409 `environment_in_use`。行は残す |
| それ以外 | 204。フォームは一覧へ 303。Agent の行も消える |

## 権限

Environment の参照、登録、削除はログインした管理者が行います。登録と更新の Agent 通信は、その Environment の Agent トークンを持つ Agent だけが行います。トークンの保存は [セキュリティ](../02-architecture/security-architecture.md) です。

## エラー

| 条件 | HTTP | code |
|---|---|---|
| Agent トークンが不正 | 401 | `unauthorized` |
| 名前が不正、または `local` | 400 | `invalid` |
| 同じ名前がある | 409 | `name_in_use` |
| 名前 `local` の削除 | 409 | `environment_protected` |
| アプリケーション、Job、または Volume の行が残っている削除 | 409 | `environment_in_use` |
| 配置先の行が無い | 404 | `not_found` |
| 対象 Environment が `fresh` でない状態でのデプロイ、Rollback、停止、稼働中の設定変更、Volume の削除 | 409 | `agent_offline` |
| 対象 Environment が `fresh` だが、`status` が `connected` でない、登録した実行方式が `standalone` でない、または検出結果が `standalone` でない | 409 | `mode_mismatch` |
| 対象が無い | 404 | `not_found` |

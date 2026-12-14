# Agent 通信

- ステータス: 確定
- 更新日: 2026-12-14

Agent は Control Plane へアウトバウンドで接続します。ベース URL は `CONTROL_PLANE_URL`、認証は `AGENT_TOKEN` の Bearer token です。Control Plane への HTTP クライアントの待ち時間は 60 秒です。

## 起動

Agent は Docker の情報を取得し、Hello が成功するまで 3 秒間隔で繰り返します。Hello の本文は `engine_version`、`swarm_state`、`swarm_id` です。成功後は Job の取得へ移ります。

別ループが約 10 秒ごとに Heartbeat を送ります。Heartbeat は同じ Engine 情報に加え、管理ラベルを持つコンテナの名前、ID、状態、ログ末尾、アプリケーション ID を載せます。一覧の取得に失敗したときは、コンテナ配列を省略し、前回の観測を残します。ログ末尾は送る前に 8000 文字まで短くします。

## Job

待機中が無ければ 204 です。Agent は 3 秒後に再度取得します。取得に失敗したときも 3 秒後に繰り返します。

取得に成功すると、その Job は `running` になります。種類は `deploy` または `stop` です。`deploy` の payload はアプリケーション ID、Deployment ID、リポジトリ、ブランチ、Dockerfile、両ポート、コンテナ名です。`stop` の payload はアプリケーション ID とコンテナ名です。

Agent は 1 件を実行し、`POST /api/v1/agent/jobs/{id}/result` で結果を返します。結果は `status`、`error`、`container_id`、`image_ref`、`logs`、必要なとき `observed_status` です。`observed_status=missing` の意味は [デプロイ](../03-specifications/deployment.md) です。

未対応の種類は失敗として報告します。payload を読めないときも失敗です。

## 再接続

Hello は既存の `local` Environment を更新します。Environment の `id` は初回 Hello で採番し、以降は変えません。名前は `local`、登録する実行方式は `standalone` のままです。Hello は実行方式の登録値を変えません。

Agent の `id` は Environment とは別に採番し、名前は `local` です。その行が無いときだけ作ります。Hello の本文に Agent の識別子は無く、共有トークンは Agent の行を選び分けません。

`swarm_id` は報告値として保存します。この範囲では、再接続時に以前の `swarm_id` と一致するかを確認しません。

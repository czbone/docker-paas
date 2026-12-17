# Agent 通信

- ステータス: 確定
- 更新日: 2026-12-17

Agent は Control Plane へアウトバウンドで接続します。ベース URL は `CONTROL_PLANE_URL`、認証は自 Environment の Bearer token です。Control Plane への HTTP クライアントの待ち時間は 60 秒です。

インストール先の Agent のトークンは `AGENT_TOKEN` です。追加 Environment の Agent は、登録時に一度だけ返したトークンを使います。空のトークンは認証を通しません。トークンは Agent の行を選び、その Environment 以外を更新しません。

## 起動

Agent は Docker の情報を取得し、Hello が成功するまで 3 秒間隔で繰り返します。Hello の本文は `engine_version`、`swarm_state`、`swarm_id` です。成功後は Job の取得へ移ります。

`local` が無いとき、`AGENT_TOKEN` の Hello だけが名前 `local`、実行方式 `standalone` の Environment と Agent を作ります。それ以外のトークンは Environment を作りません。Hello は実行方式の登録値と名前を変えません。Environment の `id` は作成時に採番し、以降は変えません。

Agent の `id` は Environment とは別に採番します。インストール先の Agent の名前は `local` です。その行が無いとき、`AGENT_TOKEN` の Hello だけが作ります。追加 Environment の Agent は登録時に作り、Hello では作りません。

別ループが約 10 秒ごとに Heartbeat を送ります。Heartbeat は同じ Engine 情報に加え、管理ラベルを持つコンテナの名前、ID、状態、Health、ログ末尾、アプリケーション ID を載せます。一覧の取得に失敗したときは、コンテナ配列を省略し、前回の観測を残します。ログ末尾は送る前に 8000 文字まで短くします。Heartbeat は Environment を作りません。Health の保存規則は [Standalone ランタイム](../03-specifications/standalone-runtime.md) です。

## Job

待機中が無ければ 204 です。Agent は 3 秒後に再度取得します。取得に失敗したときも 3 秒後に繰り返します。取得できるのは、その Agent の Environment に属する Job だけです。

取得に成功すると、その Job は `running` になります。種類は `deploy`、`rollback`、`stop`、`delete`、`publish` です。`deploy` の payload はアプリケーション ID、Deployment ID、リポジトリ、ブランチ、Dockerfile、両ポート、コンテナ名です。`rollback` の payload はアプリケーション ID、Deployment ID、ローカルタグ、両ポート、コンテナ名です。`stop` の payload はアプリケーション ID とコンテナ名です。`delete` の payload はアプリケーション ID とローカルタグの配列です。`publish` の payload はアプリケーション ID、現在の `image_ref`、付け替え後のホスト名、両ポート、コンテナ名です。

Agent は 1 件を実行し、`POST /api/v1/agent/jobs/{id}/result` で結果を返します。結果は `status`、`error`、`container_id`、`image_ref`、`logs`、必要なとき `observed_status` です。`observed_status=missing` の意味は [デプロイ](../03-specifications/deployment.md) です。他の Environment の Job への結果は 404 `not_found` です。

未対応の種類は失敗として報告します。payload を読めないときも失敗です。

## 再接続

Hello は、認証された Agent の既存 Environment を更新します。`swarm_id` は報告値として保存します。この範囲では、再接続時に以前の `swarm_id` と一致するかを確認しません。識別はトークンです。同じトークンが別の Engine を報告すると、その Environment の検出結果は上書きされます。

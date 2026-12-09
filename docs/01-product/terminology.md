# 用語

- ステータス: 確定
- 更新日: 2026-12-09

| 用語 | 意味 |
|---|---|
| Control Plane | 認証、Environment、アプリケーション、Deployment、Job を扱う HTTP API |
| 管理 UI | ログインと操作の画面。ブラウザの `/api` を Control Plane へ中継する |
| Agent | インストール先で Docker Engine API を操作し、Control Plane へ結果を報告するプロセス |
| Docker Environment | 管理対象の Docker の実行単位。この確定範囲ではインストール先の 1 台だけ |
| Runtime Mode | Environment の実行方式。`standalone` または `swarm` |
| Application | 利用者が登録したリポジトリとポート、および Desired State と Observed State |
| Deployment | 1 回のデプロイ要求と、その結果 |
| Job | Agent が取得して実行する非同期処理。`deploy` または `stop` |
| Desired State | 利用者が要求した状態。`running` または `stopped` |
| Observed State | Agent が Docker から確認した状態。`running`、`exited`、`missing`、`unknown` |
| 管理ラベル | Agent がコンテナに付ける `docker-paas.managed` と `docker-paas.application-id` |

# 用語

- ステータス: 確定
- 更新日: 2026-12-09

| 用語 | 意味 |
|---|---|
| Control Plane | 認証、Environment、アプリケーション、Deployment、Job を扱う HTTP API |
| 管理 UI | ログインと操作の画面。ブラウザの `/api` を Control Plane へ中継する |
| Agent | インストール先で Docker Engine API を操作し、Control Plane へ結果を報告するプロセス |
| Docker Environment | Stage 1 の既存名。共通管理モデルの Docker Platform Environment を表し、この確定範囲ではインストール先の 1 台だけ |
| Platform Environment | 実行基盤の管理単位。Docker Engine、Swarm Cluster、将来のKubernetes Clusterを表す |
| Application Environment | Project内のDevelopment、Staging、Production等の論理的ライフサイクル区分。Platform Environmentとは別概念 |
| Runtime Mode | Docker Platform Environment の実行方式。`standalone` または `swarm` |
| Deployment Target | ApplicationまたはShared ServiceとPlatform Environmentを結ぶ配置関係 |
| Component | Applicationを構成する論理的な実行要素。Docker ContainerやSwarm Serviceとは別概念 |
| Application | 利用者が登録したリポジトリとポート、および Desired State と Observed State |
| Deployment | 1 回のデプロイ要求と、その結果 |
| Job | Agent が取得して実行する非同期処理。`deploy` または `stop` |
| Desired State | 利用者が要求した状態。`running` または `stopped` |
| Observed State | Agent が Docker から確認した状態。`running`、`exited`、`missing`、`unknown` |
| 管理ラベル | Agent がコンテナに付ける `docker-paas.managed` と `docker-paas.application-id` |

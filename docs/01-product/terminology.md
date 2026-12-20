# 用語

- ステータス: 確定
- 更新日: 2026-12-20

| 用語 | 意味 |
|---|---|
| Control Plane | 認証、Environment、アプリケーション、Deployment、Job を扱う HTTP API |
| 管理 UI | ログインと操作の画面。ブラウザの `/api` を Control Plane へ中継する |
| Agent | Docker Engine API を操作し、Control Plane へ結果を報告するプロセス。Environment ごとに 1 件 |
| Docker Environment | 共通管理モデルの Docker Platform Environment を表す。インストール先の `local` と、利用者が登録した追加の Docker Engine |
| Platform Environment | 実行基盤の管理単位。Docker Engine、Swarm Cluster、将来のKubernetes Clusterを表す |
| Application Environment | Project内のDevelopment、Staging、Production等の論理的ライフサイクル区分。Platform Environmentとは別概念 |
| Runtime Mode | Docker Platform Environment の実行方式。`standalone` または `swarm` |
| Runtime Adapter | Agent が Docker の操作差を分けて呼ぶ境界。この確定範囲では Standalone の変更だけを実行する |
| Capability | Environment の接続と実行方式から決まる、デプロイと停止の可否。保存しない |
| Deployment Target | 1 件の Application を 1 件の Docker Environment へ置く配置。作成時に選び、その後は変えない |
| Component | Applicationを構成する論理的な実行要素。Docker ContainerやSwarm Serviceとは別概念 |
| Application | 利用者が登録したリポジトリとポート、および Desired State と Observed State |
| 方式 | アプリケーションの起動方法。`dockerfile` または `compose`。作成時に選び、その後は変えない |
| Deployment | 1 回のデプロイ要求と、その結果 |
| Job | Agent が取得して実行する非同期処理。`deploy`、`rollback`、`stop`、`delete`、`publish`、`configure`、`volume_delete`、`backup`、`restore` |
| バックアップ保存先 | S3 互換ストレージ。Restic のリポジトリとして使う |
| Restore | ログインした管理者が、同一 Environment のスナップショットから設定、ディレクトリ、Database を戻す操作 |
| 配信 URL | アプリケーションへ到達する URL のリスト。既定は HTTP のホストとホストポート。SSL 用のホスト名は後から追加する |
| Traefik | インストール先で 80 と 443 を待ち、保存したホスト名の証明書とルートを扱うプロセス |
| Desired State | 利用者が要求した状態。`running` または `stopped` |
| Observed State | Agent が Docker から確認した状態。`running`、`exited`、`missing`、`unknown` |
| 管理ラベル | Agent がコンテナに付ける `docker-paas.managed` と `docker-paas.application-id` |
| Volume | アプリケーションに付ける named Volume。配置先ホストに属し、停止と記録の削除では残す |
| Secret | 暗号文で保存するアプリケーションの値。コンテナへは環境変数として渡し、再表示しない |
| 監査ログ | ログインした管理者の変更操作の記録 |

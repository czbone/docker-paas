# 開発状況

- 記録日: 2026-12-10
- 位置付け: 状況の記録。確定仕様や設計案を変更するものではない
- 開発計画: [planning/work-plan.md](../../planning/work-plan.md)
- 前日の調査: [2026-12-09-current-implementation-review.md](2026-12-09-current-implementation-review.md)

## 現在地

開発計画の Stage 1 について、単一 Linux サーバーでの受入確認まで完了している。Stage 2 の複数 Environment と Swarm の管理基盤には着手していない。

## Stage 1 で完了していること

確定仕様を [docs/README.md](../README.md) の構成で記載した。対象は、現在の単一サーバー、Standalone、公開 GitHub の Dockerfile からコンテナを起動する範囲である。

実装では、再デプロイの失敗時に古い稼働状態を残さないこと、削除前にコンテナの所有を確認すること、未知の Docker 状態を `unknown` とすること、Docker API と clone とビルドに待ち時間を設けること、作業ディレクトリを削除することを、仕様に合わせた。

自動テストは `go test ./...` が成功している。PostgreSQL を使う `TestFinishJobObservedState` は、専用データベース `docker_paas_test` で成功している。手順は [ローカル PostgreSQL でのテスト](../05-quality/local-postgresql.md) にある。

2026-12-10 に、Linux サーバーで次を確認した。

- 初回導入で管理画面が開く
- インストーラを再実行しても、秘密情報と初期パスワードを上書きしない
- ログインできる
- 公開リポジトリのアプリケーションを作成し、ログの表示、停止、再デプロイができる
- `docker compose down` のあとコンテナを作り直しても、アプリケーションが残る。`down` にボリュームを削除する指定は付けていない
- サーバーを再起動したあとも、アプリケーションが残る

インストーラは、管理画面が応答するまでの再試行中に `curl` の接続エラーを表示しない。

## まだ行っていないこと

- インターネットへ公開するときの TLS、Secure Cookie、Agent 通信の保護。Stage 1 の仕様は HTTP のままである
- 複数の Docker Environment、Agent ごとの認証、Swarm へのデプロイ、Runtime Adapter の詳細仕様と実装
- Job の排他、ポート競合、取得の重複、30 分超過を、PostgreSQL でまとめて再現する自動テスト。完了結果の観測状態を確認するテストだけがある
- 管理画面をブラウザーで自動操作するテスト

# 概要

- ステータス: 確定
- 更新日: 2026-12-09

docker-paas は、単一の Linux サーバーへ導入し、管理画面から公開 GitHub リポジトリの Dockerfile を指定してコンテナを起動する管理基盤です。

管理対象の Docker は、インストール先の 1 台です。実行方式は `standalone` だけを操作します。Docker が Swarm の状態を報告した場合は、その不一致を記録し、デプロイと停止を拒否します。Swarm へのデプロイ、複数の Docker Environment、別のビルド基盤、Container Registry、ドメインと HTTPS の終端はこの確定範囲に含めません。それらを含む全体像は設計案であり、[planning/docker-standalone-swarm-platform-spec.md](../../planning/docker-standalone-swarm-platform-spec.md) にあります。設計案は、このディレクトリの確定資料より優先されません。

この段階で利用者が行うことは、次のとおりです。

1. Linux サーバーへ導入する。
2. 初期管理者でログインする。
3. 公開リポジトリ、ブランチ、Dockerfile のパス、ホストポート、コンテナポートを指定してアプリケーションを作る。
4. 状態、アクセス URL、ログの末尾を確認し、再デプロイまたは停止する。

アクセス URL は、管理画面を開いたホストと、そのアプリケーションのホストポートです。

# 概要

- ステータス: 確定
- 更新日: 2026-12-16

docker-paas は、Linux サーバーへ導入し、管理画面から公開 GitHub リポジトリの Dockerfile を指定してコンテナを起動する管理基盤です。

アプリケーションを配置する Docker は、インストール先の 1 台です。この Environment の名前は `local`、実行方式は `standalone` です。利用者は、これ以外の Docker Engine を Environment として登録し、接続状態と実行方式の検出結果を分けて確認できます。追加した Environment へはアプリケーションを配置しません。

実行方式は `standalone` だけを操作します。Docker が Swarm の状態を報告した場合は、その不一致を記録し、デプロイと停止を拒否します。Swarm の Service、Stack、Node、Task の閲覧、Swarm へのデプロイ、別のビルド基盤、Container Registry、ドメインと HTTPS の終端はこの確定範囲に含めません。それらを含む全体像は設計案であり、[planning/docker-standalone-swarm-platform-spec.md](../../planning/docker-standalone-swarm-platform-spec.md) にあります。設計案は、このディレクトリの確定資料より優先されません。

この段階で利用者が行うことは、次のとおりです。

1. Linux サーバーへ導入する。
2. 初期管理者でログインする。
3. 必要なら、追加の Docker Environment を登録し、発行された Agent トークンでその Engine を接続する。
4. 公開リポジトリ、ブランチ、Dockerfile のパス、ホストポート、コンテナポートを指定してアプリケーションを作る。配置先は `local` です。
5. 状態、アクセス URL、ログの末尾を確認し、再デプロイまたは停止する。

アクセス URL は、管理画面を開いたホストと、そのアプリケーションのホストポートです。

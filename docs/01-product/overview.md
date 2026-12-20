# 概要

- ステータス: 確定
- 更新日: 2026-12-20

docker-paas は、Linux サーバーへ導入し、管理画面から公開 GitHub リポジトリを指定してコンテナを起動する管理基盤です。作成時に、Dockerfile の単一コンテナか、Compose による複数コンテナかを選びます。

アプリケーションは、作成時に選んだ 1 つの Docker Environment へ配置します。インストール先の Environment の名前は `local`、実行方式は `standalone` です。利用者は、これ以外の Docker Engine を Environment として登録し、接続状態と実行方式の検出結果を分けて確認できます。受付条件を満たす追加 Environment も配置先にできます。1 つのアプリケーションを複数の Environment へ同時に置くことはしません。

実行方式は `standalone` だけを操作します。Docker が Swarm の状態を報告した場合は、その不一致を記録し、デプロイ、Rollback、停止を拒否します。Swarm の Service、Stack、Node、Task の閲覧、Swarm へのデプロイ、Build Worker、Container Registry、追加 Environment の Traefik、DNS-01 はこの確定範囲に含めません。配置先が `local` のアプリケーションと管理画面の SSL ホスト名は [ドメインとプロキシ](../03-specifications/domain-and-proxy.md) です。CPU とメモリの上限、Network、Volume、環境変数と Secret、監査ログは、それぞれの詳細仕様です。それら以外を含む全体像は設計案であり、[planning/docker-standalone-swarm-platform-spec.md](../../planning/docker-standalone-swarm-platform-spec.md) にあります。設計案は、このディレクトリの確定資料より優先されません。

この段階で利用者が行うことは、次のとおりです。

1. Linux サーバーへ導入する。
2. 初期管理者でログインする。
3. 必要なら、追加の Docker Environment を登録し、発行された Agent トークンでその Engine を接続する。
4. 公開リポジトリ、ブランチ、方式、パス、ホストポート、コンテナポート、配置先の Environment を指定してアプリケーションを作る。必要なら上限、Volume、環境変数、Secret を付ける。
5. 状態、Health、ログの末尾を確認し、再デプロイ、直前のローカルイメージへの Rollback、停止、または停止後の削除をする。
6. 必要なら、配置先が `local` のアプリケーションと管理画面へ、SSL 用のホスト名を後から追加する。
7. 必要なら、上限、Volume、環境変数、Secret を変え、監査ログを参照する。
8. 必要なら、S3 互換の保存先を設定し、システムまたは Application をバックアップし、同一 Environment へ手動で Restore する。
9. 管理画面で HTTP/HTTPS と SSH の保護状態を確認する。

アクセス URL の HTTP のリンクは、配置先の名前が `local` のときだけです。SSL のホスト名は、保存したときだけリストに足します。

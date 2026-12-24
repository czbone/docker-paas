# 要件

- ステータス: 確定
- 更新日: 2026-12-24

この文書は、現在の確定範囲で満たす要件です。導入手順は [stage-1-install-and-run.md](../stage-1-install-and-run.md)、機能ごとの規則は [03-specifications](../03-specifications)、契約は [04-technical](../04-technical) にあります。

## 導入

- Linux の root で、プレインストーラーのあとにインストーラーを実行して導入できる。
- プレインストーラーは Debian または Ubuntu で、ホストの待受ポート、Docker、基本ツールを確認し、足りないものを整える。対象ポートは `80`、`443`、`8000`、`127.0.0.1:8081` である。他のプロセスが使っているときは停止する。
- 使える Docker Engine と Compose プラグインがあれば、それを使う。
- 無い場合はプレインストーラーが公式の apt リポジトリから導入する。Debian または Ubuntu 以外では停止し、導入手順を表示する。
- デーモンが止まっているだけのときは起動を試みる。
- インストーラーは同じホスト確認を再実行する。Docker または Compose が不足していれば停止し、プレインストーラーの実行を案内する。
- 秘密情報は再実行しても上書きしない。
- PostgreSQL、Control Plane、Agent、管理 UI を起動し、管理画面の URL を表示する。初期パスワードは、その実行で新しく作ったときだけ表示する。

## ログイン

- 初期管理者は一人である。
- メールアドレスとパスワードでログインし、セッションを保持する。
- ログアウトでセッションを破棄する。

## Docker Platform Environment

- インストール先の Docker を、名前 `local`、実行方式 `standalone` の Docker Platform Environment として登録する。
- 利用者は、追加の Docker Platform Environment を登録、参照、削除できる。登録する実行方式は `standalone` である。
- Environment ごとに Agent の接続状態、最終接続時刻、検出した実行方式を持つ。
- ある Environment の未接続や実行方式の不一致は、他の Environment の操作を拒否しない。
- アプリケーションのデプロイ、Rollback、停止は、そのアプリケーションの配置先だけが受け付ける。
- 配置先の Agent の接続が新しく、検出した実行方式が登録と一致し、どちらも `standalone` のときだけ、デプロイ、Rollback、停止を受け付ける。

## アプリケーション

- 公開 GitHub リポジトリの URL、任意のブランチ、方式、パス、ホストポート、コンテナポート、配置先を検証して保存する。方式は `dockerfile` または `compose` である。
- 作成と同時に、選んだ Environment へデプロイする。
- 同じ定義で再デプロイできる。
- 直前に起動できたローカルイメージへ、明示的に Rollback できる。
- コンテナを停止して削除できる。
- 停止が成功したアプリケーションは、記録とローカルイメージを削除できる。Volume は残す。
- 状態、Health、ログの末尾を表示できる。配置先が `local` のときは、HTTP のホストとホストポートを表示できる。
- 配置先が `local` のアプリケーションへ、作成後に SSL 用のホスト名を追加し、削除できる。
- 管理画面の設定で、SSL 用のホスト名を追加し、削除できる。既定の入口は HTTP の 8000 番のままである。
- 任意の CPU 上限とメモリ上限を付け、作成後に変えられる。
- named Volume を付け、作成後に変えられる。停止と記録の削除では Volume を残し、明示したときだけ消す。
- 環境変数と Secret を付け、作成後に変えられる。Secret の値は再表示しない。
- ログインした管理者の変更操作を監査ログに残し、参照できる。
- 同一アプリケーションに待機中または実行中の処理があるあいだは、次のデプロイ、Rollback、停止を受け付けない。
- S3 互換の保存先を設定し、接続テストの成功後に確定できる。
- システムバックアップと Application バックアップを実行し、結果を確認できる。
- 同一 Environment へ、設定、ディレクトリ、Database を選んで手動 Restore できる。
- HTTP/HTTPS、SSH、ホストファイアウォールの保護状態を管理画面で確認できる。

## この範囲に含めないもの

Redis、Container Registry、Build Worker、追加 Environment の Traefik、DNS-01、ワイルドカード証明書、Swarm へのデプロイ、Swarm の Service、Stack、Node、Task の閲覧、1 つのアプリケーションの複数配置、Organization / Project、非公開リポジトリ、Webhook、テンプレート、メトリクス、障害通知、Network と Volume の汎用 CRUD、bind mount、ロール分割、mTLS、Health 異常時の自動 Rollback と外部検査、自動 Restore、別 Environment への Restore。

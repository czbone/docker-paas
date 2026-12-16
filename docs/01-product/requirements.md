# 要件

- ステータス: 確定
- 更新日: 2026-12-16

この文書は、現在の確定範囲で満たす要件です。導入手順は [stage-1-install-and-run.md](../stage-1-install-and-run.md)、機能ごとの規則は [03-specifications](../03-specifications)、契約は [04-technical](../04-technical) にあります。

## 導入

- Linux の root で導入できる。
- 使える Docker Engine と Compose プラグインがあれば、それを使う。
- 無い場合は Debian または Ubuntu に公式の apt リポジトリから導入する。それ以外のディストリビューションでは停止し、導入手順を表示する。
- デーモンが止まっているだけのときは起動を試みる。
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
- アプリケーションのデプロイと停止は `local` だけが受け付ける。追加した Environment は、接続の監視だけを行い、デプロイと停止を実行しない。
- `local` の Agent の接続が新しく、検出した実行方式が登録と一致するときだけ、デプロイと停止を受け付ける。

## アプリケーション

- 公開 GitHub リポジトリの URL、任意のブランチ、Dockerfile のパス、ホストポート、コンテナポートを検証して保存する。
- 作成と同時に、`local` へデプロイする。
- 同じ定義で再デプロイできる。
- コンテナを停止して削除できる。
- 状態、アクセス URL、ログの末尾を表示できる。
- 同一アプリケーションに待機中または実行中の処理があるあいだは、次のデプロイと停止を受け付けない。

## この範囲に含めないもの

Redis、別の Container Registry、Traefik、Swarm へのデプロイ、Swarm の Service、Stack、Node、Task の閲覧、追加 Environment へのアプリケーション配置、Organization / Project、非公開リポジトリ、Webhook、Compose による複数コンテナ、テンプレート、バックアップ、Secret の暗号化保存、監査ログ、ロール分割、mTLS。

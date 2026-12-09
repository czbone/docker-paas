# セキュリティ

- ステータス: 確定
- 更新日: 2026-12-09

この確定範囲の管理画面は HTTP です。セッション Cookie `docker_paas_session` は HttpOnly かつ SameSite=Lax で、Secure 属性は付けません。有効期限は 7 日です。データベースにはトークンの SHA-256 だけを保存します。パスワードは bcrypt で保存します。

初期管理者は一人です。追加の利用者、ロール、監査ログはありません。ログインに失敗しても、存在するメールアドレスかどうかは区別しません。

Agent はインストール時に生成した共有トークンを Bearer token として送ります。Control Plane はそのトークンを比較して Agent API を許可します。通信は Compose 内部の HTTP です。mTLS はこの範囲では行いません。

Docker Socket は Agent だけが使います。信頼できない Dockerfile のビルドは、その Docker ホスト上の高い権限の処理です。管理画面にその注意を表示します。この範囲ではビルドを別ホストへ分離しません。

秘密情報はインストーラが `/data/docker-paas` に作ります。秘密情報ファイルと `.env` は `0600`、ディレクトリは `0700` です。再実行しても既存の秘密情報は上書きしません。

受け付ける Git URL は `https://github.com/<owner>/<repo>` だけです。認証情報、クエリ、GitHub 以外のホストは拒否します。Dockerfile のパスはリポジトリ内の相対パスだけを許し、シンボリックリンクの Dockerfile はビルドしません。

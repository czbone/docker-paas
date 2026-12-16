# セキュリティ

- ステータス: 確定
- 更新日: 2026-12-16

この確定範囲の管理画面は HTTP です。セッション Cookie `docker_paas_session` は HttpOnly かつ SameSite=Lax で、Secure 属性は付けません。有効期限は 7 日です。データベースにはトークンの SHA-256 だけを保存します。パスワードは bcrypt で保存します。

初期管理者は一人です。追加の利用者、ロール、監査ログはありません。ログインに失敗しても、存在するメールアドレスかどうかは区別しません。

Agent の資格情報は Environment ごとに 1 つです。データベースには Bearer token の SHA-256 だけを保存し、平文は保存しません。作成時の応答で一度だけ返し、再表示と再発行はしません。失った場合は、その Environment を削除して登録し直します。通信は HTTP です。mTLS はこの範囲では行いません。

インストール先の資格情報は、インストーラが作る `AGENT_TOKEN` です。これは `local` の Agent だけを認証します。他の Environment のトークンとしては使いません。Control Plane は、`local` の Agent 行が無くハッシュも空のとき、この値のハッシュをその行へ書き込みます。空の `AGENT_TOKEN` は認証を通しません。

追加 Environment のトークンは、登録の成功応答以外の API、画面、ログに出しません。リダイレクトのクエリにも含めません。

Docker Socket は、その Environment の Agent だけが使います。信頼できない Dockerfile のビルドは、`local` の Docker ホスト上の高い権限の処理です。管理画面にその注意を表示します。この範囲ではビルドを別ホストへ分離しません。

秘密情報はインストーラが `/data/docker-paas` に作ります。秘密情報ファイルと `.env` は `0600`、ディレクトリは `0700` です。再実行しても既存の秘密情報は上書きしません。追加 Environment のトークンは、この秘密情報ファイルには書きません。

受け付ける Git URL は `https://github.com/<owner>/<repo>` だけです。認証情報、クエリ、GitHub 以外のホストは拒否します。Dockerfile のパスはリポジトリ内の相対パスだけを許し、シンボリックリンクの Dockerfile はビルドしません。

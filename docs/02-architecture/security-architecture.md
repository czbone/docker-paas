# セキュリティ

- ステータス: 確定
- 更新日: 2026-12-24

管理画面の既定の入口は HTTP の 8000 番です。セッション Cookie `docker_paas_session` は HttpOnly かつ SameSite=Lax で、有効期限は 7 日です。Secure 属性は、管理 UI が HTTPS として受け取ったログインだけに付けます。`:8000` のログインには付けません。`:8000` で受け取った `X-Forwarded-Proto` は、HTTPS の判定に使いません。データベースにはトークンの SHA-256 だけを保存します。パスワードは bcrypt で保存します。

初期管理者は一人です。追加の利用者とロールはありません。変更操作は監査ログに残します。規則は [監査ログ](../03-specifications/audit-log.md) です。ログインに失敗しても、存在するメールアドレスかどうかは区別しません。

Agent の資格情報は Environment ごとに 1 つです。データベースには Bearer token の SHA-256 だけを保存し、平文は保存しません。作成時の応答で一度だけ返し、再表示と再発行はしません。失った場合は、その Environment を削除して登録し直します。インストール先の Agent は Compose 内部の HTTP のままです。Control Plane を新たに公開しません。mTLS はこの範囲では行いません。追加 Environment の Agent は、利用者が用意した経路と Bearer token を使います。このシステムはその経路の TLS を終端しません。

インストール先の資格情報は、インストーラが作る `AGENT_TOKEN` です。これは `local` の Agent だけを認証します。他の Environment のトークンとしては使いません。Control Plane は、`local` の Agent 行が無くハッシュも空のとき、この値のハッシュをその行へ書き込みます。空の `AGENT_TOKEN` は認証を通しません。

追加 Environment のトークンは、登録の成功応答以外の API、画面、ログに出しません。リダイレクトのクエリにも含めません。

Docker Socket は、その Environment の Agent だけが使います。信頼できない Dockerfile と Compose ファイルのビルドは、配置先の Docker ホスト上の高い権限の処理です。管理画面にその注意を表示します。この範囲ではビルドを別ホストへ分離しません。Compose ファイルは、[Compose ランタイム](../03-specifications/compose-runtime.md) が拒否する項目を実行しません。

環境変数は平文で保存します。Secret はインストーラが作る鍵で暗号化して保存します。Secret の値は、作成と更新の入力以外の API、画面、ログ、監査、Job の payload に出しません。規則は [環境変数と Secret](../03-specifications/config-and-secrets.md) です。

秘密情報はインストーラが `/data/docker-paas` に作ります。秘密情報ファイルと `.env` は `0600`、ディレクトリは `0700` です。再実行しても既存の秘密情報は上書きしません。追加 Environment のトークンは、この秘密情報ファイルには書きません。Secret の鍵も再実行では上書きしません。

受け付ける Git URL は `https://github.com/<owner>/<repo>` だけです。認証情報、クエリ、GitHub 以外のホストは拒否します。Dockerfile と Compose ファイルのパスはリポジトリ内の相対パスだけを許し、シンボリックリンクはビルドしません。

## サーバー保護

サーバー全体の異常検知とアクセス遮断には CrowdSec を使用する。

対象は次である。

- Traefik 経由の管理画面
- Traefik 経由の Application
- HTTP/HTTPS の公開入口
- SSH の認証ログ
- ホスト上の公開サービスログ

CrowdSec Agent は Docker コンテナとして動かせる。Traefik の HTTP/HTTPS入口には bouncer を配置する。Traefik は管理画面と Application のルーティングを、CrowdSec は異常なアクセスの検知と遮断判定を担う。

SSH は、ホストの認証ログを読み取る収集設定と、ホストのファイアウォール連携が必要である。CrowdSec コンテナだけでホストのiptables/nftablesを変更しない。ホスト上の bouncer または利用者が用意するファイアウォール連携がIPを隔離する。

Docker SocketはCrowdSecの用途だけに開かない。CrowdSecの対象範囲は、既存のDocker Socket制限、Agent認証、Secret暗号化、入出力検証とは別にする。

誤隔離を避けるため、ホワイトリストと隔離解除手順を運用する。ホストのパケットフィルターで必要なポートだけを許可する。docker-paas はポートの開閉を行わない。

CrowdSecは侵入検知と遮断を補助する基盤であり、Docker、Agent、アプリケーションコード、認証・認可、ファイアウォール設定を個別に不要にしない。

## インストーラーへの組み込み

インストーラーまたはDocker Composeには、CrowdSec AgentとTraefik bouncerを含める。

プレインストーラーはホストの Firewall Bouncer パッケージを入れる。インストーラーはホストの認証ログを読み取り専用でマウントし、ホストFirewall Bouncerまたは利用者が用意するホスト連携を設定できる。

ホストファイアウォール連携に失敗しても、docker-paasの起動自体を失敗させない。管理画面とインストーラー出力でHTTP/HTTPSまたはSSHの保護状態を確認できるようにする。

インストーラー再実行時は、CrowdSec設定、ホワイトリスト、ban解除情報、バックアップ設定を既存のものへ上書きしない。

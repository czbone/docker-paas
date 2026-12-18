# 環境変数と Secret

- ステータス: 確定
- 更新日: 2026-12-18

アプリケーションは、環境変数と Secret を持てる。どちらもコンテナへは環境変数として渡す。作成後の変更は設定変更である。

関連: [アプリケーション](application-management.md)、[セキュリティ](../02-architecture/security-architecture.md)、[設定](../04-technical/configuration.md)

## 名前

環境変数と Secret の名前は、同じ規則である。1〜64 文字。先頭は英字または `_`。以降は英数字と `_`。同じアプリケーションの中で、環境変数と Secret の名前は重ねない。重ねたときは 400 `invalid` である。

値の長さは 4096 までである。空の値は受け付ける。

## 環境変数

環境変数は平文で保存する。詳細画面と詳細 API は、名前と値を返す。一覧は返さなくてよい。

## Secret

Secret は、インストーラが作る鍵で暗号化して保存する。鍵は `/data/docker-paas/secrets/config_key` である。再実行でも上書きしない。Control Plane は `CONFIG_KEY` でその鍵を読む。

Secret の値は、作成と更新の入力以外に出さない。詳細 API と画面は名前だけを返す。一覧、ログ、監査、Job の payload、Job の結果には出さない。再表示はしない。値を変えるときは、新しい値を入力する。空の更新は、今の値を残す。

Agent は、Job の実行に必要な Secret を、その Job 専用の Agent API で受け取る。規則は [Agent 通信](../04-technical/agent-protocol.md) である。

## 渡し方

方式が `dockerfile` のときは、その 1 コンテナへ渡す。方式が `compose` のときは、そのアプリケーションのすべてのサービスへ渡す。Compose ファイルに同じ名前があるときは、このシステムの値で上書きする。

再デプロイ、Rollback、`publish`、`configure` は、その時点で確定している値を使う。

## 変更

値の変更は保存できる。Observed State が `running` でないときは、Job を作らず保存だけする。`running` のときは `configure` Job にする。確定は Job の成功後だけである。規則は [アプリケーション](application-management.md) である。

## 置かないもの

Secret の再表示、構成ファイルの配布、Environment 全体の共有 Secret、鍵の画面からの更新。

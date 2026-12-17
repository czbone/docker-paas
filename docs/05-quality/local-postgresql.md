# ローカル PostgreSQL でのテスト

- ステータス: 確定
- 更新日: 2026-12-17

`internal/store` の統合テストは PostgreSQL を使います。それ以外の `go test ./...` はデータベースなしで実行できます。変数が無いときは、統合テストをスキップして成功扱いにします。

## データベース

このプロジェクト専用の空のデータベースを使います。既存のアプリケーションのデータベースは使いません。テストは未適用のマイグレーションを適用します。一部のテストは、開始時にこのデータベースの `applications` と `users` を削除します。確認用の行はテストの終わりに削除します。

```sql
CREATE DATABASE docker_paas_test;
```

## 接続

`go test` は `.env` を読みません。テストと同じシェルで `DOCKER_PAAS_TEST_DATABASE` を設定します。

```text
postgres://ユーザー:パスワード@127.0.0.1:5432/docker_paas_test?sslmode=disable
```

ホストは `127.0.0.1` にします。PostgreSQL が IPv4 だけで待ち受けているとき、`localhost` は IPv6 の `::1` へ先に接続しようとします。`schema` などの追加パラメータは付けません。

PowerShell では次です。

```powershell
$env:DOCKER_PAAS_TEST_DATABASE = "postgres://ユーザー:パスワード@127.0.0.1:5432/docker_paas_test?sslmode=disable"
go test ./internal/store -count=1 -v
```

成功すると、各テストが `--- PASS` と表示されます。`--- SKIP` のときは変数が空です。データベースが無い、認証に失敗した、というサーバーのエラーは、再試行せずに表示します。

パッケージ全体は次です。

```powershell
go test ./...
```

## このテストが確認すること

ビルド失敗の結果では、Observed State、コンテナ ID、Image Ref を維持します。コンテナ削除後の起動失敗では、Observed State を `missing`、コンテナ ID を空にし、Image Ref と Desired State は維持します。

ほかに、初期管理者とセッション、ホストポートの予約、停止前の削除拒否、Agent 未接続での削除拒否、削除 Job の成功で記録を消すこと、Job の排他と取得、30 分超過の失敗記録、停止の成功時だけ Desired State を変えること、Environment の `connected` / `unknown` / `mode_mismatch` / 未接続、ログとエラーの末尾、マイグレーションの再実行を確認します。Hello の再実行では `local` Environment と Agent の識別子を維持し、登録した実行方式は変えません。取得した Job の payload も確認します。複数の Environment では、接続状態、観測、Job の取得が互いを変えず、Agent トークンの平文を保存しないこと、`local` と使用中の削除を拒否することを確認します。表名 `platform_environments` は作りません。

## この手順に含まれないもの

管理画面の操作、実在の Docker Engine へのデプロイ、インストーラの実行は、このテストでは確認しません。

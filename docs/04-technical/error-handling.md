# エラー処理

- ステータス: 確定
- 更新日: 2026-12-18

利用者へ返す HTTP と `code` は [HTTP API](api-specification.md) です。ここでは、失敗したあとに何が残るかを定めます。

## 受付で拒否するとき

検証エラー、ポート競合、Agent 未接続、実行方式の不一致、実行中の Job、戻すイメージが無いときでは、新しい Deployment と Job を作りません。既存の Desired State、Observed State、コンテナは変わりません。設定変更と Volume の削除も同じです。

## デプロイの実行

| 失敗 | コンテナ | アプリケーションに残すもの |
|---|---|---|
| 実行直前の実行方式が `standalone` でない、または Docker 情報を読めない | 削除しない。clone もしない | 状態とコンテナ ID と Image Ref はそのまま。ログ末尾は失敗内容で更新してよい |
| clone、サイズ超過、Dockerfile、Compose ファイル、ビルド、Pull | 削除しない | 状態とコンテナ ID と Image Ref はそのまま。ログ末尾は失敗内容で更新してよい |
| 所有確認の不一致、削除 API の失敗 | 削除しない | 状態とコンテナ ID と Image Ref はそのまま |
| 削除の成功後、起動に失敗 | 戻さない | Observed State は `missing`、コンテナ ID は空。Image Ref は最後に起動できた値。Desired State は変えない |
| 起動後のログ取得の失敗 | 起動したコンテナを残す | デプロイは成功。ログはビルドログでよい |

Rollback で対象イメージが無いとき、および削除に失敗したときは、コンテナを残します。削除に成功したあとの起動失敗は、上の表と同じです。方式が `compose` のときは、公開するサービスを含むそのアプリケーションのコンテナを戻しません。Health の値は、この失敗記録では変えません。

所有確認と削除、起動の規則は [Standalone ランタイム](../03-specifications/standalone-runtime.md) と [Compose ランタイム](../03-specifications/compose-runtime.md) です。

## SSL ホスト名

アプリケーションのホスト名を、Observed State が `running` のときに追加または削除する処理は `publish` です。イメージが Engine に無いときはコンテナを削除せず、ホスト名のリストも変えません。削除したあとに起動へ失敗したときは、Observed State を `missing`、コンテナ ID を空にし、リストは操作前のままに戻します。証明書の発行失敗では、この Job の結果もリストも変えません。

管理画面のホスト名は、データベースのリストと Traefik のファイル設定の両方が更新できたときだけ確定します。ファイルの書き込みに失敗したときはリストを変えません。リストの確定に失敗したときは、ファイルを操作前の内容へ戻します。

## 設定変更

稼働中の上限、Volume、環境変数、Secret の変更は `configure` です。イメージが Engine に無いときはコンテナを削除せず、設定も変えません。削除したあとに起動へ失敗したときは、Observed State を `missing`、コンテナ ID を空にし、設定は操作前のままに戻します。以前のコンテナは戻しません。

## Volume の削除

所有確認に失敗した Volume は消しません。Job が失敗したときは、行を残します。成功したときだけ行を消します。アプリケーションの記録、コンテナ、他の Volume は変えません。

## 停止の実行

所有確認を満たすコンテナを削除できれば成功です。存在しなくても成功です。成功すると Desired State は `stopped`、Observed State は `missing`、コンテナ ID は空です。削除を拒否または失敗したときは、状態を変えません。Volume は消しません。

アプリケーションの記録の削除は、この停止の成功後だけです。Agent がローカルイメージを消せたときだけ行を消します。イメージが無いときは成功です。消せないとき、および条件を満たさないときは行を残します。Volume の行は、記録の削除が成功しても残します。

## 観測

未知の Docker 状態は `exited` にせず `unknown` です。対応表は [Standalone ランタイム](../03-specifications/standalone-runtime.md) です。実行中の Job があるアプリケーションは、Heartbeat の「一覧に無い」では `missing` にしません。Heartbeat が更新するのは、その Agent の Environment に紐づくアプリケーションの Observed State と `health_status` だけです。他の Environment の Observed State と `health_status` は変えません。方式が `compose` のときは、公開するサービスのコンテナを使います。

Environment の登録に失敗したときは、Environment と Agent の行を残しません。削除を拒否したときは、行も Docker 上のリソースも消しません。削除に成功したときは、このシステムの行だけを消します。

## 内部エラー

想定していない失敗は 500 `error` です。詳細はログに残し、応答本文には載せません。Secret の値はログに載せません。

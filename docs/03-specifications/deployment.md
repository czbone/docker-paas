# デプロイ

- ステータス: 確定
- 更新日: 2026-12-18

デプロイ、Rollback、停止、SSL ホスト名の付け替え、設定変更、Volume の削除は Job です。受付条件、排他、30 分の失敗記録は [Job](../04-technical/job-system.md) です。配置先は [Deployment Target](deployment-target.md) です。ホスト名のリストと `publish` の結果は [ドメインとプロキシ](domain-and-proxy.md) です。設定変更は [アプリケーション](application-management.md) です。

## 作成と再デプロイ

作成は Application、Deployment、`deploy` Job を一つの処理で記録します。再デプロイは、保存済みの定義を複製した Deployment と `deploy` Job を記録します。フォームは詳細画面へ移動します。JSON は `202` と、アプリケーション、Deployment、Job を返します。作成の JSON 成功は `201` です。

Agent は実行直前に Docker 情報を読み、検出結果が `standalone` のときだけ次へ進みます。それ以外、または Docker 情報を読めないときは、clone の前に失敗します。この失敗が残す状態は、ビルド前の失敗と同じです。規則は [Runtime Adapter](runtime-adapter.md) です。

配置先が `local` のとき、公開するコンテナはネットワーク `docker-paas` に入れ、その時点の SSL ホスト名の Traefik ラベルを付けます。方式が `compose` の規則は [Compose ランタイム](compose-runtime.md) です。起動するコンテナには、その時点で確定している上限、Volume、環境変数、Secret を付けます。

方式が `dockerfile` のとき、Agent は次の順で実行します。

1. リポジトリを取得する。
2. Dockerfile を確認する。
3. イメージをビルドする。
4. 所有確認に成功した既存コンテナを削除する。
5. 新しいコンテナを起動する。

方式が `compose` のときは、Dockerfile の確認の代わりに Compose ファイルを検証し、必要なイメージをビルドまたは Pull してから、既存コンテナを削除して起動します。

ビルドまたは Pull に失敗したときは、稼働中のコンテナを残します。ビルドに成功したあと起動に失敗すると、削除したコンテナは戻しません。方式が `compose` のときは、公開するサービスを含むそのアプリケーションのコンテナを戻しません。

## 結果が残す状態

| 結果 | Desired State | Observed State | コンテナ ID | Image Ref | ログ |
|---|---|---|---|---|---|
| デプロイ成功 | `running` | `running` | 新しい ID | 起動したイメージ | コンテナログ。空ならビルドログ |
| ビルド前の失敗、または削除の失敗 | 変えない | 変えない | 変えない | 変えない | 失敗内容があれば末尾を更新する |
| 削除に成功したあとの起動失敗 | 変えない | `missing` | 空 | 最後に起動できた値のまま | 失敗内容で更新する |
| 停止成功 | `stopped` | `missing` | 空 | 変えない | 報告があれば更新する |
| 停止失敗 | 変えない | 変えない | 変えない | 変えない | 変えない |

Image Ref は、起動できたデプロイだけが更新します。削除後に起動できなかったイメージへは置き換えません。方式が `compose` の Image Ref は、公開するサービスのローカルタグです。組の全体は Deployment が持ちます。コンテナ ID は、公開するサービスのコンテナです。

Agent は、削除成功後の起動失敗のときだけ、Job 結果の `observed_status` に `missing` を載せます。それ以外の失敗では `observed_status` を空にします。Control Plane は、`deploy`、`rollback`、`publish`、`configure` が失敗し、かつ `observed_status` が `missing` のときだけ、Observed State とコンテナ ID をそのように更新します。

## Rollback

Rollback は、成功した Deployment のうち、アプリケーションの現在の `image_ref` と異なり、最も新しいローカルタグを対象にします。方式が `compose` のときは、その Deployment のイメージの組です。`image_ref` が空の成功は対象にしません。対象が無いときは Deployment と Job を作らず、409 `nothing_to_rollback` です。

受付はデプロイと同じです。JSON は `202` と、アプリケーション、Deployment、Job を返します。フォームは詳細画面へ移動します。Deployment の `action` は `rollback` です。要求の時点で Desired State は `running` になります。

Agent は clone もビルドもしません。対象イメージが配置先の Engine に無いときは、コンテナを削除せずに失敗します。この失敗はビルド前の失敗と同じ状態を残します。イメージがあるときは、所有確認に成功した既存コンテナを削除し、そのイメージで起動します。方式が `compose` のときは、組のすべてがあることを確認してから削除します。

| 結果 | Desired State | Observed State | コンテナ ID | Image Ref |
|---|---|---|---|---|
| 成功 | `running` | `running` | 新しい ID | 戻したイメージ |
| イメージが無い、または削除の失敗 | 変えない。要求で `running` にした値は戻さない | 変えない | 変えない | 変えない |
| 削除に成功したあとの起動失敗 | 変えない | `missing` | 空 | 最後に起動できた値のまま |

`unhealthy` を理由に Rollback を自動では始めません。

## 停止

停止はコンテナを削除します。方式が `compose` のときは、そのアプリケーションのコンテナをすべて削除します。存在しなければ成功です。所有確認に失敗したコンテナは削除しません。JSON は `202` と Job を返します。フォームは詳細画面へ移動します。Volume は消しません。

## Deployment の状態

状態は `queued`、`running`、`succeeded`、`failed` です。`action` は `deploy` または `rollback` です。再デプロイと作成の `action` は `deploy` です。Job の取得で `running`、結果の報告で `succeeded` または `failed` になります。30 分を超えた実行中 Job は、対応する Deployment も `failed` にし、エラーは「処理が時間内に完了しませんでした」です。

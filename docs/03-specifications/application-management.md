# アプリケーション

- ステータス: 確定
- 更新日: 2026-12-18

配置先は [Deployment Target](deployment-target.md) です。再デプロイと Rollback は保存済みの定義と配置先を使い、リポジトリ、ブランチ、方式、パス、両ポート、配置先、公開するサービス名の変更は受け付けません。SSL ホスト名の追加と削除は [ドメインとプロキシ](domain-and-proxy.md) です。上限、Volume、環境変数、Secret は作成後に変えられます。

## 入力

作成時に受け付ける値です。

| 項目 | 規則 |
|---|---|
| 名前 | 1〜64 文字。文字、数字、空白、`.`、`_`、`-`。前後の空白を除いた名前は、アプリケーション全体で一意 |
| リポジトリ | `https://github.com/<owner>/<repo>`。末尾の `.git` と `/` は同じリポジトリとして正規化する |
| ブランチ | 空ならリモートの既定ブランチ。指定するときは英数字と `.` `_` `/` `-`。長さは 128 まで。`..`、`//`、先頭の `-` と `/`、末尾の `/` は拒否する |
| 方式 | `dockerfile` または `compose`。空なら `dockerfile`。作成後は変えない |
| Dockerfile | 方式が `dockerfile` のとき使う。空なら `Dockerfile`。リポジトリ内の相対パス。長さは 200 まで。絶対パス、`..`、バックスラッシュ、`//` は拒否する |
| Compose ファイル | 方式が `compose` のとき使う。規則は [Compose ランタイム](compose-runtime.md) |
| 公開するサービス | 方式が `compose` のとき必要。規則は [Compose ランタイム](compose-runtime.md) |
| ホストポート | 1〜65535。`8000` は拒否する。配置先が `local` のときは `80` と `443` も拒否する。アプリケーションごとに一つを予約し、停止しても同じ Environment の他のアプリケーションへは譲らない。一意の範囲は同じ Environment である |
| コンテナポート | 1〜65535 |
| `environment_id` | 配置先の Environment。規則は [Deployment Target](deployment-target.md) |
| CPU 上限、メモリ上限 | 任意。規則は [リソース制限](resource-limits.md) |
| Volume | 任意。規則は [Volume](storage.md) |
| 環境変数、Secret | 任意。規則は [環境変数と Secret](config-and-secrets.md) |

GitHub 以外のホスト、`www`、認証情報、クエリ、フラグメントは拒否します。owner と repo は 1〜100 文字で、英数字と `.` `_` `-` だけです。先頭と末尾の `.` と `-` は拒否します。

方式が `dockerfile` のとき、シンボリックリンクの Dockerfile、通常ファイルでない Dockerfile、リポジトリの外を指すパスはビルドしません。ビルドコンテキストは、その Dockerfile があるディレクトリです。`COPY` と `ADD` はそのディレクトリからの相対パスです。方式が `compose` の検証は [Compose ランタイム](compose-runtime.md) です。

## 出力

一覧はログ本文を除きます。詳細はアプリケーション、デプロイ履歴、Job、戻す対象の `rollback_image_ref` を返します。戻すイメージが無いときは空です。ログ API は保存している末尾を返します。末尾は 16000 文字までです。

アプリケーションは `environment_id`、`runtime`、`health_status`、保存した SSL ホスト名の配列、確定している上限、Volume、環境変数を返します。Secret は名前だけを返します。HTTP のアクセス URL は [Deployment Target](deployment-target.md) です。Control Plane はその URL を組み立てません。方式が `compose` の詳細は、補足として他のサービスの状態を返してよいです。

## 状態

Desired State は、作成、再デプロイ、Rollback の要求で `running`、停止の成功で `stopped` です。Observed State の意味と遷移は [デプロイ](deployment.md) です。`health_status` の初期値は `none` です。

作成に成功すると Desired State は `running`、Observed State は未観測の `unknown` から始まります。成功したデプロイまたは Rollback が Observed State を `running` にします。作成したアプリケーションは、入力の `environment_id` に紐づきます。

## 設定変更

上限、Volume、環境変数、Secret は、アプリ詳細から変えられます。リポジトリ、ブランチ、方式、パス、両ポート、配置先、公開するサービス名は変えません。

Observed State が `running` でないとき、または `image_ref` が空のときは、Job を作らず保存だけします。JSON は 200 と、確定した設定を返します。次のデプロイ、Rollback、`publish`、`configure` で、その時点の値を使います。

Observed State が `running` のときは `configure` Job にします。JSON は 202 と Job を返します。フォームは詳細へ移動します。Agent は clone もビルドもしません。削除の前に、現在のイメージがその Engine にあることを確認します。方式が `compose` のときは、そのアプリケーションの組を確認します。無いときはコンテナを削除せず失敗し、`observed_status` は空です。あるときは所有確認のあと削除し、同じイメージ、同じポート、変更後の上限、Volume、環境変数、Secret で作り直します。

確定は、この Job の成功後だけです。成功するまでは操作前の値のままです。イメージが無い失敗では、値もコンテナも操作前のままです。削除したあとに起動へ失敗したときは、Observed State を `missing`、コンテナ ID を空にし、値は操作前のままに戻します。以前のコンテナは戻しません。Image Ref は変えません。

待機中または実行中の Job があるあいだは、409 `job_active` で拒否します。対象 Environment が `fresh` でなく、かつ Observed State が `running` のときは 409 `agent_offline` です。`fresh` でも実行方式の受付条件を満たさないときは 409 `mode_mismatch` です。判定はデプロイと同じです。

## 権限

作成、参照、再デプロイ、Rollback、停止、削除、ログ参照、SSL ホスト名の追加と削除、設定変更、Volume の明示削除、監査ログの参照、バックアップ設定、手動バックアップ、Restore は、ログインした管理者が行います。未ログインは 401 です。

## エラー

| 条件 | HTTP | code |
|---|---|---|
| 名前、リポジトリ、ブランチ、Dockerfile、ポートが不正 | 400 | `invalid_name`、`invalid_repo`、`invalid_branch`、`invalid_dockerfile`、`invalid_port` |
| 方式、Compose ファイル、公開するサービス、上限、Volume、環境変数、Secret が不正 | 400 | `invalid` |
| 同じ名前のアプリケーションがある | 409 | `application_name_in_use` |
| ホストポートが同じ Environment の他のアプリケーションに予約済み | 409 | `port_in_use` |
| `environment_id` が空または UUID でない | 400 | `invalid` |
| 配置先が無い、またはアプリケーションが無い | 404 | `not_found` |
| 戻すイメージが無い | 409 | `nothing_to_rollback` |
| Agent 未接続、実行方式の不一致、実行中の Job | 409 | [Environment](docker-environment.md) と [Job](../04-technical/job-system.md) |
| 停止が成功していない、または Observed State が `running` | 409 | `not_stopped` |

アプリケーション作成でエラーになったとき、フォーム送信の入力は作成画面へ戻して再表示します。Secret の値は再表示しません。

作成は、同時更新を直列化するロックを取ったあと、行を挿入する前に既存のアプリケーションを読みます。同じ名前があれば `application_name_in_use` です。同じ Environment の同じホストポートがあれば `port_in_use` です。両方に当たるときは、名前の方を返します。データベースの一意制約は残します。API は、その制約違反を拒否理由にしません。

## 削除

削除は、このシステムからの登録解除です。停止が成功し、Desired State が `stopped` で、Observed State が `running` でなく、待機中または実行中の Job が無く、配置先がデプロイを受け付けるときだけ受け付けます。受け付けると `delete` の Job を作ります。Agent は、そのアプリケーションのローカルタグを消します。方式が `dockerfile` のタグは `docker-paas/app-<application-id>:<deployment-id>` です。方式が `compose` のタグは [Compose ランタイム](compose-runtime.md) です。タグが無いときは成功です。使用中で消せないときは Job を失敗にし、行を残します。Job が成功すると、アプリケーション、配置、Deployment、Job、SSL ホスト名、環境変数、Secret の行を消します。Volume の行は残します。名前とホストポートは再び使えます。削除の処理はコンテナを停止しません。停止そのものは [デプロイ](deployment.md) です。Volume の明示削除は [Volume](storage.md) です。

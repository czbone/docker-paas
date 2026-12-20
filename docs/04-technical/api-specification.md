# HTTP API

- ステータス: 確定
- 更新日: 2026-12-20

ブラウザは管理 UI の `/api/v1` を呼びます。管理 UI が Control Plane へ中継します。リクエストと応答のスキーマは [openapi.yaml](../openapi.yaml) です。

JSON の本文は 1 MiB までです。未知のフィールドは拒否し、400 `invalid` を返します。エラー JSON は `error` と `code` です。フォームのときは、同じ `code` をクエリにして指定の画面へ 303 で移動します。

## 利用者

セッションが必要な操作は、Cookie `docker_paas_session` です。無い、または期限切れなら 401 です。

| 操作 | メソッドとパス | 成功 |
|---|---|---|
| ログイン | `POST /api/v1/login` | JSON は 200 と利用者。フォームは 303 で `/apps` |
| ログアウト | `POST /api/v1/logout` | JSON は 204。フォームは 303 で `/login` |
| 自分 | `GET /api/v1/me` | 200 と利用者 |
| Docker Platform Environment 一覧（互換名） | `GET /api/v1/docker-environments` | 200 と配列 |
| Docker Platform Environment 一覧 | `GET /api/v1/platform-environments` | 200 と配列。互換 API と同じ要素 |
| Docker Platform Environment の登録 | `POST /api/v1/platform-environments` | JSON は 201 と Environment、一度だけの `agent_token`。本文は `name` だけ |
| Docker Platform Environment の詳細 | `GET /api/v1/platform-environments/{id}` | 200。トークンは返さない |
| Docker Platform Environment の削除 | `DELETE /api/v1/platform-environments/{id}` | JSON は 204 |
| 同じ削除のフォーム | `POST /api/v1/platform-environments/{id}/delete` | 303 で `/environments` |
| アプリ一覧 | `GET /api/v1/applications` | 200。ログ本文は空 |
| 作成 | `POST /api/v1/applications` | JSON は 201 と `DeployResponse`。フォームは詳細へ 303 |
| 詳細 | `GET /api/v1/applications/{id}` | 200。アプリ、直近の Deployment、直近 20 件の Job、`rollback_image_ref`、`hostnames`、上限、Volume、環境変数、Secret の名前 |
| 再デプロイ | `POST /api/v1/applications/{id}/deployments` | JSON は 202 と `DeployResponse`。フォームは詳細へ 303 |
| Rollback | `POST /api/v1/applications/{id}/rollback` | JSON は 202 と `DeployResponse`。フォームは詳細へ 303 |
| 停止 | `POST /api/v1/applications/{id}/stop` | JSON は 202 と `StopResponse`（`job`）。フォームは詳細へ 303 |
| 削除 | `DELETE /api/v1/applications/{id}` | JSON は 202 と `job` |
| 同じ削除のフォーム | `POST /api/v1/applications/{id}/delete` | 303 で詳細 |
| ログ | `GET /api/v1/applications/{id}/logs` | 200 |
| SSL ホスト名の追加 | `POST /api/v1/applications/{id}/hostnames` | 稼働中の JSON は 202 と Job。それ以外の JSON は 200 とホスト名の配列。フォームは詳細へ 303。本文は `hostname` |
| SSL ホスト名の削除 | `DELETE /api/v1/applications/{id}/hostnames/{hostname}` | 稼働中は 202 と Job。それ以外は 200 とホスト名の配列 |
| 同じ削除のフォーム | `POST /api/v1/applications/{id}/hostnames/{hostname}/delete` | 303 で詳細 |
| 設定変更 | `PUT /api/v1/applications/{id}/config` | 稼働中の JSON は 202 と Job。それ以外の JSON は 200 と確定した設定。フォームは詳細へ 303 |
| Volume 一覧 | `GET /api/v1/volumes` | 200 と配列。アプリケーション削除後に残った Volume を含む |
| Volume の削除 | `DELETE /api/v1/volumes/{id}` | JSON は 202 と Job |
| 同じ削除のフォーム | `POST /api/v1/volumes/{id}/delete` | 303。アプリケーションが残っていれば詳細、無ければ Volume 一覧 |
| 監査ログ | `GET /api/v1/audit-logs` | 200 と新しい順の配列。最大 100 件 |
| 管理画面の SSL ホスト名一覧 | `GET /api/v1/admin-hostnames` | 200 と配列 |
| 管理画面の SSL ホスト名の追加 | `POST /api/v1/admin-hostnames` | JSON は 201 と配列。本文は `hostname`。フォームは設定へ 303 |
| 管理画面の SSL ホスト名の削除 | `DELETE /api/v1/admin-hostnames/{hostname}` | JSON は 204 |
| 同じ削除のフォーム | `POST /api/v1/admin-hostnames/{hostname}/delete` | 303 で設定 |
| Deployment | `GET /api/v1/deployments/{id}` | 200 |
| バックアップ保存先 | `GET /api/v1/backup-destination` | 200。認証情報と Restic パスワードは含めない |
| バックアップ保存先の下書き | `PUT /api/v1/backup-destination` | JSON は 200。接続テスト前の下書き。フォームは設定へ 303 |
| バックアップ保存先の接続テスト | `POST /api/v1/backup-destination/test` | 成功は 200 と確定した保存先。失敗は設定を確定しない |
| システムバックアップの開始 | `POST /api/v1/system-backups` | JSON は 202 と Job |
| バックアップ結果一覧 | `GET /api/v1/backups` | 200 と新しい順の配列 |
| Application のバックアップ設定 | `GET /api/v1/applications/{id}/backup-settings` | 200 |
| Application のバックアップ設定の保存 | `PUT /api/v1/applications/{id}/backup-settings` | JSON は 200。フォームは詳細へ 303 |
| Application バックアップの開始 | `POST /api/v1/applications/{id}/backups` | JSON は 202 と Job |
| Application のスナップショット | `GET /api/v1/applications/{id}/snapshots` | 200 と配列 |
| Restore の確認内容 | `POST /api/v1/applications/{id}/restore-preview` | 200 と対象、上書き範囲、再起動方針 |
| Restore の開始 | `POST /api/v1/applications/{id}/restores` | JSON は 202 と Job。`confirm` が真のときだけ受け付ける |
| 保護状態 | `GET /api/v1/protection` | 200 と HTTP/HTTPS、SSH、ホストファイアウォールの状態 |

`GET /api/v1/docker-environments` は、`GET /api/v1/platform-environments` と同じ一覧です。このパスは維持し、削除予定にはしません。各要素は `capabilities.deploy` と `capabilities.stop` を含みます。どちらも真なのは、`fresh` であり、`status` が `connected` であり、登録した実行方式と検出結果がどちらも `standalone` のときだけです。判定は [Runtime Adapter](../03-specifications/runtime-adapter.md) です。

登録の JSON 成功は 201 です。応答の `agent_token` はこのときだけ含めます。詳細と一覧には含めません。フォームから登録する場合、管理 UI がこの JSON を受け、トークンをクエリに載せずに一度だけ表示します。名前の規則と削除の拒否は [Docker Environment](../03-specifications/docker-environment.md) です。

作成、Rollback、ログイン、SSL ホスト名の追加、管理画面の SSL ホスト名の追加、設定変更は JSON と `application/x-www-form-urlencoded` を受けます。Environment の登録は JSON だけを受けます。作成の本文には `environment_id` が必要です。ホスト名の規則は [ドメインとプロキシ](../03-specifications/domain-and-proxy.md) です。設定変更の規則は [アプリケーション](../03-specifications/application-management.md) です。詳細と設定の応答に Secret の値は含めません。

## Agent

`Authorization: Bearer <token>` が必要です。失敗は 401 `unauthorized` です。

| 操作 | メソッドとパス | 成功 |
|---|---|---|
| Hello | `POST /api/v1/agent/hello` | 200 と Environment |
| Heartbeat | `POST /api/v1/agent/heartbeat` | 204 |
| Job 取得 | `GET /api/v1/agent/jobs` | 200 と Job。無ければ 204 |
| 実行用の設定 | `GET /api/v1/agent/jobs/{id}/runtime-config` | 200 と環境変数、Secret、上限、Volume。その Job の Environment の Agent だけ |
| バックアップ実行用の設定 | `GET /api/v1/agent/jobs/{id}/backup-config` | 200 と保存先の認証情報、対象、方式。`backup` と `restore` の実行中だけ |
| 結果 | `POST /api/v1/agent/jobs/{id}/result` | 204。完了済みの再報告も 204 |

結果の `status` は `succeeded` または `failed` です。`observed_status` は、`deploy`、`rollback`、`publish`、`configure` が削除済みで未起動の失敗のとき `missing` です。省略または空のときは、アプリケーションの Observed State を変えません。`publish` の成功のときだけ、ホスト名のリストを payload の内容で確定します。`configure` の成功のときだけ、設定を payload の内容で確定します。`volume_delete` の成功のときだけ、Volume の行を消します。`backup` と `restore` の結果には、Restic スナップショット識別子、警告、Restore の段階を含められます。Secret の値、S3 認証情報、Restic パスワードは含めません。

## 共通の拒否

| code | HTTP | 意味 |
|---|---|---|
| `credentials` | 401 | メールアドレスまたはパスワードが違う |
| `agent_offline` | 409 | 対象 Environment が `fresh` でない |
| `mode_mismatch` | 409 | 対象 Environment が `fresh` だが、`status` が `connected` でない、登録した実行方式が `standalone` でない、または検出結果が `standalone` でない |
| `nothing_to_rollback` | 409 | 現在の Image Ref と異なる、成功したローカルタグが無い |
| `name_in_use` | 409 | Environment の名前が使用されている |
| `application_name_in_use` | 409 | アプリケーションの名前が使用されている |
| `environment_protected` | 409 | 名前 `local` は削除できない |
| `environment_in_use` | 409 | アプリケーション、Job、または Volume の行が残っている Environment は削除できない |
| `port_in_use` | 409 | 同じ Environment でホストポートが使用されている |
| `hostname_in_use` | 409 | 同じホスト名がアプリケーションまたは管理画面にある |
| `job_active` | 409 | 実行中の処理が終わるまで待つ |
| `not_stopped` | 409 | アプリケーションは停止が成功するまで削除できない。Volume の削除も、アプリケーションが残っているときは停止が成功するまで受け付けない |
| `not_found` | 404 | 見つからない |
| `invalid` | 400 | 形式が不正 |
| `invalid_name` など | 400 | [アプリケーション](../03-specifications/application-management.md) の入力 |

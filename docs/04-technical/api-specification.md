# HTTP API

- ステータス: 確定
- 更新日: 2026-12-15

ブラウザは管理 UI の `/api/v1` を呼びます。管理 UI が Control Plane へ中継します。リクエストと応答のスキーマは [openapi.yaml](../openapi.yaml) です。

JSON の本文は 1 MiB までです。未知のフィールドは拒否し、400 `invalid` を返します。エラー JSON は `error` と `code` です。フォームのときは、同じ `code` をクエリにして指定の画面へ 303 で移動します。

## 利用者

セッションが必要な操作は、Cookie `docker_paas_session` です。無い、または期限切れなら 401 です。

| 操作 | メソッドとパス | 成功 |
|---|---|---|
| ログイン | `POST /api/v1/login` | JSON は 200 と利用者。フォームは 303 で `/apps` |
| ログアウト | `POST /api/v1/logout` | JSON は 204。フォームは 303 で `/login` |
| 自分 | `GET /api/v1/me` | 200 と利用者 |
| Docker Platform Environment 一覧（Stage 1互換名） | `GET /api/v1/docker-environments` | 200 と配列 |
| アプリ一覧 | `GET /api/v1/applications` | 200。ログ本文は空 |
| 作成 | `POST /api/v1/applications` | JSON は 201 と `DeployResponse`。フォームは詳細へ 303 |
| 詳細 | `GET /api/v1/applications/{id}` | 200。アプリ、直近の Deployment、直近 20 件の Job |
| 再デプロイ | `POST /api/v1/applications/{id}/deployments` | JSON は 202 と `DeployResponse`。フォームは詳細へ 303 |
| 停止 | `POST /api/v1/applications/{id}/stop` | JSON は 202 と `StopResponse`（`job`）。フォームは詳細へ 303 |
| ログ | `GET /api/v1/applications/{id}/logs` | 200 |
| Deployment | `GET /api/v1/deployments/{id}` | 200 |

`GET /api/v1/docker-environments` が、この範囲の Environment API です。このパスは維持し、削除予定にはしません。`/api/v1/platform-environments` は追加しません。各要素は `capabilities.deploy` と `capabilities.stop` を含みます。どちらも真なのは、`fresh` であり、`status` が `connected` であり、登録した実行方式と検出結果がどちらも `standalone` のときだけです。判定は [Runtime Adapter](../03-specifications/runtime-adapter.md) です。

作成とログインは JSON と `application/x-www-form-urlencoded` を受けます。

## Agent

`Authorization: Bearer <token>` が必要です。失敗は 401 `unauthorized` です。

| 操作 | メソッドとパス | 成功 |
|---|---|---|
| Hello | `POST /api/v1/agent/hello` | 200 と Environment |
| Heartbeat | `POST /api/v1/agent/heartbeat` | 204 |
| Job 取得 | `GET /api/v1/agent/jobs` | 200 と Job。無ければ 204 |
| 結果 | `POST /api/v1/agent/jobs/{id}/result` | 204。完了済みの再報告も 204 |

結果の `status` は `succeeded` または `failed` です。`observed_status` は、削除済みで未起動の失敗のとき `missing` です。省略または空のときは、アプリケーションの Observed State を変えません。

## 共通の拒否

| code | HTTP | 意味 |
|---|---|---|
| `credentials` | 401 | メールアドレスまたはパスワードが違う |
| `agent_offline` | 409 | Environment の行が無い、または `fresh` でない |
| `mode_mismatch` | 409 | `fresh` だが、`status` が `connected` でない、登録した実行方式が `standalone` でない、または検出結果が `standalone` でない |
| `port_in_use` | 409 | ホストポートが使用されている |
| `job_active` | 409 | 実行中の処理が終わるまで待つ |
| `not_found` | 404 | 見つからない |
| `invalid` | 400 | 形式が不正 |
| `invalid_name` など | 400 | [アプリケーション](../03-specifications/application-management.md) の入力 |

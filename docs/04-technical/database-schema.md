# データベース

- ステータス: 確定
- 更新日: 2026-12-16

スキーマの正本は [db/migrations/001_init.sql](../../db/migrations/001_init.sql) と [db/migrations/002_environment_scope.sql](../../db/migrations/002_environment_scope.sql) です。Control Plane は起動時に、未適用の SQL をファイル名順に適用します。

## 表

| 表 | 内容 |
|---|---|
| `users` | 管理者。メールは一意。パスワードは bcrypt |
| `sessions` | `id` はセッショントークンの SHA-256。利用者の削除で消える。期限は `expires_at` |
| `docker_environments` | Docker Platform Environment。名前は一意。実行方式は `standalone` または `swarm` |
| `agents` | Environment に 1 件。Environment の削除で消える。`token_hash` は Bearer token の SHA-256。NULL は未設定。非 NULL は一意 |
| `applications` | 定義、Desired State、Observed State、コンテナ ID、Image Ref、ログ末尾、所属 Environment。ホストポートは全体で一意で、1〜65535 |
| `deployments` | デプロイの要求と結果。状態は `queued`、`running`、`succeeded`、`failed` |
| `jobs` | Agent が取得する処理。種類は `deploy` または `stop`。状態は Deployment と同じ 4 つ。所属 Environment を持つ。`payload` と `result` は JSON |

`docker_environments` と `agents` が、この範囲の正本の表名です。`platform_environments` への改名はしません。`docker_environments` は共通管理モデル上の Docker Platform Environment に相当する名前です。この範囲では Organization、Project、Application Environment、Deployment Target は実装しません。

`applications.environment_id` と `jobs.environment_id` は `docker_environments` を参照し、削除は `RESTRICT` です。Job の Environment は、作成時のアプリケーションの Environment と同じです。既存のアプリケーションと Job は、名前 `local` の Environment に紐づけます。アプリケーションがあるのに `local` が無いときは、`002` の適用を失敗させます。

`agents.environment_id` は一意です。1 Environment に Agent は 1 件です。

この範囲の `002` は列と制約の追加です。名前 `local` 以外の Environment が無いとき、次の逆 SQL で `002` の適用前へ戻せます。適用器は前進だけなので、この SQL は起動時に実行しません。実行したあとは `schema_migrations` から `002_environment_scope.sql` を削除します。

```sql
ALTER TABLE jobs DROP CONSTRAINT jobs_environment_id_fkey;
DROP INDEX jobs_environment_status_created;
ALTER TABLE jobs DROP COLUMN environment_id;
ALTER TABLE applications DROP CONSTRAINT applications_environment_id_fkey;
ALTER TABLE applications DROP COLUMN environment_id;
DROP INDEX agents_environment_id_key;
DROP INDEX agents_token_hash_key;
ALTER TABLE agents DROP COLUMN token_hash;
```

名前 `local` 以外の Environment があるときは、この逆 SQL を使わず、PostgreSQL のボリュームを `002` 適用前の状態へ復元します。

Desired State は `running` または `stopped` です。Observed State にデータベース制約はありません。仕様上の値は `running`、`exited`、`missing`、`unknown` です。未観測の初期値は `unknown` です。

## 索引と削除

- `deployments (application_id, created_at DESC)`
- `jobs (status, created_at)`
- `jobs (environment_id, status, created_at)`
- アプリケーションを削除すると、その Deployment と Job も削除されます。この確定範囲に、利用者によるアプリケーション削除はありません。
- Environment を削除すると Agent も削除されます。アプリケーションまたは Job が残る Environment は、API が削除を拒否します。外部キーも `RESTRICT` です。

## このスキーマがまだ持たないもの

Secret の暗号文、監査ログ、Deployment Target、Swarm の Node や Service の表。追加 Environment へのアプリケーション配置は、それを実装するフェーズの確定仕様で定義してから行います。

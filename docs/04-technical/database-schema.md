# データベース

- ステータス: 確定
- 更新日: 2026-12-20

スキーマの正本は [db/migrations/001_init.sql](../../db/migrations/001_init.sql)、[db/migrations/002_environment_scope.sql](../../db/migrations/002_environment_scope.sql)、[db/migrations/003_deployment_target.sql](../../db/migrations/003_deployment_target.sql)、[db/migrations/004_application_name.sql](../../db/migrations/004_application_name.sql)、[db/migrations/005_delete_job.sql](../../db/migrations/005_delete_job.sql)、[db/migrations/006_hostnames.sql](../../db/migrations/006_hostnames.sql)、[db/migrations/007_runtime_ops.sql](../../db/migrations/007_runtime_ops.sql)、[db/migrations/008_compose_runtime.sql](../../db/migrations/008_compose_runtime.sql)、[db/migrations/009_backup_restore.sql](../../db/migrations/009_backup_restore.sql) です。Control Plane は起動時に、未適用の SQL をファイル名順に適用します。

既存のアプリケーションは、方式 `dockerfile`、上限なし、Volume なし、環境変数なし、Secret なし、バックアップ設定なしとして扱います。

## 表

| 表 | 内容 |
|---|---|
| `users` | 管理者。メールは一意。パスワードは bcrypt |
| `sessions` | `id` はセッショントークンの SHA-256。利用者の削除で消える。期限は `expires_at` |
| `docker_environments` | Docker Platform Environment。名前は一意。実行方式は `standalone` または `swarm` |
| `agents` | Environment に 1 件。Environment の削除で消える。`token_hash` は Bearer token の SHA-256。NULL は未設定。非 NULL は一意 |
| `applications` | 定義、方式、上限、Desired State、Observed State、`health_status`、コンテナ ID、Image Ref、ログ末尾、所属 Environment。名前は一意。ホストポートは同じ Environment 内で一意で、1〜65535。方式は `dockerfile` または `compose` |
| `deployment_targets` | Application と Environment の配置。`application_id` は一意。Environment の削除は `RESTRICT`。アプリケーションの削除で消える |
| `deployments` | デプロイまたは Rollback の要求と結果。状態は `queued`、`running`、`succeeded`、`failed`。`action` は `deploy` または `rollback`。方式が `compose` のときは、サービスごとのローカルタグと、検証済みの環境変数および依存も持つ |
| `application_hostnames` | アプリケーションに保存した SSL ホスト名。`hostname` は一意。アプリケーションの削除で消える |
| `admin_hostnames` | 管理画面の設定に保存した SSL ホスト名。`hostname` は一意 |
| `application_volumes` | named Volume。アプリケーションの削除では消さない。Environment の削除は `RESTRICT`。名前は同じアプリケーションの中で一意 |
| `application_env` | 環境変数。平文。アプリケーションの削除で消える。名前は同じアプリケーションの中で一意 |
| `application_secrets` | Secret の暗号文。アプリケーションの削除で消える。名前は同じアプリケーションの中で一意。値は API に出さない |
| `application_config_pending` | 稼働中の設定変更が確定するまでの値。成功または失敗で消える |
| `audit_logs` | 管理者の変更操作。削除しない |
| `jobs` | Agent が取得する処理。種類は `deploy`、`rollback`、`stop`、`delete`、`publish`、`configure`、`volume_delete`、`backup`、`restore`。状態は Deployment と同じ 4 つ。所属 Environment を持つ。`payload` と `result` は JSON。payload に Secret の値は入れない |
| `backup_destination` | 確定した S3 保存先。1 行。Access Key、Secret Key、Restic パスワードは暗号文。API に値は出さない |
| `backup_destination_pending` | 接続テスト前の保存先。成功したときだけ `backup_destination` へ移す |
| `application_backup_settings` | Application ごとのディレクトリ、Database、方式。アプリケーションの削除で消える |
| `backup_snapshots` | システムまたは Application のバックアップ結果。Restic 識別子、方式、警告、復元単位を持つ |
| `restore_runs` | Restore の選択項目、復元前バックアップ、段階、結果 |
| `protection_status` | HTTP/HTTPS、SSH、ホストファイアウォールの保護状態。1 行 |

`docker_environments` と `agents` が、この範囲の正本の表名です。`platform_environments` への改名はしません。`docker_environments` は共通管理モデル上の Docker Platform Environment に相当する名前です。この範囲では Organization、Project、Application Environment は実装しません。Deployment Target は `deployment_targets` です。

`deployment_targets.environment_id` と `applications.environment_id` は同じ値です。作成と `003` の移行は、同じ処理で両方を書きます。`003` は、適用時点の各アプリケーションから配置を 1 件作ります。アプリケーションがあるのに配置を作れないときは、適用を失敗させます。

`applications.environment_id` と `jobs.environment_id` は `docker_environments` を参照し、削除は `RESTRICT` です。Job の Environment は、作成時のアプリケーションの Environment と同じです。既存のアプリケーションと Job は、名前 `local` の Environment に紐づけます。アプリケーションがあるのに `local` が無いときは、`002` の適用を失敗させます。

`agents.environment_id` は一意です。1 Environment に Agent は 1 件です。

`application_volumes.application_id` は、アプリケーションが残っているあいだその行を参照します。アプリケーションの削除後は空でよく、`environment_id` と名前は残します。Volume の行が残る Environment は削除できません。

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

`003` は列、表、制約の追加と、ホストポートの一意制約の付け替えです。次の逆 SQL で `003` の適用前へ戻せます。別々の Environment が同じホストポートを使っているときは、この逆 SQL を使わず、PostgreSQL のボリュームを `003` 適用前の状態へ復元します。適用器は前進だけなので、この SQL は起動時に実行しません。実行したあとは `schema_migrations` から `003_deployment_target.sql` を削除します。

```sql
ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'stop'));
ALTER TABLE deployments DROP CONSTRAINT deployments_action_check;
ALTER TABLE deployments DROP COLUMN action;
ALTER TABLE applications DROP CONSTRAINT applications_health_status_check;
ALTER TABLE applications DROP COLUMN health_status;
DROP TABLE deployment_targets;
ALTER TABLE applications DROP CONSTRAINT applications_environment_host_port_key;
ALTER TABLE applications ADD CONSTRAINT applications_host_port_key UNIQUE (host_port);
```

`004` はアプリケーション名の一意制約です。同じ名前が既にあるときは適用を失敗させます。次の逆 SQL で `004` の適用前へ戻せます。適用器は前進だけなので、この SQL は起動時に実行しません。実行したあとは `schema_migrations` から `004_application_name.sql` を削除します。

```sql
ALTER TABLE applications DROP CONSTRAINT applications_name_key;
```

`005` は Job の種類に `delete` を加えます。`delete` の Job が残っているときは、この逆 SQL を使わず、PostgreSQL のボリュームを `005` 適用前の状態へ復元します。適用器は前進だけなので、この SQL は起動時に実行しません。実行したあとは `schema_migrations` から `005_delete_job.sql` を削除します。

```sql
ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'rollback', 'stop'));
```

Desired State は `running` または `stopped` です。Observed State にデータベース制約はありません。仕様上の値は `running`、`exited`、`missing`、`unknown` です。未観測の初期値は `unknown` です。`health_status` は `none`、`starting`、`healthy`、`unhealthy` です。初期値は `none` です。

## 索引と削除

- `deployments (application_id, created_at DESC)`
- `jobs (status, created_at)`
- `jobs (environment_id, status, created_at)`
- `audit_logs (created_at DESC)`
- アプリケーションを削除すると、その Deployment Target、Deployment、Job、SSL ホスト名、環境変数、Secret も削除されます。Volume の行は残します。削除を受け付ける条件は [アプリケーション](../03-specifications/application-management.md) です。
- Environment を削除すると Agent も削除されます。アプリケーション、Job、または Volume の行が残る Environment は、API が削除を拒否します。外部キーも `RESTRICT` です。

`006` は SSL ホスト名の 2 表と、Job の種類 `publish` です。HTTP の既定 URL は列にしません。ホスト名は 2 表を通して一意です。追加の前に両方を読み、どちらかにあれば拒否します。`publish` の Job が残っているときは、種類を戻す逆 SQL を使わず、PostgreSQL のボリュームを `006` 適用前の状態へ復元します。適用器は前進だけなので、この SQL は起動時に実行しません。実行したあとは `schema_migrations` から `006_hostnames.sql` を削除します。

```sql
ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'rollback', 'stop', 'delete'));
DROP TABLE admin_hostnames;
DROP TABLE application_hostnames;
```

`007` は方式、上限、Volume、環境変数、Secret、監査ログ、Job の種類 `configure` と `volume_delete` です。`jobs.application_id` は、アプリケーション削除後の Volume 削除のために空を許します。`configure` または `volume_delete` の Job、方式が `compose` のアプリケーション、Volume、環境変数、Secret、監査ログが残っていれば、逆 SQL を使わず、PostgreSQL のボリュームを `007` 適用前へ復元します。

`008` は、方式が `compose` の Deployment に、再作成で使うサービスごとの環境変数と依存を残します。既存行は空の組です。`compose_runtime` が空でない行があるときは、逆 SQL を使わず、PostgreSQL のボリュームを `008` 適用前へ復元します。

`009` はバックアップ保存先、Application のバックアップ設定、スナップショット、Restore、保護状態、Job の種類 `backup` と `restore` です。これらの行または Job が残っているときは、逆 SQL を使わず、PostgreSQL のボリュームを `009` 適用前へ復元します。

## このスキーマがまだ持たないもの

Registry のイメージ参照、Swarm の Node や Service の表、メトリクス。1 つのアプリケーションに複数の Deployment Target を持たせることはしません。利用者の証明書ファイル、DNS-01 の資格情報も持ちません。

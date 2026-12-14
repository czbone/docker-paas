# データベース

- ステータス: 確定
- 更新日: 2026-12-14

スキーマの正本は [db/migrations/001_init.sql](../../db/migrations/001_init.sql) です。Control Plane は起動時に、未適用の SQL をファイル名順に適用します。

## 表

| 表 | 内容 |
|---|---|
| `users` | 管理者。メールは一意。パスワードは bcrypt |
| `sessions` | `id` はセッショントークンの SHA-256。利用者の削除で消える。期限は `expires_at` |
| `docker_environments` | ローカル Docker。名前は一意。実行方式は `standalone` または `swarm` |
| `agents` | Environment に属する Agent。Environment の削除で消える |
| `applications` | 定義、Desired State、Observed State、コンテナ ID、Image Ref、ログ末尾。ホストポートは一意で、1〜65535 |
| `deployments` | デプロイの要求と結果。状態は `queued`、`running`、`succeeded`、`failed` |
| `jobs` | Agent が取得する処理。種類は `deploy` または `stop`。状態は Deployment と同じ 4 つ。`payload` と `result` は JSON |

`docker_environments` と `agents` が、この範囲の正本の表名です。`platform_environments` への改名はしません。`docker_environments` は共通管理モデル上の Docker Platform Environment に相当する互換名です。この範囲では Organization、Project、Application Environment、Deployment Target は実装しません。

`applications` と `jobs` に、Environment や Agent への外部キーは追加しません。Agent ごとの資格情報、発行、失効、Job の所属先は、複数 Agent を実装するフェーズの確定仕様で定義するまで追加しません。

この範囲に破壊的なマイグレーションはありません。ロールバックは、スキーマを変えないことで成立します。破壊的な移行が必要になったフェーズは、実装の前に、逆 SQL かボリューム復元かを確定仕様で決めます。

Desired State は `running` または `stopped` です。Observed State にデータベース制約はありません。仕様上の値は `running`、`exited`、`missing`、`unknown` です。未観測の初期値は `unknown` です。

## 索引と削除

- `deployments (application_id, created_at DESC)`
- `jobs (status, created_at)`
- アプリケーションを削除すると、その Deployment と Job も削除されます。この確定範囲に、利用者によるアプリケーション削除はありません。

## このスキーマがまだ持たないもの

Environment と Application の関連、Agent ごとの資格情報、Secret の暗号文、監査ログ。複数 Environment を扱うときは、この表のままでは足りません。追加は、それを実装するフェーズの確定仕様で定義してから行います。

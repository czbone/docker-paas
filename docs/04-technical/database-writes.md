# データベースへの書き込み

- ステータス: 確定
- 更新日: 2026-12-18

行の登録、更新、削除では、先に既存の値と条件を読み、その結果で拒否します。PostgreSQL の一意制約違反や外部キー違反は、API の拒否理由にしません。

確認は、書き込みと同じトランザクションで行います。同時更新を直列化するロックがある処理では、ロックを取ったあと、書き込みの前に読みます。一意制約や外部キーはスキーマに残します。表と制約は [データベース](database-schema.md) です。

拒否する例は、重複する名前、同じ範囲で予約済みのポート、削除の前提を満たさない状態、参照先が残っている削除、アプリケーションと管理画面のどちらにもあるホスト名、同じアプリケーションの中で重なる環境変数と Secret の名前、同じ Volume 名です。アプリケーションの名前とホストポートは [アプリケーション](../03-specifications/application-management.md)、Environment の名前は [Docker Environment](../03-specifications/docker-environment.md)、ホスト名は [ドメインとプロキシ](../03-specifications/domain-and-proxy.md)、Volume は [Volume](../03-specifications/storage.md)、環境変数と Secret は [環境変数と Secret](../03-specifications/config-and-secrets.md) です。

書く前に読みます。

```go
var taken bool
err := tx.QueryRow(ctx, `SELECT exists(SELECT 1 FROM applications WHERE name=$1)`, name).Scan(&taken)
if taken {
    return ErrApplicationNameInUse
}
_, err = tx.Exec(ctx, `INSERT INTO applications (name) VALUES ($1)`, name)
```

制約違反を API の拒否理由にしません。

```go
_, err = tx.Exec(ctx, `INSERT INTO applications (name) VALUES ($1)`, name)
if isUniqueViolation(err) {
    return ErrApplicationNameInUse
}
```

# Job

- ステータス: 確定
- 更新日: 2026-12-09

Job は PostgreSQL に保存します。Redis などの別キューは使いません。Agent が `GET /api/v1/agent/jobs` で 1 件を取得します。取得は `FOR UPDATE SKIP LOCKED` で、同時の取得が同じ行を実行中にしません。

## 状態

`queued` で作成し、取得で `running`、結果で `succeeded` または `failed` になります。完了した Job へ同じ結果を再度報告しても、内容は変えず成功にします。`running` 以外の未完了へ結果を報告することは拒否します。

`deploy` の取得時、対応する Deployment が `queued` なら `running` にします。

## 排他

同一アプリケーションに `queued` または `running` の Job があるあいだは、次のデプロイと停止を 409 `job_active` で拒否します。失敗または成功のあとは、再デプロイと停止を受け付けます。自動再試行はしません。

作成、再デプロイ、停止、Hello、Heartbeat、Job 取得は、単一のアドバイザリロックを取ります。ホストポートの一意制約と合わせ、同じポートの二重作成を拒みます。

## 時間超過

実行中のまま開始から 30 分を超えた Job は、`failed` と「処理が時間内に完了しませんでした」を記録します。対応する Deployment が `queued` または `running` なら、同じエラーで `failed` にします。この記録は、次のロックを取る DB 操作のときに行います。超過だけではアプリケーションの Observed State を変えません。

## 保持

完了した Job と Deployment の削除期限は、この確定範囲では決めません。詳細画面が返す Job は新しい 20 件です。

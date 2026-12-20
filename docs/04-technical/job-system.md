# Job

- ステータス: 確定
- 更新日: 2026-12-20

Job は PostgreSQL に保存します。Redis などの別キューは使いません。Agent が `GET /api/v1/agent/jobs` で、自分の Environment の 1 件を取得します。取得は `FOR UPDATE SKIP LOCKED` で、同時の取得が同じ行を実行中にしません。

## 状態

`queued` で作成し、取得で `running`、結果で `succeeded` または `failed` になります。完了した Job へ同じ結果を再度報告しても、内容は変えず成功にします。報告できるのは、その Job の Environment の Agent だけです。`running` 以外の未完了へ結果を報告することは拒否します。

`deploy` または `rollback` の取得時、対応する Deployment が `queued` なら `running` にします。`delete` は、そのアプリケーションのローカルイメージを消します。成功したときだけ、Control Plane がアプリケーションの行を消します。Volume の行は残します。`publish` は、配置先が `local` の稼働中アプリケーションの SSL ホスト名を付け替えます。成功したときだけ、ホスト名のリストを確定します。規則は [ドメインとプロキシ](../03-specifications/domain-and-proxy.md) です。`configure` は、稼働中の上限、Volume、環境変数、Secret を付け替えます。成功したときだけ、設定を確定します。規則は [アプリケーション](../03-specifications/application-management.md) です。`volume_delete` は Docker 上の Volume を消します。成功したときだけ、Volume の行を消します。規則は [Volume](../03-specifications/storage.md) です。`backup` はシステムまたは Application のバックアップです。`restore` は同一 Environment の手動 Restore です。規則は [バックアップと Restore](../03-specifications/backup-and-restore.md) です。

## 排他

同一アプリケーションに `queued` または `running` の Job があるあいだは、次のデプロイ、Rollback、停止、削除、SSL ホスト名の追加と削除、設定変更、そのアプリケーションに残る Volume の削除、バックアップ、Restoreを 409 `job_active` で拒否します。失敗または成功のあとは、再デプロイ、Rollback、停止、ホスト名の追加と削除、設定変更、バックアップ、Restoreを受け付けます。システムバックアップは `local` の Environment に属し、同じ Environment のシステムバックアップが待機中または実行中なら、次のシステムバックアップを拒否します。自動再試行はしません。`unhealthy` では Job を作りません。

アプリケーションは 1 つの Environment に紐づきます。他の Environment の未接続や実行方式の不一致は、対象 Environment のデプロイ、Rollback、停止を拒否しません。他の Environment の Agent は、その Job を取得しません。

作成、再デプロイ、Rollback、停止、削除、SSL ホスト名の追加と削除、管理画面のホスト名の追加と削除、設定変更、Volume の削除、Hello、Heartbeat、Job 取得は、単一のアドバイザリロックを取ります。これは同時更新を直列化するための短いロックです。アプリケーションの作成は、このロックの中で既存の名前とホストポートを読んでから挿入します。同じ名前、または同じ Environment の同じホストポートは、挿入の前に拒否します。ホスト名は、アプリケーションと管理画面の既存行を読んでから挿入します。片方の Environment の障害状態を、他方の拒否理由にはしません。

## 時間超過

実行中のまま開始から 30 分を超えた Job は、`failed` と「処理が時間内に完了しませんでした」を記録します。`backup` と `restore` は 120 分です。対応する Deployment が `queued` または `running` なら、同じエラーで `failed` にします。この記録は、その Job だけが対象です。他の Environment の未超過の Job は失敗にしません。この記録は、次のロックを取る DB 操作のときに行います。超過だけではアプリケーションの Observed State を変えません。`publish` と `configure` の超過では、ホスト名と設定は操作前のままです。`restore` の超過では、完了した項目だけを成功扱いにしません。

## 保持

完了した Job と Deployment の削除期限は、この確定範囲では決めません。詳細画面が返す Job は、そのアプリケーションの新しい 20 件です。

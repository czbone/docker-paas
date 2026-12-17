# コンポーネント

- ステータス: 確定
- 更新日: 2026-12-16

| 要素 | 実装 | 責務 |
|---|---|---|
| 管理 UI | Astro SSR / Node.js | ログイン、Environment の登録と状態、アプリケーションの作成と操作。`/api` を Control Plane へ中継する |
| Control Plane | Go | 認証、入力の受付、Environment の登録と照合、配置先の記録、Capability の計算、Deployment と Job の記録、観測結果と Health の保存 |
| Database | PostgreSQL 16 | 利用者、セッション、Environment、Agent、アプリケーション、Deployment Target、Deployment、Job |
| Agent | Go | 自 Environment の Docker の検査、自 Environment の Job の取得、git clone、イメージビルド、保存済みローカルイメージでの Rollback、Standalone Adapter によるコンテナの起動と削除、ログ取得、Health を含む結果の報告 |
| サンプル | [examples/hello](../../examples/hello) | ポート 8080 で応答する最小の Dockerfile アプリ |

Docker Engine API を呼ぶのは Agent だけです。Control Plane は Docker Socket を持ちません。

管理 UI は画面の入力を検証せず、Control Plane の結果を表示します。フォームは成功と失敗を画面へリダイレクトし、JSON を送った場合は JSON で応答します。Environment の作成で発行する Agent トークンは、リダイレクトのクエリに含めません。管理 UI がその JSON を受け、応答画面に一度だけ表示します。

Agent は自 Environment の Job を待って取得し、1 件ずつ実行して結果を返します。実行の成否を確定するのは Control Plane です。配置先の Agent だけが、そのアプリケーションの Job を取得します。

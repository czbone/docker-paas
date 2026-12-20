# コンポーネント

- ステータス: 確定
- 更新日: 2026-12-20

| 要素 | 実装 | 責務 |
|---|---|---|
| 管理 UI | Astro SSR / Node.js | ログイン、Environment の登録と状態、アプリケーションの作成と操作、設定変更、Volume、監査ログ、バックアップ、Restore、保護状態。`/api` を Control Plane へ中継する |
| Control Plane | Go | 認証、入力の受付、Environment の登録と照合、配置先の記録、Capability の計算、Deployment と Job の記録、観測結果と Health の保存、SSL ホスト名のリストと管理画面用 Traefik ファイルの更新、上限、Volume、環境変数、Secret、監査ログ、バックアップ保存先、日次バックアップの予約、Restore の受付、保護状態の参照 |
| Database | PostgreSQL 16 | 利用者、セッション、Environment、Agent、アプリケーション、Deployment Target、Deployment、Job、ホスト名、Volume、環境変数、Secret、監査ログ、バックアップ設定、スナップショット、Restore、保護状態 |
| Agent | Go | 自 Environment の Docker の検査、自 Environment の Job の取得、git clone、イメージビルド、Compose の検証と起動、保存済みローカルイメージでの Rollback、`publish`、`configure`、`backup`、`restore`、Standalone Adapter によるコンテナの起動と削除、Volume と内部ネットワーク、ログ取得、Health を含む結果の報告 |
| Traefik | Traefik | インストール先の 80 と 443。Docker Provider でアプリケーションのラベルを読み、ファイル設定で管理画面のホスト名を管理 UI へ渡す。証明書は ACME HTTP-01。CrowdSec bouncer の判定を通す |
| CrowdSec | CrowdSec Agent と Traefik bouncer | HTTP/HTTPS と SSH の異常検知。ホストのファイアウォール変更はホスト側の連携が行う |
| サンプル | [examples/hello](../../examples/hello)、[examples/compose-hello](../../examples/compose-hello)、[examples/compose-image](../../examples/compose-image)、[examples/compose-pull-timeout](../../examples/compose-pull-timeout) | Dockerfile と Compose の最小アプリ。Pull の打ち切り確認用も含む |

コンテナの作成と削除で Docker Engine API を呼ぶのは Agent だけです。Control Plane は Docker Socket を持ちません。Traefik は発見のためにインストール先の Socket を読みます。規則は [ドメインとプロキシ](../03-specifications/domain-and-proxy.md) です。

管理 UI は画面の入力を検証せず、Control Plane の結果を表示します。フォームは成功と失敗を画面へリダイレクトし、JSON を送った場合は JSON で応答します。Environment の作成で発行する Agent トークンは、リダイレクトのクエリに含めません。管理 UI がその JSON を受け、応答画面に一度だけ表示します。Secret の値は、作成と更新の入力以外では表示しません。

Agent は自 Environment の Job を待って取得し、1 件ずつ実行して結果を返します。実行の成否を確定するのは Control Plane です。配置先の Agent だけが、そのアプリケーションの Job を取得します。

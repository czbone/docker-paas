# Phase 5: セキュリティとバックアップ

- ステータス: 確定
- 更新日: 2026-12-24

この文書は、Phase 5で確定するサーバーセキュリティ、バックアップ、Restoreの動作範囲をまとめる。

個別の正本は、[セキュリティ](../02-architecture/security-architecture.md)と[Backup と Restore](backup-and-restore.md)である。競合する場合は個別仕様を優先する。

## 対象

Phase 5の確定範囲は次である。

- CrowdSecによるHTTP/HTTPSとSSHの保護
- Docker ComposeとインストーラーへのCrowdSec構成の組み込み
- ホストファイアウォール連携
- Resticによるシステムバックアップとアプリケーションバックアップ
- S3互換ストレージへの保存
- 管理画面でのバックアップ設定
- ホットバックアップとコールドバックアップ
- 管理者による手動個別Restore

次はこの範囲に含めない。

- 自動Restore
- 複数S3保存先への同時書き込み
- Dockerイメージのバックアップ
- ホストシェルからの任意バックアップコマンド
- Restoreテストの自動スケジュール
- メトリクス、外部障害通知
- Applicationテンプレート

## サーバーセキュリティ

サーバー全体の異常検知にはCrowdSecを使用する。

対象は次である。

- Traefik経由の管理画面
- Traefik経由のアプリケーション
- HTTP/HTTPSの公開入口
- SSH認証ログ
- ホスト上で収集対象として設定された公開サービスログ

CrowdSec AgentとTraefik bouncerはDocker Composeに含める。

```text
ブラウザ
  -> Traefik
  -> CrowdSec bouncer
  -> 管理画面またはApplication

SSHD認証ログ
  -> 読み取り専用ログマウント
  -> CrowdSec Agent
  -> ホストFirewall Bouncer
  -> iptables/nftables
```

Docker SocketはCrowdSec専用の目的で追加マウントしない。ホストファイアウォールの変更は、Composeコンテナから直接Dockerに対して行わず、ホスト側または利用者が用意するFirewall Bouncerで行う。

誤隔離を避けるため、ホワイトリストと隔離解除手順を用意する。ホストのパケットフィルターで必要なポートだけを許可する。docker-paasはパケットフィルターを開閉しない。

SSHは鍵認証を推奨する。パスワード認証を無効化するかどうかはホストの導入手順で確認する。

## インストーラーとCompose

導入はプレインストーラーのあとにインストーラーを実行する。プレインストーラーはホストの Firewall Bouncer パッケージを入れる。インストーラーまたはComposeは、次を含める。

- CrowdSec Agent
- Traefik bouncer
- CrowdSec設定の保存先
- SSH認証ログの読み取り専用マウント
- ホストFirewall Bouncerまたはホスト連携設定
- Resticバックアップコンテナまたはバックアップジョブ

インストーラー再実行時は、既存のCrowdSec設定、Secret、ACME設定、バックアップ設定を上書きしない。

CrowdSec設定やホスト連携に失敗した場合でも、docker-paasの起動は失敗させず警告として記録する。ただし、HTTP/HTTPSまたはSSHの保護が無効になった場合は管理画面とインストーラー出力で確認できるようにする。

ホストファイアウォール機能が利用できない場合は、CrowdSec Agentによる検知とTraefik bouncerによるHTTP/HTTPS保護を有効にできる範囲で実行する。

## バックアップ保存先

バックアップ方式はRestic、保存先はS3互換ストレージを標準とする。

管理画面では次を設定できる。

- エンドポイント
- バケット名
- プレフィックス
- リージョン
- Access Key
- Secret Key
- Resticリポジトリパスワード

設定後に接続テストを実行できる。接続テストでバケットへの読み書きが確認できない場合は設定を確定しない。

S3認証情報とResticリポジトリパスワードはSecretとして暗号化保存する。画面、APIレスポンス、ログ、監査、Job payload、Job resultへ値を出さない。

初期リリースでは、ローカルディスクを標準保存先にしない。複数保存先の同時運用も行わない。

## バックアップ対象

システムバックアップは、サーバーとdocker-paasを復旧するために必要なデータをデフォルトですべて取得する。

- PostgreSQL論理バックアップ
- docker-paasの設定
- Environment、Application、Deployment Target、Deployment、Job履歴
- インストーラーが生成した秘密情報
- Secret暗号化鍵
- TraefikのACME設定と証明書
- バックアップ設定
- Applicationごとのバックアップ設定

コンテナイメージはバックアップしない。復旧時はGitまたはRegistryから再取得または再ビルドする。

ApplicationバックアップはApplicationごとに設定する。

- Application設定
- Environment Variables
- Secretの名前と暗号化された値
- named Volumeのディレクトリ
- Database論理バックアップまたはDatabaseデータディレクトリ

ディレクトリはコンテナ内の絶対パスを指定する。bind mount、ホストパス、ホストディレクトリの直接指定は受け付けない。

## ホットバックアップ

ディレクトリバックアップの既定はホットバックアップである。Applicationを停止せず、稼働中のファイルを取得する。

Databaseバックアップの既定もホットバックアップである。

- PostgreSQL、MySQL、MariaDB等の標準コマンドを提供する。
- 利用者はカスタムバックアップコマンドを指定できる。
- ホットバックアップの標準コマンドとカスタムコマンドは対象DBコンテナ内で実行する。
- ホストシェルへ任意コマンドを渡さない。

取得できないファイル、変更中のファイル、アクセス不能なファイルはスキップできる。スキップしたファイルと警告をJob結果へ記録する。

ホットバックアップでは、ファイルやDatabaseの厳密な時刻整合性を保証しない。整合性が必要な場合はコールドバックアップを選択する。

## コールドバックアップ

コールドバックアップは明示的なオプションである。

ディレクトリバックアップでは、対象Applicationと必要なDatabaseを停止し、停止中のDirectoryまたはnamed Volumeを取得する。

- 元々停止中のApplication/DBは、バックアップ後も停止状態を維持する。
- 元々稼働中のApplication/DBは、取得完了後に再起動する。
- 再起動失敗時はJobを失敗とし、Observed Stateを確認できる状態にする。
- Compose Applicationでは、停止範囲を確認画面へ表示する。

Databaseコールドバックアップでは、カスタムバックアップコマンドを実行しない。

- 対象DBコンテナをAgentが停止する。
- Agentがnamed VolumeからDatabaseデータを取得する。
- 元々稼働中のDBは取得後に再起動する。
- 元々停止中のDBは停止状態を維持する。

バックアップジョブ中は対象Applicationのデプロイ、設定変更、停止、削除、Volume削除、Restoreを拒否する。同一Applicationのバックアップを直列化する。

## カスタムDatabaseバックアップコマンド

カスタムコマンドは、任意のシェル文字列ではなく次を構造化して保存する。

- 実行ファイル
- 引数
- 出力先
- タイムアウト

シェルリダイレクト、コマンド連結、ホストパス、Docker Socketを指定できない。

認証情報は既存のEnvironment VariablesまたはSecretを参照する。コマンド文字列、環境変数、ログ、監査、Job payloadへSecret値を出さない。

## バックアップジョブと保持

システムバックアップとApplicationバックアップは個別のJobまたは関連Jobとして記録する。

実行時刻の既定はUTCの03:00とする。実行頻度、保持世代は次を既定にする。

- 日次: 7世代
- 週次: 4世代
- 月次: 12世代

保持世代の削除は、Resticの保持ポリシーとして実行する。

ジョブ結果には対象種別、対象識別子と名前、実行時刻、完了時刻、ホットまたはコールド方式、保存先、Resticスナップショット識別子、成功または失敗を記録する。

バックアップ失敗は管理画面で確認できる。初期リリースでは外部通知の方式を定義しない。

## 個別Restore

Restoreはスケジュール実行せず、ログインした管理者が手動で開始する。

設定、ディレクトリ、Databaseを個別または任意の組み合わせで選択できる。

- 設定のみ
- ディレクトリのみ
- Databaseのみ
- 複数ディレクトリとDatabase
- 設定、ディレクトリ、Databaseの全項目

スナップショットに存在しない項目は選択できない。複数ディレクトリは個別に選択できる。

実行前に対象Environment、Application、named Volume、Database、上書き範囲、復元後の再起動方針を表示し、明示的な確認を要求する。

復元前の状態を保全できる場合は、その時点のバックアップを取得する。復元前バックアップの取得に失敗した場合はRestoreを開始しない。

Restoreは `restore` Jobとして記録する。対象ApplicationまたはEnvironmentに待機中または実行中のJobがある間は開始しない。

Restore中は対象Applicationのデプロイ、Rollback、停止、設定変更、バックアップ、Volume削除、削除を拒否する。

## Restore方式

設定の復元では、Application定義、Environment Variables、Secret情報を復元する。Secret暗号化鍵が異なる場合はSecretの復元を失敗させる。

ディレクトリの復元では、選択したnamed Volumeへ保存データを復元する。既存ファイルは上書き対象として確認する。

ホットDatabaseバックアップの復元では、対象DBコンテナ内で対応する復元コマンドを実行する。

コールドDatabaseバックアップの復元では、Agentが対象DBコンテナを停止し、named Volumeへデータを復元して再起動する。

Restore後は次の再起動方針とする。

- 復元前に稼働中だったApplicationまたはDBは復元後に再起動する。
- 復元前に停止中だったApplicationまたはDBは停止状態を維持する。
- 再起動失敗時はJobを失敗として記録し、Observed Stateを確認できる状態にする。

Restoreは同一Platform Environmentを基本とする。別Environmentまたは別ホストへの復元では、Application名、named Volume、Database構成、ポート、ホスト名の競合を確認し、競合を明示して確認を要求する。

## Restore状態と監査

Restoreジョブは次を記録する。

- 復元前バックアップ中
- 復元中
- 成功
- 失敗

部分的に完了した項目だけを成功扱いにしない。対象スナップショット、選択項目、復元前バックアップ、上書き項目、再起動結果を記録する。

バックアップ設定変更、手動バックアップ実行、Restore開始、Restore完了、Restore失敗を監査ログへ記録する。

Secret値、S3認証情報、Resticリポジトリパスワード、Database認証情報は監査ログへ記録しない。

定期Restoreテストは初期リリースでは自動化せず、運用手順で実施する。

## 置かないもの

初期リリースでは次を提供しない。

- 自動Restore
- 複数保存先への同時書き込み
- Dockerイメージのバックアップ
- ホストシェルからの任意バックアップコマンド
- Restoreテストの自動スケジュール
- メトリクスと外部障害通知
- Applicationテンプレート

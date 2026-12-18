# Compose ランタイム

- ステータス: 確定
- 更新日: 2026-12-18

方式が `compose` のアプリケーションは、公開 GitHub リポジトリの Compose ファイルから、複数のコンテナを起動できる。方式が `dockerfile` の規則は [Standalone ランタイム](standalone-runtime.md) である。入口は [Runtime Adapter](runtime-adapter.md) である。

関連: [アプリケーション](application-management.md)、[デプロイ](deployment.md)、[ビルド](build-system.md)、[Network](networking.md)、[Volume](storage.md)、[ドメインとプロキシ](domain-and-proxy.md)

## 入力

作成時に `runtime` は `compose` である。作成後は変えない。

| 項目 | 規則 |
|---|---|
| Compose ファイル | 空なら `compose.yaml`。リポジトリ内の相対パス。長さは 200 まで。絶対パス、`..`、バックスラッシュ、`//` は拒否する |
| 公開するサービス | 1〜64 文字。英数字と `_` `-`。先頭は英数字 |
| ホストポート | [アプリケーション](application-management.md) と同じ |
| コンテナポート | 1〜65535。公開するサービスのコンテナポートである |

Dockerfile のパスは使わない。compose ファイルの `ports` は使わない。公開は、指定した 1 サービスと、指定したホストポートとコンテナポートだけである。

## 検証

Agent は clone したあと、Compose ファイルを検証してからビルドする。シンボリックリンク、通常ファイルでないもの、リポジトリの外を指すパスは拒否する。利用者の入力をシェル文字列へ連結しない。

受け付けるのは、次だけである。

- サービスの `build` または `image`
- サービスの環境変数
- named Volume
- サービス間の依存

次は拒否する。

- `privileged`
- ホストネットワーク、`network_mode`
- ホストパス、bind mount
- ファイル側の公開ポート
- `container_name`、`devices`、Docker Socket のマウント
- Swarm 専用の項目。`deploy` のうち、この範囲が使わないもの
- 公開するサービスがファイルに無いこと

`image` だけのサービスは、その Engine で Pull する。Registry の資格情報は保存しない。Pull に失敗したときは、既存コンテナを削除する前に失敗する。

## ビルドと起動

`build` があるサービスは、その Engine でビルドする。成果物はローカルタグ `docker-paas/app-<application-id>-<service>:<deployment-id>` である。Registry へは Push しない。

コンテナ名は、公開するサービスが `docker-paas-app-<application-id>`、それ以外が `docker-paas-app-<application-id>-<service>` である。ラベルは管理ラベルに加え、`docker-paas.service` と `docker-paas.deployment-id` である。配置先が `local` で SSL ホスト名があるときは、公開するサービスのコンテナへ Traefik のラベルを付ける。

起動の前に、そのアプリケーションの内部ネットワークを用意する。Volume の規則は [Volume](storage.md)、上限は [リソース制限](resource-limits.md)、環境変数と Secret は [環境変数と Secret](config-and-secrets.md) である。

再起動は `unless-stopped` である。公開するサービスのホストポートだけを、指定したホストポートへ出す。

## 観測

Observed State、`health_status`、ログ末尾は、公開するサービスのコンテナを正とする。対応は [Standalone ランタイム](standalone-runtime.md) と同じである。

他のサービスの異常だけでは、Observed State を `running` 以外にしない。詳細は、補足として他のサービスの名前と Docker の状態を返してよい。この補足は保存しなくてよい。Heartbeat は、管理ラベルを持つ Compose のコンテナも載せる。Control Plane は、公開するサービスの観測だけをアプリケーションの Observed State に使う。

## 所有確認

停止、削除、Rollback、`configure` で消すのは、次をすべて満たすコンテナだけである。`publish` は公開するサービスのコンテナだけを消して作り直す。

- ラベル `docker-paas.managed` が `true` である
- ラベル `docker-paas.application-id` がそのアプリケーション ID と一致する
- 名前が `docker-paas-app-<application-id>`、または `docker-paas-app-<application-id>-` で始まる

名前が一致してもラベルが一致しなければ消さず、Job を失敗にする。そのとき Observed State とコンテナ ID は変えない。

## Rollback

Rollback は、成功した Deployment のうち、現在の公開サービスの `image_ref` と異なり、最も新しい組を対象にする。組のどれかのイメージが Engine に無いときは、コンテナを削除せずに失敗する。あるときは、所有確認のあと、そのアプリケーションのコンテナをすべて削除し、その組で起動する。

## 停止と記録の削除

停止は、所有確認に成功したそのアプリケーションのコンテナをすべて削除する。存在しなければ成功である。内部ネットワークは [Network](networking.md) である。Volume は消さない。

記録の削除は、そのアプリケーションのローカルタグをすべて消す。タグが無いときは成功である。Volume の行は残す。

## 置かないもの

compose ファイルの `ports` による複数公開、利用者が選ぶ Network、bind mount、Swarm の Stack、Compose ファイルの画面上での編集。

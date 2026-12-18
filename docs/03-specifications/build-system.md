# ビルド

- ステータス: 確定
- 更新日: 2026-12-18

イメージは、配置先 Environment の Agent が、その Docker Engine API でビルドします。方式が `dockerfile` のビルドコンテキストは Dockerfile があるディレクトリです。方式が `compose` の規則は [Compose ランタイム](compose-runtime.md) です。

方式が `dockerfile` の成果物は、その Engine 上のローカルタグ `docker-paas/app-<application-id>:<deployment-id>` です。方式が `compose` の成果物は、`build` があるサービスごとの `docker-paas/app-<application-id>-<service>:<deployment-id>` です。これは Registry のイメージ参照ではありません。Registry の参照は保存せず、Push もしません。方式が `dockerfile` のときは Pull もしません。方式が `compose` で `image` だけのサービスは、その Engine で Pull します。Engine 間でイメージを移さないため、ビルドを Agent から分離する Build Worker と BuildKit は、この確定範囲に含めません。Rollback は、同じ Engine に残っている過去のローカルタグを使います。

## 上限

| 対象 | 上限 |
|---|---|
| git clone | 5 分 |
| clone したツリー | 256 MiB。超えたらビルドせず失敗する |
| ビルドコンテキスト | 256 MiB |
| イメージビルド | 25 分 |
| Inspect、削除、起動、ログ、Info、バージョン取得、Volume、Network | 各 30 秒 |
| Compose の `image` の Pull | 5 分 |

Job 全体の失敗記録は開始から 30 分です。clone とビルドがそれぞれの上限までかかると、この 30 分と重なり得ます。通常の clone では、ビルドの 25 分で Agent が先に戻ります。

## 作業ディレクトリ

clone 先は Agent の作業ディレクトリ配下の、アプリケーション ID と Deployment ID のディレクトリです。処理の成功、失敗、中断のいずれでも、そのデプロイの作業ディレクトリを削除します。部分的に取得した clone も残しません。

## 失敗

clone、サイズ超過、Dockerfile の拒否、Compose ファイルの拒否、ビルドの失敗、Pull の失敗は、既存コンテナを削除する前に終わります。状態の残し方は [デプロイ](deployment.md) です。

ビルドログとエラーは末尾だけを保存します。ログは 16000 文字、Job のエラーは 4000 文字までです。

## 注意

このビルドは、配置先の Docker Socket を持つ Agent のホストで実行されます。信頼できない Dockerfile と Compose ファイルは、そのホストに対する高い権限の処理です。管理画面にその注意を表示します。環境変数と Secret の保存規則は [環境変数と Secret](config-and-secrets.md) です。

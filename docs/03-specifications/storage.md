# Volume

- ステータス: 確定
- 更新日: 2026-12-18

アプリケーションは named Volume を 0 件以上持てる。bind mount とホストパスは受け付けない。Volume はその配置先ホストに属する。別の Environment へは移らない。

関連: [アプリケーション](application-management.md)、[デプロイ](deployment.md)、[Compose ランタイム](compose-runtime.md)、[Docker Environment](docker-environment.md)

## 入力

各件は名前と、コンテナ内の絶対パスである。

| 項目 | 規則 |
|---|---|
| 名前 | 1〜32 文字。英数字と `_` `-`。先頭と末尾の `-` は拒否する。同じアプリケーションの中で一意 |
| パス | `/` で始まる。長さは 200 まで。`..`、バックスラッシュ、末尾以外の空要素は拒否する。同じアプリケーションの中で一意 |

方式が `compose` のときは、加えてマウントするサービス名が必要である。その名前は、検証に成功した Compose ファイルにあるサービスでなければならない。方式が `dockerfile` のときは、サービス名は空である。

同じパスを 2 件に付けない。不正は 400 `invalid` である。

## Docker 上の名前

Agent が作る Volume の名前は `docker-paas-vol-<application-id>-<volume-name>` である。ラベルは `docker-paas.managed=true` と `docker-paas.application-id` である。利用者が Docker 上の名前を指定する操作は置かない。

既にある同じ名前の Volume は再利用する。ラベルが一致しなければ Job を失敗にし、その Volume は消さない。

## 付け直し

再デプロイ、Rollback、`publish`、`configure` は、その時点で確定している Volume を同じパスへ付け直す。方式が `compose` のときは、指定したサービスへ付ける。

作成後の追加と削除は設定変更である。Observed State が `running` のときは `configure` Job にする。成功するまでは、操作前の一覧のままである。

設定変更で一覧から外した Volume は、コンテナから外す。Docker 上の Volume と行は残す。

## 残すものと消すもの

停止とアプリケーションの記録の削除は、Volume を消さない。アプリケーションを削除したあとも、Volume の行は残す。管理画面は、残った Volume を参照し、明示的に削除できる。

Volume の削除は、次をすべて満たすときだけ受け付ける。

- その Volume の行がある
- アプリケーションが残っているときは、停止が成功し、Desired State が `stopped` で、Observed State が `running` でない
- 待機中または実行中の Job が無い。アプリケーションが残っているときは、そのアプリケーションの Job を見る。残っていないときは、その Volume の Environment の Job のうち、この Volume を対象にするものを見る
- 配置先がデプロイを受け付ける

受け付けると `volume_delete` Job を作る。JSON は 202 と Job を返す。Agent は、所有確認のあと Docker 上の Volume を消す。無いときは成功である。ラベルが一致しなければ消さず、Job を失敗にする。Job が成功したときだけ、Control Plane が行を消す。失敗したときは行を残す。

## Environment

Volume はその Environment に属する。Environment の削除は、対象 Docker 上の Volume を消さない。Volume の行が残る Environment は、API が削除を拒否する。

## 置かないもの

bind mount、ホストパス、Volume の汎用 CRUD、Volume の中身の閲覧、別ホストへの移動、ディスク容量の上限。

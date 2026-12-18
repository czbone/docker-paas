# Network

- ステータス: 確定
- 更新日: 2026-12-18

利用者が Network を作成、選択、削除する操作は置かない。コンテナの接続先は、配置先と方式で決まる。

関連: [ドメインとプロキシ](domain-and-proxy.md)、[Standalone ランタイム](standalone-runtime.md)、[Compose ランタイム](compose-runtime.md)、[Deployment Target](deployment-target.md)

## 配置先 `local`

配置先が `local` の公開コンテナは、Docker ネットワーク `docker-paas` に入れる。方式が `dockerfile` のときは、その 1 コンテナである。方式が `compose` のときは、公開するサービスのコンテナである。Traefik はこのネットワーク経由でコンテナポートへ届く。

Traefik、管理 UI、インストール先の Agent も `docker-paas` にいる。このネットワークはインストーラが作り、アプリケーションの停止と削除では消さない。

## 追加 Environment

追加 Environment のコンテナは `docker-paas` に入れない。方式が `dockerfile` のときは、その Engine の既定の bridge に入れる。ホストポートの直接待受は残す。

## Compose の内部ネットワーク

方式が `compose` のとき、Agent はそのアプリケーション専用の bridge ネットワークを作る。名前は `docker-paas-net-<application-id>` である。そのアプリケーションの Compose コンテナは、このネットワークで互いに届く。

このネットワークは、その配置先の Engine にだけ作る。別の Environment の Network とは同じものとして扱わない。Overlay は使わない。

配置先が `local` の公開サービスは、内部ネットワークに加え `docker-paas` にも入れる。追加 Environment の公開サービスは、内部ネットワークと、その Engine の既定の bridge に入れる。

## 停止と削除

停止は、そのアプリケーションのコンテナを消す。停止が成功したときは、`docker-paas-net-<application-id>` を消してよい。`docker-paas` は消さない。

アプリケーションの記録の削除は、内部ネットワークが残っていても成功にしてよい。残っていれば、同じ名前のネットワークを次のデプロイで再利用する。

Environment の削除は、対象 Docker 上の Network を消さない。

## 置かないもの

Network の一覧、作成、接続変更、Overlay、Environment をまたぐ Network、利用者が指定する Network 名。

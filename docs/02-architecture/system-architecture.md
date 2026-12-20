# システム構成

- ステータス: 確定
- 更新日: 2026-12-20

```text
ブラウザ
  ├─ HTTP :8000 ─────────────── 管理 UI（Astro SSR）
  └─ :80 / :443 ─ Traefik ─ CrowdSec bouncer ─┬── 管理 UI（保存したホスト名）
                                              └── 配置先 local のアプリケーション
                                    │
                                    │  ネットワーク docker-paas
                                    ▼
管理 UI ── Compose 内部の HTTP ── Control Plane（Go）
                                      │                ▲ アウトバウンド HTTP、Environment ごとの Bearer token
                                      ▼                │
                                   PostgreSQL      Agent（Go、Environment ごと）
                                                      │  Unix socket
                                                      ▼
                                                   Docker Engine（Environment ごと）
```

ホストで待つのは、管理 UI の `8000` と Traefik の `80` と `443` です。これは待受であり、パケットフィルターの開閉ではありません。PostgreSQL、Control Plane、インストール先の Agent は Compose の内部ネットワークに置きます。Control Plane の待受はコンテナ内の `8080` です。Traefik、管理 UI、インストール先の Agent、配置先が `local` の公開コンテナは、Docker ネットワーク `docker-paas` を共有します。方式が `compose` のアプリケーションは、加えてそのアプリケーション専用の内部ネットワークを持ちます。規則は [Network](../03-specifications/networking.md) です。

Agent は Control Plane へアウトバウンドで接続します。管理側から Docker ホストへ着信ポートを開く必要はありません。Docker Socket を外部へは公開しません。コンテナの作成と削除に使う Socket は、その Environment の Agent だけがマウントします。インストール先では、Traefik がコンテナの発見のために同じ Engine の Socket を読みます。

追加 Environment の Agent は、この Compose の外で動作します。Control Plane へ到達できるネットワークは、利用者が用意します。このシステムは、その経路の TLS を終端しません。

永続化は PostgreSQL の named volume です。インストール先 Agent の clone 作業ディレクトリは別の named volume です。アプリケーションの named Volume は、その配置先ホストの Docker に置きます。

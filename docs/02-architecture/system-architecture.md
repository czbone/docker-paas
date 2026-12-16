# システム構成

- ステータス: 確定
- 更新日: 2026-12-16

```text
ブラウザ
  │  HTTP :8000
  ▼
管理 UI（Astro SSR）
  │  Compose 内部の HTTP
  ▼
Control Plane（Go）
  │                ▲ アウトバウンド HTTP、Environment ごとの Bearer token
  ▼                │
PostgreSQL      Agent（Go、Environment ごと）
                   │  Unix socket
                   ▼
                Docker Engine（Environment ごと）
```

ホストへ公開するのは管理 UI の `8000` だけです。PostgreSQL、Control Plane、インストール先の Agent は Compose の内部ネットワークに置きます。Control Plane の待受はコンテナ内の `8080` です。

Agent は Control Plane へアウトバウンドで接続します。管理側から Docker ホストへ着信ポートを開く必要はありません。Docker Socket は、その Environment の Agent だけがマウントし、外部へは公開しません。

追加 Environment の Agent は、この Compose の外で動作します。Control Plane へ到達できるネットワークは、利用者が用意します。このシステムは、その経路の TLS を終端しません。

永続化は PostgreSQL の named volume です。インストール先 Agent の clone 作業ディレクトリは別の named volume です。

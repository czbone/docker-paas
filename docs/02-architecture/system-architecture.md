# システム構成

- ステータス: 確定
- 更新日: 2026-12-09

```text
ブラウザ
  │  HTTP :8000
  ▼
管理 UI（Astro SSR）
  │  Compose 内部の HTTP
  ▼
Control Plane（Go）
  │                ▲ アウトバウンド HTTP、Bearer token
  ▼                │
PostgreSQL      Agent（Go）
                   │  Unix socket
                   ▼
                Docker Engine
```

ホストへ公開するのは管理 UI の `8000` だけです。PostgreSQL、Control Plane、Agent は Compose の内部ネットワークに置きます。Control Plane の待受はコンテナ内の `8080` です。

Agent は Control Plane へアウトバウンドで接続します。管理側から Docker ホストへ着信ポートを開く必要はありません。Docker Socket は Agent コンテナだけがマウントし、外部へは公開しません。

永続化は PostgreSQL の named volume です。Agent の clone 作業ディレクトリは別の named volume です。

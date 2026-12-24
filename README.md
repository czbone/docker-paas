# docker-paas

単一の Linux サーバーへ導入し、公開 GitHub リポジトリの Dockerfile からコンテナを起動する管理基盤です。

確定した範囲は [docs/README.md](docs/README.md) です。導入手順は [docs/stage-1-install-and-run.md](docs/stage-1-install-and-run.md) です。設計案は、次の資料にあります。

- [planning/docker-standalone-swarm-platform-spec.md](planning/docker-standalone-swarm-platform-spec.md) — Docker Standalone / Swarm の統合管理
- [planning/kubernetes-future-support.md](planning/kubernetes-future-support.md) — 将来の Kubernetes 対応
- [planning/platform-management-model.md](planning/platform-management-model.md) — 共通の管理モデル

## サーバーへの導入

```bash
curl -fsSL https://raw.githubusercontent.com/czbone/docker-paas/main/deploy/preinstall.sh | sudo bash
curl -fsSL https://raw.githubusercontent.com/czbone/docker-paas/main/deploy/install.sh | sudo bash
```

手元のツリーから入れるときは、そのディレクトリで `sudo bash deploy/preinstall.sh` のあと `sudo bash deploy/install.sh` を実行します。プレインストーラーは待受ポートと Docker を確認し、足りない Docker Engine とホストの Firewall Bouncer パッケージを入れます。既存の Docker が使えればそれを使います。

## 手元での起動

```bash
cp deploy/env.example .env
docker compose -f deploy/compose.yaml --env-file .env up --build
```

管理画面は `http://127.0.0.1:8000` です。`deploy/env.example` のパスワードは開発用です。

## テスト

PostgreSQL を使う Store のテスト手順は [docs/05-quality/local-postgresql.md](docs/05-quality/local-postgresql.md) です。

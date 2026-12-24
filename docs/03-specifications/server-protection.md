# サーバー保護

- ステータス: 確定
- 更新日: 2026-12-24

サーバー全体の異常検知とアクセス遮断には CrowdSec を使う。規則の正本は [セキュリティ](../02-architecture/security-architecture.md) と [Phase 5](phase-5-operational-security.md) である。

## 構成

Docker Compose には次を含める。

- CrowdSec Agent
- Traefik bouncer
- CrowdSec 設定の保存先
- SSH 認証ログの読み取り専用マウント

HTTP/HTTPS の入口は Traefik であり、bouncer がその手前で遮断判定を行う。CrowdSec 専用の Docker Socket は追加しない。ホストの iptables と nftables は、Compose コンテナから直接変更しない。

ホスト Firewall Bouncer のパッケージは、プレインストーラーが Debian または Ubuntu で導入を試みる。CrowdSec の apt リポジトリもプレインストーラーが追加する。ホストへ CrowdSec エンジンは入れない。設定と起動は、bouncer キーと Local API が揃ったあとインストーラーが行う。インストーラーは Local API の応答を待ってからホスト Firewall Bouncer を起動する。導入できないとき、および利用者が自分で連携するときは、検知と Traefik bouncer による HTTP/HTTPS 保護だけを有効にする。連携の失敗は docker-paas の起動を失敗させない。

## 保護状態

管理画面とインストーラー出力は、次を確認できるようにする。

- HTTP/HTTPS の保護が有効か
- SSH の保護が有効か
- ホストファイアウォール連携が有効か

どれかが無効でも、管理画面とアプリケーションの起動は続ける。

## ホワイトリストと隔離解除

誤隔離を避けるため、運用者は次を行う。

1. 管理用の送信元 IP を CrowdSec のホワイトリストへ入れる。
2. 隔離された IP は、ホストの Firewall Bouncer または CrowdSec の決定一覧から解除する。
3. Traefik 経由で拒否された場合は、同じ IP の決定が残っていないかを確認する。

ホワイトリストと ban 解除の情報は、インストーラーの再実行で上書きしない。

## 置かないもの

docker-paas によるパケットフィルターの開閉、CrowdSec 専用の Docker Socket、ホストシェルからの任意の遮断コマンド。

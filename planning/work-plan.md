# 開発計画

1. Stage 1：現状の完成度を高める
   - インストール処理の検証
   - ログイン・セッション管理
   - Agentとの通信
   - Dockerfileビルドとコンテナ起動
   - Jobの排他制御
   - エラー処理とテスト
   まずは現在の機能を安定させます。
2. Stage 2：Docker Platform Environmentの管理基盤
   - Docker Platform Environmentの登録・削除
   - Agentの登録と認証
   - Agentの接続状態管理
   - Docker Engineの情報取得
   - Runtime Modeの検出
   - Standalone / Swarmの識別
   ここが、このシステムの最も重要な基盤になります。
3. Stage 3：Runtime Adapter
   - Standalone Adapter
   - Swarm Adapter
   - Capability管理
   - Container / Service / Taskの情報取得
   - Runtime Modeに応じたAPI制御
   StandaloneとSwarmの違いを吸収する部分です。
4. Stage 4：PaaSとしてのアプリケーション管理
   - ApplicationとDeployment Target
   - Git連携
   - Build Worker / BuildKit
   - Registry
   - 環境変数・Secret
   - デプロイ履歴とRollback
   - Health Check
5. Stage 5：運用機能
   - Traefikによるドメイン管理
   - HTTPS
   - ログ・メトリクス
   - Volume・Network管理
   - Backup / Restore
   - リソース制限
   - テンプレート

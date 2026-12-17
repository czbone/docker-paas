# Deployment Target

- ステータス: 確定
- 更新日: 2026-12-17

Deployment Target は、1 件の Application を 1 件の Docker Environment へ置く配置です。同じ Application を複数の Environment へ同時に置くことはしません。配置先は作成時に選び、その後は変えません。

関連: [アプリケーション](application-management.md)、[デプロイ](deployment.md)、[Docker Environment](docker-environment.md)

## 記録

`deployment_targets` が配置の正本です。1 行が 1 アプリケーションです。`application_id` は一意です。

`applications.environment_id` は、その行の `environment_id` と同じ値です。作成時に同じ処理で書きます。Job の取得と Heartbeat は、この列で対象を絞ります。

既存のアプリケーションは、移行時に今の `environment_id` から配置を 1 件作ります。

## 作成時の選択

作成の入力に `environment_id` が必要です。次をすべて満たす Environment だけを受け付けます。

- 行がある
- `fresh` である
- `status` が `connected` である
- 登録した実行方式と検出結果がどちらも `standalone` である

行が無いときは 404 `not_found` です。`fresh` でないときは 409 `agent_offline` です。`fresh` でも受付条件を満たさないときは 409 `mode_mismatch` です。他の Environment の状態は、この判定に使いません。

## ホストポート

ホストポートの一意範囲は、同じ Environment のアプリケーションです。別の Environment では、同じホストポートを使えます。`8000` は、どの Environment でも拒否します。配置先が `local` のときは、`80` と `443` も拒否します。

## アクセス URL

管理画面は、配置先の名前が `local` のとき、開いているホストとホストポートの HTTP をリストの先頭にします。この 1 件は削除できません。保存した SSL ホスト名は、その後に `https://ホスト名` として足します。管理画面を SSL のホスト名で開いているとき、先頭のホストはそのホスト名です。それ以外の配置先には公開アドレスが無いので、リンクは出さず、Environment の名前とホストポートだけを表示します。Control Plane は HTTP の URL を組み立てません。SSL ホスト名の追加と削除は [ドメインとプロキシ](domain-and-proxy.md) です。

## この範囲に含めないもの

1 つの Application を複数の Deployment Target へ置くこと、配置先の変更、Shared Service、Organization、Project、Application Environment。

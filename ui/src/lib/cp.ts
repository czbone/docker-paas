export interface User {
  id: string;
  email: string;
}

export interface Capabilities {
  deploy: boolean;
  stop: boolean;
}

export interface Environment {
  id: string;
  name: string;
  runtime_mode: string;
  status: string;
  detected_mode: string;
  engine_version: string;
  swarm_id: string;
  swarm_state: string;
  last_seen_at?: string | null;
  fresh: boolean;
  capabilities?: Capabilities;
}

export interface Application {
  id: string;
  name: string;
  repo_url: string;
  branch: string;
  dockerfile_path: string;
  host_port: number;
  container_port: number;
  environment_id: string;
  desired_state: string;
  observed_status: string;
  health_status: string;
  container_id: string;
  image_ref: string;
  log_tail?: string;
  observed_at?: string | null;
  created_at: string;
  updated_at: string;
  hostnames?: string[];
  runtime?: string;
  compose_path?: string;
  published_service?: string;
  cpu_limit?: string;
  memory_limit_mib?: number | null;
  volumes?: Volume[];
  env?: EnvVar[];
  secret_names?: string[];
}

export interface Volume {
  id: string;
  application_id?: string | null;
  environment_id: string;
  name: string;
  path: string;
  service: string;
  docker_name: string;
}

export interface EnvVar {
  name: string;
  value: string;
}

export interface AuditLog {
  id: string;
  created_at: string;
  action: string;
  target_type: string;
  target_id: string;
  target_name: string;
  result: string;
}

export interface Deployment {
  id: string;
  application_id: string;
  repo_url: string;
  branch: string;
  dockerfile_path: string;
  host_port: number;
  container_port: number;
  action: string;
  status: string;
  image_ref: string;
  container_id: string;
  error?: string;
  created_at: string;
  finished_at?: string | null;
}

export interface Job {
  id: string;
  application_id: string;
  deployment_id?: string;
  type: string;
  status: string;
  error?: string;
  created_at: string;
  started_at?: string | null;
  finished_at?: string | null;
}

export interface ApplicationDetail {
  application: Application;
  deployments: Deployment[];
  jobs: Job[];
  rollback_image_ref: string;
  hostnames: string[];
  volumes?: Volume[];
  env?: EnvVar[];
  secret_names?: string[];
}

export interface Hostnames {
  hostnames: string[];
}

function controlPlane(): string {
  return process.env.CONTROL_PLANE_URL ?? "http://127.0.0.1:8080";
}

export async function loadJSON<T>(path: string, request: Request): Promise<{ status: number; data: T | null }> {
  const response = await fetch(controlPlane() + path, {
    headers: {
      accept: "application/json",
      cookie: request.headers.get("cookie") ?? "",
    },
  });
  if (response.status === 204) {
    return { status: 204, data: null };
  }
  const text = await response.text();
  if (!text) {
    return { status: response.status, data: null };
  }
  return { status: response.status, data: JSON.parse(text) as T };
}

export const errorText: Record<string, string> = {
  credentials: "メールアドレスまたはパスワードが違います",
  invalid_name: "名前は1〜64文字の文字、数字、空白、ピリオド、アンダースコア、ハイフンで指定してください",
  invalid_repo: "公開 GitHub リポジトリの https://github.com/owner/repo 形式だけを受け付けます",
  invalid_branch: "ブランチ名に使えない文字が含まれています",
  invalid_dockerfile: "Dockerfile のパスはリポジトリ内の相対パスだけを指定できます",
  invalid_port: "ポートは 1 から 65535 の整数です。8000 は管理画面が使用しています。配置先が local のときは 80 と 443 も使えません",
  agent_offline: "Agent が接続されていません。しばらくしてから再度実行してください",
  mode_mismatch: "Docker の実行方式が登録内容と一致しないため、操作を止めています",
  port_in_use: "そのホストポートは別のアプリケーションが使用しています",
  job_active: "実行中の処理が終わるまで待ってください",
  nothing_to_rollback: "戻すイメージがありません",
  not_stopped: "停止してから削除してください",
  not_found: "対象が見つかりません",
  name_in_use: "その名前の Environment は既にあります",
  application_name_in_use: "その名前のアプリケーションは既にあります",
  environment_protected: "インストール先の Environment は削除できません",
  environment_in_use: "アプリケーションが残っている Environment は削除できません",
  hostname_in_use: "そのホスト名は使用されています",
  unauthorized: "ログインが必要です",
  invalid: "要求の形式を確認してください",
  error: "処理に失敗しました",
};

export function errorMessage(code: string | null): string {
  if (!code) return "";
  return errorText[code] ?? "処理に失敗しました";
}

export function formatTime(value?: string | null): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("ja-JP", {
    dateStyle: "medium",
    timeStyle: "medium",
    timeZone: "Asia/Tokyo",
  }).format(date);
}

export function localEnvironment(envs: Environment[] | null | undefined): Environment | undefined {
  return envs?.find((env) => env.name === "local");
}

export function environmentByID(envs: Environment[] | null | undefined, id: string): Environment | undefined {
  return envs?.find((env) => env.id === id);
}

export function anyDeployable(envs: Environment[] | null | undefined): boolean {
  return envs?.some((env) => canDeploy(env)) === true;
}

export function canDeploy(env: Environment | undefined): boolean {
  return env?.capabilities?.deploy === true;
}

export function canStop(env: Environment | undefined): boolean {
  return env?.capabilities?.stop === true;
}

const operationBlocked = "作成、再デプロイ、ロールバック、停止はできません";

export function environmentLabel(env: Environment | undefined): { title: string; detail: string } {
  if (!env || !env.fresh) {
    if (env?.status === "mode_mismatch") {
      return { title: "未接続", detail: `直前の検査では実行方式が一致していませんでした。${operationBlocked}` };
    }
    return { title: "未接続", detail: `Agent からの接続を待っています。${operationBlocked}` };
  }
  if (env.status === "mode_mismatch") {
    return {
      title: "実行方式の不一致",
      detail: `登録は ${env.runtime_mode}、検出は ${env.detected_mode || "不明"} です。${operationBlocked}`,
    };
  }
  if (env.status === "connected") {
    const mode = `実行方式は ${env.runtime_mode} です`;
    if (!canDeploy(env) || !canStop(env)) {
      return { title: "接続中", detail: `${mode}。${operationBlocked}` };
    }
    return { title: "接続中", detail: mode };
  }
  return { title: "未確認", detail: `Docker の状態をまだ判定できていません。${operationBlocked}` };
}

export function appAccessURL(pageURL: URL, hostPort: number): string {
  const host = pageURL.hostname.includes(":") ? `[${pageURL.hostname}]` : pageURL.hostname;
  return `http://${host}:${hostPort}`;
}

export function appAccessURLs(pageURL: URL, hostPort: number, hostnames: string[] | undefined): string[] {
  return [appAccessURL(pageURL, hostPort), ...(hostnames ?? []).map((hostname) => `https://${hostname}`)];
}

export function desiredLabel(value: string): string {
  return value === "running" ? "稼働" : value === "stopped" ? "停止" : value;
}

export function healthLabel(value: string): string {
  switch (value) {
    case "starting":
      return "起動待ち";
    case "healthy":
      return "正常";
    case "unhealthy":
      return "異常";
    default:
      return "未設定";
  }
}

export function observedLabel(value: string): string {
  switch (value) {
    case "running":
      return "稼働中";
    case "exited":
      return "終了";
    case "missing":
      return "なし";
    default:
      return "未確認";
  }
}

export function jobLabel(value: string): string {
  switch (value) {
    case "queued":
      return "待機中";
    case "running":
      return "実行中";
    case "succeeded":
      return "成功";
    case "failed":
      return "失敗";
    case "deploy":
      return "デプロイ";
    case "stop":
      return "停止";
    case "delete":
      return "削除";
    case "rollback":
      return "ロールバック";
    case "publish":
      return "公開";
    case "configure":
      return "設定変更";
    case "volume_delete":
      return "Volume 削除";
    case "backup":
      return "バックアップ";
    case "restore":
      return "Restore";
    default:
      return value;
  }
}

export interface BackupDestination {
  endpoint: string;
  bucket: string;
  prefix: string;
  region: string;
  configured: boolean;
  verified_at?: string | null;
}

export interface BackupSettings {
  directories: string[];
  directory_mode: string;
  database_enabled: boolean;
  database_service: string;
  database_kind: string;
  database_mode: string;
  database_data_path: string;
  custom_executable: string;
  custom_args: string[];
  custom_output: string;
  custom_timeout_sec?: number | null;
  stop_scope: string;
}

export interface BackupSnapshot {
  id: string;
  kind: string;
  application_id?: string;
  application_name: string;
  mode: string;
  destination: string;
  restic_snapshot_id: string;
  status: string;
  warnings: string[];
  units: string[];
  error?: string;
  started_at: string;
  finished_at?: string | null;
}

export interface ProtectionStatus {
  http_https: string;
  ssh: string;
  firewall: string;
  detail: string;
}

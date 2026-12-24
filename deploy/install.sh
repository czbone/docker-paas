#!/usr/bin/env bash
# docker-paas を単一の Linux サーバーへ導入する。
# ホストの確認と準備は preinstall.sh が行い、このスクリプトは同じ確認を再実行する。
set -euo pipefail

DEFAULT_REPO="https://github.com/czbone/docker-paas.git"
DEFAULT_REF="main"
DATA_DIR="/data/docker-paas"

load_host_setup() {
  local self="${BASH_SOURCE[0]:-}"
  local dir=""
  local ref="${DOCKER_PAAS_REF:-$DEFAULT_REF}"
  local url tmp
  if [[ -n "$self" && -f "$self" ]]; then
    dir=$(cd "$(dirname "$self")" && pwd)
    if [[ -f "$dir/host-setup.sh" ]]; then
      # shellcheck disable=SC1091
      . "$dir/host-setup.sh"
      return
    fi
  fi
  if ! command -v curl >/dev/null 2>&1; then
    echo "host-setup.sh の取得には curl が必要です。先に sudo bash deploy/preinstall.sh を実行してください。" >&2
    return 1
  fi
  url="${DOCKER_PAAS_RAW_BASE:-https://raw.githubusercontent.com/czbone/docker-paas/${ref}}/deploy/host-setup.sh"
  tmp=$(mktemp)
  curl -fsSL "$url" -o "$tmp"
  # shellcheck disable=SC1090
  . "$tmp"
  rm -f "$tmp"
}

load_host_setup

random_hex() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 16
  else
    od -An -N16 -tx1 /dev/urandom | tr -d ' \n'
    printf '\n'
  fi
}

resolve_source() {
  if [[ -n "${DOCKER_PAAS_SRC:-}" ]]; then
    if [[ ! -f "${DOCKER_PAAS_SRC}/deploy/compose.yaml" ]]; then
      echo "DOCKER_PAAS_SRC に deploy/compose.yaml がありません。" >&2
      return 1
    fi
    SRC=$(cd "${DOCKER_PAAS_SRC}" && pwd)
    return
  fi
  local self="${BASH_SOURCE[0]:-}"
  if [[ -n "$self" && -f "$self" ]]; then
    local dir
    dir=$(cd "$(dirname "$self")" && pwd)
    if [[ -f "$dir/compose.yaml" && -f "$dir/../go.mod" ]]; then
      SRC=$(cd "$dir/.." && pwd)
      return
    fi
  fi
  if ! command -v git >/dev/null 2>&1; then
    echo "リポジトリの取得には git が必要です。先に sudo bash deploy/preinstall.sh を実行してください。" >&2
    return 1
  fi
  local repo="${DOCKER_PAAS_REPO:-$DEFAULT_REPO}"
  local ref="${DOCKER_PAAS_REF:-$DEFAULT_REF}"
  SRC="${DATA_DIR}/src"
  mkdir -p "${DATA_DIR}"
  if [[ -d "${SRC}/.git" ]]; then
    git -C "${SRC}" fetch --depth 1 origin "${ref}"
    git -C "${SRC}" checkout --force FETCH_HEAD
  else
    rm -rf "${SRC}"
    git clone --depth 1 --branch "${ref}" "${repo}" "${SRC}"
  fi
}

prepare_secrets() {
  local data_dir="$1"
  mkdir -p "${data_dir}/secrets"
  chmod 700 "${data_dir}" "${data_dir}/secrets"
  if [[ -L "${data_dir}/secrets" ]]; then
    echo "secrets ディレクトリがシンボリックリンクです。" >&2
    return 1
  fi

  admin_created=0
  if [[ ! -s "${data_dir}/secrets/admin_password" ]]; then
    admin_created=1
  fi
  local name file
  for name in postgres_password agent_token admin_password config_key crowdsec_bouncer_key; do
    file="${data_dir}/secrets/${name}"
    if [[ -L "$file" ]]; then
      echo "秘密情報ファイルがシンボリックリンクです: ${file}" >&2
      return 1
    fi
    if [[ ! -s "$file" ]]; then
      random_hex > "$file"
    fi
    chmod 600 "$file"
  done

  local admin_email="${ADMIN_EMAIL:-admin@localhost}"
  local acme_email="${ACME_EMAIL:-}"
  if [[ -z "$acme_email" && -f "${data_dir}/.env" ]]; then
    acme_email=$(awk -F= '/^ACME_EMAIL=/{print substr($0,12)}' "${data_dir}/.env" | tr -d '\r')
  fi
  cat > "${data_dir}/.env" <<EOF
POSTGRES_PASSWORD=$(tr -d '\n' < "${data_dir}/secrets/postgres_password")
AGENT_TOKEN=$(tr -d '\n' < "${data_dir}/secrets/agent_token")
ADMIN_EMAIL=${admin_email}
ADMIN_INITIAL_PASSWORD=$(tr -d '\n' < "${data_dir}/secrets/admin_password")
CONFIG_KEY=$(tr -d '\n' < "${data_dir}/secrets/config_key")
CROWDSEC_BOUNCER_KEY=$(tr -d '\n' < "${data_dir}/secrets/crowdsec_bouncer_key")
DOCKER_PAAS_HOST_DATA=${data_dir}
ACME_EMAIL=${acme_email}
EOF
  if [[ ! -f "${data_dir}/protection.json" ]]; then
    cat > "${data_dir}/protection.json" <<'PROTECT'
{"http_https":"unknown","ssh":"unknown","firewall":"unknown","detail":""}
PROTECT
    chmod 600 "${data_dir}/protection.json"
  fi
  chmod 600 "${data_dir}/.env"
}

write_bouncer_conf() {
  local data_dir="$1"
  local bouncer_conf
  bouncer_conf=$(bouncer_conf_path)
  if bouncer_conf_is_docker_paas "${bouncer_conf}"; then
    return 0
  fi
  mkdir -p "$(dirname "${bouncer_conf}")"
  local key
  key=$(tr -d '\n' < "${data_dir}/secrets/crowdsec_bouncer_key")
  local mode="iptables"
  if [[ "$(firewall_bouncer_package)" == "crowdsec-firewall-bouncer-nftables" ]]; then
    mode="nftables"
  fi
  cat > "${bouncer_conf}" <<EOF
mode: ${mode}
pid_dir: /var/run/
update_frequency: 10s
daemonize: true
log_mode: file
log_dir: /var/log/
api_url: http://127.0.0.1:8081/
api_key: ${key}
disable_ipv6: false
deny_action: DROP
EOF
  chmod 600 "${bouncer_conf}"
}

wait_for_crowdsec_lapi() {
  local i=0
  if ! command -v curl >/dev/null 2>&1; then
    return 1
  fi
  while [[ "$i" -lt 60 ]]; do
    i=$((i + 1))
    # 起動直後は接続が切れる。再試行中の curl の表示は出さない。
    if curl -fs -o /dev/null "http://127.0.0.1:8081/health" 2>/dev/null; then
      return 0
    fi
    sleep 2
  done
  return 1
}

start_firewall_bouncer() {
  local i=0
  systemctl enable crowdsec-firewall-bouncer >/dev/null 2>&1 || true
  while [[ "$i" -lt 15 ]]; do
    i=$((i + 1))
    if systemctl is-active --quiet crowdsec-firewall-bouncer >/dev/null 2>&1; then
      return 0
    fi
    systemctl start crowdsec-firewall-bouncer >/dev/null 2>&1 || true
    sleep 2
  done
  systemctl is-active --quiet crowdsec-firewall-bouncer >/dev/null 2>&1
}

configure_protection() {
  local data_dir="$1"
  local src="$2"
  local http_https="disabled"
  local ssh="disabled"
  local firewall="disabled"
  local detail=""
  if docker compose --env-file "${data_dir}/.env" -f "${src}/deploy/compose.yaml" ps --status running crowdsec >/dev/null 2>&1; then
    http_https="enabled"
    ssh="enabled"
  else
    detail="CrowdSec Agent が起動していません。"
  fi
  if command -v crowdsec-firewall-bouncer >/dev/null 2>&1; then
    write_bouncer_conf "${data_dir}"
    if [[ "${http_https}" == "enabled" ]] && ! wait_for_crowdsec_lapi; then
      detail="${detail} CrowdSec の Local API が応答しませんでした。"
    fi
    if ! start_firewall_bouncer; then
      detail="${detail} ホスト Firewall Bouncer を起動できませんでした。"
    fi
    if systemctl is-active --quiet crowdsec-firewall-bouncer >/dev/null 2>&1; then
      firewall="enabled"
    fi
  else
    detail="${detail} ホスト Firewall Bouncer がありません。先に sudo bash deploy/preinstall.sh を実行してください。"
  fi
  cat > "${data_dir}/protection.json" <<EOF
{"http_https":"${http_https}","ssh":"${ssh}","firewall":"${firewall}","detail":"${detail}"}
EOF
  chmod 600 "${data_dir}/protection.json"
  if [[ "${http_https}" != "enabled" || "${ssh}" != "enabled" || "${firewall}" != "enabled" ]]; then
    echo "警告: HTTP/HTTPS、SSH、またはホストファイアウォールの保護が無効です。" >&2
  fi
}

main() {
  check_host "deploy/install.sh"

  umask 077
  prepare_secrets "${DATA_DIR}"
  local created="${admin_created}"
  local admin_email="${ADMIN_EMAIL:-admin@localhost}"

  # 秘密情報を書いたあと、ソースとイメージは通常の権限で作る。
  # umask 077 のままだと package.json が 0600 でイメージに入り、管理画面が起動しない。
  umask 022

  resolve_source

  if [[ ! -f "${SRC}/deploy/compose.yaml" ]]; then
    echo "compose.yaml が見つかりません: ${SRC}" >&2
    exit 1
  fi

  docker compose --env-file "${DATA_DIR}/.env" -f "${SRC}/deploy/compose.yaml" up -d --build postgres control-plane agent ui traefik
  if ! docker compose --env-file "${DATA_DIR}/.env" -f "${SRC}/deploy/compose.yaml" up -d crowdsec; then
    echo "警告: CrowdSec を起動できませんでした。docker-paas の起動は続けます。" >&2
  fi
  configure_protection "${DATA_DIR}" "${SRC}"

  local ready=0
  if command -v curl >/dev/null 2>&1; then
    local i=0
    while [[ "$i" -lt 60 ]]; do
      i=$((i + 1))
      # 起動直後は接続が切れる。再試行中の curl の表示は出さない。
      if curl -fs -o /dev/null "http://127.0.0.1:8000/login" 2>/dev/null; then
        ready=1
        break
      fi
      sleep 2
    done
  else
    ready=1
  fi

  if [[ "$ready" -ne 1 ]]; then
    echo "管理画面の応答を確認できませんでした。" >&2
    docker compose --env-file "${DATA_DIR}/.env" -f "${SRC}/deploy/compose.yaml" logs --tail 80 >&2 || true
    exit 1
  fi

  local ip
  ip=$(hostname -I 2>/dev/null | awk '{print $1}')
  if [[ -z "${ip}" ]]; then
    ip="127.0.0.1"
  fi

  echo
  echo "docker-paas を起動しました。"
  echo "管理画面: http://${ip}:8000"
  echo "管理者メール: ${admin_email}"
  if [[ -f "${DATA_DIR}/protection.json" ]]; then
    echo "保護状態: $(tr -d '\n' < "${DATA_DIR}/protection.json")"
  fi
  if [[ "$created" -eq 1 ]]; then
    echo "初期パスワード: $(tr -d '\n' < "${DATA_DIR}/secrets/admin_password")"
  else
    echo "初期パスワードは変更していません。保存先: ${DATA_DIR}/secrets/admin_password"
  fi
}

# curl | bash では標準入力から読まれ、BASH_SOURCE が未設定になる。
if [[ -z "${BASH_SOURCE+x}" || -z "${BASH_SOURCE[0]:-}" || "${BASH_SOURCE[0]}" == "$0" ]]; then
  main
fi

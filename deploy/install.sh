#!/usr/bin/env bash
# docker-paas を単一の Linux サーバーへ導入する。
# 既存の Docker が使えればそれを使い、無ければ Debian/Ubuntu に Docker Engine を導入する。
set -euo pipefail

DEFAULT_REPO="https://github.com/czbone/docker-paas.git"
DEFAULT_REF="main"
DATA_DIR="/data/docker-paas"

random_hex() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 16
  else
    od -An -N16 -tx1 /dev/urandom | tr -d ' \n'
    printf '\n'
  fi
}

docker_ready() {
  command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 && docker compose version >/dev/null 2>&1
}

read_os() {
  # テストは DOCKER_PAAS_OS_RELEASE で /etc/os-release の代わりを渡す。
  local release="${DOCKER_PAAS_OS_RELEASE:-/etc/os-release}"
  if [[ -f "$release" ]]; then
    # shellcheck disable=SC1090
    . "$release"
  fi
}

install_docker() {
  read_os
  if [[ "${ID:-}" != "ubuntu" && "${ID:-}" != "debian" ]]; then
    echo "Docker が見つかりません。Debian または Ubuntu 以外では自動導入しません。" >&2
    echo "Docker Engine と Docker Compose プラグインを導入してから、再度実行してください。" >&2
    return 1
  fi
  export DEBIAN_FRONTEND=noninteractive
  apt-get update
  apt-get install -y ca-certificates curl
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL "https://download.docker.com/linux/${ID}/gpg" -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/${ID} ${VERSION_CODENAME} stable" \
    > /etc/apt/sources.list.d/docker.list
  apt-get update
  apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  systemctl enable --now docker
}

ensure_tools() {
  read_os
  if [[ "${ID:-}" != "ubuntu" && "${ID:-}" != "debian" ]]; then
    return
  fi
  export DEBIAN_FRONTEND=noninteractive
  local missing=()
  command -v curl >/dev/null 2>&1 || missing+=(curl)
  command -v git >/dev/null 2>&1 || missing+=(git)
  command -v openssl >/dev/null 2>&1 || missing+=(openssl)
  if [[ ${#missing[@]} -gt 0 ]]; then
    apt-get update
    apt-get install -y ca-certificates "${missing[@]}"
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
    echo "リポジトリの取得には git が必要です。" >&2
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

ensure_docker() {
  if command -v docker >/dev/null 2>&1; then
    if ! docker info >/dev/null 2>&1; then
      systemctl enable --now docker >/dev/null 2>&1 || service docker start >/dev/null 2>&1 || true
    fi
    if ! docker info >/dev/null 2>&1; then
      echo "Docker は見つかりましたが、デーモンが応答しません。起動してから再度実行してください。" >&2
      return 1
    fi
    if ! docker compose version >/dev/null 2>&1; then
      read_os
      if [[ "${ID:-}" == "ubuntu" || "${ID:-}" == "debian" ]]; then
        export DEBIAN_FRONTEND=noninteractive
        apt-get update
        apt-get install -y docker-compose-plugin
      else
        echo "Docker Compose プラグインがありません。導入してから再度実行してください。" >&2
        return 1
      fi
    fi
    echo "既存の Docker を使用します。"
  else
    echo "Docker を導入します。"
    install_docker
  fi

  if ! docker_ready; then
    echo "Docker を利用できません。" >&2
    return 1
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
  if command -v apt-get >/dev/null 2>&1; then
    read_os
    if [[ "${ID:-}" == "ubuntu" || "${ID:-}" == "debian" ]]; then
      if ! command -v crowdsec-firewall-bouncer >/dev/null 2>&1; then
        export DEBIAN_FRONTEND=noninteractive
        apt-get install -y crowdsec-firewall-bouncer-iptables >/dev/null 2>&1 || detail="${detail} ホスト Firewall Bouncer を導入できませんでした。"
      fi
      if command -v crowdsec-firewall-bouncer >/dev/null 2>&1; then
        local bouncer_conf="/etc/crowdsec/bouncers/crowdsec-firewall-bouncer.yaml"
        if [[ ! -f "${bouncer_conf}" ]]; then
          mkdir -p /etc/crowdsec/bouncers
          local key
          key=$(tr -d '\n' < "${data_dir}/secrets/crowdsec_bouncer_key")
          cat > "${bouncer_conf}" <<EOF
mode: iptables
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
        fi
        systemctl enable --now crowdsec-firewall-bouncer >/dev/null 2>&1 || detail="${detail} ホスト Firewall Bouncer を起動できませんでした。"
        if systemctl is-active --quiet crowdsec-firewall-bouncer >/dev/null 2>&1; then
          firewall="enabled"
        fi
      fi
    else
      detail="${detail} このディストリビューションではホスト Firewall Bouncer を自動導入しません。"
    fi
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
  if [[ "$(uname -s)" != "Linux" ]]; then
    echo "docker-paas のインストーラは Linux サーバーで実行してください。" >&2
    exit 1
  fi
  if [[ "$(id -u)" -ne 0 ]]; then
    echo "root で実行してください。例: sudo bash deploy/install.sh" >&2
    exit 1
  fi

  umask 077
  ensure_tools
  ensure_docker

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

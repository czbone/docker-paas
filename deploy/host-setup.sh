# docker-paas のホスト確認と準備。preinstall.sh と install.sh から読み込む。
# 直接実行はしない。

DOCKER_PAAS_HOST_SETUP_RAW_BASE="${DOCKER_PAAS_RAW_BASE:-https://raw.githubusercontent.com/czbone/docker-paas}"

read_os() {
  # テストは DOCKER_PAAS_OS_RELEASE で /etc/os-release の代わりを渡す。
  local release="${DOCKER_PAAS_OS_RELEASE:-/etc/os-release}"
  if [[ -f "$release" ]]; then
    # shellcheck disable=SC1090
    . "$release"
  fi
}

require_linux_root() {
  local script_name="$1"
  if [[ "$(uname -s)" != "Linux" ]]; then
    echo "docker-paas は Linux サーバーで実行してください。" >&2
    return 1
  fi
  if [[ "$(id -u)" -ne 0 ]]; then
    echo "root で実行してください。例: sudo bash ${script_name}" >&2
    return 1
  fi
}

require_debian_ubuntu() {
  read_os
  if [[ "${ID:-}" != "ubuntu" && "${ID:-}" != "debian" ]]; then
    echo "Debian または Ubuntu で実行してください。" >&2
    return 1
  fi
}

docker_ready() {
  command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 && docker compose version >/dev/null 2>&1
}

docker_paas_publishes_port() {
  local port="$1"
  command -v docker >/dev/null 2>&1 || return 1
  docker info >/dev/null 2>&1 || return 1
  docker ps --format '{{.Label "com.docker.compose.project"}} {{.Ports}}' 2>/dev/null | awk -v port="$port" '
    $1 == "docker-paas" && $0 ~ (":" port "->") { found = 1 }
    END { exit found ? 0 : 1 }
  '
}

port_is_listening() {
  local port="$1"
  if ! command -v ss >/dev/null 2>&1; then
    echo "ポート確認には ss が必要です。" >&2
    return 2
  fi
  ss -lntH | awk -v port="$port" '
    {
      local_addr = $4
      n = split(local_addr, parts, ":")
      if (parts[n] == port) {
        found = 1
      }
    }
    END { exit found ? 0 : 1 }
  '
}

check_listen_ports() {
  local port status busy=()
  for port in 80 443 8000 8081; do
    status=0
    port_is_listening "$port" || status=$?
    if [[ "$status" -eq 2 ]]; then
      return 1
    fi
    if [[ "$status" -eq 0 ]] && ! docker_paas_publishes_port "$port"; then
      busy+=("$port")
    fi
  done
  if [[ ${#busy[@]} -gt 0 ]]; then
    echo "次のポートが他のプロセスに使われています: ${busy[*]}" >&2
    echo "使用中のプロセスは停止しません。ポートを空けてから再度実行してください。" >&2
    return 1
  fi
}

check_docker() {
  if command -v docker >/dev/null 2>&1; then
    if ! docker info >/dev/null 2>&1; then
      systemctl enable --now docker >/dev/null 2>&1 || service docker start >/dev/null 2>&1 || true
    fi
  fi
  if docker_ready; then
    echo "Docker を確認しました。"
    return 0
  fi
  echo "Docker Engine と Compose プラグインが使えません。先に sudo bash deploy/preinstall.sh を実行してください。" >&2
  return 1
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
  export DEBIAN_FRONTEND=noninteractive
  local missing=()
  command -v curl >/dev/null 2>&1 || missing+=(curl)
  command -v git >/dev/null 2>&1 || missing+=(git)
  command -v openssl >/dev/null 2>&1 || missing+=(openssl)
  command -v gpg >/dev/null 2>&1 || missing+=(gnupg)
  command -v ss >/dev/null 2>&1 || missing+=(iproute2)
  if [[ ${#missing[@]} -gt 0 ]]; then
    apt-get update
    apt-get install -y ca-certificates "${missing[@]}"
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
      export DEBIAN_FRONTEND=noninteractive
      apt-get update
      apt-get install -y docker-compose-plugin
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

ensure_crowdsec_repo() {
  export DEBIAN_FRONTEND=noninteractive
  apt-get install -y ca-certificates curl gnupg
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL "https://packagecloud.io/crowdsec/crowdsec/gpgkey" | gpg --dearmor > /etc/apt/keyrings/crowdsec_crowdsec-archive-keyring.gpg
  chmod a+r /etc/apt/keyrings/crowdsec_crowdsec-archive-keyring.gpg
  echo "deb [signed-by=/etc/apt/keyrings/crowdsec_crowdsec-archive-keyring.gpg] https://packagecloud.io/crowdsec/crowdsec/any any main" \
    > /etc/apt/sources.list.d/crowdsec_crowdsec.list
  apt-get update
}

firewall_bouncer_package() {
  if command -v iptables >/dev/null 2>&1 && iptables -V 2>/dev/null | grep -q nf_tables; then
    echo "crowdsec-firewall-bouncer-nftables"
    return
  fi
  echo "crowdsec-firewall-bouncer-iptables"
}

bouncer_conf_path() {
  echo "${DOCKER_PAAS_BOUNCER_CONF:-/etc/crowdsec/bouncers/crowdsec-firewall-bouncer.yaml}"
}

bouncer_conf_is_docker_paas() {
  local conf="$1"
  [[ -f "$conf" ]] || return 1
  grep -Eq '^[[:space:]]*api_url:[[:space:]]*http://127\.0\.0\.1:8081/?[[:space:]]*$' "$conf"
}

install_firewall_bouncer_package() {
  local pkg conf
  if command -v crowdsec-firewall-bouncer >/dev/null 2>&1; then
    echo "既存の Firewall Bouncer を使用します。"
  else
    pkg=$(firewall_bouncer_package)
    export DEBIAN_FRONTEND=noninteractive
    if ! apt-get install -y "$pkg"; then
      echo "ホスト Firewall Bouncer を導入できませんでした。" >&2
      return 1
    fi
  fi
  conf=$(bouncer_conf_path)
  if bouncer_conf_is_docker_paas "$conf"; then
    return 0
  fi
  # Local API がまだ無いので、docker-paas 用設定が入るまで止めておく。
  systemctl disable --now crowdsec-firewall-bouncer >/dev/null 2>&1 || true
}

check_host() {
  require_linux_root "$1" || return 1
  require_debian_ubuntu || return 1
  check_listen_ports || return 1
  check_docker || return 1
}

prepare_host() {
  require_linux_root "deploy/preinstall.sh" || return 1
  require_debian_ubuntu || return 1
  ensure_tools
  check_listen_ports || return 1
  ensure_docker || return 1
  check_listen_ports || return 1
  if ! ensure_crowdsec_repo; then
    echo "警告: CrowdSec の apt リポジトリを追加できませんでした。" >&2
  fi
  if ! install_firewall_bouncer_package; then
    echo "警告: ホスト Firewall Bouncer の導入に失敗しました。docker-paas の起動は続けられます。" >&2
  fi
}

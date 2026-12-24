#!/usr/bin/env bash
# プレインストーラーのホスト確認を、root や実 apt なしで確認する。
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck disable=SC1091
source "${root}/deploy/preinstall.sh"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

assert_fail() {
  local pattern=$1
  shift
  set +e
  local output
  output=$("$@" 2>&1)
  local status=$?
  set -e
  if [[ "$status" -eq 0 ]]; then
    fail "$* succeeded: ${output}"
  fi
  if [[ "$output" != *"$pattern"* ]]; then
    fail "$* output ${output}"
  fi
}

os_release=${tmp}/os-release
export DOCKER_PAAS_OS_RELEASE="$os_release"
printf 'ID=alpine\n' > "$os_release"
assert_fail "Debian または Ubuntu" require_debian_ubuntu

printf 'ID=ubuntu\nVERSION_CODENAME=noble\n' > "$os_release"
require_debian_ubuntu

ss() {
  cat "${tmp}/ss.out"
}
docker_info_status=1
docker_ps_out=""
docker() {
  case "${1:-}" in
    info) return "$docker_info_status" ;;
    compose) return 0 ;;
    ps) printf '%s\n' "$docker_ps_out" ;;
    *) return 1 ;;
  esac
}

: > "${tmp}/ss.out"
check_listen_ports

printf '%s\n' "LISTEN 0 4096 0.0.0.0:80 0.0.0.0:*" > "${tmp}/ss.out"
assert_fail "80" check_listen_ports

docker_info_status=0
docker_ps_out='docker-paas 0.0.0.0:80->80/tcp, :::80->80/tcp'
check_listen_ports

printf '%s\n' "LISTEN 0 4096 127.0.0.1:8081 0.0.0.0:*" > "${tmp}/ss.out"
docker_ps_out=""
assert_fail "8081" check_listen_ports

docker_ps_out='docker-paas 127.0.0.1:8081->8080/tcp'
check_listen_ports

iptables() {
  echo "iptables v1.8.10 (nf_tables)"
}
[[ "$(firewall_bouncer_package)" == "crowdsec-firewall-bouncer-nftables" ]] || fail "nftables package"

iptables() {
  echo "iptables v1.8.10 (legacy)"
}
[[ "$(firewall_bouncer_package)" == "crowdsec-firewall-bouncer-iptables" ]] || fail "iptables package"

apt-get() {
  echo "apt-get $*" >> "${tmp}/apt.log"
  return 0
}
systemctl() { return 1; }
service() { return 1; }

docker_info_status=0
docker() {
  case "${1:-}" in
    info) return "$docker_info_status" ;;
    compose) return 0 ;;
    ps) return 0 ;;
    *) return 1 ;;
  esac
}
output=$(ensure_docker)
[[ "$output" == "既存の Docker を使用します。" ]] || fail "existing docker: ${output}"
[[ ! -f "${tmp}/apt.log" ]] || fail "apt ran for existing docker"

[[ ! -e /data/docker-paas/secrets ]] || echo "note: existing docker-paas data was left untouched by tests"
if [[ -d "${tmp}/data" ]]; then
  fail "preinstall created data dir"
fi

if [[ "$(id -u)" -ne 0 || "$(uname -s)" != "Linux" ]]; then
  set +e
  stdin_output=$(bash < "${root}/deploy/preinstall.sh" 2>&1)
  stdin_status=$?
  set -e
  if [[ "$stdin_status" -eq 0 || "$stdin_output" == *"unbound variable"* ]]; then
    fail "stdin preinstall: ${stdin_status} ${stdin_output}"
  fi
fi

echo "preinstall tests passed"

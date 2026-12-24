#!/usr/bin/env bash
# インストーラの秘密情報と Docker 判定を、root や導入処理なしで確認する。
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck disable=SC1091
source "${root}/deploy/install.sh"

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

file_mode() {
  stat -c '%a' "$1" 2>/dev/null || stat -f '%OLp' "$1"
}

ADMIN_EMAIL=admin@localhost
export ADMIN_EMAIL

prepare_secrets "${tmp}/data"
if [[ "$admin_created" -ne 1 ]]; then
  fail "admin_created ${admin_created}"
fi
read_secret() {
  tr -d '\r\n' < "$1"
}

postgres=$(read_secret "${tmp}/data/secrets/postgres_password")
agent=$(read_secret "${tmp}/data/secrets/agent_token")
admin=$(read_secret "${tmp}/data/secrets/admin_password")
config=$(read_secret "${tmp}/data/secrets/config_key")
bouncer=$(read_secret "${tmp}/data/secrets/crowdsec_bouncer_key")
[[ -n "$postgres" && -n "$agent" && -n "$admin" && -n "$config" && -n "$bouncer" ]] || fail "empty secret"
if [[ "$(uname -s)" == "Linux" ]]; then
  [[ "$(file_mode "${tmp}/data")" == "700" ]] || fail "data mode"
  [[ "$(file_mode "${tmp}/data/secrets")" == "700" ]] || fail "secrets mode"
  [[ "$(file_mode "${tmp}/data/secrets/postgres_password")" == "600" ]] || fail "secret mode"
  [[ "$(file_mode "${tmp}/data/.env")" == "600" ]] || fail "env mode"
fi
grep -q "POSTGRES_PASSWORD=${postgres}" "${tmp}/data/.env" || fail ".env password"

prepare_secrets "${tmp}/data"
if [[ "$admin_created" -ne 0 ]]; then
  fail "recreated admin"
fi
[[ "$(read_secret "${tmp}/data/secrets/postgres_password")" == "$postgres" ]] || fail "postgres overwritten"
[[ "$(read_secret "${tmp}/data/secrets/agent_token")" == "$agent" ]] || fail "token overwritten"
[[ "$(read_secret "${tmp}/data/secrets/admin_password")" == "$admin" ]] || fail "admin overwritten"
[[ "$(read_secret "${tmp}/data/secrets/config_key")" == "$config" ]] || fail "config key overwritten"
[[ "$(read_secret "${tmp}/data/secrets/crowdsec_bouncer_key")" == "$bouncer" ]] || fail "bouncer overwritten"
[[ -f "${tmp}/data/protection.json" ]] || fail "protection status missing"

: > "${tmp}/data/secrets/agent_token"
prepare_secrets "${tmp}/data"
[[ -s "${tmp}/data/secrets/agent_token" ]] || fail "empty token kept"
[[ "$(read_secret "${tmp}/data/secrets/postgres_password")" == "$postgres" ]] || fail "postgres changed with token"
[[ "$(read_secret "${tmp}/data/secrets/agent_token")" != "$agent" ]] || fail "empty token reused"

link_or_skip() {
  local target=$1
  local link=$2
  local kind=$3
  MSYS=winsymlinks:nativestrict ln -s "$target" "$link" 2>/dev/null || true
  if [[ -e "$link" && ! -L "$link" ]]; then
    if [[ -d "$link" ]]; then
      rm -rf "$link"
    else
      rm -f "$link"
    fi
  fi
  if [[ -L "$link" ]]; then
    return 0
  fi
  if command -v cmd.exe >/dev/null 2>&1; then
    local win_link win_target
    win_link=$(cygpath -w "$link")
    win_target=$(cygpath -w "$target")
    if [[ "$kind" == "dir" ]]; then
      cmd.exe //c mklink /D "$win_link" "$win_target" >/dev/null 2>&1 || true
    else
      cmd.exe //c mklink "$win_link" "$win_target" >/dev/null 2>&1 || true
    fi
  fi
  [[ -L "$link" ]]
}

mkdir -p "${tmp}/link-file/secrets"
printf '%s\n' "$postgres" > "${tmp}/link-file/secrets/postgres_password"
if link_or_skip "${tmp}/link-file/secrets/postgres_password" "${tmp}/link-file/secrets/agent_token" file; then
  assert_fail "シンボリックリンク" prepare_secrets "${tmp}/link-file"
else
  echo "skip file symlink check"
fi

mkdir -p "${tmp}/secret-target"
mkdir -p "${tmp}/link-dir"
if link_or_skip "${tmp}/secret-target" "${tmp}/link-dir/secrets" dir; then
  assert_fail "シンボリックリンク" prepare_secrets "${tmp}/link-dir"
else
  echo "skip directory symlink check"
fi

docker_info_status=0
docker_compose_status=0
docker() {
  case "${1:-}" in
    info) return "$docker_info_status" ;;
    compose) return "$docker_compose_status" ;;
    ps) return 0 ;;
    *) return 1 ;;
  esac
}
systemctl() { return 1; }
service() { return 1; }
apt-get() {
  echo "apt-get $*" >> "${tmp}/apt.log"
  return 0
}
ss() {
  return 0
}

os_release=${tmp}/os-release
export DOCKER_PAAS_OS_RELEASE="$os_release"
printf 'ID=debian\n' > "$os_release"

output=$(check_docker)
[[ "$output" == "Docker を確認しました。" ]] || fail "existing docker: ${output}"
[[ ! -f "${tmp}/apt.log" ]] || fail "apt ran for existing docker"

docker_info_status=1
assert_fail "Docker Engine と Compose プラグインが使えません" check_docker
[[ ! -f "${tmp}/apt.log" ]] || fail "apt ran when docker daemon was down"

docker_info_status=0
docker_compose_status=1
assert_fail "preinstall.sh" check_docker
[[ ! -f "${tmp}/apt.log" ]] || fail "apt ran for missing compose plugin"

unset -f docker
saved_path=$PATH
export PATH="${tmp}"
assert_fail "preinstall.sh" check_docker
[[ ! -f "${tmp}/apt.log" ]] || fail "apt ran without docker"
export PATH="$saved_path"
docker() {
  case "${1:-}" in
    info) return "$docker_info_status" ;;
    compose) return "$docker_compose_status" ;;
    ps) return 0 ;;
    *) return 1 ;;
  esac
}

printf 'api_url: http://127.0.0.1:8080/\n' > "${tmp}/bouncer.yaml"
export DOCKER_PAAS_BOUNCER_CONF="${tmp}/bouncer.yaml"
if bouncer_conf_is_docker_paas "${tmp}/bouncer.yaml"; then
  fail "default bouncer conf treated as docker-paas"
fi
printf 'api_url: http://127.0.0.1:8081/\n' > "${tmp}/bouncer.yaml"
bouncer_conf_is_docker_paas "${tmp}/bouncer.yaml" || fail "docker-paas bouncer conf not detected"

sleep() { :; }
curl_status=1
curl_calls=0
curl() {
  curl_calls=$((curl_calls + 1))
  if [[ "$curl_calls" -ge 3 ]]; then
    return 0
  fi
  return "$curl_status"
}
wait_for_crowdsec_lapi || fail "lapi wait should succeed after retries"
[[ "$curl_calls" -ge 3 ]] || fail "lapi wait retries ${curl_calls}"

curl_calls=0
curl() { return 1; }
if wait_for_crowdsec_lapi; then
  fail "lapi wait succeeded without health"
fi

bouncer_active=1
systemctl() {
  case "${1:-}" in
    is-active)
      [[ "$bouncer_active" -eq 0 ]]
      ;;
    enable|start)
      bouncer_active=0
      return 0
      ;;
    *) return 1 ;;
  esac
}
start_firewall_bouncer || fail "bouncer start"
[[ "$bouncer_active" -eq 0 ]] || fail "bouncer not started"

# root で Linux の標準入力実行は導入が始まる。それ以外では、未設定の BASH_SOURCE で止まらないことを確認する。
if [[ "$(id -u)" -ne 0 || "$(uname -s)" != "Linux" ]]; then
  set +e
  stdin_output=$(bash < "${root}/deploy/install.sh" 2>&1)
  stdin_status=$?
  set -e
  if [[ "$stdin_status" -eq 0 || "$stdin_output" == *"unbound variable"* ]]; then
    fail "stdin install: ${stdin_status} ${stdin_output}"
  fi
fi

echo "install tests passed"

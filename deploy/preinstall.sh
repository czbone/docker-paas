#!/usr/bin/env bash
# docker-paas が動作するホストを確認し、足りない下地を整える。
set -euo pipefail

load_host_setup() {
  local self="${BASH_SOURCE[0]:-}"
  local dir=""
  local ref="${DOCKER_PAAS_REF:-main}"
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
    echo "host-setup.sh の取得には curl が必要です。" >&2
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

main() {
  umask 022
  prepare_host
  echo
  echo "ホストの準備が終わりました。"
  echo "続けてインストーラーを実行してください。例: sudo bash deploy/install.sh"
  echo "SSH は鍵認証を推奨します。パスワード認証を無効にするかどうかは、このホストの導入方針で確認してください。"
}

# curl | bash では標準入力から読まれ、BASH_SOURCE が未設定になる。
if [[ -z "${BASH_SOURCE+x}" || -z "${BASH_SOURCE[0]:-}" || "${BASH_SOURCE[0]}" == "$0" ]]; then
  main
fi

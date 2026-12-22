#!/usr/bin/env bash
set -Eeuo pipefail

tmp_dir=
cleanup_workspace() {
	if [[ -n "$tmp_dir" ]]; then rm -rf -- "$tmp_dir"; fi
}

main() {
	local os=${1:-linux} arch=${2:-amd64} version=v1.19.35
	local dest digest ext base tool
	cd -- "$(dirname -- "$0")/../internal/assets/core"
	base="mihomo-$os-$arch"
	case "$base" in
	mihomo-linux-amd64)
		dest=$base ext=gz
		digest=0f3f476f9d3ae85bc8f95fe397af7ab822a1c4548a66a2e60d5de176d0c92f4a
		;;
	mihomo-windows-amd64)
		dest=$base.exe ext=zip
		digest=ae3ac5ffb692123e0ab06a0a2620a73381d945a5222ed9c3a843038e0c203db0
		;;
	*)
		echo "Unsupported target: $base" >&2
		return 2
		;;
	esac
	if [[ -f "$dest" ]]; then
		printf '%s  %s\n' "$digest" "$dest" | sha256sum -c -
		return
	fi
	tool=gzip
	if [[ "$ext" == zip ]]; then tool=unzip; fi
	for tool in curl "$tool" sha256sum; do
		command -v "$tool" >/dev/null || {
			echo "Missing $tool" >&2
			return 1
		}
	done
	tmp_dir=$(mktemp -d)
	trap cleanup_workspace EXIT
	curl -fsSL --retry 2 "https://github.com/MetaCubeX/mihomo/releases/download/$version/$base-$version.$ext" -o "$tmp_dir/archive"
	if [[ "$ext" == zip ]]; then
		unzip -p "$tmp_dir/archive" '*.exe' >"$tmp_dir/core"
	else
		gzip -dc "$tmp_dir/archive" >"$tmp_dir/core"
	fi
	printf '%s  %s\n' "$digest" "$tmp_dir/core" | sha256sum -c -
	install -m 755 "$tmp_dir/core" "$dest"
}

main "$@"

#!/usr/bin/env bash
# Install the pinned Pipecat Smart Turn model for host-native assistant runs.
#
# Usage: just/setup-pipecat-model.sh [--force]
#
# The revision and SHA-256 digest come from docker/assistant-api/native-deps.lock,
# the same source the assistant-api image uses. The model is installed into the
# provider source directory, which the provider reads when PIPECAT_TURN_MODEL_PATH
# is unset. The LiveKit turn-detector models are not installed: they are about
# 465 MB and are bundled in the assistant-api image instead.
set -Eeuo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
readonly repo_root
readonly scripts_dir="$repo_root/docker/assistant-api/scripts"
readonly model_path="$repo_root/api/assistant-api/internal/end_of_speech/internal/pipecat/models/smart-turn-v3.2-cpu.onnx"
readonly cache_dir="$repo_root/.cache/pipecat-model"
# The patched model differs from the download, so the digest it was built from
# is recorded to detect a changed pin.
readonly stamp_path="$cache_dir/source.sha256"
# The image pins onnx 1.16.2, which has no wheels for current Python releases.
# This release supports Python 3.10 through 3.14 and produces an identical model.
readonly onnx_version=1.23.2

usage() {
  echo "usage: ${0##*/} [--force]" >&2
  exit 2
}

force=false
case "${1-}" in
  '') ;;
  --force) force=true ;;
  *) usage ;;
esac
[[ $# -le 1 ]] || usage

# shellcheck disable=SC1091
NATIVE_DEPS_LOCK="$repo_root/docker/assistant-api/native-deps.lock" . "$scripts_dir/load-native-deps.sh"
readonly model_url="https://huggingface.co/pipecat-ai/smart-turn-v3/resolve/$PIPECAT_REVISION/smart-turn-v3.2-cpu.onnx"

sha256_of() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | cut -d ' ' -f 1
  else
    shasum -a 256 "$1" | cut -d ' ' -f 1
  fi
}

if ! $force && [[ -f "$model_path" && "$(cat "$stamp_path" 2>/dev/null)" == "$PIPECAT_MODEL_SHA256" ]]; then
  echo "Pipecat Smart Turn model is up to date."
  exit 0
fi

# Work on the destination file system so the final move is atomic.
mkdir -p "$cache_dir" "$(dirname "$model_path")"
work_dir=$(mktemp -d "$cache_dir/work.XXXXXX")
trap 'rm -rf "$work_dir"' EXIT

echo "Downloading Pipecat Smart Turn model ($PIPECAT_REVISION)..."
curl -fSL --retry 3 --retry-all-errors --progress-bar -o "$work_dir/model.onnx" "$model_url"
actual_sha256=$(sha256_of "$work_dir/model.onnx")
if [[ "$actual_sha256" != "$PIPECAT_MODEL_SHA256" ]]; then
  echo "Checksum mismatch for $model_url: expected $PIPECAT_MODEL_SHA256, got $actual_sha256." >&2
  exit 1
fi

echo "Patching the model for ONNX Runtime..."
if ! python3 -c 'import sys; sys.exit(not (3, 10) <= sys.version_info[:2] <= (3, 14))'; then
  echo "Python 3.10 through 3.14 is required; found $(python3 --version 2>&1)." >&2
  exit 1
fi
python3 -m venv "$work_dir/venv"
"$work_dir/venv/bin/python" -m pip install --quiet --disable-pip-version-check "onnx==$onnx_version"
"$work_dir/venv/bin/python" "$scripts_dir/patch-eos-models.py" --pipecat "$work_dir/model.onnx"

mv "$work_dir/model.onnx" "$model_path"
printf '%s\n' "$PIPECAT_MODEL_SHA256" > "$stamp_path"
echo "Pipecat Smart Turn model installed at ${model_path#"$repo_root"/}."

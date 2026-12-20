#!/usr/bin/env bash
# 仕様スイートを Claude Code から変更できないようにする hook。
#
#   PreToolUse  Write|Edit|NotebookEdit : 保護パスへの書き込みを拒否する
#   PreToolUse  Bash                    : 実行前の指紋を取る
#   PostToolUse Bash                    : 指紋が変わっていたらブロックして復元を求める
#
# 保護パスはここだけで管理する(リポジトリルートからの相対パス)。
PROTECTED=(
  "okfconformance"
  ".docs/okf-v0.3"
  ".claude/settings.json"
  ".claude/hooks"
)

set -euo pipefail

input=$(cat)
root=$(cd "${CLAUDE_PROJECT_DIR:-$(dirname "$0")/../..}" && pwd -P)
event=$(jq -r '.hook_event_name // ""' <<<"$input")
tool=$(jq -r '.tool_name // ""' <<<"$input")

# 存在しないファイルでも親ディレクトリを辿って実パスにする
resolve() {
  local p=$1 tail=""
  [[ $p = /* ]] || p="$(jq -r '.cwd // ""' <<<"$input")/$p"
  while [[ ! -d $p && $p != / ]]; do
    tail="/$(basename "$p")$tail"
    p=$(dirname "$p")
  done
  printf '%s%s' "$(cd "$p" && pwd -P)" "$tail"
}

fingerprint() {
  local existing=() p
  for p in "${PROTECTED[@]}"; do
    [[ -e $root/$p ]] && existing+=("$p")
  done
  ((${#existing[@]})) || { echo none; return; }
  (cd "$root" && find "${existing[@]}" -type f ! -name .DS_Store -print0 |
    LC_ALL=C sort -z | xargs -0 shasum | shasum | cut -d' ' -f1)
}

snapdir="${TMPDIR:-/tmp}/okf-spec-suite-guard"
snapfile="$snapdir/$(jq -r '(.session_id // "s") + "-" + (.tool_use_id // "t")' <<<"$input" | tr -c 'A-Za-z0-9_.-' '_')"

case "$event:$tool" in
  PreToolUse:Bash)
    mkdir -p "$snapdir"
    fingerprint >"$snapfile"
    ;;
  PostToolUse:Bash)
    [[ -f $snapfile ]] || exit 0
    before=$(cat "$snapfile")
    rm -f "$snapfile"
    if [[ $before != "$(fingerprint)" ]]; then
      echo "仕様スイート(${PROTECTED[*]})が直前の Bash コマンドで変更されました。ここは変更禁止です。その変更だけを元に戻し、スイートを変える必要があるならユーザーに依頼してください。" >&2
      exit 2
    fi
    ;;
  PreToolUse:*)
    target=$(jq -r '.tool_input.file_path // .tool_input.notebook_path // ""' <<<"$input")
    [[ -n $target ]] || exit 0
    target=$(resolve "$target")
    for p in "${PROTECTED[@]}"; do
      if [[ $target == "$root/$p" || $target == "$root/$p/"* ]]; then
        echo "$p は仕様スイートとして保護されており、変更できません。スイートを変える必要があるならユーザーに依頼してください。" >&2
        exit 2
      fi
    done
    ;;
esac
exit 0

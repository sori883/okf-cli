#!/usr/bin/env bash
# 先に書いたテストと、変えてはいけないものが、base から変わっていないことを確かめる。
#   scripts/check-frozen.sh <base-ref>
# - okfconformance/、.docs/okf-v0.3/、internal/refimpl/ は一切変えない。
# - それ以外の *_test.go と testdata/ は、追加だけを許す(変更・削除・改名は失敗)。
# 作業ツリーの未コミットの変更も見る。
# 例外は EXCEPTIONS だけ。
set -euo pipefail
base="${1:?usage: check-frozen.sh <base-ref>}"
fail=0

# 変更を認めたテスト。「パス 変えた後の blob のハッシュ」で書き、中身がこのとおりのときだけ許す。
# D74: okf list が deprecated を既定で除くようになり、期待する出力が変わった 4 件。
EXCEPTIONS=(
  "internal/cli/testdata/cases/list/json/stdout 2167eb72efc13e151e65c9a2696e163e1981a9f9"
  "internal/cli/testdata/cases/list/text/stdout d7a625c017b3f87e2552b5d6452bfcdc2a166576"
  "internal/cli/testdata/cases/list/tier/stdout 740cf0098665e03e68ae45c25fe0447aac123a0d"
  "internal/cli/testdata/cases/list/type/stdout fe0790c8290bbed4b178665f890cb99ccafddea4"
)
excepted() {
  local e
  for e in "${EXCEPTIONS[@]}"; do
    if [ "$e" = "$1 $(git hash-object -- "$1" 2>/dev/null)" ]; then return 0; fi
  done
  return 1
}

locked=$(git diff --name-status "$base" -- okfconformance .docs/okf-v0.3 internal/refimpl)
if [ -n "$locked" ]; then
  echo "変えてはいけないファイルが変わっています:" >&2
  echo "$locked" >&2
  fail=1
fi

changed=$(git diff --name-status "$base" -- . ':!okfconformance' ':!internal/refimpl')
tests=$(printf '%s\n' "$changed" | awk -F'\t' '
  $1 == "A" { next }
  {
    for (i = 2; i <= NF; i++) {
      if ($i ~ /_test\.go$/ || $i ~ /(^|\/)testdata\//) { print; next }
    }
  }')
refused=""
while IFS= read -r line; do
  [ -n "$line" ] || continue
  if [ "${line%%$'\t'*}" = "M" ] && excepted "${line#*$'\t'}"; then continue; fi
  refused+="$line"$'\n'
done <<<"$tests"
if [ -n "$refused" ]; then
  echo "先に書いたテストが変わっています(追加だけが許されます):" >&2
  printf '%s' "$refused" >&2
  fail=1
fi

# 既存のケースや共有バンドルにファイルを足すと、そのケースの入力や期待が変わる。追加でも失敗にする。
fixture_dir() {
  case "$1" in
    */testdata/cases/*/*/*) printf '%s\n' "$1" | sed -E 's#(.*/testdata/cases/[^/]+/[^/]+)/.*#\1#' ;;
    */testdata/bundles/*/*) printf '%s\n' "$1" | sed -E 's#(.*/testdata/bundles/[^/]+)/.*#\1#' ;;
  esac
}
grown=""
while IFS=$'\t' read -r status path; do
  [ "$status" = "A" ] || continue
  dir=$(fixture_dir "$path")
  [ -n "$dir" ] || continue
  if [ -n "$(git ls-tree -r --name-only "$base" -- "$dir" | head -n 1)" ]; then
    grown+="$path"$'\n'
  fi
done <<<"$changed"
if [ -n "$grown" ]; then
  echo "既存のケースや共有バンドルにファイルが足されています:" >&2
  printf '%s' "$grown" >&2
  fail=1
fi

exit "$fail"

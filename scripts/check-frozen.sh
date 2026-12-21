#!/usr/bin/env bash
# 先に書いたテストと、変えてはいけないものが、base から変わっていないことを確かめる。
#   scripts/check-frozen.sh <base-ref>
# - okfconformance/、.docs/okf-v0.3/、internal/refimpl/ は一切変えない。
# - それ以外の *_test.go と testdata/ は、追加だけを許す(変更・削除・改名は失敗)。
# 作業ツリーの未コミットの変更も見る。
set -euo pipefail
base="${1:?usage: check-frozen.sh <base-ref>}"
fail=0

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
if [ -n "$tests" ]; then
  echo "先に書いたテストが変わっています(追加だけが許されます):" >&2
  echo "$tests" >&2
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

#!/usr/bin/env bash
# scripts/check_headers.sh
# Verifies the 3-line header of every source file under modules/ and pkg/.
# Usable by developers and CI; needs only bash and find.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

checked=0
failed=0

fail() {
  echo "FAIL: $1: $2"
  failed=$((failed + 1))
}

check_file() {
  local file="$1" prefix suffix="" start=0 i line
  local -a lines=()

  case "$file" in
    *.go) prefix="//" ;;
    *.sql) prefix="--" ;;
    *.toml | *.yaml | *.yml | *.sh) prefix="#" ;;
    *.md)
      prefix="<!--"
      suffix="-->"
      ;;
  esac

  # Read up to 4 lines: a shell script may start with a shebang.
  while ((${#lines[@]} < 4)) && { IFS= read -r line || [[ -n "$line" ]]; }; do
    lines+=("${line%$'\r'}")
  done <"$file"

  if [[ "$file" == *.sh && "${lines[0]:-}" == '#!'* ]]; then
    start=1
  fi

  checked=$((checked + 1))

  for i in 0 1 2; do
    line="${lines[start + i]:-}"
    if [[ "$line" != "$prefix"* ]]; then
      fail "$file" "header line $((i + 1)) must start with '$prefix'"
      return
    fi
    line="${line#"$prefix"}"
    if [[ -n "$suffix" ]]; then
      if [[ "$line" != *"$suffix" ]]; then
        fail "$file" "header line $((i + 1)) must end with '$suffix'"
        return
      fi
      line="${line%"$suffix"}"
    fi
    # Trim surrounding whitespace.
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    if [[ -z "$line" ]]; then
      fail "$file" "header line $((i + 1)) is empty"
      return
    fi
    if ((i == 0)) && [[ "$line" != "$file" ]]; then
      fail "$file" "header line 1 must be the file path, found '$line'"
      return
    fi
  done
}

roots=()
for dir in modules pkg; do
  [[ -d "$dir" ]] && roots+=("$dir")
done

if ((${#roots[@]} > 0)); then
  while IFS= read -r -d '' file; do
    # Empty placeholders are exempt.
    [[ -s "$file" ]] && check_file "$file"
  done < <(find "${roots[@]}" -type f \( -name '*.go' -o -name '*.sql' -o -name '*.toml' \
    -o -name '*.yaml' -o -name '*.yml' -o -name '*.sh' -o -name '*.md' \) -print0)
fi

if ((failed > 0)); then
  echo "Header check failed: $failed of $checked files."
  exit 1
fi

echo "OK: $checked files checked"

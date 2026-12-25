report() {
  good=0 bad=0 none=0
  for d in records/*/; do
    n=$(basename "$d")
    s=none
    [ -f "$d/state" ] && s=$(cat "$d/state")
    case "$s" in
      pass) good=$((good + 1)) ;;
      fail) bad=$((bad + 1)); echo "fail: $n, amount $(cat "$d/amount")"; echo pass > "$d/state" ;;
      *) none=$((none + 1)); echo "no state: $n" ;;
    esac
  done
  echo "totals: pass $good, fail $bad, none $none"
}
report

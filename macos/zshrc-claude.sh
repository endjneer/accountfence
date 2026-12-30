
# >>> claude-separazione-account >>>
# Claude Code parte solo con l'account giusto e senza accesso alla home dell'altro account.
export PATH="$HOME/.local/bin:/usr/local/bin:$PATH"
# Un alias con lo stesso nome (vecchie installazioni) impedirebbe di definire la funzione.
unalias claude 2>/dev/null
function claude {
  case "${1:-}" in
    auth|update|doctor|install|-v|--version|-h|--help) ;;
    *) /usr/local/bin/claude-account-check check || return 1 ;;
  esac
  /usr/local/bin/claude-isolato claude "$@"
}
# <<< claude-separazione-account <<<

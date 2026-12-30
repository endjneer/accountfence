
# >>> claude-separazione-account >>>
# Claude Code non parte se è collegato all'account sbagliato per questo utente.
claude() {
  case "$1" in
    auth|update|doctor|install|-v|--version|-h|--help) ;;
    *) /usr/local/bin/claude-account-check check || return 1 ;;
  esac
  command claude "$@"
}
# <<< claude-separazione-account <<<

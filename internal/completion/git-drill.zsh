#compdef git-drill

# Completes "git-drill ..." and "git drill ...".
#
# For "git drill ...", zsh's git completion looks for a function named
# _git-<command> and calls it with the command line from "drill" onwards.
_git-drill() {
  local -a request candidates
  request=("${(@)words[1,CURRENT-1]}")
  if [[ "${request[1]}" == drill ]]; then
    request[1]=git-drill
  fi
  # git-drill lists flags only when the word being completed starts with a dash.
  if [[ "${words[CURRENT]}" == -* ]]; then
    request+=("${words[CURRENT]}")
  fi
  candidates=("${(@f)$("${request[@]}" --generate-shell-completion 2>/dev/null)}")
  if [[ -n "${candidates[1]}" ]]; then
    _describe 'values' candidates
  else
    _files
  fi
}

compdef _git-drill git-drill

# When this file is loaded from $fpath, zsh runs it as the body of _git-drill
# on first use; having defined the real function above, run it. When the file
# is sourced instead, there is nothing to complete yet.
if [[ "${funcstack[1]}" == _git-drill ]]; then
  _git-drill
fi

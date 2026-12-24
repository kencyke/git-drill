# bash completion for "git-drill ..." and "git drill ...".
#
# The candidates come from git-drill itself, run with the words typed so far
# and --generate-shell-completion. The words are passed to it as arguments and
# are never evaluated: pressing TAB must not run a command substitution or
# write to the target of a redirection that is on the command line.

# __git_drill_complete <program> <word>... <word being completed>
# sets COMPREPLY to what git-drill offers after the given words.
__git_drill_complete() {
  local cur="${!#}"
  local -a request=() descriptions=()
  local word target="" line token description rest i width=0

  COMPREPLY=()
  # bash gives a redirection as words of their own: the operator, then its
  # target. Neither is an argument of git-drill.
  for word in "${@:1:$#-1}"; do
    if [[ -n "${target}" ]]; then
      target=""
    elif [[ "${word}" == [\<\>]* ]]; then
      target=1
    else
      request+=("${word}")
    fi
  done
  # The word being completed is the target of a redirection, a file name.
  # With no candidates bash completes file names itself.
  if [[ -n "${target}" ]]; then
    return 0
  fi

  # git-drill lists flags only when the word being completed starts with a dash.
  if [[ "${cur}" == -* ]]; then
    request+=("${cur}")
  fi
  # In "--flag=<value>" only the value is completed, where "=" does not split words.
  if [[ "${cur}" == -*=* ]]; then
    cur="${cur#*=}"
  fi

  while IFS= read -r line; do
    # A line is "<candidate>" or "<candidate>:<description>". A colon that is
    # part of the candidate is written "\:".
    token=""
    description=""
    rest="${line}"
    while [[ "${rest}" == *:* ]]; do
      token+="${rest%%:*}"
      rest="${rest#*:}"
      if [[ "${token}" != *\\ ]]; then
        description="${rest}"
        rest=""
        break
      fi
      token="${token%\\}:"
    done
    token+="${rest}"
    if [[ -z "${token}" || "${token}" != "${cur}"* ]]; then
      continue
    fi
    COMPREPLY+=("${token}")
    descriptions+=("${description}")
    if (( ${#token} > width )); then
      width=${#token}
    fi
  done < <("${request[@]}" --generate-shell-completion 2>/dev/null)

  # COMP_TYPE 63 ("?"): bash is listing the candidates rather than inserting
  # one, so the descriptions can be shown next to them.
  if [[ "${COMP_TYPE:-}" == 63 ]]; then
    for i in "${!COMPREPLY[@]}"; do
      if [[ -n "${descriptions[i]}" ]]; then
        # bash before 4.1, such as the one of macOS, cannot printf -v into an array element.
        printf -v line '%-*s  -- %s' "${width}" "${COMPREPLY[i]}" "${descriptions[i]}"
        COMPREPLY[i]="${line}"
      fi
    done
  fi
}

# Completes "git-drill ...". The program that is run is the first word, as typed.
__git_drill_main() {
  __git_drill_complete "${COMP_WORDS[@]:0:COMP_CWORD}" "${COMP_WORDS[COMP_CWORD]}"
}

complete -o bashdefault -o default -F __git_drill_main git-drill

# Completes "git drill ...". git's bash completion completes the arguments of
# "git <command>" by calling the function _git_<command>, and loads the
# completion file named git-<command> to find it. So this script has to be
# installed under the name "git-drill".
#
# git's completion sets words and cword, and __git_cmd_idx to the index of the
# command in words. Everything before the command, such as "-C <dir>", is for
# git; the words after it are for git-drill. git before 2.32 does not set
# __git_cmd_idx, and the command is then taken to be the word after "git".
_git_drill() {
  local command="${__git_cmd_idx:-1}"
  # shellcheck disable=SC2154  # words and cword are set by git's completion
  __git_drill_complete git-drill "${words[@]:command+1:cword-command-1}" "${words[cword]}"
}

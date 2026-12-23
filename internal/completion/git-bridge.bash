
# Completion for "git drill ...". git's bash completion completes the arguments
# of "git <command>" by calling the function _git_<command>, and loads the
# completion file named git-<command> to find it. So this script has to be
# installed under the name "git-drill".
_git_drill() {
  __git-drill_bash_autocomplete
}

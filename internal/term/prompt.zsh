# Davish prompt for zsh, on a terminal tab on this computer (ADR 0034).
# The same look as prompt.bash: user@host, folder, git branch, then the exit
# code, the run time and a clock, with ❯ on the next line. Loaded last, after
# the user's own startup files, so it replaces their prompt only while
# Settings → Terminal → Davish prompt is on.

zmodload zsh/datetime 2>/dev/null
autoload -Uz add-zsh-hook

typeset -g __davish_git=
(( $+commands[git] )) && __davish_git=1
typeset -g __davish_e=$'\e'

# Palette from DESIGN.md as truecolor "r;g;b".
typeset -g __davish_dark='29;31;37'
typeset -g __davish_user='126;226;168'
typeset -g __davish_root='255;138;101'
typeset -g __davish_path='138;180;255'
typeset -g __davish_branch='255;184;107'
typeset -g __davish_ok='126;226;168'
typeset -g __davish_err='255;107;107'
typeset -g __davish_muted='164;169;182'

typeset -g __davish_t0=
__davish_preexec() { __davish_t0=$EPOCHREALTIME }

__davish_duration() {
	local -i s=$(( $1 / 1000000 ))
	if (( s >= 3600 )); then
		print -rn -- "$(( s / 3600 ))h $(( s % 3600 / 60 ))m"
	elif (( s >= 60 )); then
		print -rn -- "$(( s / 60 ))m $(( s % 60 ))s"
	else
		print -rn -- "${s}.$(( $1 % 1000000 / 100000 ))s"
	fi
}

# One coloured block; the arrow into it takes the previous block's colour.
__davish_seg() {
	local bg=$1 text=$2
	if [[ -z $__davish_prev ]]; then
		__davish_line+="${__davish_e}[38;2;${bg}m"$''
	else
		__davish_line+="${__davish_e}[38;2;${__davish_prev};48;2;${bg}m"$''
	fi
	__davish_line+="${__davish_e}[48;2;${bg};38;2;${__davish_dark}m ${text} "
	__davish_prev=$bg
	(( __davish_width += ${#text} + 3 ))
}

# Says the folder as OSC 7. Only what would end the sequence early, or read
# as an escape, is encoded.
__davish_cwd() {
	local p=${PWD//\%/%25}
	p=${p//$'\a'/%07}
	p=${p//$'\e'/%1B}
	p=${p//$'\n'/%0A}
	print -rn -- $'\e]7;file://'"${HOST}${p}"$'\a'
}

__davish_precmd() {
	local -i code=$? elapsed=0
	local dir branch status_line='' clock
	__davish_cwd
	if [[ -n $__davish_t0 ]]; then
		elapsed=$(( (EPOCHREALTIME - __davish_t0) * 1000000 ))
	fi
	__davish_t0=

	typeset -g __davish_line='' __davish_prev=''
	typeset -gi __davish_width=0
	if (( EUID == 0 )); then
		__davish_seg "$__davish_root" "${USER:-root}@${HOST%%.*}"
	else
		__davish_seg "$__davish_user" "${USER:-$(id -un)}@${HOST%%.*}"
	fi
	dir=${PWD/#$HOME/\~}
	(( ${#dir} > 40 )) && dir="…/${dir:h:t}/${dir:t}"
	__davish_seg "$__davish_path" $''" $dir"
	if [[ -n $__davish_git ]]; then
		branch=$(git symbolic-ref --short -q HEAD 2>/dev/null || git rev-parse --short HEAD 2>/dev/null)
		[[ -n $branch ]] && __davish_seg "$__davish_branch" $''" $branch"
	fi
	__davish_line+="${__davish_e}[0m${__davish_e}[38;2;${__davish_prev}m"$''"${__davish_e}[0m"

	if (( code != 0 )); then
		status_line+="${__davish_e}[38;2;${__davish_err}m"$''" $code"
	fi
	if (( elapsed >= 1000000 )); then
		(( code == 0 )) && status_line+="${__davish_e}[38;2;${__davish_ok}m"$''
		status_line+="${__davish_e}[38;2;${__davish_muted}m $(__davish_duration $elapsed)"
	fi
	[[ -n $status_line ]] && __davish_line+=" ${status_line}${__davish_e}[0m"

	# The clock sits on the right while it fits; status width is a rough guess.
	strftime -s clock '%H:%M' $EPOCHSECONDS
	if (( __davish_width + 24 < ${COLUMNS:-80} )); then
		__davish_line+="${__davish_e}[$(( COLUMNS - 7 ))G${__davish_e}[38;2;${__davish_muted}m"$''" ${clock}${__davish_e}[0m"
	fi
	print -r -- "$__davish_line"

	local mark=$__davish_ok
	(( code != 0 )) && mark=$__davish_err
	PROMPT="%{${__davish_e}]0;%n@%m: %~"$'\a'"%}%{${__davish_e}[38;2;${mark}m%}"$'❯'"%{${__davish_e}[0m%} "
	RPROMPT=
}

add-zsh-hook preexec __davish_preexec
add-zsh-hook precmd __davish_precmd

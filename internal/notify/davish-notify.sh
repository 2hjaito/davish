#!/bin/sh
# davish-notify: sends a message to the channels set up in Davish's Notify
# app (Telegram, Zalo Bot, Discord, WeCom, ntfy, a webhook). Davish installed it;
# nothing runs in the background, and it needs only sh and curl.
#
#   davish-notify -c telegram "Backup done"
#   make deploy || davish-notify -c zalo "Deploy failed on $(hostname)"
#   tail -20 job.log | davish-notify -c discord -
#   davish-notify -c all "…"
#
# Each channel is ~/.config/davish-notify/channels/<name>.conf, KEY=value
# lines, readable by its owner only. The files are read line by line, never
# sourced, so a value cannot run a command. Secrets reach curl on its
# standard input (-K -), never on its command line.
# davish-notify-version: 2
set -u

DIR=${DAVISH_NOTIFY_DIR:-$HOME/.config/davish-notify}/channels
TELEGRAM_API=${DAVISH_NOTIFY_TELEGRAM_API:-https://api.telegram.org}
ZALO_API=${DAVISH_NOTIFY_ZALO_API:-https://bot-api.zaloplatforms.com}

usage() {
	echo "usage: davish-notify -c CHANNEL|all MESSAGE (or - to read it from standard input)" >&2
	exit 2
}

chan=
while getopts c: opt; do
	case $opt in
	c) chan=$OPTARG ;;
	*) usage ;;
	esac
done
shift $((OPTIND - 1))
[ -n "$chan" ] && [ $# -ge 1 ] || usage
if [ "$1" = - ]; then
	msg=$(cat)
else
	msg=$*
fi
[ -n "$msg" ] || { echo "davish-notify: the message is empty" >&2; exit 2; }
command -v curl > /dev/null 2>&1 || { echo "davish-notify: curl is not installed" >&2; exit 3; }

valid_name() {
	case $1 in '' | *[!a-z0-9_-]*) return 1 ;; esac
	return 0
}

# A value that goes into curl's config file: no quote, backslash or line
# break can end the string it sits in.
safe() {
	case $1 in *'"'* | *'\'* | *'
'*) return 1 ;; esac
	return 0
}

# load reads a channel file into C_* variables; unknown keys are ignored.
load() {
	C_KIND= C_TOKEN= C_CHAT_ID= C_URL= C_HEADER=
	while IFS= read -r line || [ -n "$line" ]; do
		case $line in '' | '#'*) continue ;; esac
		key=${line%%=*}
		val=${line#*=}
		case $key in
		KIND) C_KIND=$val ;;
		TOKEN) C_TOKEN=$val ;;
		CHAT_ID) C_CHAT_ID=$val ;;
		URL) C_URL=$val ;;
		HEADER) C_HEADER=$val ;;
		esac
	done < "$1"
}

# json prints $1 as a JSON string: quotes, backslashes, tabs and line breaks
# escaped, other control characters dropped.
json() {
	printf '%s' "$1" | tr -d '\000-\010\013\014\016-\037' | awk '
		BEGIN { ORS = ""; printf "\"" }
		{
			if (NR > 1) printf "\\n"
			s = $0
			gsub(/\\/, "\\\\", s)
			gsub(/"/, "\\\"", s)
			gsub(/\t/, "\\t", s)
			gsub(/\r/, "\\r", s)
			printf "%s", s
		}
		END { printf "\"" }'
}

# plain drops control characters other than tab and line break, for a
# body sent as text.
plain() {
	printf '%s' "$1" | tr -d '\000-\010\013\014\016-\037'
}

# cut keeps the first $2 bytes of $1, which is never more characters than
# $2, and drops a character cut in half when iconv is there to tell.
cut_to() {
	printf '%s' "$1" | head -c "$2" | { iconv -c -f UTF-8 -t UTF-8 2> /dev/null || cat; }
}

# post sends the body $2 with curl, its URL and headers in the config $1 on
# standard input, and prints the HTTP status then the reply.
post() {
	printf '%s\n' "$1" | curl -sS --max-time 10 -K - --data-binary "$2" -w '\n%{http_code}' 2>&1
}

send() {
	name=$1
	file=$DIR/$name.conf
	valid_name "$name" || { echo "davish-notify: $name: not a channel name" >&2; return 1; }
	[ -f "$file" ] || { echo "davish-notify: $name: no such channel (no $file)" >&2; return 1; }
	load "$file"
	for v in "$C_TOKEN" "$C_CHAT_ID" "$C_URL" "$C_HEADER"; do
		safe "$v" || { echo "davish-notify: $name: a value holds a quote, backslash or line break" >&2; return 1; }
	done
	host=$(hostname 2> /dev/null || echo server)
	case $C_KIND in
	telegram)
		cfg="url = \"$TELEGRAM_API/bot$C_TOKEN/sendMessage\"
header = \"Content-Type: application/json\""
		body="{\"chat_id\":$(json "$C_CHAT_ID"),\"text\":$(json "$(cut_to "$msg" 4096)")}"
		;;
	zalo)
		cfg="url = \"$ZALO_API/bot$C_TOKEN/sendMessage\"
header = \"Content-Type: application/json\""
		body="{\"chat_id\":$(json "$C_CHAT_ID"),\"text\":$(json "$(cut_to "$msg" 2000)")}"
		;;
	wecom)
		# A WeCom (WeChat Work) group bot: 2048 bytes at most, and it says
		# no with HTTP 200 and a non-zero errcode.
		cfg="url = \"$C_URL\"
header = \"Content-Type: application/json\""
		body="{\"msgtype\":\"text\",\"text\":{\"content\":$(json "$(cut_to "$msg" 2000)")}}"
		;;
	discord)
		cfg="url = \"$C_URL\"
header = \"Content-Type: application/json\""
		body="{\"content\":$(json "$(cut_to "$msg" 2000)")}"
		;;
	ntfy)
		cfg="url = \"$C_URL\""
		[ -n "$C_TOKEN" ] && cfg="$cfg
header = \"Authorization: Bearer $C_TOKEN\""
		body=$(plain "$(cut_to "$msg" 4000)")
		;;
	webhook)
		cfg="url = \"$C_URL\"
header = \"Content-Type: application/json\""
		[ -n "$C_HEADER" ] && cfg="$cfg
header = \"$C_HEADER\""
		body="{\"text\":$(json "$(cut_to "$msg" 8000)"),\"host\":$(json "$host"),\"time\":$(json "$(date -u +%Y-%m-%dT%H:%M:%SZ)")}"
		;;
	*)
		echo "davish-notify: $name: unknown kind \"$C_KIND\"" >&2
		return 1
		;;
	esac
	out=$(post "$cfg" "$body")
	code=$(printf '%s\n' "$out" | tail -n 1)
	reply=$(printf '%s\n' "$out" | sed '$d')
	case $code in
	2??)
		# Zalo answers 200 with "ok":false when it refuses, WeCom with an
		# errcode other than 0.
		case $reply in
		*'"ok":false'* | *'"ok": false'*) ;;
		*'"errcode":'*) case $reply in *'"errcode":0,'* | *'"errcode":0}'* | *'"errcode": 0'*) return 0 ;; esac ;;
		*) return 0 ;;
		esac
		;;
	esac
	echo "davish-notify: $name: failed (HTTP $code) $(printf '%s' "$reply" | head -c 300)" >&2
	return 1
}

failed=0
if [ "$chan" = all ]; then
	found=0
	for f in "$DIR"/*.conf; do
		[ -f "$f" ] || continue
		found=1
		n=${f##*/}
		send "${n%.conf}" || failed=$((failed + 1))
	done
	[ "$found" = 1 ] || { echo "davish-notify: no channel is set up in $DIR" >&2; exit 1; }
else
	send "$chan" || failed=1
fi
[ "$failed" = 0 ]

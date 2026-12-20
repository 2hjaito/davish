# Prints one process snapshot for procs.go on FreeBSD, which has no /proc:
# the same @@sections as procs.sh, made from ps and sysctl.
export LC_ALL=C
page=$(sysctl -n hw.pagesize 2>/dev/null) || page=4096
boot=$(sysctl -n kern.boottime 2>/dev/null | sed -n 's/.*{ sec = \([0-9][0-9]*\).*/\1/p')
now=$(date +%s)
up=$((now - ${boot:-$now}))
# Threads are a column of ps on 9.x; a system whose ps has no nlwp keyword
# still lists its processes, one thread each.
nl=1
# -ww keeps a long command line whole: without it 9.x cuts it at the
# terminal width, and the parser would see a truncated name.
ps -axww -o pid,nlwp >/dev/null 2>&1 || nl=0
echo '@@uptime'
echo "$up"
# procs.go counts CPU time in clock ticks. ps prints it in seconds, so a tick
# is a hundredth of one; the value is the same on every POSIX system.
echo '@@clk'
echo 100
echo '@@pagesize'
echo "$page"
echo '@@meminfo'
echo "MemTotal: $(( $(sysctl -n hw.physmem 2>/dev/null || echo 0) / 1024 )) kB"
echo '@@passwd'
cut -d: -f1,3 /etc/passwd 2>/dev/null
echo '@@ps'
ps -axww -o pid,user,args 2>/dev/null | sed 1d
echo '@@stat'
# One line per process in the shape of /proc/<pid>/stat, which the parser
# reads: field 3 is the state, 4 the parent, 14 and 15 the CPU ticks, 20 the
# threads, 22 the ticks since boot and 24 the resident pages. Everything
# between is a field FreeBSD keeps elsewhere and no one here reads, so they
# are printed as 0 to hold the positions.
if [ "$nl" = 1 ]; then
	ps -axww -o pid,ppid,state,nlwp,time,etime,rss,comm 2>/dev/null
else
	ps -axww -o pid,ppid,state,time,etime,rss,comm 2>/dev/null
fi | sed 1d | awk -v up="$up" -v page="$page" -v nl="$nl" '
# [[dd-]hh:]mm:ss to hundredths of a second.
function ticks(t,   i, n, f, s, days) {
	days = 0
	i = index(t, "-")
	if (i > 0) { days = substr(t, 1, i - 1) + 0; t = substr(t, i + 1) }
	n = split(t, f, ":")
	s = 0
	for (i = 1; i <= n; i++) s = s * 60 + f[i]
	return (days * 86400 + s) * 100
}
{
	# A command name can hold a space, and it is the last column.
	name = $i_comm
	for (i = i_comm + 1; i <= NF; i++) name = name " " $i
	age = ticks($i_etime) / 100
	start = (up - age) * 100
	if (start < 0) start = 0
	rss = ($i_rss * 1024) / page
	printf "%s (%s) %s %s 0 0 0 0 0 0 0 0 0 %d 0 0 0 0 0 %d 0 %d 0 %d\n",
		$1, name, substr($i_state, 1, 1), $2, ticks($i_time), nl ? $4 : 1, start, rss
}
BEGIN {
	i_time = nl ? 5 : 4
	i_etime = i_time + 1
	i_rss = i_etime + 1
	i_comm = i_rss + 1
	i_state = 3
}'
echo '@@end'

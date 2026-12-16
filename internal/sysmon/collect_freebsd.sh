# Prints a metrics snapshot every $every seconds for parse.go, one @@section
# per source, in the shapes the Linux script prints them: the lines of
# /proc/stat, /proc/meminfo, /proc/loadavg, /proc/uptime and /proc/net/dev,
# and df -kP. FreeBSD 9 and up, base tools only: nothing is installed on the
# server, and the parser needs nothing added for it.
export LC_ALL=C
page=$(sysctl -n hw.pagesize 2>/dev/null) || page=4096
physmem=$(sysctl -n hw.physmem 2>/dev/null) || physmem=0
while :; do
	echo '@@stat'
	# kern.cp_time is user nice sys intr idle; the Linux line is user nice
	# system idle iowait irq softirq steal. So intr goes to irq, idle moves
	# up, and iowait, softirq and steal stay 0: FreeBSD keeps no such
	# counters. Per-core lines are left out on purpose — kern.cp_times on
	# i386 9.2 wraps its idle counter negative.
	set -- $(sysctl -n kern.cp_time 2>/dev/null)
	[ $# -ge 5 ] && echo "cpu $1 $2 $3 $5 0 $4 0 0"
	echo '@@meminfo'
	# The kernel's page counts are what top shows as Active, Inact, Wired,
	# Cache and Free; inactive and cached pages are the reclaimable ones, so
	# they play the part of Linux's buff/cache.
	free=$(sysctl -n vm.stats.vm.v_free_count 2>/dev/null) || free=0
	inact=$(sysctl -n vm.stats.vm.v_inactive_count 2>/dev/null) || inact=0
	cache=$(sysctl -n vm.stats.vm.v_cache_count 2>/dev/null) || cache=0
	swap=$(sysctl -n vm.swap_total 2>/dev/null) || swap=0
	used=$(swapinfo -k 2>/dev/null | awk 'NR > 1 && $2 ~ /^[0-9]+$/ { u += $3 } END { print u + 0 }')
	[ -n "$used" ] || used=0
	echo "MemTotal: $((physmem / 1024)) kB"
	echo "MemFree: $((free * page / 1024)) kB"
	echo "Cached: $(((inact + cache) * page / 1024)) kB"
	echo "MemAvailable: $(((free + inact + cache) * page / 1024)) kB"
	echo "SwapTotal: $((swap / 1024)) kB"
	echo "SwapFree: $((swap / 1024 - used)) kB"
	echo '@@loadavg'
	# vm.loadavg prints { 0.79 0.65 0.31 }; the line ends with the process
	# count, which ps is the only base tool to give.
	set -- $(sysctl -n vm.loadavg 2>/dev/null | tr -d '{}')
	if [ $# -ge 3 ]; then
		n=$(ps -axo pid= 2>/dev/null | wc -l | tr -d ' ')
		echo "$1 $2 $3 0/$n $n"
	fi
	echo '@@uptime'
	# "usec = " also matches "sec = ", so the pattern spells out "{ sec = ".
	boot=$(sysctl -n kern.boottime 2>/dev/null | sed -n 's/.*{ sec = \([0-9][0-9]*\).*/\1/p')
	[ -n "$boot" ] && echo $(( $(date +%s) - boot ))
	echo '@@netdev'
	# netstat -ibn prints one <Link#> line per interface with that
	# interface's own counters. The address column is empty for links that
	# have no address, so the byte counters are counted from the end: the
	# last three columns are Coll, Obytes and the two before them.
	netstat -ibn 2>/dev/null | awk '$3 ~ /^<Link#/ {
		name = $1
		sub(/\*$/, "", name)
		printf "%s: %s 0 0 0 0 0 0 0 %s 0 0 0\n", name, $(NF - 4), $(NF - 1)
	}'
	echo '@@df'
	df -kP 2>/dev/null
	echo '@@block'
	# Whole disks, one per line, as /sys/block lists them on Linux.
	for d in $(sysctl -n kern.disks 2>/dev/null); do echo "$d"; done
	echo '@@end'
	sleep "$every"
done

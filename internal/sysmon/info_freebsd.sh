# Prints what the server is, for info.go, from what FreeBSD has instead of
# /proc, lsblk and systemd. Every source is optional.
export LC_ALL=C
echo '@@os'
# 9.x has no /etc/os-release, so the version is made up from uname, in the
# shape info.go reads.
echo "PRETTY_NAME=\"$(uname -s) $(uname -r)\""
echo "ID=freebsd"
echo "VERSION_ID=\"$(uname -r)\""
echo '@@uname'
uname -r
uname -m
echo '@@hostname'
hostname 2>/dev/null
echo '@@cpu'
sysctl -n hw.model 2>/dev/null
echo '@@cpucount'
sysctl -n hw.ncpu 2>/dev/null
echo '@@mem'
# kB, as /proc/meminfo has them.
echo "MemTotal: $(( $(sysctl -n hw.physmem 2>/dev/null || echo 0) / 1024 )) kB"
echo "SwapTotal: $(( $(sysctl -n vm.swap_total 2>/dev/null || echo 0) / 1024 )) kB"
echo '@@boot'
echo "btime $(sysctl -n kern.boottime 2>/dev/null | sed -n 's/.*{ sec = \([0-9][0-9]*\).*/\1/p')"
echo '@@tz'
readlink /etc/localtime 2>/dev/null
echo '@@users'
who 2>/dev/null | awk '{print $1}' | sort -u
echo '@@dns'
grep '^nameserver' /etc/resolv.conf 2>/dev/null | awk '{print $2}'
echo '@@end'

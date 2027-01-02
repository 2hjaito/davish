# Prints a metrics snapshot every $every seconds for parse.go, one @@section
# per source. Go sets every and healthEvery above this script. POSIX sh and base tools only: nothing is installed on the server.
export LC_ALL=C
# Asking for GPUs only makes sense where the NVIDIA driver tools exist.
gpu=
command -v nvidia-smi >/dev/null 2>&1 && gpu=1
# AMD and Intel GPUs have no tool to ask: the kernel shows them under sysfs.
# DAVISH_DRM is for the tests, which point it at a fake tree.
drm=${DAVISH_DRM:-/sys/class/drm}
# The CPU's own temperature comes from the kernel as well: hwmon channels
# (coretemp, k10temp…) and, where no driver offers one, the thermal zones.
# DAVISH_HWMON and DAVISH_THERMAL are for the tests, which point them at a
# fake tree.
hwmon=${DAVISH_HWMON:-/sys/class/hwmon}
thermal=${DAVISH_THERMAL:-/sys/class/thermal}
# Marketing names come from lspci when it is there; one call, not one per snapshot.
pcinames=
command -v lspci >/dev/null 2>&1 && pcinames=$(lspci -D -mm 2>/dev/null | grep -E '"(VGA compatible|3D|Display)')
docker=
command -v docker >/dev/null 2>&1 && docker=1
# Failed services and container restarts change slowly: every healthEvery-th
# snapshot (30 seconds), starting with the first.
n=0
while :; do
	echo '@@stat'
	grep '^cpu' /proc/stat
	echo '@@meminfo'
	cat /proc/meminfo
	echo '@@loadavg'
	cat /proc/loadavg
	echo '@@uptime'
	cat /proc/uptime
	echo '@@netdev'
	cat /proc/net/dev
	echo '@@df'
	df -kP 2>/dev/null
	echo '@@diskstats'
	cat /proc/diskstats 2>/dev/null
	echo '@@block'
	ls /sys/block 2>/dev/null
	echo '@@gpu'
	[ -n "$gpu" ] && nvidia-smi --query-gpu=index,name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw \
		--format=csv,noheader,nounits 2>/dev/null
	# One line per card: slot|vendor|driver|busy %|vram used|vram total|temp m°C|power µW|product name
	echo '@@gpudrm'
	for c in "$drm"/card[0-9]*; do
		case "$c" in *-*) continue ;; esac # card0-DP-1 and the like are connectors
		d=$c/device
		[ -r "$d/vendor" ] || continue
		vendor= slot= driver= busy= used= total= temp= power= pname=
		{ read -r vendor < "$d/vendor"; } 2>/dev/null
		# NVIDIA cards are nvidia-smi's, unless it is missing.
		[ "$vendor" = 0x10de ] && [ -n "$gpu" ] && continue
		while IFS='=' read -r k v; do
			case $k in PCI_SLOT_NAME) slot=$v ;; DRIVER) driver=$v ;; esac
		done < "$d/uevent" 2>/dev/null
		# Not every card lists DRIVER= in its uevent (an old GPU under a
		# legacy bridge does not, on some kernels); the symlink always names
		# the module that owns the card.
		if [ -z "$driver" ]; then
			driver=$(basename "$(readlink -f "$d/driver" 2>/dev/null)" 2>/dev/null)
		fi
		{ read -r busy < "$d/gpu_busy_percent"; } 2>/dev/null
		{ read -r used < "$d/mem_info_vram_used"; } 2>/dev/null
		{ read -r total < "$d/mem_info_vram_total"; } 2>/dev/null
		{ read -r pname < "$d/product_name"; } 2>/dev/null
		for h in "$d"/hwmon/hwmon*; do
			{ read -r temp < "$h/temp1_input"; } 2>/dev/null
			{ read -r power < "$h/power1_average" || read -r power < "$h/power1_input"; } 2>/dev/null
			break
		done
		echo "$slot|$vendor|$driver|$busy|$used|$total|$temp|$power|$pname"
	done
	echo '@@gpuname'
	[ -n "$pcinames" ] && printf '%s\n' "$pcinames"
	echo '@@cputemp'
	# One line per channel: hwmon|driver|label|temp m°C|max m°C|crit m°C.
	# A file the driver does not implement is printed empty, and parse.go
	# reads an empty field as "the sensor reports none" — never as a 0.
	for h in "$hwmon"/hwmon*; do
		[ -r "$h/name" ] || continue
		name=
		{ read -r name < "$h/name"; } 2>/dev/null
		[ -n "$name" ] || continue
		for i in "$h"/temp[0-9]*_input; do
			[ -r "$i" ] || continue
			b=${i%_input}
			temp= max= crit= label=
			{ read -r temp < "$i"; } 2>/dev/null
			{ read -r max < "${b}_max"; } 2>/dev/null
			{ read -r crit < "${b}_crit"; } 2>/dev/null
			{ read -r label < "${b}_label"; } 2>/dev/null
			case $temp in ''|*[!0-9-]*) continue ;; esac
			echo "hwmon|$name|$label|$temp|$max|$crit"
		done
	done
	# The kernel's thermal zones, for a CPU whose driver has no hwmon channel;
	# a zone has no thresholds to read.
	for z in "$thermal"/thermal_zone*; do
		[ -r "$z/type" ] || continue
		ztype= ztemp=
		{ read -r ztype < "$z/type"; } 2>/dev/null
		{ read -r ztemp < "$z/temp"; } 2>/dev/null
		case $ztemp in ''|*[!0-9-]*) continue ;; esac
		echo "thermal|$ztype||$ztemp||"
	done
	if [ $((n % healthEvery)) -eq 0 ]; then
		echo '@@failed'
		systemctl list-units --type=service --state=failed --no-legend --plain 2>/dev/null | cut -d' ' -f1
		echo '@@containers'
		if [ -n "$docker" ]; then
			ids=$(docker ps -aq 2>/dev/null)
			# Word splitting of $ids is wanted: one argument per container.
			[ -n "$ids" ] && docker inspect --format '{{.Name}} {{.RestartCount}} {{.State.Status}}' $ids 2>/dev/null
		fi
	fi
	n=$((n + 1))
	echo '@@end'
	sleep "$every"
done

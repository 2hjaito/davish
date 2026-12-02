# Measures the built Windows app for the perf workflow (.github/workflows/perf.yml):
# time to the first screen, memory and CPU with no server. Never touches a server.
#
#   pwsh scripts/perf-windows.ps1 [-Binary build\bin\Davish.exe] [-Runs 3]
#
# Prints one JSON line per run. Memory counts Davish.exe and every process it
# spawned (the WebView2 msedgewebview2.exe browser, renderer, GPU and utility
# processes): working_set_mb is their resident memory, private_mb what they
# hold for themselves, the figure Task Manager's details are closest to.
param(
  [string]$Binary = "build\bin\Davish.exe",
  [int]$Runs = 3
)
$ErrorActionPreference = "Stop"
if (-not (Test-Path $Binary)) { throw "build first: wails build" }

# The process and all its descendants.
function Get-Tree([int]$Root) {
  $all = Get-CimInstance Win32_Process | Select-Object ProcessId, ParentProcessId
  $keep = @{ $Root = $true }
  do {
    $grew = $false
    foreach ($p in $all) {
      if (-not $keep.ContainsKey([int]$p.ProcessId) -and $keep.ContainsKey([int]$p.ParentProcessId)) {
        $keep[[int]$p.ProcessId] = $true
        $grew = $true
      }
    }
  } while ($grew)
  $keep.Keys
}

function Get-Usage([int]$Root) {
  $ws = 0; $priv = 0; $cpu = 0.0; $n = 0
  foreach ($id in Get-Tree $Root) {
    $p = Get-Process -Id $id -ErrorAction SilentlyContinue
    if (-not $p) { continue }
    $ws += $p.WorkingSet64
    $priv += $p.PrivateMemorySize64
    $cpu += $p.TotalProcessorTime.TotalSeconds
    $n++
  }
  [pscustomobject]@{ WS = $ws; Priv = $priv; Cpu = $cpu; Procs = $n }
}

$size = (Get-Item $Binary).Length / 1MB
'{"os":"windows","binary_mb":' + [math]::Round($size, 1) + '}'

for ($run = 1; $run -le $Runs; $run++) {
  $data = Join-Path $env:RUNNER_TEMP ("davish-perf-" + [guid]::NewGuid())
  New-Item -ItemType Directory -Path $data | Out-Null
  $cfg = Join-Path $data "davish"
  New-Item -ItemType Directory -Path $cfg | Out-Null
  Set-Content -Path (Join-Path $cfg "settings.json") -Value '{"version":1,"ui":{"tourDone":true}}' -NoNewline
  $log = Join-Path $data "stderr.txt"
  $out = Join-Path $data "stdout.txt"

  # os.UserConfigDir is %AppData%: a fresh one holds no server, as a new install.
  $env:APPDATA = $data
  $env:DAVISH_BENCH = "1"
  $proc = Start-Process -FilePath $Binary -PassThru -RedirectStandardError $log -RedirectStandardOutput $out
  Start-Sleep -Seconds 15
  $ready = $null
  if (Test-Path $log) {
    $m = Select-String -Path $log -Pattern 'davish-bench ready_ms=(\d+)' | Select-Object -First 1
    if ($m) { $ready = $m.Matches[0].Groups[1].Value }
  }
  $a = Get-Usage $proc.Id
  Start-Sleep -Seconds 10
  $b = Get-Usage $proc.Id
  $cpuPct = [math]::Round(($b.Cpu - $a.Cpu) / 10 * 100, 1)
  $readyJson = if ($ready) { $ready } else { "null" }
  '{"os":"windows","scenario":"noserver","run":' + $run + ',"ready_ms":' + $readyJson +
    ',"working_set_mb":' + [math]::Round($b.WS / 1MB, 1) + ',"private_mb":' + [math]::Round($b.Priv / 1MB, 1) +
    ',"procs":' + $b.Procs + ',"cpu_pct":' + $cpuPct + '}'
  foreach ($id in Get-Tree $proc.Id) { Stop-Process -Id $id -Force -ErrorAction SilentlyContinue }
  Start-Sleep -Seconds 2
}

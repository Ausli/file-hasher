# Compare file-hasher against OpenHashTab HashEngineBenchmark on Windows.
#
# Used by .github/workflows/bench-compare.yml (pwsh on windows-latest); can also
# be run locally:
#   pwsh tools/benchcompare/oht-compare.ps1 `
#     -BenchExe path\to\HashEngineBenchmark.exe `
#     -FileHasherExe path\to\file-hasher.exe `
#     -WorkDir path\to\workdir -Rounds 9 -JsonOut oht.json
#
# Each scenario alternates the two tools for -Rounds rounds and reports the
# median throughput/ratio plus a paired-per-round bootstrap 95% CI of the
# ratio (ratio_ci_low / ratio_ci_high in the JSON), so readers can tell
# significant differences from noise on shared runners. Scenarios whose warm
# single-invocation window is below 0.5 s (many/small batch runs) repeat the
# command back-to-back within each round and aggregate total work over total
# time, extending the sampling window to about 1 s (repeat is capped at 12).
#
# WorkDir layout (created automatically; existing data is reused):
#   data/big/big.bin          1 GiB single file
#   data/many/*.bin           256 x 4 MiB (1 GiB total)
#   data/small/*.bin          2048 x 128 KiB (256 MiB total)
#   lists/*.txt               checksum lists for -c scenarios
#   out/*.txt                 generated checksum lists
param(
    [Parameter(Mandatory = $true)][string]$BenchExe,
    [Parameter(Mandatory = $true)][string]$FileHasherExe,
    [Parameter(Mandatory = $true)][string]$WorkDir,
    [Parameter(Mandatory = $true)][string]$JsonOut,
    [int]$Rounds = 9,
    [string]$LogOut = '',
    [string]$OsLabel = 'Windows',
    [string]$GoVersion = '',
    [string]$OpenHashTabCommit = '2a44515'
)

$ErrorActionPreference = 'Stop'

if ($Rounds -lt 1) { throw "Rounds must be >= 1" }
$BenchExe = (Resolve-Path -LiteralPath $BenchExe).Path
$FileHasherExe = (Resolve-Path -LiteralPath $FileHasherExe).Path
New-Item -ItemType Directory -Force -Path $WorkDir | Out-Null
$WorkDir = (Resolve-Path -LiteralPath $WorkDir).Path
if (-not [System.IO.Path]::IsPathRooted($JsonOut)) { $JsonOut = Join-Path $WorkDir $JsonOut }

$script:logLines = [System.Collections.Generic.List[string]]::new()
function Log([string]$line) {
    $script:logLines.Add($line) | Out-Null
    Write-Output $line
}

function Invoke-Proc([string]$Exe, [string[]]$Argv) {
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $Exe
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.StandardOutputEncoding = [System.Text.Encoding]::UTF8
    $psi.StandardErrorEncoding = [System.Text.Encoding]::UTF8
    $psi.CreateNoWindow = $true
    foreach ($a in $Argv) { $psi.ArgumentList.Add($a) }
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $p = [System.Diagnostics.Process]::Start($psi)
    $null = $p.Handle
    $outTask = $p.StandardOutput.ReadToEndAsync()
    $errTask = $p.StandardError.ReadToEndAsync()
    $p.WaitForExit()
    $sw.Stop()
    [pscustomobject]@{
        Exit = $p.ExitCode
        Out  = $outTask.Result
        Err  = $errTask.Result
        Wall = $sw.Elapsed.TotalSeconds
    }
}

function Get-Median([double[]]$Values) {
    $n = $Values.Count
    if ($n -eq 0) { return [double]::NaN }
    $s = [double[]]$Values.Clone()
    [Array]::Sort($s)
    if ($n % 2 -eq 1) { return $s[($n - 1) / 2] }
    return ($s[$n / 2 - 1] + $s[$n / 2]) / 2
}

function Get-Quantile([double[]]$Values, [double]$Q) {
    $n = $Values.Count
    if ($n -eq 0) { return [double]::NaN }
    $s = [double[]]$Values.Clone()
    [Array]::Sort($s)
    $pos = $Q * ($n - 1)
    $lo = [int][math]::Floor($pos)
    $hi = [int][math]::Ceiling($pos)
    if ($lo -eq $hi) { return $s[$lo] }
    return $s[$lo] + ($s[$hi] - $s[$lo]) * ($pos - $lo)
}

# Paired-round bootstrap: each resample keeps OHT and FH observations from the
# same round together (the two are measured back-to-back in alternating order),
# returning the 95% CI of median(FH) / median(OHT). Fixed seed keeps the report
# reproducible for the same raw runs.
function Get-BootstrapRatioCI([double[]]$OhtRates, [double[]]$FhRates, [int]$Iterations = 2000) {
    $n = $OhtRates.Count
    if ($n -lt 2 -or $n -ne $FhRates.Count) {
        return @{ Low = [double]::NaN; High = [double]::NaN }
    }
    $rng = [System.Random]::new(20270101)
    $ratios = [double[]]::new($Iterations)
    $o = [double[]]::new($n)
    $f = [double[]]::new($n)
    for ($it = 0; $it -lt $Iterations; $it++) {
        for ($i = 0; $i -lt $n; $i++) {
            $j = $rng.Next($n)
            $o[$i] = $OhtRates[$j]
            $f[$i] = $FhRates[$j]
        }
        $ratios[$it] = (Get-Median $f) / (Get-Median $o)
    }
    return @{ Low = (Get-Quantile $ratios 0.025); High = (Get-Quantile $ratios 0.975) }
}

function Invoke-OhtOnce([string]$Algorithms, [string]$Path) {
    $r = Invoke-Proc $BenchExe @('--algorithms', $Algorithms, '--runs', '1', $Path)
    if ($r.Exit -ne 0) { throw "OpenHashTab benchmark exit=$($r.Exit): $($r.Err) $($r.Out)" }
    $m = [regex]::Match($r.Out, '(?m)^\s*([\d.]+) s\s+([\d.]+) s of processor time\s+([\d.]+) MB/s')
    if (-not $m.Success) {
        throw "no OpenHashTab result line: $($r.Out.Substring(0, [Math]::Min(300, $r.Out.Length)))"
    }
    [pscustomobject]@{
        Rate = [double]$m.Groups[3].Value
        Sec  = [double]$m.Groups[1].Value
        Cpu  = [double]$m.Groups[2].Value
    }
}

function Invoke-FHOnce([string[]]$Argv, [double]$MB) {
    $r = Invoke-Proc $FileHasherExe $Argv
    if ($r.Exit -ne 0) { throw "file-hasher exit=$($r.Exit): $($r.Err) $($r.Out)" }
    $m = [regex]::Match($r.Out, '耗时:\s*([0-9.]+)s')
    if (-not $m.Success) {
        throw "no file-hasher elapsed time in output: $($r.Out.Substring(0, [Math]::Min(300, $r.Out.Length)))"
    }
    $internal = [double]$m.Groups[1].Value
    if ($internal -le 0) { throw "invalid file-hasher elapsed time: $internal" }
    [pscustomobject]@{
        Internal     = $internal
        Wall         = $r.Wall
        InternalRate = $MB / $internal
        WallRate     = if ($r.Wall -gt 0) { $MB / $r.Wall } else { 0.0 }
    }
}

# Short scenarios (<0.5 s per invocation, e.g. many/small batch runs) are
# vulnerable to transient scheduler noise: one 100 ms hiccup can move a sample
# by tens of percent. For one round, run the same command Repeat times
# back-to-back and aggregate total work over total time, so the sampling window
# is extended while the round/statistics design stays unchanged.
function Invoke-OhtSample([string]$Algorithms, [string]$Path, [int]$Repeat) {
    $work = 0.0
    $sec = 0.0
    $cpu = 0.0
    for ($k = 0; $k -lt $Repeat; $k++) {
        $r = Invoke-OhtOnce $Algorithms $Path
        $work += $r.Rate * $r.Sec
        $sec += $r.Sec
        $cpu += $r.Cpu
    }
    if ($sec -le 0) { throw "invalid OpenHashTab elapsed time: $sec" }
    [pscustomobject]@{
        Rate = $work / $sec
        Sec  = $sec
        Cpu  = $cpu
    }
}

function Invoke-FHSample([string[]]$Argv, [double]$MB, [int]$Repeat) {
    $internal = 0.0
    $wall = 0.0
    for ($k = 0; $k -lt $Repeat; $k++) {
        $r = Invoke-FHOnce $Argv $MB
        $internal += $r.Internal
        $wall += $r.Wall
    }
    if ($internal -le 0) { throw "invalid file-hasher elapsed time: $internal" }
    [pscustomobject]@{
        Internal     = $internal
        Wall         = $wall
        InternalRate = $MB * $Repeat / $internal
        WallRate     = if ($wall -gt 0) { $MB * $Repeat / $wall } else { 0.0 }
    }
}

function Ensure-File([string]$Path, [int64]$Size) {
    if (Test-Path -LiteralPath $Path) {
        if ((Get-Item -LiteralPath $Path).Length -eq $Size) { return }
    }
    $dir = Split-Path -Parent $Path
    if ($dir) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    $fs = [System.IO.File]::Open($Path, [System.IO.FileMode]::Create, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
    try { $fs.SetLength($Size) } finally { $fs.Dispose() }
}

function Ensure-DataSet([string]$Dir, [int]$Count, [int64]$Size) {
    if (Test-Path -LiteralPath $Dir) {
        $existing = @(Get-ChildItem -LiteralPath $Dir -File -ErrorAction SilentlyContinue)
        if ($existing.Count -ge $Count -and $existing[0].Length -eq $Size) { return }
    }
    New-Item -ItemType Directory -Force -Path $Dir | Out-Null
    for ($i = 0; $i -lt $Count; $i++) {
        Ensure-File (Join-Path $Dir ('file-{0:D4}.bin' -f $i)) $Size
    }
}

function Ensure-List([string]$ListPath, [string]$Dir) {
    if (Test-Path -LiteralPath $ListPath) { return }
    Log "Generating checksum list $ListPath ..."
    $r = Invoke-Proc $FileHasherExe @('-g', $Dir, '-a', 'MD5,SHA256,SHA512', '-o', $ListPath, '-nopause')
    if ($r.Exit -ne 0) { throw "file-hasher -g failed: $($r.Err) $($r.Out)" }
}

# ---------- environment ----------
$cpu = ''
try { $cpu = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name } catch { }
if ($cpu) { $cpu = $cpu.Trim() }
if (-not $cpu) { $cpu = $env:PROCESSOR_IDENTIFIER }
if (-not $GoVersion) {
    try {
        $goLine = (& go version) -join ' '
        if ($goLine -match 'go\d+\.\d+(?:\.\d+)?') { $GoVersion = $Matches[0] }
    } catch { }
}

Log '===== file-hasher vs OpenHashTab HashEngineBenchmark ====='
Log ("CPU={0} logical={1} rounds={2}  (warm cache, alternating order)" -f $cpu, [Environment]::ProcessorCount, $Rounds)
Log ("OpenHashTab commit: {0} (archived HashEngineBenchmark.exe)" -f $OpenHashTabCommit)
Log ''

# ---------- datasets ----------
$dataDir = Join-Path $WorkDir 'data'
$bigDir = Join-Path $dataDir 'big'
$big = Join-Path $bigDir 'big.bin'
$many = Join-Path $dataDir 'many'
$small = Join-Path $dataDir 'small'
$lists = Join-Path $WorkDir 'lists'
$outDir = Join-Path $WorkDir 'out'
New-Item -ItemType Directory -Force -Path $lists, $outDir | Out-Null

Log "Preparing datasets under $dataDir ..."
Ensure-File $big ([int64]1GB)
Ensure-DataSet $many 256 ([int64]4MB)
Ensure-DataSet $small 2048 ([int64]128KB)
$manyList = Join-Path $lists 'many-triple.txt'
$smallList = Join-Path $lists 'small-triple.txt'
Ensure-List $manyList $many
Ensure-List $smallList $small
Log ''

# ---------- scenarios ----------
$configs = @(
    [pscustomobject]@{
        Key = 'single-sha256'; LabelZh = '单文件 1 GiB · SHA-256'; LabelEn = 'Single 1 GiB · SHA-256'
        MB = 1024.0; OhtAlgs = 'SHA-256'; Path = $big
        FHArgs = @($big, '-a', 'SHA256', '-noclipboard', '-nopause')
    },
    [pscustomobject]@{
        Key = 'single-triple'; LabelZh = '单文件 1 GiB · 三算法'; LabelEn = 'Single 1 GiB · triple'
        MB = 1024.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; Path = $big
        FHArgs = @($big, '-noclipboard', '-nopause')
    },
    [pscustomobject]@{
        Key = 'many-sha256-g'; LabelZh = '多文件 1 GiB · SHA-256 `-g`'; LabelEn = 'Many files 1 GiB · SHA-256 `-g`'
        MB = 1024.0; OhtAlgs = 'SHA-256'; Path = $many
        FHArgs = @('-g', $many, '-a', 'SHA256', '-o', (Join-Path $outDir 'many-sha256.txt'), '-nopause')
    },
    [pscustomobject]@{
        Key = 'many-triple-g'; LabelZh = '多文件 1 GiB · 三算法 `-g`'; LabelEn = 'Many files 1 GiB · triple `-g`'
        MB = 1024.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; Path = $many
        FHArgs = @('-g', $many, '-a', 'MD5,SHA256,SHA512', '-o', (Join-Path $outDir 'many-triple.txt'), '-nopause')
    },
    [pscustomobject]@{
        Key = 'many-triple-c'; LabelZh = '多文件 1 GiB · 三算法 `-c`'; LabelEn = 'Many files 1 GiB · triple `-c`'
        MB = 1024.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; Path = $many
        FHArgs = @('-c', $manyList, '-nopause')
    },
    [pscustomobject]@{
        Key = 'small-sha256-g'; LabelZh = '小文件 256 MiB · SHA-256 `-g`'; LabelEn = 'Small files 256 MiB · SHA-256 `-g`'
        MB = 256.0; OhtAlgs = 'SHA-256'; Path = $small
        FHArgs = @('-g', $small, '-a', 'SHA256', '-o', (Join-Path $outDir 'small-sha256.txt'), '-nopause')
    },
    [pscustomobject]@{
        Key = 'small-triple-g'; LabelZh = '小文件 256 MiB · 三算法 `-g`'; LabelEn = 'Small files 256 MiB · triple `-g`'
        MB = 256.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; Path = $small
        FHArgs = @('-g', $small, '-a', 'MD5,SHA256,SHA512', '-o', (Join-Path $outDir 'small-triple.txt'), '-nopause')
    },
    [pscustomobject]@{
        Key = 'small-triple-c'; LabelZh = '小文件 256 MiB · 三算法 `-c`'; LabelEn = 'Small files 256 MiB · triple `-c`'
        MB = 256.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; Path = $small
        FHArgs = @('-c', $smallList, '-nopause')
    }
)

$results = @()
foreach ($cfg in $configs) {
    # Warm up twice (not counted): the first pass fills the page cache and lets
    # antivirus/background scans settle, the second gives a stable window
    # estimate so short scenarios can be extended by repeating the command
    # within each round.
    $warmO = $null
    $warmF = $null
    for ($w = 0; $w -lt 2; $w++) {
        $warmO = Invoke-OhtOnce $cfg.OhtAlgs $cfg.Path
        $warmF = Invoke-FHOnce $cfg.FHArgs $cfg.MB
    }
    $window = [math]::Min($warmO.Sec, $warmF.Internal)
    $repeat = 1
    if ($window -gt 0 -and $window -lt 0.5) {
        $repeat = [int][math]::Min(12, [math]::Max(2, [math]::Ceiling(1.0 / $window)))
    }
    Log ("[{0}] dataset={1}MB  OHT algorithms={2}  repeat={3}  warm window={4:N2}s" -f $cfg.Key, $cfg.MB, $cfg.OhtAlgs, $repeat, $window)

    $ohtRates = @()
    $fhRates = @()
    $fhWallRates = @()
    for ($i = 0; $i -lt $Rounds; $i++) {
        if ($i % 2 -eq 0) {
            $o = Invoke-OhtSample $cfg.OhtAlgs $cfg.Path $repeat
            $f = Invoke-FHSample $cfg.FHArgs $cfg.MB $repeat
        } else {
            $f = Invoke-FHSample $cfg.FHArgs $cfg.MB $repeat
            $o = Invoke-OhtSample $cfg.OhtAlgs $cfg.Path $repeat
        }
        $ohtRates += $o.Rate
        $fhRates += $f.InternalRate
        $fhWallRates += $f.WallRate
    }

    $mo = Get-Median ([double[]]$ohtRates)
    $mi = Get-Median ([double[]]$fhRates)
    $mw = Get-Median ([double[]]$fhWallRates)
    $ratio = $mi / $mo
    $wallRatio = $mw / $mo
    $ci = Get-BootstrapRatioCI ([double[]]$ohtRates) ([double[]]$fhRates)

    Log ("  OpenHashTab : median={0:N1} MB/s" -f $mo)
    Log ("  file-hasher : internal median={0:N1} MB/s  wall median={1:N1} MB/s  FH/OHT internal={2:P1} wall={3:P1}" -f $mi, $mw, $ratio, $wallRatio)
    if (-not [double]::IsNaN($ci.Low)) {
        Log ("  ratio 95% CI: {0:P1} .. {1:P1}" -f $ci.Low, $ci.High)
    }
    Log ("  OHT runs: " + (($ohtRates | ForEach-Object { '{0:N1}' -f $_ }) -join ' '))
    Log ("  FH internal runs: " + (($fhRates | ForEach-Object { '{0:N1}' -f $_ }) -join ' '))
    Log ''

    $row = [ordered]@{
        key             = $cfg.Key
        label_zh        = $cfg.LabelZh
        label_en        = $cfg.LabelEn
        ours_mbps       = [math]::Round($mi, 1)
        peer_mbps       = [math]::Round($mo, 1)
        ratio           = [math]::Round($ratio, 4)
        ours_wall_mbps  = [math]::Round($mw, 1)
        wall_ratio      = [math]::Round($wallRatio, 4)
    }
    if (-not [double]::IsNaN($ci.Low) -and -not [double]::IsNaN($ci.High) -and $ci.High -gt $ci.Low) {
        $row['ratio_ci_low'] = [math]::Round($ci.Low, 4)
        $row['ratio_ci_high'] = [math]::Round($ci.High, 4)
    }
    $results += $row
}

$report = [ordered]@{
    environment = [ordered]@{
        cpu          = $cpu
        logical_cpus = [Environment]::ProcessorCount
        os           = $OsLabel
        go           = $GoVersion
        openhashtab  = $OpenHashTabCommit
    }
    rows = @($results)
}

$jsonDir = Split-Path -Parent $JsonOut
if ($jsonDir) { New-Item -ItemType Directory -Force -Path $jsonDir | Out-Null }
$json = $report | ConvertTo-Json -Depth 6
[System.IO.File]::WriteAllText($JsonOut, $json + "`n", [System.Text.UTF8Encoding]::new($false))

if ($LogOut) {
    $logDir = Split-Path -Parent $LogOut
    if ($logDir) { New-Item -ItemType Directory -Force -Path $logDir | Out-Null }
    [System.IO.File]::WriteAllLines($LogOut, $script:logLines, [System.Text.UTF8Encoding]::new($false))
}
Log "Wrote $JsonOut"

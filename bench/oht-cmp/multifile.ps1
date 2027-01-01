param(
    [int]$Rounds = 7,
    [string]$LogFile = 'G:\Agents\file-hasher\bench\oht-cmp\results-multifile.txt'
)
$ErrorActionPreference = 'Stop'
$w = 'G:\Agents\file-hasher\bench\oht-cmp'
$bench = Join-Path $w 'bin\HashEngineBenchmark.exe'
$fh = Join-Path $w 'bin\file-hasher.exe'
$many = Join-Path $w 'data\many'
$small = Join-Path $w 'data\small'
$lists = Join-Path $w 'lists'
$out = Join-Path $w 'out'
New-Item -ItemType Directory -Force $out | Out-Null
Set-Content -Path $LogFile -Value '' -Encoding UTF8

function Log([string]$line) {
    Write-Output $line
    Add-Content -Path $LogFile -Value $line -Encoding UTF8
}

function Get-Median([double[]]$values) {
    $s = @($values | Sort-Object)
    $n = $s.Count
    if ($n -eq 0) { return [double]::NaN }
    if ($n % 2 -eq 1) { return $s[($n - 1) / 2] }
    return ($s[$n / 2 - 1] + $s[$n / 2]) / 2
}

function Invoke-Proc([string]$exe, [string[]]$argv) {
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $exe
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true
    foreach ($a in $argv) { [void]$psi.ArgumentList.Add($a) }
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $p = [System.Diagnostics.Process]::Start($psi)
    $null = $p.Handle
    $ot = $p.StandardOutput.ReadToEndAsync()
    $et = $p.StandardError.ReadToEndAsync()
    $p.WaitForExit()
    $sw.Stop()
    [pscustomobject]@{
        Exit = $p.ExitCode
        Out  = $ot.Result
        Err  = $et.Result
        Wall = $sw.Elapsed.TotalSeconds
        Cpu  = $p.TotalProcessorTime.TotalSeconds
    }
}

function Invoke-OhtOnce([string]$algs, [string]$path) {
    $r = Invoke-Proc $bench @('--algorithms', $algs, '--runs', '1', $path)
    if ($r.Exit -ne 0) { throw "OHT exit=$($r.Exit): $($r.Err) $($r.Out)" }
    $m = [regex]::Match($r.Out, '(?m)^\s*([\d.]+) s\s+([\d.]+) s of processor time\s+([\d.]+) MB/s')
    if (-not $m.Success) { throw "no OHT result line: $($r.Out)" }
    [pscustomobject]@{
        Sec  = [double]$m.Groups[1].Value
        Cpu  = [double]$m.Groups[2].Value
        Rate = [double]$m.Groups[3].Value
    }
}

function Get-FHSteps($cfg) {
    $steps = @()
    switch ($cfg.FHKind) {
        'g' {
            $steps += , @('-g', $cfg.Dir, '-a', $cfg.FHAlgo, '-o', $cfg.OutFile, '-nopause')
        }
        'c' {
            $steps += , @('-c', $cfg.List, '-nopause')
        }
    }
    return , $steps
}

function Invoke-FHOnce($cfg) {
    $wall = 0.0; $int = 0.0; $cpu = 0.0
    foreach ($st in (Get-FHSteps $cfg)) {
        $r = Invoke-Proc $fh $st
        if ($r.Exit -ne 0) { throw "FH $($cfg.Name) exit=$($r.Exit): $($r.Err) $($r.Out)" }
        $m = [regex]::Match($r.Out, '耗时:\s*([0-9.]+)s')
        if (-not $m.Success) { throw "no FH elapsed in output: $($r.Out.Substring(0, [Math]::Min(300, $r.Out.Length)))" }
        $wall += $r.Wall
        $int += [double]$m.Groups[1].Value
        $cpu += $r.Cpu
    }
    [pscustomobject]@{ Wall = $wall; Internal = $int; Cpu = $cpu }
}

$configs = @(
    @{ Name = 'many-sha256-g'; MB = 1024.0; OhtAlgs = 'SHA-256'; OhtPath = $many
       FHKind = 'g'; Dir = $many; FHAlgo = 'SHA256'; OutFile = "$out\many-sha256.txt" },
    @{ Name = 'many-triple-c'; MB = 1024.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; OhtPath = $many
       FHKind = 'c'; List = "$lists\many-triple.txt" },
    @{ Name = 'many-triple-g'; MB = 1024.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; OhtPath = $many
       FHKind = 'g'; Dir = $many; FHAlgo = 'MD5,SHA256,SHA512'; OutFile = "$out\many-triple-g.txt" },
    @{ Name = 'small-sha256-g'; MB = 256.0; OhtAlgs = 'SHA-256'; OhtPath = $small
       FHKind = 'g'; Dir = $small; FHAlgo = 'SHA256'; OutFile = "$out\small-sha256.txt" },
    @{ Name = 'small-triple-c'; MB = 256.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; OhtPath = $small
       FHKind = 'c'; List = "$lists\small-triple.txt" },
    @{ Name = 'small-triple-g'; MB = 256.0; OhtAlgs = 'MD5,SHA-256,SHA-512'; OhtPath = $small
       FHKind = 'g'; Dir = $small; FHAlgo = 'MD5,SHA256,SHA512'; OutFile = "$out\small-triple-g.txt" }
)

Log ("===== file-hasher {0} vs OpenHashTab HashEngineBenchmark =====" -f (Get-Item $fh).LastWriteTime)
Log ("CPU={0} logical={1} RAM={2:N1}GB  rounds={3}  (warm cache, alternating order)" -f `
    (Get-CimInstance Win32_Processor | Select-Object -First 1).Name,
    [Environment]::ProcessorCount,
    ((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB), $Rounds)
$ohtSrc = Join-Path $env:TEMP 'oht-bench'
$ohtCommit = if (Test-Path $ohtSrc) { git -C $ohtSrc rev-parse --short HEAD } else { '2a44515' }
Log ("OpenHashTab commit: {0} (HashEngineBenchmark.exe archived in bin/)" -f $ohtCommit)
Log ''

foreach ($cfg in $configs) {
    # 预热（不计入）
    [void](Invoke-OhtOnce $cfg.OhtAlgs $cfg.OhtPath)
    [void](Invoke-FHOnce $cfg)

    $ohtRate = @(); $ohtSec = @(); $ohtCpu = @()
    $fhIntRate = @(); $fhIntSec = @(); $fhWallRate = @(); $fhWallSec = @(); $fhCpu = @()
    for ($i = 0; $i -lt $Rounds; $i++) {
        if ($i % 2 -eq 0) {
            $o = Invoke-OhtOnce $cfg.OhtAlgs $cfg.OhtPath
            $f = Invoke-FHOnce $cfg
        } else {
            $f = Invoke-FHOnce $cfg
            $o = Invoke-OhtOnce $cfg.OhtAlgs $cfg.OhtPath
        }
        $ohtRate += $o.Rate; $ohtSec += $o.Sec; $ohtCpu += $o.Cpu
        $fhIntRate += ($cfg.MB / $f.Internal); $fhIntSec += $f.Internal
        $fhWallRate += ($cfg.MB / $f.Wall); $fhWallSec += $f.Wall; $fhCpu += $f.Cpu
    }

    $mo = Get-Median $ohtRate
    $mi = Get-Median $fhIntRate
    $mw = Get-Median $fhWallRate
    Log ("[{0}] dataset={1}MB  OHT algorithms={2}  FH kind={3}" -f $cfg.Name, $cfg.MB, $cfg.OhtAlgs, $cfg.FHKind)
    Log ("  OpenHashTab : median={0:N1} MB/s  elapsed(median)={1:N3}s  cpu(median)={2:N2}s" -f $mo, (Get-Median $ohtSec), (Get-Median $ohtCpu))
    Log ("  file-hasher : internal median={0:N1} MB/s ({1:N3}s, cpu={2:N2}s)  wall median={3:N1} MB/s ({4:N3}s)  FH/OHT internal={5:P1}  FH/OHT wall={6:P1}" -f `
        $mi, (Get-Median $fhIntSec), (Get-Median $fhCpu), $mw, (Get-Median $fhWallSec), ($mi / $mo), ($mw / $mo))
    Log ("  OHT runs: " + (($ohtRate | ForEach-Object { '{0:N1}' -f $_ }) -join ' '))
    Log ("  FH internal runs: " + (($fhIntRate | ForEach-Object { '{0:N1}' -f $_ }) -join ' '))
    Log ("  FH wall runs:     " + (($fhWallRate | ForEach-Object { '{0:N1}' -f $_ }) -join ' '))
    Log ''
}

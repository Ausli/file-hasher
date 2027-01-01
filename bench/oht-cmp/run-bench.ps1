param(
    [string]$Mode = 'all'
)
$ErrorActionPreference = 'Stop'
$w = 'G:\Agents\file-hasher\bench\oht-cmp'
$bench = Join-Path $w 'bin\HashEngineBenchmark.exe'
$fh = Join-Path $w 'bin\file-hasher.exe'
$big = Join-Path $w 'data\big\Directory 0\File 0.bin'
$many = Join-Path $w 'data\many'
$small = Join-Path $w 'data\small'

function Invoke-FHOnce([string]$file, [string[]]$algArgs) {
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $fh
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true
    [void]$psi.ArgumentList.Add($file)
    foreach ($a in $algArgs) { [void]$psi.ArgumentList.Add($a) }
    [void]$psi.ArgumentList.Add('-noclipboard')
    [void]$psi.ArgumentList.Add('-nopause')
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $p = [System.Diagnostics.Process]::Start($psi)
    $out = $p.StandardOutput.ReadToEnd()
    $err = $p.StandardError.ReadToEnd()
    $p.WaitForExit()
    $sw.Stop()
    if ($p.ExitCode -ne 0) { throw "file-hasher exit=$($p.ExitCode): $err $out" }
    $m = [regex]::Match($out, '耗时:\s*([0-9.]+)s')
    $internal = if ($m.Success) { [double]$m.Groups[1].Value } else { [double]::NaN }
    [pscustomobject]@{
        Wall     = $sw.Elapsed.TotalSeconds
        Internal = $internal
        Cpu      = $p.TotalProcessorTime.TotalSeconds
    }
}

function Get-Median([double[]]$values) {
    $s = $values | Sort-Object
    $n = $s.Count
    if ($n % 2 -eq 1) { return $s[($n - 1) / 2] }
    return ($s[$n / 2 - 1] + $s[$n / 2]) / 2
}

function Run-FHSingle([string]$label, [string]$file, [string[]]$algArgs, [int]$runs = 7) {
    $sizeMB = (Get-Item -LiteralPath $file).Length / 1MB
    for ($i = 0; $i -lt 2; $i++) { [void](Invoke-FHOnce $file $algArgs) }
    $rows = @()
    for ($i = 0; $i -lt $runs; $i++) { $rows += Invoke-FHOnce $file $algArgs }
    $mw = Get-Median ($rows.Wall)
    $mi = Get-Median ($rows.Internal)
    $mc = Get-Median ($rows.Cpu)
    Write-Output ("[{0}] file-hasher  runs={1} size={2:N0}MB" -f $label, $runs, $sizeMB)
    Write-Output ("  wall(median)={0:N3}s  internal(median)={1:N3}s  cpu(median)={2:N3}s" -f $mw, $mi, $mc)
    Write-Output ("  internal throughput={0:N1} MB/s   wall throughput={1:N1} MB/s" -f ($sizeMB / $mi), ($sizeMB / $mw))
    Write-Output ("  wall runs: " + (($rows.Wall | ForEach-Object { '{0:N3}' -f $_ }) -join ' '))
    Write-Output ("  internal runs: " + (($rows.Internal | ForEach-Object { '{0:N3}' -f $_ }) -join ' '))
}

function Run-OHT([string]$label, [string]$path, [string]$algorithms, [int]$runs = 7) {
    Write-Output ("[{0}] OpenHashTab HashEngineBenchmark  algorithms={1}  runs={2}  path={3}" -f $label, $algorithms, $runs, (Split-Path $path -Leaf))
    $benchArgs = @('--algorithms', $algorithms, '--runs', "$runs")
    if ($path) { $benchArgs += $path }
    $out = & $bench @benchArgs
    $out | ForEach-Object { Write-Output ("  " + $_) }
}

function Run-BatchFH([string]$label, [string]$dir, [string[]]$algArgs, [int]$passes = 3) {
    $files = Get-ChildItem -LiteralPath $dir -Recurse -File | ForEach-Object { $_.FullName }
    $totalMB = ($files | ForEach-Object { (Get-Item -LiteralPath $_).Length } | Measure-Object -Sum).Sum / 1MB
    Write-Output ("[{0}] file-hasher 外部逐文件循环  files={1} total={2:N0}MB  passes={3}" -f $label, $files.Count, $totalMB, $passes)
    for ($p = 0; $p -lt $passes; $p++) {
        $sumWall = 0.0; $sumInt = 0.0; $sumCpu = 0.0
        foreach ($f in $files) {
            $r = Invoke-FHOnce $f $algArgs
            $sumWall += $r.Wall; $sumInt += $r.Internal; $sumCpu += $r.Cpu
        }
        Write-Output ("  pass{0}: wall={1:N2}s  internal_sum={2:N3}s  cpu_sum={3:N3}s  internal_throughput={4:N1} MB/s  wall_throughput={5:N1} MB/s" -f ($p + 1), $sumWall, $sumInt, $sumCpu, ($totalMB / $sumInt), ($totalMB / $sumWall))
    }
}

if ($Mode -in 'all', 'single') {
    Write-Output '===== 单文件 1 GiB: SHA-256 ====='
    Run-OHT 'big-sha256' $big 'SHA-256' 7
    Run-FHSingle 'big-sha256' $big @('-a', 'SHA256') 7
    Write-Output ''
    Write-Output '===== 单文件 1 GiB: MD5+SHA-256+SHA-512 ====='
    Run-OHT 'big-triple' $big 'MD5,SHA-256,SHA-512' 7
    Run-FHSingle 'big-triple' $big @() 7
    Write-Output ''
}

if ($Mode -in 'all', 'batch') {
    Write-Output '===== 多文件 256 x 4 MiB = 1 GiB: MD5+SHA-256+SHA-512 ====='
    Run-OHT 'many-triple' $many 'MD5,SHA-256,SHA-512' 7
    Run-BatchFH 'many-triple' $many @() 2
    Write-Output ''
    Write-Output '===== 多文件 256 x 4 MiB = 1 GiB: SHA-256 ====='
    Run-OHT 'many-sha256' $many 'SHA-256' 7
    Run-BatchFH 'many-sha256' $many @('-a', 'SHA256') 1
    Write-Output ''
    Write-Output '===== 小文件 2048 x 128 KiB = 256 MiB: MD5+SHA-256+SHA-512 ====='
    Run-OHT 'small-triple' $small 'MD5,SHA-256,SHA-512' 7
    Run-BatchFH 'small-triple' $small @() 1
    Write-Output ''
}

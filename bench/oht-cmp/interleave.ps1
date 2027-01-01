$ErrorActionPreference = 'Stop'
$w = 'G:\Agents\file-hasher\bench\oht-cmp'
$bench = Join-Path $w 'bin\HashEngineBenchmark.exe'
$fh = Join-Path $w 'bin\file-hasher.exe'
$big = Join-Path $w 'data\big\Directory 0\File 0.bin'
$sizeMB = 1024.0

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
    [pscustomobject]@{
        Wall = $sw.Elapsed.TotalSeconds
        Internal = [double]$m.Groups[1].Value
        Cpu = $p.TotalProcessorTime.TotalSeconds
    }
}

function Get-Median([double[]]$values) {
    $s = @($values | Sort-Object)
    $n = $s.Count
    if ($n % 2 -eq 1) { return $s[($n - 1) / 2] }
    return ($s[$n / 2 - 1] + $s[$n / 2]) / 2
}

$configs = @(
    @{ Name = 'SHA-256'; OHT = 'SHA-256'; FH = @('-a', 'SHA256') },
    @{ Name = 'MD5'; OHT = 'MD5'; FH = @('-a', 'MD5') },
    @{ Name = 'SHA-512'; OHT = 'SHA-512'; FH = @('-a', 'SHA512') },
    @{ Name = 'triple'; OHT = 'MD5,SHA-256,SHA-512'; FH = @() }
)
$rounds = 7
foreach ($cfg in $configs) {
    # warmup
    & $bench --algorithms $cfg.OHT --runs 1 $big | Out-Null
    [void](Invoke-FHOnce $big $cfg.FH)
    $ohtRates = @(); $ohtCpu = @(); $fhInt = @(); $fhWall = @(); $fhCpu = @()
    for ($i = 0; $i -lt $rounds; $i++) {
        $out = & $bench --algorithms $cfg.OHT --runs 1 $big
        $m = [regex]::Match(($out -join "`n"), '(?m)^\s*([\d.]+) s\s+([\d.]+) s of processor time\s+([\d.]+) MB/s')
        $ohtRates += [double]$m.Groups[3].Value
        $ohtCpu += [double]$m.Groups[2].Value
        $r = Invoke-FHOnce $big $cfg.FH
        $fhInt += ($sizeMB / $r.Internal)
        $fhWall += ($sizeMB / $r.Wall)
        $fhCpu += $r.Cpu
    }
    "{0}: OHT median={1:N1} MB/s (cpu={2:N2}s) | FH internal median={3:N1} MB/s wall={4:N1} MB/s (cpu={5:N2}s) | FH/OHT internal={6:P1}" -f `
        $cfg.Name, (Get-Median $ohtRates), (Get-Median $ohtCpu), (Get-Median $fhInt), (Get-Median $fhWall), (Get-Median $fhCpu), ((Get-Median $fhInt) / (Get-Median $ohtRates))
    "  OHT runs: " + ($ohtRates | ForEach-Object { '{0:N1}' -f $_ }) -join ' '
    "  FH  runs: " + ($fhInt | ForEach-Object { '{0:N1}' -f $_ }) -join ' '
}

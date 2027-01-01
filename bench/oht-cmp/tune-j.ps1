param([int]$Rounds = 3)
$ErrorActionPreference = 'Stop'
$w = 'G:\Agents\file-hasher\bench\oht-cmp'
$fh = Join-Path $w 'bin\file-hasher.exe'
$many = Join-Path $w 'data\many'
$small = Join-Path $w 'data\small'
$lists = Join-Path $w 'lists'
$out = Join-Path $w 'out'

function Get-Median([double[]]$values) {
    $s = @($values | Sort-Object); $n = $s.Count
    if ($n % 2 -eq 1) { return $s[($n - 1) / 2] }
    return ($s[$n / 2 - 1] + $s[$n / 2]) / 2
}
function Invoke-Proc([string]$exe, [string[]]$argv) {
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $exe; $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true; $psi.RedirectStandardError = $true; $psi.CreateNoWindow = $true
    foreach ($a in $argv) { [void]$psi.ArgumentList.Add($a) }
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $p = [System.Diagnostics.Process]::Start($psi)
    $null = $p.Handle
    $ot = $p.StandardOutput.ReadToEndAsync(); $et = $p.StandardError.ReadToEndAsync()
    $p.WaitForExit(); $sw.Stop()
    [pscustomobject]@{ Exit = $p.ExitCode; Out = $ot.Result; Err = $et.Result; Wall = $sw.Elapsed.TotalSeconds; Cpu = $p.TotalProcessorTime.TotalSeconds }
}

$cases = @(
    @{ Name = 'many-sha256-g'; MB = 1024.0; Args = @('-g', $many, '-a', 'SHA256', '-o', "$out\tune-many-sha256.txt", '-nopause') },
    @{ Name = 'many-triple-c'; MB = 1024.0; Args = @('-c', "$lists\many-triple.txt", '-nopause') },
    @{ Name = 'small-sha256-g'; MB = 256.0; Args = @('-g', $small, '-a', 'SHA256', '-o', "$out\tune-small-sha256.txt", '-nopause') },
    @{ Name = 'small-triple-c'; MB = 256.0; Args = @('-c', "$lists\small-triple.txt", '-nopause') }
)
foreach ($c in $cases) {
    foreach ($j in @(2, 4, 8, 16, 32)) {
        $argv = $c.Args + @('-j', "$j")
        [void](Invoke-Proc $fh $argv)  # warmup
        $wall = @(); $int = @(); $cpu = @()
        for ($i = 0; $i -lt $Rounds; $i++) {
            $r = Invoke-Proc $fh $argv
            if ($r.Exit -ne 0) { throw "exit=$($r.Exit): $($r.Err)" }
            $m = [regex]::Match($r.Out, '耗时:\s*([0-9.]+)s')
            $wall += ($c.MB / $r.Wall); $int += ($c.MB / [double]$m.Groups[1].Value); $cpu += $r.Cpu
        }
        "{0,-16} j={1,-3} internal={2,7:N1} MB/s  wall={3,7:N1} MB/s  cpu={4:N2}s" -f $c.Name, $j, (Get-Median $int), (Get-Median $wall), (Get-Median $cpu)
    }
    ''
}

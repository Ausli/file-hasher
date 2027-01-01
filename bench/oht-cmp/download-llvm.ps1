$ErrorActionPreference = 'Stop'
$tc = 'G:\Agents\file-hasher\bench\oht-cmp\toolchain\llvm'
$url = 'https://github.com/llvm/llvm-project/releases/download/llvmorg-23.1.3/clang+llvm-23.1.3-x86_64-pc-windows-msvc.tar.xz'
$total = 901331280
$final = Join-Path $tc 'clang+llvm-23.1.3-x86_64-pc-windows-msvc.tar.xz'
$status = Join-Path $tc 'download-status.txt'
$parts = Join-Path $tc 'parts'
New-Item -ItemType Directory -Force $parts | Out-Null
"RUNNING" | Set-Content $status

try {
    if (-not ((Test-Path $final) -and ((Get-Item $final).Length -eq $total))) {
        $n = 12
        $chunk = [math]::Ceiling($total / $n)
        $procs = @()
        for ($i = 0; $i -lt $n; $i++) {
            $start = [int64]$i * $chunk
            $end = [math]::Min($total - 1, $start + $chunk - 1)
            $part = Join-Path $parts ("part{0:D2}.bin" -f $i)
            $args = @('-x', 'http://127.0.0.1:49000', '-L', '-sS', '--retry', '8', '--retry-delay', '2',
                '-r', "$start-$end", '-o', $part, $url)
            $log = Join-Path $parts ("part{0:D2}.log" -f $i)
            $p = Start-Process -FilePath 'curl.exe' -ArgumentList $args -PassThru -NoNewWindow -RedirectStandardError $log
            $procs += [pscustomobject]@{ Proc = $p; Part = $part; Expected = ($end - $start + 1); Index = $i }
        }
        $failed = @()
        foreach ($x in $procs) {
            $x.Proc.WaitForExit()
            $len = if (Test-Path $x.Part) { (Get-Item $x.Part).Length } else { -1 }
            if ($x.Proc.ExitCode -ne 0 -or $len -ne $x.Expected) {
                $failed += "part$($x.Index): exit=$($x.Proc.ExitCode) len=$len expected=$($x.Expected)"
            }
        }
        if ($failed.Count -gt 0) { throw ($failed -join '; ') }
        $out = [System.IO.File]::Create($final)
        try {
            for ($i = 0; $i -lt $n; $i++) {
                $part = Join-Path $parts ("part{0:D2}.bin" -f $i)
                $in = [System.IO.File]::OpenRead($part)
                try { $in.CopyTo($out, 1MB) } finally { $in.Close() }
            }
        } finally { $out.Close() }
        Remove-Item $parts -Recurse -Force
    }
    $len = (Get-Item $final).Length
    if ($len -ne $total) { throw "final size $len != $total" }
    "OK size=$len" | Set-Content $status
} catch {
    "FAIL $($_.Exception.Message)" | Set-Content $status
}

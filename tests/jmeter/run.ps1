# run.ps1 -- JMeter on-sale overload test, CLI (non-GUI) mode, with the HTML dashboard (Windows PowerShell).
#
#   .\tests\jmeter\run.ps1                         smoke profile (40 identities, < 3 min)
#   .\tests\jmeter\run.ps1 -Mode spike          bigger spike (200 threads total, seed USERS=250 first)
#   .\tests\jmeter\run.ps1 -Extra '-Jduration=300' extra -J properties passed through to JMeter
#   .\tests\jmeter\run.ps1 -Docker                 force the container (justb4/jmeter:5.5)
#
# Output (wiped at every run): tests\jmeter\results\results.jtl, results\jmeter.log, tests\jmeter\report\index.html
param(
    [ValidateSet('smoke', 'spike')][string]$Mode = 'smoke',
    [string]$Base = '',
    [string]$EventId = '22222222-2222-4222-8222-000000000194',
    [string]$Heap = '-Xms512m -Xmx1g',
    [string]$Image = 'justb4/jmeter:5.5',
    [switch]$Docker,
    [string[]]$Extra = @()
)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

if ($Mode -eq 'smoke') { $p = @{ users = 20; ramp = 5; duration = 60; wait_users = 10; checkout_users = 5; ai_users = 5 } }
else { $p = @{ users = 150; ramp = 10; duration = 120; wait_users = 30; checkout_users = 10; ai_users = 10 } }
$need = $p.users + $p.wait_users + $p.checkout_users + $p.ai_users

# One CSV line per identity, shared by all thread groups: identities 1..$need must be seeded (tests/load/seed-load.sh).
$lines = @('n') + (1..$need | ForEach-Object { "$_" })
[System.IO.File]::WriteAllText((Join-Path $PSScriptRoot 'data\users.csv'), (($lines -join "`n") + "`n"))

foreach ($d in 'results', 'report') { if (Test-Path $d) { Remove-Item -Recurse -Force $d } }
New-Item -ItemType Directory -Force results | Out-Null

$useLocal = (-not $Docker) -and ($null -ne (Get-Command jmeter -ErrorAction SilentlyContinue))
if (-not $Base) { if ($useLocal) { $Base = 'http://localhost:8080' } else { $Base = 'http://host.docker.internal:8080' } }

$jmArgs = @('-n', '-t', 'EventFlow-OnSale.jmx', '-l', 'results/results.jtl', '-j', 'results/jmeter.log', '-e', '-o', 'report',
    "-Jbase=$Base", "-Jevent=$EventId") + ($p.GetEnumerator() | ForEach-Object { "-J$($_.Key)=$($_.Value)" }) + $Extra

Write-Host "[jmeter] profile=$Mode base=$Base event=$EventId identities=1..$need heap='$Heap'"
if ($useLocal) {
    $env:HEAP = $Heap
    & jmeter @jmArgs
} elseif (Get-Command docker -ErrorAction SilentlyContinue) {
    # --entrypoint: the image's own entrypoint sizes the heap from free memory; we want $Heap.
    & docker run --rm --memory 1536m -e "HEAP=$Heap" --add-host=host.docker.internal:host-gateway `
        -v "${PSScriptRoot}:/w" -w /w --entrypoint /opt/apache-jmeter-5.5/bin/jmeter $Image @jmArgs
} else {
    throw 'Neither jmeter nor docker found. Install Apache JMeter 5.5+ (Java 11+) or Docker.'
}
if ($LASTEXITCODE -ne 0) { throw "jmeter exited with $LASTEXITCODE" }
Write-Host '[jmeter] done: results\results.jtl, report\index.html (Statistics: 95th pct, Throughput, Error %)'
Write-Host '[jmeter] oversell check (authoritative): bash tests/load/seed-load.sh verify'

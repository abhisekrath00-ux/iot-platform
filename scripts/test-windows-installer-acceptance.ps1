# Native Windows installer acceptance (WJ-2c), hosted-runner only.
# Executes the read-only review surface of the real installer scripts on real
# NTFS and proves the fail-closed probes: junction/refusal, unresolved-pending
# refusal, strict ACL review. NEVER installs or starts a service, never uses
# the real ProgramData: every child run redirects ProgramData to a fixture.
# Manual-dispatch evidence only; it changes nothing about owner readiness.
param([string]$TranscriptDir = "")
$ErrorActionPreference = "Stop"
if (Get-Variable PSNativeCommandUseErrorActionPreference -ErrorAction SilentlyContinue) { $PSNativeCommandUseErrorActionPreference = $false }

$repo = Split-Path -Parent $PSScriptRoot
$packaging = Join-Path $repo 'edge\packaging'
$scriptNames = @('install.ps1','install-windows.ps1','upgrade-transaction.ps1','first-install-review.ps1','uninstall-windows.ps1','update-windows.ps1','setup-wizard.ps1')
if (-not $TranscriptDir) { $TranscriptDir = Join-Path $env:TEMP ('hx-installer-acceptance-' + [guid]::NewGuid().ToString('N')) }
New-Item -ItemType Directory -Force -Path $TranscriptDir | Out-Null
$log = Join-Path $TranscriptDir 'acceptance.log'
function Log([string]$m) { $line = ('{0} {1}' -f [DateTime]::UtcNow.ToString('o'), $m); Add-Content -LiteralPath $log -Value $line; Write-Host $line }

Log 'WJ-2c installer acceptance start'

# The hosted runner must not already carry this product's service.
if (Get-Service HexmonEdge -ErrorAction SilentlyContinue) { throw 'HexmonEdge service unexpectedly present on the runner before acceptance.' }
Log 'pre-check: HexmonEdge service absent'

# 1. Parse-check every shipped edge packaging script under this engine.
foreach ($name in $scriptNames) {
  $tokens = $null; $errors = $null
  $null = [System.Management.Automation.Language.Parser]::ParseFile((Join-Path $packaging $name), [ref]$tokens, [ref]$errors)
  if ($errors.Count -ne 0) { throw ("Parse errors in {0}: {1}" -f $name, ($errors | Out-String)) }
}
Log ('parse-check: {0} scripts clean under {1}' -f $scriptNames.Count, $PSVersionTable.PSVersion)

# Same parse-check under Windows PowerShell 5.1 when present.
$ps51 = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
if (Test-Path -LiteralPath $ps51) {
  $namesArg = ($scriptNames | ForEach-Object { "'$_'" }) -join ','
  & $ps51 -NoProfile -Command "`$ErrorActionPreference='Stop'; foreach (`$n in @($namesArg)) { `$t=`$null; `$e=`$null; `$null=[System.Management.Automation.Language.Parser]::ParseFile((Join-Path '$packaging' `$n),[ref]`$t,[ref]`$e); if (`$e.Count -ne 0) { Write-Error `$n; exit 1 } }; exit 0"
  if ($LASTEXITCODE -ne 0) { throw 'Parse-check failed under Windows PowerShell 5.1.' }
  Log 'parse-check: clean under Windows PowerShell 5.1'
} else {
  Log 'parse-check: Windows PowerShell 5.1 not present; skipped (reported, not assumed)'
}

# Fixture root with a redirected ProgramData; children inherit the redirect.
$fixture = Join-Path $env:TEMP ('hx-installer-fixture-' + [guid]::NewGuid().ToString('N'))
$fakePD = Join-Path $fixture 'ProgramData'
$dir = Join-Path $fakePD 'Hexmon\edge'
New-Item -ItemType Directory -Force -Path $dir, (Join-Path $dir 'data'), (Join-Path $dir 'data\logs') | Out-Null
$env:ProgramData = $fakePD
Log ('fixture: ' + $fixture)

function Fixture-Manifest([string]$Path) {
  $rows = @()
  foreach ($f in Get-ChildItem -LiteralPath $Path -Recurse -Force -File) {
    $rows += ('{0}  {1}' -f (Get-FileHash -LiteralPath $f.FullName -Algorithm SHA256).Hash, $f.FullName.Substring($Path.Length))
  }
  ($rows | Sort-Object) -join "`n"
}

# 2. upgrade-transaction plain/ACL assertions on real NTFS.
. (Join-Path $packaging 'upgrade-transaction.ps1')
Assert-EdgeUpgradePlain $dir
Log 'plain assertion: clean fixture accepted'
$junctionTarget = Join-Path $fixture 'junction-target'
New-Item -ItemType Directory -Force -Path $junctionTarget | Out-Null
$junction = Join-Path $fixture 'linked'
cmd /c mklink /J "$junction" "$junctionTarget" | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'junction fixture setup failed' }
$threw = $false
try { Assert-EdgeUpgradePlain (Join-Path $junction 'anything') } catch { $threw = $true }
if (-not $threw) { throw 'Assert-EdgeUpgradePlain accepted a path through a junction' }
Remove-Item -LiteralPath $junction -Force
Log 'plain assertion: junction path refused'

# Strict ACL: SYSTEM/Administrators only is accepted; a user write grant is refused.
# /inheritance:r copies the runner's personal TEMP ACEs as explicit; the strict assertion allows SYSTEM/Administrators only, so strip them first.
$me = '{0}\{1}' -f $env:USERDOMAIN, $env:USERNAME
icacls $dir /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'icacls protect failed' }
icacls $dir /remove:g $me 'CREATOR OWNER' | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'icacls personal ACE removal failed' }
icacls $dir /setowner '*S-1-5-32-544' | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'icacls owner failed' }
Assert-EdgeUpgradeAcl $dir
Log 'ACL assertion: SYSTEM/Administrators-only fixture accepted'
icacls $dir /grant ("{0}:(OI)(CI)F" -f $me) | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'icacls loosen failed' }
$threw = $false
try { Assert-EdgeUpgradeAcl $dir } catch { $threw = $true }
if (-not $threw) { throw 'Assert-EdgeUpgradeAcl accepted a user write grant' }
icacls $dir /remove:g $me | Out-Null
Assert-EdgeUpgradeAcl $dir
Log 'ACL assertion: user write grant refused, fixture restored'

# 3. Read-only first-install review on a synthetic interrupted-install fixture.
$exePath = Join-Path $dir 'edge-agent.exe'
Set-Content -LiteralPath $exePath -Value 'synthetic candidate bytes' -NoNewline
$cfgPath = Join-Path $dir 'edge-agent.yaml'
Set-Content -LiteralPath $cfgPath -Value 'synthetic: config' -NoNewline
New-Item -ItemType File -Force -Path (Join-Path $dir 'installation.lock') | Out-Null
$rng = New-Object System.Security.Cryptography.RNGCryptoServiceProvider
$randBytes = New-Object byte[] 16
$rng.GetBytes($randBytes)
$archiveName = 'install-' + ([BitConverter]::ToString($randBytes)).Replace('-','').ToLowerInvariant()
$archive = Join-Path $dir $archiveName
New-Item -ItemType Directory -Force -Path $archive | Out-Null
$record = [ordered]@{
  version = 1
  root = [IO.Path]::GetFullPath($dir)
  candidate = (Get-FileHash -LiteralPath $exePath -Algorithm SHA256).Hash
  archive = $archive
  enrollment_requested = $false
  config_sha256 = (Get-FileHash -LiteralPath $cfgPath -Algorithm SHA256).Hash
}
($record | ConvertTo-Json -Compress) | Set-Content -LiteralPath (Join-Path $archive 'intent.json') -NoNewline
($record | ConvertTo-Json -Compress) | Set-Content -LiteralPath (Join-Path $dir 'install-pending.json') -NoNewline
. (Join-Path $packaging 'first-install-review.ps1')
$review = Get-EdgeFirstInstallReview $dir
if (-not $review.review_only -or $review.binary -ne 'exact_candidate' -or -not $review.config_exact -or $review.service -ne 'absent' -or $review.can_retry_enrollment -or $review.can_start -or $review.can_clear_pending) {
  throw ('Unexpected review result: ' + ($review | ConvertTo-Json -Compress))
}
Log 'first-install review: exact synthetic fixture reviewed read-only, all can_* flags false'
# A mismatched intent must be refused.
$bad = [ordered]@{}
foreach ($k in $record.Keys) { $bad[$k] = $record[$k] }
$bad['config_sha256'] = '0' * 64
($bad | ConvertTo-Json -Compress) | Set-Content -LiteralPath (Join-Path $archive 'intent.json') -NoNewline
$threw = $false
try { Get-EdgeFirstInstallReview $dir | Out-Null } catch { $threw = $true }
if (-not $threw) { throw 'review accepted an intent differing from the pending record' }
($record | ConvertTo-Json -Compress) | Set-Content -LiteralPath (Join-Path $archive 'intent.json') -NoNewline
Log 'first-install review: intent/record mismatch refused'

# 4. install-windows.ps1 child runs under the redirected ProgramData.
$installer = Join-Path $packaging 'install-windows.ps1'
$engines = @()
$pwshExe = Join-Path $PSHOME 'pwsh.exe'
if (Test-Path -LiteralPath $pwshExe) { $engines += $pwshExe }
if (Test-Path -LiteralPath $ps51) { $engines += $ps51 }
foreach ($engine in $engines) {
  $engineName = Split-Path -Leaf $engine
  # Probe A: read-only review mode returns the review and mutates nothing.
  $before = Fixture-Manifest $fakePD
  $out = Join-Path $TranscriptDir ('review-' + $engineName + '.json')
  & $engine -NoProfile -File $installer -ReviewInstall *> $out
  if ($LASTEXITCODE -ne 0) { throw "ReviewInstall child failed under $engineName" }
  $parsed = (Get-Content -LiteralPath $out -Raw | ConvertFrom-Json)
  if (-not $parsed.review_only -or $parsed.binary -ne 'exact_candidate' -or $parsed.service -ne 'absent') { throw "ReviewInstall output unexpected under $engineName" }
  if ((Fixture-Manifest $fakePD) -cne $before) { throw "ReviewInstall mutated the fixture under $engineName" }
  Log "probe A ($engineName): -ReviewInstall read-only, output exact, fixture unchanged"

  # Probe B: unresolved pending install refuses before any mutation.
  $before = Fixture-Manifest $fakePD
  $out = Join-Path $TranscriptDir ('pending-' + $engineName + '.log')
  & $engine -NoProfile -File $installer *> $out
  if ($LASTEXITCODE -eq 0) { throw "pending-install refusal missing under $engineName" }
  if (-not ((Get-Content -LiteralPath $out -Raw) -match 'earlier first installation is unresolved')) { throw "pending refusal reason absent under $engineName" }
  if ((Fixture-Manifest $fakePD) -cne $before) { throw "pending probe mutated the fixture under $engineName" }
  Log "probe B ($engineName): unresolved pending install refused, fixture unchanged"
}

# Probe C: a junction at the install root ancestor refuses before creation.
$realPD = Join-Path $fixture 'ProgramData-real'
New-Item -ItemType Directory -Force -Path $realPD | Out-Null
Remove-Item -LiteralPath $fakePD -Recurse -Force
cmd /c mklink /J "$fakePD" "$realPD" | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'junction setup for probe C failed' }
foreach ($engine in $engines) {
  $engineName = Split-Path -Leaf $engine
  $out = Join-Path $TranscriptDir ('junction-' + $engineName + '.log')
  & $engine -NoProfile -File $installer *> $out
  if ($LASTEXITCODE -eq 0) { throw "junction ancestor accepted under $engineName" }
  if (Get-ChildItem -LiteralPath $realPD -Recurse -Force -File -ErrorAction SilentlyContinue) { throw "junction probe created files under $engineName" }
  Log "probe C ($engineName): junction install root refused, nothing created"
}
Remove-Item -LiteralPath $fakePD -Force

# 5. Final assertions and pinned transcript.
if (Get-Service HexmonEdge -ErrorAction SilentlyContinue) { throw 'HexmonEdge service appeared during acceptance; this must never happen.' }
Log 'post-check: HexmonEdge service still absent'
$manifestPath = Join-Path $TranscriptDir 'fixture-manifest.txt'
Fixture-Manifest $fixture | Set-Content -LiteralPath $manifestPath -NoNewline
$logHash = (Get-FileHash -LiteralPath $log -Algorithm SHA256).Hash
Add-Content -LiteralPath $manifestPath -Value ('')
Add-Content -LiteralPath $manifestPath -Value ('acceptance.log sha256 captured before this line: ' + $logHash)
Log ('acceptance.log sha256: ' + $logHash)
Log 'WJ-2c installer acceptance PASS'
exit 0

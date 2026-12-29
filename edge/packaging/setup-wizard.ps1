# Bundled Windows desktop setup/manager. No internet download, embedded secrets or public networking.
param([switch]$ContractOnly, [string]$RenderPreview = "", [switch]$NoShow)
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$dir = Join-Path $env:ProgramData 'Hexmon\edge'
$exe = Join-Path $dir 'edge-agent.exe'
$config = Join-Path $dir 'edge-agent.yaml'
function Assert-SetupExit([int]$Code, [string]$Step) { if ($Code -ne 0) { throw "$Step failed (exit $Code)" } }
function Assert-NoPendingUpgrade {
  if (Test-Path -LiteralPath (Join-Path $dir 'install-pending.json')) { throw 'An earlier first installation needs review. Preserve its files and any saved identity. Do not repeat enrollment or start the service.' }
  if (Test-Path -LiteralPath (Join-Path $dir 'upgrade-pending.json')) { throw 'An executable upgrade is unresolved. Keep its files. Use explicit executable upgrade recovery before starting, pairing or replacing configuration.' }
}
function Repair-SetupUpgrade {
  & (Join-Path $here 'install-windows.ps1') -RecoverUpgrade
  Assert-SetupExit $LASTEXITCODE 'Executable upgrade recovery'
}
function Get-SetupInstallReview {
  $text=& (Join-Path $here 'install-windows.ps1') -ReviewInstall
  Assert-SetupExit $LASTEXITCODE 'Interrupted installation review'
  $value=($text -join "`n") | ConvertFrom-Json
  if($value.version -ne 1 -or $value.review_only -ne $true -or $value.can_start -ne $false -or $value.can_retry_enrollment -ne $false -or $value.can_clear_pending -ne $false){throw 'No verified read-only installation review.'}
  return $value
}
function Confirm-SetupRecovery([string]$Title,[string]$Message) {
  return ([System.Windows.Forms.MessageBox]::Show($Message,$Title,'YesNo','Warning') -eq 'Yes')
}
function Invoke-SetupRecoveryAction([string]$Action) {
  if($Action -eq 'review') {
    $value=Get-SetupInstallReview
    $identity=if(@($value.saved_identity_files).Count){'Saved identity or pairing files are present and will be retained.'}else{'No saved identity files were found in this review.'}
    $next=if($value.enrollment_was_requested){'Pairing may have reached the server. Keep your claim code blank. Install-only recovery is blocked until the server and saved identity are reconciled.'}else{'If this was install-only, Resume install can finish service registration without starting it.'}
    return ('Review only. Executable: '+$value.binary+'. Service: '+$value.service+'. '+$identity+' '+$next+' Nothing changed.')
  }
  if($Action -eq 'resume') {
    $value=Get-SetupInstallReview
    if($value.enrollment_was_requested){throw 'Pairing outcome is uncertain. Keep the saved identity and claim code unchanged. Install-only recovery cannot repeat or accept enrollment. Review the gateway on your server first.'}
    if($value.binary -ne 'exact_candidate' -or $value.config_exact -ne $true -or $value.service -notin @('absent','Stopped')){throw 'Recovery needs the exact saved executable/config and an absent or stopped service. Nothing changed.'}
    if(-not(Confirm-SetupRecovery 'Resume install only?' 'Finish this interrupted install-only service registration? The service will remain stopped/manual. Saved configuration and identity are retained. No pairing, download or Start will run.')){return 'Recovery cancelled. Pending installation retained. Nothing changed.'}
    & (Join-Path $here 'install-windows.ps1') -ResumeInstall |Out-Null
    Assert-SetupExit $LASTEXITCODE 'Install-only recovery'
    return 'Install-only recovery verified. Service is stopped/manual. Identity and config retained. Connect/get config or review saved config before choosing Start. Check actual readings separately.'
  }
  if($Action -eq 'restore') {
    if(Test-Path -LiteralPath (Join-Path $dir 'install-pending.json')){throw 'This is an interrupted first install, not an executable upgrade. Choose Review install first.'}
    if(-not(Test-Path -LiteralPath (Join-Path $dir 'upgrade-pending.json'))){throw 'No interrupted executable upgrade is recorded. Nothing changed.'}
    if(-not(Confirm-SetupRecovery 'Restore previous executable?' 'Stop the edge service if running and restore the exact retained executable from the interrupted upgrade? Saved config, identity and startup choice are retained. The service stays stopped until you separately choose Start. No pairing or download will run.')){return 'Restore cancelled. Pending upgrade retained. Nothing changed.'}
    Repair-SetupUpgrade |Out-Null
    return 'Previous executable verified and restored. Service is stopped. Config, identity and startup choice retained. Review Health/config before choosing Start; verify readings separately.'
  }
  throw 'Choose Review install, Resume install or Restore previous executable.'
}
function Assert-ReadyConfig {
  Assert-NoPendingUpgrade
  if (-not (Test-Path $config)) { throw 'Import your generated gateway YAML first.' }
  $sample = Join-Path $here 'edge-agent.example.yaml'
  if ((Test-Path $sample) -and (Get-FileHash $sample).Hash -eq (Get-FileHash $config).Hash) { throw 'The example YAML is not a commissioned gateway config. Import your generated YAML first.' }
  & $exe -check-config -config $config -identity-dir "$dir\data"
  Assert-SetupExit $LASTEXITCODE 'Configuration check'
}
function Invoke-SetupInstall([hashtable]$Parameters) {
  & (Join-Path $here 'install-windows.ps1') @Parameters
  Assert-SetupExit $LASTEXITCODE 'Agent installation'
}
function Set-SetupBoot([bool]$Enabled) {
  Assert-NoPendingUpgrade
  if ($Enabled) { Assert-ReadyConfig }
  if ($Enabled) { Set-Content -Path "$dir\start-on-boot" -Value 'yes' } elseif (Test-Path "$dir\start-on-boot") { Remove-Item "$dir\start-on-boot" -Force }
  $mode = if ($Enabled) { 'Automatic' } else { 'Manual' }
  Set-Service -Name HexmonEdge -StartupType $mode
}
function Import-SetupConfig([string]$candidate, [bool]$StartOnBoot) {
  Assert-NoPendingUpgrade
  & $exe -check-config -config $candidate -identity-dir "$dir\data";Assert-SetupExit $LASTEXITCODE 'New configuration check'
  $sample=Join-Path $here 'edge-agent.example.yaml';if ((Get-FileHash $candidate).Hash -eq (Get-FileHash $sample).Hash) { throw 'Do not use the unchanged example config.' }
  if ((Get-Service HexmonEdge).Status -eq 'Running') { throw 'Stop the service before replacing its config.' }
  if (Test-Path $config) { Copy-Item $config "$config.previous" -Force };Copy-Item $candidate $config -Force
  Set-SetupBoot $StartOnBoot
}
function Assert-SecureSetupServer([string]$Address) {
  $uri=$null
  if (-not [Uri]::TryCreate($Address,[UriKind]::Absolute,[ref]$uri) -or $uri.UserInfo -or $uri.Query -or $uri.Fragment -or $uri.AbsolutePath -notin @('','/')) { throw 'Enter the server HTTPS address only, without a login or path.' }
  if ($uri.Scheme -ne 'https' -and -not ($uri.Scheme -eq 'http' -and $uri.IsLoopback)) { throw 'Use HTTPS for server pairing. HTTP is only available for a local loopback test.' }
}
function Get-SetupConfig([string]$ServerAddress,[string]$GatewaySerial,[bool]$StartOnBoot,[bool]$AllowSignedSources) {
  Assert-NoPendingUpgrade
  Assert-SecureSetupServer $ServerAddress
  if (-not $GatewaySerial.Trim()) { throw 'Enter the saved gateway serial.' }
  if (-not (Test-Path $exe)) { throw 'Install the edge application first.' }
  if ((Get-Service HexmonEdge).Status -eq 'Running') { throw 'Stop the service before refreshing its saved configuration.' }
  $candidate=Join-Path $dir ('setup-'+[guid]::NewGuid().ToString('N')+'.yaml')
  try {
    $flags=@('-fetch-setup','-setup-server',$ServerAddress.Trim(),'-setup-serial',$GatewaySerial.Trim(),'-identity-dir',"$dir\data",'-setup-output',$candidate)
    if ($AllowSignedSources) { $flags+='-allow-managed-devices' }
    & $exe @flags
    Assert-SetupExit $LASTEXITCODE 'Secure server configuration download'
    Import-SetupConfig $candidate $StartOnBoot
    @{ server=$ServerAddress.Trim(); serial=$GatewaySerial.Trim() } | ConvertTo-Json | Set-Content (Join-Path $dir 'setup-connection.json')
  } finally { if (Test-Path $candidate) { Remove-Item $candidate -Force } }
}
function Get-SetupSerialPorts {
  # OS inventory only. This never opens a port or sends Modbus traffic.
  Add-Type -AssemblyName System.IO.Ports
  @([System.IO.Ports.SerialPort]::GetPortNames() | Sort-Object -Unique)
}
function Invoke-SetupPairing([string]$ServerAddress,[string]$GatewaySerial,[string]$Action) {
  Assert-NoPendingUpgrade
  Assert-SecureSetupServer $ServerAddress
  if (-not $GatewaySerial.Trim()) { throw 'Enter the saved gateway serial.' }
  if (-not (Test-Path $exe)) { throw 'Install the edge application first.' }
  if ((Get-Service HexmonEdge).Status -eq 'Running') { throw 'Stop the service before certificate pairing or recovery.' }
  $flag=switch ($Action) { 'request' {'-request-secure-pairing'} 'finish' {'-finish-secure-pairing'} 'recover' {'-recover-secure-pairing'} default {throw 'Unknown pairing action'} }
  $text=& $exe $flag -setup-server $ServerAddress.Trim() -setup-serial $GatewaySerial.Trim() -identity-dir "$dir\data" 2>&1
  Assert-SetupExit $LASTEXITCODE "Secure pairing: $text"
  return ($text -join "`r`n")
}
function Get-TimeSourceCommands([string]$ServerAddress) {
  Assert-SecureSetupServer $ServerAddress
  $hostName=([Uri]$ServerAddress.Trim()).Host
  if ($hostName -notmatch '^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$') { throw 'The server host name is not valid for a time source.' }
  return @("w32tm /config /manualpeerlist:`"$hostName`" /syncfromflags:manual /reliable:no /update","net stop w32time","net start w32time","w32tm /resync")
}
function Use-ServerAsTimeSource([string]$ServerAddress) {
  $commands=Get-TimeSourceCommands $ServerAddress
  $text="This changes this PC's Windows time source to the HexThings server. If the server clock is wrong, this PC follows it. Commands (administrator):`n`n"+($commands -join "`n")+"`n`nRun them now?"
  if (-not (Confirm-SetupRecovery 'Use server as time source' $text)) { return 'Cancelled. The time source was not changed.' }
  foreach ($c in $commands) { $out=cmd.exe /c $c 2>&1; if ($LASTEXITCODE -ne 0) { throw "Time command failed: $c`n$($out -join "`n")" } }
  return 'Time source set to the server and resync requested. Check the clock, then press Secure connect.'
}
function Invoke-SecureConnect([string]$ServerAddress,[string]$GatewaySerial) {
  # One guided action: request, then wait for the workspace administrator's fingerprint approval
  # (a human step on the dashboard, never automatic), then finish. Exit 3 from the agent means
  # "stored, not approved yet": keep waiting. Anything else non-zero stops with its message.
  Assert-NoPendingUpgrade
  Assert-SecureSetupServer $ServerAddress
  if (-not $GatewaySerial.Trim()) { throw 'Enter the saved gateway serial.' }
  if (-not (Test-Path $exe)) { throw 'Install the edge application first.' }
  if ((Get-Service HexmonEdge).Status -eq 'Running') { throw 'Stop the service before certificate pairing or recovery.' }
  $common=@('-setup-server',$ServerAddress.Trim(),'-setup-serial',$GatewaySerial.Trim(),'-identity-dir',"$dir\data")
  $text=& $exe '-request-secure-pairing' @common 2>&1
  Assert-SetupExit $LASTEXITCODE "Secure pairing request: $text"
  $shown=($text -join "`r`n")
  $deadline=(Get-Date).AddMinutes(14)
  while ((Get-Date) -lt $deadline) {
    $output.Text="$shown`r`n`r`nWaiting for the administrator to approve this fingerprint on the dashboard (Edge setup, Load pairing requests). Checking every 10 seconds. Close this window to stop waiting; nothing is installed until approval."
    for ($i=0;$i -lt 10;$i++) { Start-Sleep -Seconds 1;[System.Windows.Forms.Application]::DoEvents() }
    $text=& $exe '-finish-secure-pairing' @common 2>&1
    $rc=$LASTEXITCODE
    if ($rc -eq 0) { return ($text -join "`r`n") }
    if ($rc -ne 3) { throw "Secure pairing finish failed (exit $rc): $text" }
  }
  throw 'Not approved within 14 minutes. The request stays stored for a short time; press Secure connect again to request a fresh one.'
}
function Invoke-ReportVerifiedConnection([string]$ServerAddress) {
  # Sends the connection that a real read in the explorer actually answered on. The agent refuses
  # when nothing has been read, so the dashboard can never be offered a connection nobody proved.
  Assert-SecureSetupServer $ServerAddress
  if (-not (Test-Path $exe)) { throw 'Install the edge application first.' }
  $text=& $exe -report-verified-connection -setup-server $ServerAddress.Trim() -identity-dir "$dir\data" 2>&1
  $joined=($text -join "`r`n")
  Assert-SetupExit $LASTEXITCODE "Verified connection report: $joined"
  if ($joined -notmatch 'Reported the connection that answered') { throw "No verified connection was reported: $joined" }
  return "$joined`r`nThe dashboard can now offer this connection when you create the device. It proves a read answered on those settings; it does not prove calibration."
}
function Invoke-SetupExplorer([string]$Action) {
  if ($Action -notin @('open','close')) { throw 'Choose Open or Close explorer.' }
  if (-not (Test-Path $exe)) { throw 'Install the edge application first.' }
  $service=Get-Service HexmonEdge -ErrorAction SilentlyContinue
  if (-not $service -or $service.Status -ne 'Running') { throw 'Start the configured edge service first. Explorer never starts or restarts it for you.' }
  $flag=if ($Action -eq 'open') { '-open-explorer' } else { '-close-explorer' }
  $text=& $exe $flag -identity-dir "$dir\data" 2>&1
  Assert-SetupExit $LASTEXITCODE "Explorer request: $text"
  $receipt=($text -join "`n") | ConvertFrom-Json
  $id=[guid]::Empty
  if ($receipt.state -ne 'complete' -or $receipt.error -or -not [guid]::TryParse([string]$receipt.id,[ref]$id)) { throw 'No verified explorer receipt. No browser was opened.' }
  if ($Action -eq 'open') {
    $uri=$null
    if (-not [uri]::TryCreate([string]$receipt.url,[UriKind]::Absolute,[ref]$uri) -or $uri.Scheme -ne 'http' -or $uri.Host -ne '127.0.0.1' -or $uri.Port -lt 1 -or $uri.UserInfo -or $uri.Query -or $uri.Fragment -or $uri.AbsolutePath -notin @('','/')) { throw 'Explorer returned an unexpected local address. No browser was opened.' }
    $expiry=[DateTimeOffset]::Parse([string]$receipt.expires_at)
    if ($expiry -le [DateTimeOffset]::UtcNow -or $expiry -gt [DateTimeOffset]::UtcNow.AddMinutes(61)) { throw 'Explorer receipt has an invalid lifetime. No browser was opened.' }
  }
  return $receipt
}
if ($ContractOnly) { return }
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$form = New-Object System.Windows.Forms.Form
$form.Text = 'HexThings Edge - Install and manage'
$workArea=[System.Windows.Forms.Screen]::PrimaryScreen.WorkingArea
$form.Size=New-Object System.Drawing.Size(700,([Math]::Min(800,$workArea.Height-40)))
$form.MinimumSize=New-Object System.Drawing.Size(700,500)
$form.AutoScroll=$true;$form.AutoScrollMinSize=New-Object System.Drawing.Size(0,1030)
$form.StartPosition = 'CenterScreen'; $form.AutoScaleMode = 'Dpi'
$font = New-Object System.Drawing.Font('Segoe UI',10); $form.Font = $font
function Label($text,$y) { $x=New-Object System.Windows.Forms.Label; $x.Text=$text;$x.Location=New-Object System.Drawing.Point(22,$y);$x.Size=New-Object System.Drawing.Size(635,30);$form.Controls.Add($x);return $x }
function Field($y) { $x=New-Object System.Windows.Forms.TextBox;$x.Location=New-Object System.Drawing.Point(22,$y);$x.Size=New-Object System.Drawing.Size(635,28);$form.Controls.Add($x);return $x }
$null=Label 'HexThings Edge agent: install, configure, connect, then start' 18
$null=Label 'Server API address (blank installs only; HTTPS for a secure network)' 57
$server=Field 87
$null=Label 'One-time claim code (keep private)' 123
$code=Field 153;$code.UseSystemPasswordChar=$true
$null=Label 'Gateway serial/name from your dashboard claim' 189
$serial=Field 219
if (Test-Path (Join-Path $dir 'setup-connection.json')) { try { $saved=Get-Content (Join-Path $dir 'setup-connection.json') -Raw | ConvertFrom-Json; $server.Text=$saved.server; $serial.Text=$saved.serial } catch {} }
$managed=New-Object System.Windows.Forms.CheckBox;$managed.Text='Allow signed source settings from this server (reloads source polling)';$managed.Location=New-Object System.Drawing.Point(22,294);$managed.Size=New-Object System.Drawing.Size(635,30);$form.Controls.Add($managed)
if (Test-Path $config) { $managed.Checked=[bool](Select-String -Path $config -Pattern '^managed_devices:\s*true\s*$' -Quiet) }
$boot=New-Object System.Windows.Forms.CheckBox;$boot.Text='Start automatically when this PC boots';$boot.Location=New-Object System.Drawing.Point(22,260);$boot.Size=New-Object System.Drawing.Size(630,30);$form.Controls.Add($boot)
$svc=Get-Service HexmonEdge -ErrorAction SilentlyContinue
if ($svc) { $boot.Checked = $svc.StartType -eq 'Automatic' };if (Test-Path "$dir\start-on-boot") { $boot.Checked=$true }
$null=Label 'No automatic discovery or commands. Config is checked before startup.' 330
$null=Label 'Secure connection: one guided action. Approve the fingerprint on the dashboard when asked.' 466
$output=New-Object System.Windows.Forms.TextBox;$output.Multiline=$true;$output.ReadOnly=$true;$output.ScrollBars='Vertical';$output.Location=New-Object System.Drawing.Point(22,813);$output.Size=New-Object System.Drawing.Size(635,160);$form.Controls.Add($output)
$output.Text="Install requires Administrator access. The agent runs as a Windows service. This build is unsigned.`r`nInstall does not prove a sensor is connected. Existing identity/config are retained."
function Run-Action([scriptblock]$Action) { try { $output.Text='Working...';$form.Refresh(); & $Action; } catch { $output.Text="FAILED: $($_.Exception.Message)`r`nNo claim of complete setup. Check the existing service/config before retrying." } }
function Button($text,$x,$y,$width,[scriptblock]$action) { $b=New-Object System.Windows.Forms.Button;$b.Text=$text;$b.Location=New-Object System.Drawing.Point($x,$y);$b.Size=New-Object System.Drawing.Size($width,38);$b.Add_Click($action);$form.Controls.Add($b) }
Button 'Install / upgrade' 22 372 190 { Run-Action {
  if ($code.Text -and (Test-Path "$dir\data\identity.json")) { throw 'This PC already has a saved gateway identity. Leave the claim code blank and use Connect / get config.' }
  if ($code.Text -and -not ($server.Text -and $serial.Text)) { throw 'Provide server, code and serial together, or leave all blank for install-only.' }
  if ($code.Text) { Assert-SecureSetupServer $server.Text }
  $args=@{};if ($code.Text) { if ($server.Text -notmatch '^https?://') { throw 'Server address must start with http:// or https://' };$args.ClaimApi=$server.Text.Trim();$args.ClaimCode=$code.Text.Trim();$args.ClaimSerial=$serial.Text.Trim() }
  $existingService=Get-Service HexmonEdge -ErrorAction SilentlyContinue
  Invoke-SetupInstall $args
  if ($existingService) { $code.Clear();$output.Text='Executable upgrade verified. Existing configuration, identity and startup choice were retained. No pairing or config fetch was requested. Check Health and actual readings separately.';return }
  # Keep a durable local manager. On a new install startup remains Manual until configuration.
  Copy-Item (Join-Path $here 'uninstall-windows.ps1') $dir -Force
  Copy-Item (Join-Path $here 'setup-wizard.ps1') $dir -Force
  if ($env:HEXTHINGS_SETUP_EXE -and (Test-Path $env:HEXTHINGS_SETUP_EXE)) { if ([IO.Path]::GetFullPath($env:HEXTHINGS_SETUP_EXE) -ne [IO.Path]::GetFullPath("$dir\HexThings-Edge-Setup.exe")) { Copy-Item $env:HEXTHINGS_SETUP_EXE "$dir\HexThings-Edge-Setup.exe" -Force }
    $shell=New-Object -ComObject WScript.Shell;$shortcut=$shell.CreateShortcut((Join-Path ([Environment]::GetFolderPath('CommonPrograms')) 'HexThings Edge.lnk'));$shortcut.TargetPath="$dir\HexThings-Edge-Setup.exe";$shortcut.Save() }
  if ($boot.Checked) { Set-Content -Path "$dir\start-on-boot" -Value 'yes' } else { Set-SetupBoot $false }
  $code.Clear();if ($server.Text -and $serial.Text) { Get-SetupConfig $server.Text $serial.Text $boot.Checked $managed.Checked; $output.Text='Installed and server config checked. Press Start, then Health. A running service is not proof of a sensor reading.' } else { $output.Text='Installed only. Enter your server and gateway serial, then Connect / get config. Keep an existing claim code blank. Your identity and config were retained.' }
} }
Button 'Import YAML (advanced)' 22 549 190 { Run-Action {
  if (-not (Test-Path $exe)) { throw 'Install the agent first.' }
  $dialog=New-Object System.Windows.Forms.OpenFileDialog;$dialog.Filter='YAML files (*.yaml;*.yml)|*.yaml;*.yml';if ($dialog.ShowDialog() -ne 'OK') { $output.Text='Import cancelled.';return }
  $candidate=$dialog.FileName
  Import-SetupConfig $candidate $boot.Checked
  $output.Text='Configuration imported and checked. Startup choice applied. Press Start, then check health and first reading in the dashboard.'
} }
Button 'Show local USB ports' 227 549 205 { Run-Action {
  $ports=@(Get-SetupSerialPorts)
  if ($ports.Count -eq 0) { $output.Text='Windows reports no serial ports. Check that the USB adapter is connected and its driver is installed. No ports were opened or probed.' }
  else { $output.Text="Serial ports Windows currently sees: $($ports -join ', ').`r`nThese are not verified meters. Unplug/replug your adapter and compare this list to identify its port, then choose that exact port in the dashboard. No port was opened, probed or automatically selected." }
} }
Button 'Connect / get config' 227 372 205 { Run-Action { Get-SetupConfig $server.Text $serial.Text $boot.Checked $managed.Checked;$output.Text='Server config imported and checked. Press Start, then Health. Confirm your source reading in the dashboard.' } }
Button 'Apply startup choice' 447 372 210 { Run-Action { Set-SetupBoot $boot.Checked;$output.Text='Startup choice saved. This does not start or stop the service now.' } }
Button 'Start' 22 421 110 { Run-Action { Assert-ReadyConfig;Set-SetupBoot $boot.Checked;Start-Service HexmonEdge;(Get-Service HexmonEdge).WaitForStatus('Running',[TimeSpan]::FromSeconds(30));$output.Text='Service running. Check health and first sensor reading; running is not proof of telemetry.' } }
Button 'Stop' 142 421 110 { Run-Action { Stop-Service HexmonEdge;(Get-Service HexmonEdge).WaitForStatus('Stopped',[TimeSpan]::FromSeconds(30));$output.Text='Service stopped. Boot startup setting is unchanged.' } }
Button 'Health' 262 421 110 { Run-Action { $text=& $exe -health -config $config 2>&1;$rc=$LASTEXITCODE;if ($rc -notin @(0,2)) { throw "Not healthy/running (exit $rc): $text" };$output.Text=if ($rc -eq 2) { "Running, but MQTT broker unreachable. Readings may be buffered. $text" } else { "Local health OK. Still verify sensor readings in HexThings. $text" } } }
Button 'Open logs' 382 421 125 { Run-Action { $log="$dir\data\logs\edge-agent.log";if (-not (Test-Path $log)) { throw 'No agent log yet.' };Start-Process notepad.exe -ArgumentList ('"'+$log+'"');$output.Text='Opened the local agent log.' } }
Button 'Uninstall' 517 421 140 { Run-Action { if ([System.Windows.Forms.MessageBox]::Show('Remove the HexThings Edge service and executable? Config and identity will be retained.','Uninstall edge','YesNo','Warning') -ne 'Yes') { $output.Text='Uninstall cancelled.';return }; & (Join-Path $here 'uninstall-windows.ps1');$output.Text='Uninstall script finished. Config/identity retained. This does not remove the separate HexThings server.' } }
Button 'Secure connect' 22 500 200 { Run-Action { $output.Text=Invoke-SecureConnect $server.Text $serial.Text } }
Button 'Use server as time' 237 500 195 { Run-Action { $output.Text=Use-ServerAsTimeSource $server.Text } }
Button 'Send verified connection' 447 500 210 { Run-Action {
 Assert-SecureSetupServer $server.Text
 $output.Text=Invoke-ReportVerifiedConnection $server.Text
} }
Button 'Send USB ports to dashboard' 447 549 210 { Run-Action {
 Assert-SecureSetupServer $server.Text
 if (-not (Test-Path $exe)) { throw 'Install the edge application first.' }
 $text=& $exe -report-serial-ports -setup-server $server.Text.Trim() -identity-dir "$dir\data" 2>&1
 Assert-SetupExit $LASTEXITCODE "Serial inventory report: $text";$output.Text=($text -join "`r`n")
} }
Button 'Request secure pairing' 22 598 190 { Run-Action { $output.Text=Invoke-SetupPairing $server.Text $serial.Text 'request' } }
Button 'Finish secure pairing' 227 598 205 { Run-Action { $output.Text=Invoke-SetupPairing $server.Text $serial.Text 'finish' } }
Button 'Recover pairing' 447 598 210 { Run-Action { $output.Text=Invoke-SetupPairing $server.Text $serial.Text 'recover' } }
Button 'Open device explorer' 22 647 290 { Run-Action {
 $receipt=Invoke-SetupExplorer 'open'
 Start-Process -FilePath ([string]$receipt.url)
 $output.Text='Explorer opened on this PC only, for up to one hour. No service restart or meter read. Choose a connection and Start reading in the browser. Temporary ports are not saved. Close explorer releases them without stopping telemetry.'
} }
Button 'Close device explorer' 327 647 330 { Run-Action {
 $null=Invoke-SetupExplorer 'close'
 $output.Text='Explorer listener and temporary connections closed. Existing source telemetry, configuration, identity and startup choice are unchanged.'
} }
$null=Label 'Interrupted install or upgrade? Review first. Recovery never starts the service.' 696
Button 'Review install' 22 731 190 { Run-Action { $output.Text=Invoke-SetupRecoveryAction 'review' } }
Button 'Resume install only' 227 731 205 { Run-Action { $output.Text=Invoke-SetupRecoveryAction 'resume' } }
Button 'Restore previous executable' 447 731 210 { Run-Action { $output.Text=Invoke-SetupRecoveryAction 'restore' } }
$null=Label 'Local status when running: http://127.0.0.1:8088 (on this PC only)' 985
if ($NoShow) { return }
if ($RenderPreview) {
  $form.Show();$form.Refresh();[System.Windows.Forms.Application]::DoEvents()
  $bitmap=New-Object System.Drawing.Bitmap($form.Width,$form.Height)
  $form.DrawToBitmap($bitmap,(New-Object System.Drawing.Rectangle(0,0,$form.Width,$form.Height)))
  # Preserve top and scrolled-bottom pixels in one artifact on short screens.
  # This verifies hidden controls without pretending the clipped log is visible.
  $form.AutoScrollPosition=New-Object System.Drawing.Point(0,400)
  $form.Refresh();[System.Windows.Forms.Application]::DoEvents()
  $bottom=New-Object System.Drawing.Bitmap($form.Width,$form.Height)
  $form.DrawToBitmap($bottom,(New-Object System.Drawing.Rectangle(0,0,$form.Width,$form.Height)))
  $combined=New-Object System.Drawing.Bitmap($form.Width,($form.Height*2))
  $graphics=[System.Drawing.Graphics]::FromImage($combined)
  $graphics.DrawImageUnscaled($bitmap,0,0);$graphics.DrawImageUnscaled($bottom,0,$form.Height)
  $combined.Save($RenderPreview,[System.Drawing.Imaging.ImageFormat]::Png)
  $graphics.Dispose();$combined.Dispose();$bottom.Dispose();$bitmap.Dispose();$form.Close();return
}
[void]$form.ShowDialog()

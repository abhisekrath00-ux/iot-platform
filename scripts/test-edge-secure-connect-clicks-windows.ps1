# Native WinForms PerformClick contract for the guided secure connection row
# ("Secure connect", "Use server as time"). Disposable runner only: stand-in
# agent executable, stubbed service state and stubbed confirmation. No real
# service, no enrollment, no fingerprint approval, no time-source change, no
# network, no installation. The dashboard approval step is a human action on
# another machine and cannot be exercised here.
$ErrorActionPreference='Stop'
if(-not $env:GITHUB_ACTIONS -or $env:RUNNER_OS -ne 'Windows'){throw 'Disposable Windows Actions runner required'}
$old=$env:ProgramData;$root=Join-Path $env:RUNNER_TEMP ('secure-connect-clicks-'+[guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory $root|Out-Null
$env:ProgramData=$root
try {
 . (Join-Path $PSScriptRoot '../edge/packaging/setup-wizard.ps1') -NoShow
 $here=$root;New-Item -ItemType Directory -Force $dir|Out-Null
 # Stand-in agent: records every call and reproduces the real exit contract
 # (request 0, finish 3 while unapproved, finish 0 once approved).
 @'
$mode=$args[0]
Add-Content (Join-Path $PSScriptRoot 'calls') $mode
if($mode -eq '-request-secure-pairing'){'fingerprint request stored: sha256:7f83b1657ff1fc53b92dc18148a1d65dfa1d4b1b3d3a4d1e8b7f2c5e9a0d6c4b';exit 0}
if($mode -eq '-finish-secure-pairing'){
  $count=0
  if(Test-Path (Join-Path $PSScriptRoot 'finishes')){$count=[int](Get-Content (Join-Path $PSScriptRoot 'finishes'))}
  $count++;Set-Content (Join-Path $PSScriptRoot 'finishes') $count
  if($count -lt 2){'stored, waiting for dashboard approval';exit 3}
  'paired: identity saved';exit 0
}
'exit-unexpected';exit 9
'@ |Set-Content (Join-Path $dir 'fake-agent.ps1')
 $exe=Join-Path $dir 'fake-agent.ps1'
 $script:serviceStatus='Stopped'
 function Get-Service { param([string]$Name,[string]$ErrorAction) if($script:serviceStatus -eq 'absent'){return $null};[pscustomobject]@{Status=$script:serviceStatus;StartType='Manual'} }
 $script:confirm=$false;$script:confirmTitle='';$script:confirmText=''
 function Confirm-SetupRecovery([string]$Title,[string]$Message){$script:confirmTitle=$Title;$script:confirmText=$Message;return $script:confirm}
 function Refuses([scriptblock]$Work){try{& $Work|Out-Null;return $false}catch{return $true}}
 function Click([string]$Label){$button=@($form.Controls|Where-Object {$_.Text -eq $Label -and $_ -is [System.Windows.Forms.Button]});if($button.Count -ne 1){throw "Expected exactly one button labelled '$Label'"};$form.ScrollControlIntoView($button[0]);$button[0].PerformClick();[System.Windows.Forms.Application]::DoEvents()}
 function Check-NoOverlap {
  $controls=@($form.Controls)
  for($i=0;$i -lt $controls.Count;$i++){
   for($j=$i+1;$j -lt $controls.Count;$j++){
    $a=$controls[$i].Bounds;$b=$controls[$j].Bounds
    $wide=[Math]::Min($a.Right,$b.Right)-[Math]::Max($a.Left,$b.Left)
    $high=[Math]::Min($a.Bottom,$b.Bottom)-[Math]::Max($a.Top,$b.Top)
    if($wide -gt 0 -and $high -gt 0){throw ("Actual controls overlap: '{0}' and '{1}'" -f $controls[$i].Text,$controls[$j].Text)}
   }
  }
 }
 $frames=New-Object System.Collections.ArrayList
 function Capture {
  $form.ScrollControlIntoView($secure);$form.Refresh();[System.Windows.Forms.Application]::DoEvents()
  $bitmap=New-Object System.Drawing.Bitmap($form.Width,$form.Height)
  $form.DrawToBitmap($bitmap,(New-Object System.Drawing.Rectangle(0,0,$form.Width,$form.Height)))
  [void]$frames.Add($bitmap)
 }
 $script:snapshots=New-Object System.Collections.ArrayList
 $script:timer=New-Object System.Windows.Forms.Timer
 $script:timer.Interval=200
 $script:timer.Add_Tick({[void]$script:snapshots.Add([string]$script:output.Text)})
 $script:timer.Start()
 $form.Show();[System.Windows.Forms.Application]::DoEvents()
 Check-NoOverlap
 # 1. The real buttons are present and reachable by their own labels.
 if(@($form.Controls|Where-Object {$_.Text -eq 'Secure connect'}).Count -ne 1){throw 'Secure connect button missing'}
 if(@($form.Controls|Where-Object {$_.Text -eq 'Use server as time'}).Count -ne 1){throw 'Use server as time button missing'}
 $secure=@($form.Controls|Where-Object {$_.Text -eq 'Secure connect'})[0]
 Capture
 # 2. No gateway serial: refused before the agent is called.
 $server.Text='https://hex.local';$serial.Text=''
 Click 'Secure connect'
 if($output.Text -notmatch 'Enter the saved gateway serial'){throw 'Missing serial was not refused: '+$output.Text}
 if(Test-Path (Join-Path $dir 'calls')){throw 'Agent was called without a serial'}
 Capture
 # 3. Plain HTTP to a network address: refused before the agent is called.
 $server.Text='http://192.168.1.20:8000';$serial.Text='GW-1'
 Click 'Secure connect'
 if($output.Text -notmatch 'Use HTTPS'){throw 'Plain HTTP to a network address was not refused: '+$output.Text}
 if(Test-Path (Join-Path $dir 'calls')){throw 'Agent was called over refused transport'}
 Capture
 # 4. Running service: refused before the agent is called.
 $server.Text='https://hex.local';$script:serviceStatus='Running'
 Click 'Secure connect'
 if($output.Text -notmatch 'Stop the service'){throw 'Running service was not refused: '+$output.Text}
 if(Test-Path (Join-Path $dir 'calls')){throw 'Agent was called with the service running'}
 Capture
 # 5. Real guided run: request, then exit 3 keeps waiting, then approval finishes.
 $script:serviceStatus='Stopped'
 Click 'Secure connect'
 if($output.Text -notmatch 'paired: identity saved'){throw 'Guided secure connect did not finish: '+$output.Text}
 $calls=@(Get-Content (Join-Path $dir 'calls'))
 if(($calls -join ',') -ne '-request-secure-pairing,-finish-secure-pairing,-finish-secure-pairing'){throw 'Unexpected agent call sequence: '+($calls -join ',')}
 if([int](Get-Content (Join-Path $dir 'finishes')) -ne 2){throw 'Exit 3 was not treated as waiting'}
 if(@($script:snapshots|Where-Object {$_ -match 'Waiting for the administrator'}).Count -lt 1){throw 'The waiting-for-approval text was never shown while waiting'}
 Capture
 # 6. Time source: the commands are shown and nothing runs when it is cancelled.
 $script:confirm=$false
 Click 'Use server as time'
 if($output.Text -notmatch 'Cancelled\. The time source was not changed'){throw 'Cancel did not stop the time change: '+$output.Text}
 if($script:confirmTitle -ne 'Use server as time source'){throw 'Confirmation title changed: '+$script:confirmTitle}
 if($script:confirmText -notmatch 'w32tm /config /manualpeerlist:"hex\.local"' -or $script:confirmText -notmatch 'net stop w32time'){throw 'The exact w32tm commands were not shown first'}
 Capture
 $shown=Get-TimeSourceCommands 'https://hex.local'
 if(@($shown).Count -ne 4 -or $shown[0] -notmatch 'manualpeerlist:"hex\.local"' -or $shown[3] -notmatch 'w32tm /resync'){throw 'Generated time source commands changed'}
 if((Refuses { Get-TimeSourceCommands 'https://hex.local/path' }) -ne $true){throw 'A server address with a path was accepted as a time source'}
 $combined=New-Object System.Drawing.Bitmap($form.Width,($form.Height*$frames.Count));$graphics=[System.Drawing.Graphics]::FromImage($combined)
 for($i=0;$i -lt $frames.Count;$i++){$graphics.DrawImageUnscaled($frames[$i],0,($i*$form.Height))}
 $combined.Save((Join-Path $env:RUNNER_TEMP 'hexthings-edge-setup-secure.png'),[System.Drawing.Imaging.ImageFormat]::Png)
 $graphics.Dispose();$combined.Dispose();foreach($frame in $frames){$frame.Dispose()}
 Write-Host 'PASS actual WinForms PerformClick secure-connection row: unique reachable buttons, refused serial/transport/running-service before any agent call, real request -> exit 3 wait -> approval finish sequence, waiting text shown, w32tm commands shown before a cancelled change. Stand-in agent, stubbed service and confirmation; no real enrollment, dashboard approval, time-source change, service or installation in this test.'
}finally{if($script:timer){$script:timer.Stop();$script:timer.Dispose()};if($form){$form.Close();$form.Dispose()};$env:ProgramData=$old;Remove-Item $root -Recurse -Force}
$global:LASTEXITCODE=0

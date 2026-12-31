# The app and the installer at both integrity levels, and the pages.
$ErrorActionPreference = 'Stop'
$setup = (Get-Item build/windows-amd64/tapescript-setup-*.exe).FullName
$dir = "$env:LOCALAPPDATA\Programs\TrialTapescript"
$shots = "$env:RUNNER_TEMP\shots"; [void](New-Item -ItemType Directory -Force $shots)
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
function Shot($name) {
  $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
  $bmp.Save("$shots\$name.png"); $g.Dispose(); $bmp.Dispose()
}
# Runs a command line at medium integrity, and waits for it to end.
$n = 0
function Medium($line, [switch]$NoWait) {
  $script:n++
  $bat = "$env:LOCALAPPDATA\trial$script:n.bat"; $out = "$env:LOCALAPPDATA\trial$script:n.txt"
  Remove-Item $out -ErrorAction Ignore
  "@echo off`r`n$line`r`necho %errorlevel%> `"$out`"" | Set-Content -Encoding ascii $bat
  $said = runas /machine:amd64 /trustlevel:0x20000 "cmd /c $bat" 2>&1; if ($LASTEXITCODE) { throw "runas: $said" }
  if ($NoWait) { return $out }
  foreach ($i in 1..240) { if ((Test-Path $out) -and (Get-Content $out)) { return [int](Get-Content $out) }; Start-Sleep -Milliseconds 250 }
  Shot "stuck$script:n"; throw "no end: $line"
}
function App { Get-Process Tapescript -ErrorAction Ignore }
function Wait-App { foreach ($i in 1..60) { if (App) { Start-Sleep 3; return }; Start-Sleep -Milliseconds 500 }; throw 'the app did not start' }
function Stop-All { App | Stop-Process -Force; Start-Sleep 1 }
function Expect($what, $got, $want) { if ($got -ne $want) { Shot 'failed'; throw "${what}: $got, not $want" }; "ok   ${what}: $got" }

Expect 'medium install' (Medium "`"$setup`" /S /D=$dir") 0
$exe = "$dir\Tapescript.exe"

'-- app medium, in the tray'
[void](Medium "start `"`" `"$exe`" --mygo-opened-at-login" -NoWait); Wait-App
$t = [Diagnostics.Stopwatch]::StartNew()
Expect 'install over it' (Medium "`"$setup`" /S /D=$dir") 0
"     $($t.Elapsed.TotalSeconds) s"
Expect 'app runs' ([bool](App)) $false

'-- app elevated'
$app = Start-Process $exe -ArgumentList '--mygo-opened-at-login' -PassThru; [void]$app.Handle; Wait-App
Expect 'silent install' (Medium "`"$setup`" /S /D=$dir") 2
Expect 'app exited' $app.HasExited $false
Expect 'silent uninstall' (Medium "`"$dir\Uninstall.exe`" /S _?=$dir") 2
Expect 'app exited' $app.HasExited $false
Expect 'exe is there' (Test-Path $exe) $true

'-- the pages, app elevated'
$out = Medium "`"$setup`" /D=$dir" -NoWait
Start-Sleep 5; Shot 'page1'
$shell = New-Object -ComObject WScript.Shell
foreach ($i in 2..5) {
  $w = Get-Process | Where-Object { $_.Name -like 'tapescript-setup*' -and $_.MainWindowHandle -ne 0 }
  if ($w) { [void]$shell.AppActivate($w.Id) }
  [System.Windows.Forms.SendKeys]::SendWait('{ENTER}')
  Start-Sleep 3; Shot "page$i"
  if ($i -eq 3) { 'app still runs after the prompt: ' + [bool](App) }
}
Get-Process | Where-Object MainWindowTitle | Format-Table Name, Id, MainWindowTitle | Out-String
Stop-All
$w = Get-Process | Where-Object { $_.Name -like 'tapescript-setup*' -and $_.MainWindowHandle -ne 0 }
if ($w) { [void]$shell.AppActivate($w.Id); [System.Windows.Forms.SendKeys]::SendWait('{ENTER}'); Start-Sleep 12 }
Shot 'after-retry'

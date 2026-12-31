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
Add-Type @"
using System; using System.ComponentModel; using System.Runtime.InteropServices;
public static class Low {
  [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)] struct SI { public int cb; public string r, desktop, title; public int x,y,xs,ys,xc,yc,fill,flags; public short show, r2; public IntPtr r3, i, o, e; }
  [StructLayout(LayoutKind.Sequential)] struct PI { public IntPtr p, t; public int pid, tid; }
  [StructLayout(LayoutKind.Sequential)] struct TML { public IntPtr sid; public int attr; }
  [DllImport("kernel32")] static extern IntPtr GetCurrentProcess();
  [DllImport("advapi32", SetLastError=true)] static extern bool OpenProcessToken(IntPtr p, uint a, out IntPtr t);
  [DllImport("advapi32", SetLastError=true)] static extern bool CreateRestrictedToken(IntPtr t, uint f, uint a, IntPtr x, uint b, IntPtr y, uint c, IntPtr z, out IntPtr n);
  [DllImport("advapi32", SetLastError=true, CharSet=CharSet.Unicode)] static extern bool ConvertStringSidToSid(string s, out IntPtr sid);
  [DllImport("advapi32", SetLastError=true)] static extern bool SetTokenInformation(IntPtr t, int c, ref TML v, int len);
  [DllImport("advapi32", SetLastError=true, CharSet=CharSet.Unicode)] static extern bool CreateProcessWithTokenW(IntPtr t, int f, string app, System.Text.StringBuilder cmd, int cf, IntPtr env, string dir, ref SI si, out PI pi);
  [DllImport("kernel32")] public static extern uint WaitForSingleObject(IntPtr h, uint ms);
  [DllImport("kernel32")] public static extern bool GetExitCodeProcess(IntPtr h, out int code);
  static void Ok(bool b) { if (!b) throw new Win32Exception(); }
  public static IntPtr Start(string line) {
    IntPtr t, n, sid; Ok(OpenProcessToken(GetCurrentProcess(), 0xF01FF, out t));
    Ok(CreateRestrictedToken(t, 1, 0, IntPtr.Zero, 0, IntPtr.Zero, 0, IntPtr.Zero, out n)); // DISABLE_MAX_PRIVILEGE: no SeDebugPrivilege
    Ok(ConvertStringSidToSid("S-1-16-8192", out sid));
    var l = new TML { sid = sid, attr = 0x20 }; Ok(SetTokenInformation(n, 25, ref l, Marshal.SizeOf(l) + 12));
    var si = new SI { desktop = "winsta0\\default" }; si.cb = Marshal.SizeOf(si); PI pi;
    Ok(CreateProcessWithTokenW(n, 0, null, new System.Text.StringBuilder(line), 0, IntPtr.Zero, "C:\\", ref si, out pi));
    return pi.p;
  }
}
"@
# Runs a command line at medium integrity, and waits for it to end.
function Medium($line, [switch]$NoWait) {
  $h = [Low]::Start($line)
  if ($NoWait) { return }
  if ([Low]::WaitForSingleObject($h, 60000) -ne 0) { Shot 'stuck'; throw "no end: $line" }
  $code = 0; [void][Low]::GetExitCodeProcess($h, [ref]$code); $code
}
function App { Get-Process Tapescript -ErrorAction Ignore }
function Wait-App { foreach ($i in 1..60) { if (App) { Start-Sleep 3; return }; Start-Sleep -Milliseconds 500 }; throw 'the app did not start' }
function Stop-All { App | Stop-Process -Force; Start-Sleep 1 }
function Expect($what, $got, $want) { if ($got -ne $want) { Shot 'failed'; throw "${what}: $got, not $want" }; "ok   ${what}: $got" }

Medium 'cmd /c whoami /all > %LOCALAPPDATA%\who.txt' | Out-Null; Get-Content $env:LOCALAPPDATA\who.txt | Select-String 'Label|Administrators|Se.*Privilege'
Expect 'medium install' (Medium "`"$setup`" /S /D=$dir") 0
$exe = "$dir\Tapescript.exe"

'-- app medium, in the tray'
Medium "`"$exe`" --mygo-opened-at-login" -NoWait; Wait-App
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
Medium "`"$setup`" /D=$dir" -NoWait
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

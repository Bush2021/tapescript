# Opens targets of each kind with the given build of the shell probe.
param([string]$exe)
$tmp = $env:TEMP
$log = Join-Path $tmp 'hang.log'
New-Item -ItemType Directory -Force "$tmp\folder" | Out-Null
Set-Content "$tmp\a.probeunknown" x
Set-Content "$tmp\a.probehang" x
Set-Content "$tmp\a.txt" x
$dll = (Resolve-Path hang.dll).Path
$clsid = '{6B1B3C52-0C5D-4E0B-9C64-6A1D3F0E7A11}'
function Hang($on) {
  $k = "HKLM\Software\Classes\CLSID\$clsid"
  if ($on) {
    reg add "$k\InprocServer32" /f /ve /d $dll | Out-Null
    reg add "$k\InprocServer32" /f /v ThreadingModel /d Apartment | Out-Null
    reg add "HKLM\Software\Classes\Directory\shellex\ContextMenuHandlers\Probe" /f /ve /d $clsid | Out-Null
    reg add "HKLM\Software\Classes\.probehang" /f /ve /d ProbeHang | Out-Null
    reg add "HKLM\Software\Classes\ProbeHang\shell\open\command" /f /ve /d "notepad.exe %1" | Out-Null
    reg add "HKLM\Software\Classes\ProbeHang\shell\open\command" /f /v DelegateExecute /d $clsid | Out-Null
  } else {
    reg delete $k /f | Out-Null
    reg delete "HKLM\Software\Classes\Directory\shellex\ContextMenuHandlers\Probe" /f | Out-Null
  }
}
function Try-Open($name, $mode, $kind, $target) {
  Remove-Item $log -ErrorAction SilentlyContinue
  & $exe $name $mode $kind $target | Out-Host
  if (Test-Path $log) { Get-Content $log | ForEach-Object { "  extension $_" } | Out-Host }
  Get-Process OpenWith, notepad, dllhost -ErrorAction SilentlyContinue | Stop-Process -Force
}
Try-Open 'text file' goroutine path "$tmp\a.txt"
Try-Open 'folder' goroutine path "$tmp\folder"
Try-Open 'missing file' goroutine path "$tmp\missing.txt"
Try-Open 'file no program opens' goroutine path "$tmp\a.probeunknown"
Try-Open 'link no program opens' goroutine external 'probe-unknown:hello'
Try-Open 'unreachable share' goroutine path '\\198.51.100.7\share\report.txt'
Try-Open 'unreachable share' handler path '\\198.51.100.8\share\report.txt'
Hang $true
Try-Open 'folder with a waiting extension' goroutine path "$tmp\folder"
Try-Open 'file whose handler waits' goroutine path "$tmp\a.probehang"
Try-Open 'file whose handler waits' handler path "$tmp\a.probehang"
Hang $false
exit 0

# deej resource benchmark. Runs one deej exe as a portable copy with your installed config,
# measures 4 phases, prints a result block. The installed deej must be stopped first (COM port).
# usage: powershell -ExecutionPolicy Bypass -File bench.ps1 -Exe <path to deej.exe> -Label <name> [-TraySeconds 300] [-NoBoard]
param([string]$Exe, [string]$Label, [int]$TraySeconds = 300, [int]$PhaseSeconds = 60, [switch]$NoBoard)
$ErrorActionPreference = 'Stop'

Add-Type @"
using System; using System.Runtime.InteropServices; using System.Text;
public class BW { public delegate bool EP(IntPtr h, IntPtr l);
[DllImport("user32.dll")] static extern bool EnumWindows(EP f, IntPtr l);
[DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint p);
[DllImport("user32.dll")] static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
[DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c);
[DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
public static IntPtr Find(uint pid, string title){ IntPtr r=IntPtr.Zero; EnumWindows((h,l)=>{uint p; GetWindowThreadProcessId(h,out p); if(p==pid){var t=new StringBuilder(200);GetWindowText(h,t,200); if(t.ToString()==title){r=h;return false;}} return true;},IntPtr.Zero); return r;}}
"@

$dir = Join-Path $env:TEMP "deej-bench-$Label"
if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
New-Item -ItemType Directory $dir | Out-Null
Copy-Item $Exe "$dir\deej.exe"
Copy-Item "$env:APPDATA\deej\config.yaml" "$dir\config.yaml"
# -NoBoard: measure no board mode (2.0): no port search, keyboard sliders
if ($NoBoard) { Add-Content "$dir\config.yaml" "`nno_board: true" }
# same app choices so automations behave the same
if (Test-Path "$env:APPDATA\deej\logs\app_choices.json") { New-Item -ItemType Directory "$dir\logs" | Out-Null; Copy-Item "$env:APPDATA\deej\logs\app_choices.json" "$dir\logs\" }

# own WebView2 data folder (os.UserCacheDir): with the shared one, the settings page runs in the
# installed deej's browser processes and this script does not see them
New-Item -ItemType Directory "$dir\local" | Out-Null
$env:LOCALAPPDATA = "$dir\local"

function Tree($rootId) {
  $all = Get-CimInstance Win32_Process
  $ids = @($rootId); $grew = $true
  while ($grew) { $grew = $false; foreach ($p in $all) { if ($ids -contains $p.ParentProcessId -and -not ($ids -contains $p.ProcessId)) { $ids += $p.ProcessId; $grew = $true } } }
  return $ids
}
function Snap($rootId) {
  $ids = Tree $rootId
  $procs = Get-Process -Id $ids -ErrorAction SilentlyContinue
  $main = $procs | Where-Object Id -eq $rootId
  [pscustomobject]@{
    T = Get-Date; Ids = $ids; Count = $procs.Count
    MainCpu = $main.CPU; TreeCpu = ($procs | Measure-Object CPU -Sum).Sum
    MainPriv = $main.PrivateMemorySize64 / 1MB; MainWS = $main.WorkingSet64 / 1MB
    TreePriv = ($procs | Measure-Object PrivateMemorySize64 -Sum).Sum / 1MB
    TreeWS = ($procs | Measure-Object WorkingSet64 -Sum).Sum / 1MB
    Handles = $main.HandleCount; Threads = $main.Threads.Count
  }
}
function Report($name, $a, $b) {
  $secs = ($b.T - $a.T).TotalSeconds
  "{0,-18} procs={1,2} mainCPU={2,6:N2}% treeCPU={3,6:N2}% mainPriv={4,6:N1}MB mainWS={5,6:N1}MB treePriv={6,7:N1}MB treeWS={7,7:N1}MB handles={8}->{9} ({10:+0;-0}/min) threads={11}" -f `
    $name, $b.Count, (100 * ($b.MainCpu - $a.MainCpu) / $secs), (100 * ($b.TreeCpu - $a.TreeCpu) / $secs), $b.MainPriv, $b.MainWS, $b.TreePriv, $b.TreeWS, $a.Handles, $b.Handles, (60 * ($b.Handles - $a.Handles) / $secs), $b.Threads
}

# phase 1: tray only (like a normal day)
$p = Start-Process "$dir\deej.exe" -ArgumentList '--autostart' -WorkingDirectory $dir -PassThru
Start-Sleep 30
$a = Snap $p.Id; Start-Sleep $TraySeconds; $b = Snap $p.Id
"=== $Label ($Exe)"
Report "tray-only" $a $b

# phase 2: settings window open and visible
Start-Process "$dir\deej.exe" -ArgumentList '--settings' -WorkingDirectory $dir | Out-Null
Start-Sleep 15
$a = Snap $p.Id; Start-Sleep $PhaseSeconds; $b = Snap $p.Id
Report "settings-open" $a $b

# phase 3: settings window minimized
$h = [BW]::Find([uint32]$p.Id, 'deej settings')
if ($h -eq [IntPtr]::Zero) { "settings window not found" } else {
  [BW]::ShowWindow($h, 6) | Out-Null   # SW_MINIMIZE
  Start-Sleep 5
  $a = Snap $p.Id; Start-Sleep $PhaseSeconds; $b = Snap $p.Id
  Report "settings-minimized" $a $b

  # phase 4: settings closed again
  [BW]::ShowWindow($h, 9) | Out-Null; [BW]::PostMessage($h, 0x10, [IntPtr]::Zero, [IntPtr]::Zero) | Out-Null   # restore, WM_CLOSE
  Start-Sleep 15
  $a = Snap $p.Id; Start-Sleep $PhaseSeconds; $b = Snap $p.Id
  Report "settings-closed" $a $b
}

$logLines = (Get-Content "$dir\logs\deej-latest-run.log" | Measure-Object -Line).Lines
"log lines written: $logLines"
$left = Tree $p.Id
Stop-Process -Id $left -Force -ErrorAction SilentlyContinue

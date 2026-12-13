param([string]$Out = "$env:TEMP\kitsune-shot.png", [int]$Width = 1440, [int]$Height = 900, [string[]]$Click = @(), [switch]$ListButtons)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class W {
  [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr a, int x, int y, int cx, int cy, uint f);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
}
"@
$profile = Join-Path ([IO.Path]::GetTempPath()) ('kitsunehw-shot-' + [guid]::NewGuid())
$prevProfile = $env:WEBVIEW2_USER_DATA_FOLDER
$prevDemo = $env:KITSUNE_DEMO
try {
  $env:WEBVIEW2_USER_DATA_FOLDER = $profile
  $env:KITSUNE_DEMO = '1'
  $p = Start-Process "$PSScriptRoot\..\bin\KitsuneHW.exe" -PassThru
  $deadline = (Get-Date).AddSeconds(25)
  do { Start-Sleep -Milliseconds 300; $p.Refresh() } until ($p.MainWindowHandle -ne 0 -or (Get-Date) -gt $deadline)
  if ($p.MainWindowHandle -eq 0) { throw 'no window' }
  [void][W]::SetWindowPos($p.MainWindowHandle, [IntPtr]::new(-1), 40, 40, $Width, $Height, 0x0040)
  [void][W]::SetForegroundWindow($p.MainWindowHandle)
  Start-Sleep -Seconds 5

  Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
  $A = [System.Windows.Automation.AutomationElement]
  $scope = [System.Windows.Automation.TreeScope]::Descendants
  $root = $A::FromHandle($p.MainWindowHandle)
  if ($ListButtons) {
    $cond = [System.Windows.Automation.PropertyCondition]::new($A::ControlTypeProperty, [System.Windows.Automation.ControlType]::Button)
    foreach ($b in $root.FindAll($scope, $cond)) { Write-Output ("[{0}]" -f $b.Current.Name) }
    return
  }
  foreach ($name in $Click) {
    $cond = [System.Windows.Automation.AndCondition]::new(
      [System.Windows.Automation.PropertyCondition]::new($A::NameProperty, $name),
      [System.Windows.Automation.PropertyCondition]::new($A::ControlTypeProperty, [System.Windows.Automation.ControlType]::Button))
    $btn = $root.FindFirst($scope, $cond)
    if (!$btn) { throw "button '$name' not found" }
    $btn.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
    Start-Sleep -Milliseconds 1200
  }
  Start-Sleep -Seconds 2
  $bmp = New-Object System.Drawing.Bitmap($Width, $Height)
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.CopyFromScreen(40, 40, 0, 0, $bmp.Size)
  $bmp.Save($Out, [System.Drawing.Imaging.ImageFormat]::Png)
  $g.Dispose(); $bmp.Dispose()
  Write-Output $Out
} finally {
  if ($p -and !$p.HasExited) { [void]$p.CloseMainWindow(); if (!$p.WaitForExit(3000)) { $p.Kill() } }
  $env:KITSUNE_DEMO = $prevDemo
  $env:WEBVIEW2_USER_DATA_FOLDER = $prevProfile
  if (Test-Path $profile) { Remove-Item -LiteralPath $profile -Recurse -Force -ErrorAction SilentlyContinue }
}

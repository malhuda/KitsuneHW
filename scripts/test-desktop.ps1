param([string]$Executable = "$PSScriptRoot\..\bin\KitsuneHW.exe")
# Exercise the packaged WebView, not a browser page with stubbed Go bindings.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
$A = [System.Windows.Automation.AutomationElement]
$scope = [System.Windows.Automation.TreeScope]::Descendants
$profile = Join-Path ([IO.Path]::GetTempPath()) ('kitsunehw-smoke-' + [guid]::NewGuid())
$previousProfile = $env:WEBVIEW2_USER_DATA_FOLDER
$previousDemo = $env:KITSUNE_DEMO
function Find-Button($root,[string]$name) {
  $filter = [System.Windows.Automation.AndCondition]::new(
    [System.Windows.Automation.PropertyCondition]::new($A::NameProperty,$name),
    [System.Windows.Automation.PropertyCondition]::new($A::ControlTypeProperty,[System.Windows.Automation.ControlType]::Button))
  $root.FindFirst($scope,$filter)
}
try {
  $env:WEBVIEW2_USER_DATA_FOLDER = $profile
  $env:KITSUNE_DEMO = '1'
  $p = Start-Process $Executable -PassThru
  $deadline = (Get-Date).AddSeconds(30)
  do {
    Start-Sleep -Milliseconds 250
    $p.Refresh()
    if ($p.HasExited) { throw 'Desktop process exited before first render' }
    if ($p.MainWindowHandle -ne 0) {
      $root = $A::FromHandle($p.MainWindowHandle)
      foreach ($name in 'Settings','Pengaturan','設定') {
        $button = Find-Button $root $name
        if ($button) { break }
      }
    }
  } until ($button -or (Get-Date) -gt $deadline)
  if (!$button) { throw 'Rendered Settings button not found' }
  $button.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
  Write-Output 'Packaged WebView rendered; Settings button invoked.'
} finally {
  if ($p -and !$p.HasExited) { [void]$p.CloseMainWindow(); if (!$p.WaitForExit(3000)) { $p.Kill() } }
  $env:KITSUNE_DEMO = $previousDemo
  $env:WEBVIEW2_USER_DATA_FOLDER = $previousProfile
  if (Test-Path $profile) { Remove-Item -LiteralPath $profile -Recurse -Force -ErrorAction SilentlyContinue }
}

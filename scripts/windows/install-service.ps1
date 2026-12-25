param(
  [Parameter(Mandatory = $true)][string]$RuntimeDir,
  [Parameter(Mandatory = $true)][string]$DataDir,
  [string]$Http = '127.0.0.1:8090'
)

$ErrorActionPreference = 'Stop'
$principal = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
  throw '请在管理员 PowerShell 中运行此脚本。'
}
$runtime = (Resolve-Path -LiteralPath $RuntimeDir).Path
$data = (Resolve-Path -LiteralPath $DataDir).Path
$exe = Join-Path $runtime 'opsnote.exe'
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) { throw "程序不存在：$exe" }
if (Test-Path -LiteralPath (Join-Path $data '.opsnote-security.json')) {
  $capability = & $exe security-info 2>$null
  if ($LASTEXITCODE -ne 0) { throw '数据已启用安全加密，旧程序不能安装为服务。请使用源码后端，或明确重新打包包含加密功能的程序。' }
  try { $encryptionVersion = ($capability | ConvertFrom-Json).encryptionVersion } catch { throw '无法确认运行程序的加密兼容版本。' }
  if ($encryptionVersion -lt 1) { throw '运行程序不支持当前数据加密格式。' }
}
if (Get-Service -Name certimate -ErrorAction SilentlyContinue) { throw 'certimate 服务已存在，请先核对其运行路径。' }

$listeners = Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object LocalPort -eq ([int]($Http.Split(':')[-1]))
foreach ($listener in $listeners) {
  $process = Get-CimInstance Win32_Process -Filter "ProcessId=$($listener.OwningProcess)"
  if ($process.ExecutablePath -ne $exe) { throw '监听端口被其他程序占用。' }
  $running = Get-Process -Id $listener.OwningProcess
  Stop-Process -Id $listener.OwningProcess
  if (-not $running.WaitForExit(10000)) { throw '原进程未退出，请检查后重试。' }
}
& $exe --dir $data winsc install --dir $data --http $Http
if ($LASTEXITCODE -ne 0 -or -not (Get-Service certimate -ErrorAction SilentlyContinue)) { throw '服务安装失败。' }
& sc.exe failure certimate reset= 86400 actions= restart/5000/restart/5000/restart/5000
if ($LASTEXITCODE -ne 0) { throw '无法配置服务恢复策略。' }
$startupKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$startup = [Microsoft.Win32.Registry]::GetValue('HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Run', 'OpsNote', $null)
if ($startup -and $startup.Contains($runtime)) { Remove-ItemProperty -LiteralPath $startupKey -Name OpsNote }
Get-Service certimate

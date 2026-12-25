param(
  [Parameter(Mandatory = $true)][string]$RuntimeDir,
  [Parameter(Mandatory = $true)][string]$DataDir,
  [string]$Http = '127.0.0.1:8090'
)

$ErrorActionPreference = 'Stop'
$runtime = (Resolve-Path -LiteralPath $RuntimeDir).Path
$data = (Resolve-Path -LiteralPath $DataDir).Path
$exe = Join-Path $runtime 'opsnote.exe'
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) { throw "程序不存在：$exe" }
if (Test-Path -LiteralPath (Join-Path $data '.opsnote-security.json')) {
  $capability = & $exe security-info 2>$null
  if ($LASTEXITCODE -ne 0) { throw '数据已启用安全加密，旧程序不能启动。请使用源码后端，或明确重新打包包含加密功能的程序。' }
  try { $encryptionVersion = ($capability | ConvertFrom-Json).encryptionVersion } catch { throw '无法确认运行程序的加密兼容版本。' }
  if ($encryptionVersion -lt 1) { throw '运行程序不支持当前数据加密格式。' }
}
$port = [int]($Http.Split(':')[-1])
$listeners = @(Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object LocalPort -eq $port)
if ($listeners.Count) {
  foreach ($listener in $listeners) {
    $process = Get-CimInstance Win32_Process -Filter "ProcessId=$($listener.OwningProcess)"
    if ($process.ExecutablePath -ne $exe) { throw '监听端口被其他程序占用。' }
  }
  return
}
$logs = Join-Path $runtime 'logs'
New-Item -ItemType Directory -Path $logs -Force | Out-Null
$process = Start-Process -FilePath $exe -ArgumentList @('serve', '--dir', "`"$data`"", '--http', $Http) -WorkingDirectory $runtime -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $logs 'stdout.log') -RedirectStandardError (Join-Path $logs 'stderr.log')
for ($attempt = 0; $attempt -lt 30; $attempt++) {
  if ($process.HasExited) { throw "启动失败，请检查 $logs\stderr.log" }
  try {
    $null = Invoke-RestMethod "http://$Http/api/health" -TimeoutSec 2
    $process.Id | Set-Content -LiteralPath (Join-Path $runtime 'opsnote.pid')
    return
  } catch { Start-Sleep -Milliseconds 300 }
}
throw "启动超时，请检查 $logs\stderr.log"

param(
  [string]$ProjectRoot = (Join-Path $PSScriptRoot '../..'),
  [string]$LogDir = 'G:/DevTools/services/opsnote/dev-ui',
  [int]$Port = 5173
)

$ErrorActionPreference = 'Stop'
$project = (Resolve-Path -LiteralPath $ProjectRoot).Path
$ui = Join-Path $project 'ui'
$vite = Join-Path $ui 'node_modules/vite/bin/vite.js'
if (-not (Test-Path -LiteralPath $vite -PathType Leaf)) { throw '缺少前端依赖，请先在 ui 目录安装依赖。' }
$nodeCommand = Get-Command node -ErrorAction SilentlyContinue
$node = if ($nodeCommand) { $nodeCommand.Source } else { 'G:/DevTools/runtimes/nodejs/node-v24.22.2-win-x64/node.exe' }
if (-not (Test-Path -LiteralPath $node -PathType Leaf)) { throw '未找到 Node.js，请先配置开发环境。' }
$nodeMajor = [int]((& $node --version) -replace '^v(\d+).*$', '$1')
if ($nodeMajor -lt 24) { throw '前端开发需要 Node.js 24 或更高版本。' }
$null = Invoke-RestMethod 'http://127.0.0.1:8090/api/health' -TimeoutSec 5

$listeners = @(Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue)
if ($listeners.Count) {
  foreach ($listener in $listeners) {
    $owner = Get-CimInstance Win32_Process -Filter "ProcessId=$($listener.OwningProcess)"
    if ($owner.ExecutablePath -ne $node -or -not $owner.CommandLine.Contains($vite)) {
      throw "端口 $Port 已被其他程序占用。"
    }
  }
  Write-Output "源码开发页面：http://127.0.0.1:$Port"
  return
}

New-Item -ItemType Directory -Path $LogDir -Force | Out-Null
$logs = (Resolve-Path -LiteralPath $LogDir).Path
$process = Start-Process -FilePath $node -ArgumentList @("`"$vite`"", '--host', '127.0.0.1', '--port', "$Port", '--strictPort') -WorkingDirectory $ui -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $logs 'stdout.log') -RedirectStandardError (Join-Path $logs 'stderr.log')
$process.Id | Set-Content -LiteralPath (Join-Path $logs 'vite.pid')
for ($attempt = 0; $attempt -lt 60; $attempt++) {
  if ($process.HasExited) { throw "开发服务启动失败，请检查 $logs/stderr.log" }
  try {
    $null = Invoke-WebRequest "http://127.0.0.1:$Port/@vite/client" -TimeoutSec 2
    Write-Output "源码开发页面：http://127.0.0.1:$Port"
    Write-Output '前端修改自动热更新；后端接口使用 127.0.0.1:8090。'
    return
  } catch { Start-Sleep -Milliseconds 300 }
}
throw "开发服务启动超时，请检查 $logs/stderr.log"

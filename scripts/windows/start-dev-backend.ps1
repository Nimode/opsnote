param(
  [string]$ProjectRoot = (Join-Path $PSScriptRoot '../..'),
  [string]$DataDir = 'G:/DevTools/data/certimate',
  [string]$Http = '127.0.0.1:8090',
  [string]$LogDir = 'G:/DevTools/services/opsnote/dev-backend'
)

$ErrorActionPreference = 'Stop'
$project = (Resolve-Path -LiteralPath $ProjectRoot).Path
$port = [int]($Http.Split(':')[-1])
if (Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue) {
  throw "端口 $port 已被占用，请先停止该端口的后端进程。"
}
$goCommand = Get-Command go -ErrorAction SilentlyContinue
if (-not $goCommand) { throw '未找到 Go 开发环境，请先配置 Go 1.26.12 或启用 Go 自动工具链。' }
$toolchainRoot = & $goCommand.Source -C $project env GOROOT
if ($LASTEXITCODE -ne 0 -or -not $toolchainRoot) { throw '无法加载项目要求的 Go 工具链。' }
$go = Join-Path $toolchainRoot 'bin/go.exe'
if (-not (Test-Path -LiteralPath $go -PathType Leaf)) { throw '未找到项目使用的 Go 工具链。' }
New-Item -ItemType Directory -Path $DataDir -Force | Out-Null
$data = (Resolve-Path -LiteralPath $DataDir).Path
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null
$logs = (Resolve-Path -LiteralPath $LogDir).Path
$process = Start-Process -FilePath $go -ArgumentList @('run', '-p', '2', '.', 'serve', '--dir', "`"$data`"", '--http', $Http) -WorkingDirectory $project -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $logs 'stdout.log') -RedirectStandardError (Join-Path $logs 'stderr.log')
$process.Id | Set-Content -LiteralPath (Join-Path $logs 'go.pid')
Write-Output "源码后端启动中：http://$Http"
Write-Output "日志目录：$logs"

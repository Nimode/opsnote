use crate::config::{load_config, save_config, DesktopConfig, DesktopPaths, RunMode, DEFAULT_LOCAL_PORT};
use crate::process_guard::ProcessGuard;
use serde::Serialize;
use std::collections::VecDeque;
use std::fs::OpenOptions;
use std::io::{BufRead, BufReader, Write};
use std::net::TcpListener;
use std::path::PathBuf;
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};
use tauri::{AppHandle, Manager};
use url::Url;

#[cfg(windows)]
use std::os::windows::process::CommandExt;

#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x08000000;

const MAX_RECENT_LOGS: usize = 80;

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct RuntimeStatus {
    pub mode: RunMode,
    pub state: String,
    pub message: String,
    pub target_url: Option<String>,
    pub remote_url: String,
    pub recent_logs: Vec<String>,
}

struct RunningSidecar {
    child: Child,
    stdin: Option<ChildStdin>,
    _guard: Option<ProcessGuard>,
    _port: u16,
}

struct InnerState {
    config: DesktopConfig,
    paths: DesktopPaths,
    state: String,
    message: String,
    target_url: Option<String>,
    recent_logs: VecDeque<String>,
    running: Option<RunningSidecar>,
}

pub struct SidecarManager {
    inner: Mutex<InnerState>,
    lifecycle_lock: tokio::sync::Mutex<()>,
}

impl SidecarManager {
    pub fn new(paths: DesktopPaths) -> Self {
        let config = load_config(&paths);
        Self {
            inner: Mutex::new(InnerState {
                config,
                paths,
                state: String::from("starting"),
                message: String::from("正在初始化核心服务…"),
                target_url: None,
                recent_logs: VecDeque::with_capacity(MAX_RECENT_LOGS),
                running: None,
            }),
            lifecycle_lock: tokio::sync::Mutex::new(()),
        }
    }

    pub fn paths(&self) -> DesktopPaths {
        self.inner.lock().unwrap().paths.clone()
    }

    pub fn status(&self) -> RuntimeStatus {
        let guard = self.inner.lock().unwrap();
        RuntimeStatus {
            mode: guard.config.mode.clone(),
            state: guard.state.clone(),
            message: guard.message.clone(),
            target_url: guard.target_url.clone(),
            remote_url: guard.config.remote_url.clone(),
            recent_logs: guard.recent_logs.iter().cloned().collect(),
        }
    }

    pub fn allowed_origin(&self) -> Option<String> {
        let guard = self.inner.lock().unwrap();
        guard.target_url.clone()
    }

    pub fn minimize_to_tray(&self) -> bool {
        self.inner.lock().unwrap().config.minimize_to_tray
    }

    pub fn config_snapshot(&self) -> DesktopConfig {
        self.inner.lock().unwrap().config.clone()
    }

    pub fn set_minimize_to_tray(&self, enabled: bool) -> Result<(), String> {
        let mut guard = self.inner.lock().unwrap();
        guard.config.minimize_to_tray = enabled;
        save_config(&guard.paths, &guard.config)
    }

    pub fn active_data_dir(&self) -> PathBuf {
        let anchor = self.paths().data_dir;
        let plan_path = anchor.join(".opsnote-storage.json");
        if let Ok(raw) = std::fs::read_to_string(&plan_path) {
            if let Ok(val) = serde_json::from_str::<serde_json::Value>(&raw) {
                if let Some(current) = val.get("current").and_then(|v| v.as_str()) {
                    let candidate = PathBuf::from(current);
                    if candidate.is_dir() {
                        return candidate;
                    }
                }
            }
        }
        anchor
    }

    fn append_log(&self, line: String) {
        let mut guard = self.inner.lock().unwrap();
        if guard.recent_logs.len() >= MAX_RECENT_LOGS {
            guard.recent_logs.pop_front();
        }
        guard.recent_logs.push_back(line);
    }

    pub async fn start_or_connect(self: &Arc<Self>, app: &AppHandle) {
        let _life = self.lifecycle_lock.lock().await;
        self.stop_locked();

        let (config, paths) = {
            let mut guard = self.inner.lock().unwrap();
            guard.config = load_config(&guard.paths);
            guard.state = String::from("starting");
            guard.target_url = None;
            guard.recent_logs.clear();
            guard.message = match guard.config.mode {
                RunMode::LocalSidecar => String::from("正在启动本地核心服务…"),
                RunMode::RemoteUrl => format!("正在连接服务 {} …", guard.config.remote_url),
            };
            (guard.config.clone(), guard.paths.clone())
        };

        if config.mode == RunMode::RemoteUrl {
            match validate_remote_url(&config.remote_url) {
                Ok(base_url) => match wait_for_health(&base_url, Duration::from_secs(6)).await {
                    Ok(()) => {
                        let mut guard = self.inner.lock().unwrap();
                        guard.state = String::from("running");
                        guard.message = format!("已连接远程服务 {base_url}");
                        guard.target_url = Some(base_url);
                    }
                    Err(err) => {
                        let mut guard = self.inner.lock().unwrap();
                        guard.state = String::from("failed");
                        guard.message = format!("无法连接目标服务: {err}");
                    }
                },
                Err(err) => {
                    let mut guard = self.inner.lock().unwrap();
                    guard.state = String::from("failed");
                    guard.message = err;
                }
            }
            return;
        }

        let sidecar_bin = match resolve_sidecar_binary() {
            Ok(path) => path,
            Err(err) => {
                let mut guard = self.inner.lock().unwrap();
                guard.state = String::from("failed");
                guard.message = err;
                return;
            }
        };

        let mut port = if config.local_port > 0 {
            config.local_port
        } else {
            DEFAULT_LOCAL_PORT
        };

        let mut port_ready = false;
        for _ in 0..8 {
            if is_loopback_port_available(port) {
                port_ready = true;
                break;
            }
            tokio::time::sleep(Duration::from_millis(120)).await;
        }

        if !port_ready {
            match pick_free_port() {
                Ok(next_port) => {
                    self.persist_local_port(port, next_port);
                    port = next_port;
                }
                Err(err) => {
                    let mut guard = self.inner.lock().unwrap();
                    guard.state = String::from("failed");
                    guard.message = format!("固定端口 {port} 已被占用，且自动分配新端口失败: {err}");
                    return;
                }
            }
        }

        let mut last_err = String::new();
        for attempt in 1..=2 {
            let addr = format!("127.0.0.1:{port}");
            let base_url = format!("http://{addr}");

            let mut cmd = Command::new(&sidecar_bin);
            cmd.arg("serve")
                .arg(format!("--http={addr}"))
                .arg("--dir")
                .arg(&paths.data_dir)
                .arg("--watch-stdin")
                .env("OPSNOTE_MASTER_KEY_FILE", &paths.master_key_file)
                .stdin(Stdio::piped())
                .stdout(Stdio::piped())
                .stderr(Stdio::piped());

            #[cfg(windows)]
            cmd.creation_flags(CREATE_NO_WINDOW);

            let mut child = match cmd.spawn() {
                Ok(c) => c,
                Err(err) => {
                    last_err = format!("拉起核心服务失败 ({}): {err}", sidecar_bin.display());
                    break;
                }
            };

            let pid = child.id();
            let guard_obj = ProcessGuard::attach(pid).ok();
            let stdin = child.stdin.take();
            let stdout = child.stdout.take();
            let stderr = child.stderr.take();

            self.spawn_log_reader(stdout, &paths.logs_dir);
            self.spawn_log_reader(stderr, &paths.logs_dir);

            {
                let mut guard = self.inner.lock().unwrap();
                guard.running = Some(RunningSidecar {
                    child,
                    stdin,
                    _guard: guard_obj,
                    _port: port,
                });
            }

            match self.wait_sidecar_ready(&base_url, Duration::from_secs(15)).await {
                Ok(()) => {
                    let mut guard = self.inner.lock().unwrap();
                    guard.state = String::from("running");
                    guard.message = format!("本地服务运行中 ({base_url})");
                    guard.target_url = Some(base_url.clone());
                    drop(guard);
                    let _ = app;
                    return;
                }
                Err(err) => {
                    last_err = err;
                    self.stop_locked();
                    if attempt < 2 {
                        if is_loopback_port_available(port) {
                            tokio::time::sleep(Duration::from_millis(150)).await;
                            continue;
                        }
                        if let Ok(next_port) = pick_free_port() {
                            self.persist_local_port(port, next_port);
                            port = next_port;
                            continue;
                        }
                    }
                    break;
                }
            }
        }

        let mut guard = self.inner.lock().unwrap();
        guard.state = String::from("failed");
        guard.message = last_err;
    }

    async fn wait_sidecar_ready(&self, base_url: &str, timeout: Duration) -> Result<(), String> {
        let client = reqwest::Client::builder()
            .timeout(Duration::from_secs(2))
            .build()
            .map_err(|e| format!("初始化健康检查客户端失败: {e}"))?;
        let health_url = format!("{base_url}/api/health");
        let deadline = Instant::now() + timeout;
        let mut delay = Duration::from_millis(60);

        while Instant::now() < deadline {
            {
                let mut guard = self.inner.lock().unwrap();
                if let Some(running) = guard.running.as_mut() {
                    if let Ok(Some(status)) = running.child.try_wait() {
                        return Err(format!("核心服务提前退出 (code: {status})，请检查下方日志"));
                    }
                }
            }

            if let Ok(resp) = client.get(&health_url).send().await {
                if resp.status().is_success() {
                    return Ok(());
                }
            }

            tokio::time::sleep(delay).await;
            delay = (delay * 2).min(Duration::from_millis(250));
        }

        Err("等待本地核心服务就绪超时".into())
    }

    fn spawn_log_reader<R: std::io::Read + Send + 'static>(self: &Arc<Self>, reader: Option<R>, logs_dir: &PathBuf) {
        let Some(reader) = reader else {
            return;
        };
        let log_file_path = logs_dir.join("sidecar.log");
        let mgr = Arc::clone(self);
        std::thread::spawn(move || {
            let mut file = OpenOptions::new().create(true).append(true).open(log_file_path).ok();
            let buf = BufReader::new(reader);
            for line in buf.lines().map_while(Result::ok) {
                if let Some(f) = file.as_mut() {
                    let _ = writeln!(f, "{line}");
                }
                mgr.append_log(line);
            }
        });
    }

    pub async fn switch_mode(
        self: &Arc<Self>,
        app: &AppHandle,
        mode: RunMode,
        remote_url: String,
    ) -> Result<(), String> {
        if mode == RunMode::RemoteUrl {
            let normalized = validate_remote_url(&remote_url)?;
            let mut guard = self.inner.lock().unwrap();
            guard.config.mode = mode;
            guard.config.remote_url = normalized;
            save_config(&guard.paths, &guard.config)?;
        } else {
            let mut guard = self.inner.lock().unwrap();
            guard.config.mode = mode;
            if !remote_url.trim().is_empty() {
                guard.config.remote_url = remote_url.trim().to_string();
            }
            save_config(&guard.paths, &guard.config)?;
        }
        self.start_or_connect(app).await;
        Ok(())
    }

    pub async fn restart(self: &Arc<Self>, app: &AppHandle) {
        if let Some(window) = app.get_webview_window("main") {
            let loading_url = if cfg!(windows) {
                "http://tauri.localhost/index.html"
            } else {
                "tauri://localhost/index.html"
            };
            if let Ok(parsed) = Url::parse(loading_url) {
                let _ = window.navigate(parsed);
            }
        }
        self.start_or_connect(app).await;
    }

    fn persist_local_port(&self, old_port: u16, new_port: u16) {
        {
            let mut guard = self.inner.lock().unwrap();
            guard.config.local_port = new_port;
            let _ = save_config(&guard.paths, &guard.config);
        }
        self.append_log(format!(
            "本地端口 {old_port} 已被占用，已自动切换并保存新端口 {new_port}"
        ));
    }

    pub fn stop_sync(&self) {
        self.stop_locked();
        let mut guard = self.inner.lock().unwrap();
        guard.state = String::from("stopped");
        guard.target_url = None;
    }

    fn stop_locked(&self) {
        let running = {
            let mut guard = self.inner.lock().unwrap();
            guard.running.take()
        };
        let Some(mut running) = running else {
            return;
        };

        // 先关闭 stdin 管道通知 Go 端触发 --watch-stdin 优雅停机。
        drop(running.stdin.take());

        let deadline = Instant::now() + Duration::from_secs(5);
        while Instant::now() < deadline {
            match running.child.try_wait() {
                Ok(Some(_)) => return,
                Ok(None) => std::thread::sleep(Duration::from_millis(80)),
                Err(_) => break,
            }
        }
        let _ = running.child.kill();
        let _ = running.child.wait();
    }
}

fn is_loopback_port_available(port: u16) -> bool {
    port > 0 && TcpListener::bind(("127.0.0.1", port)).is_ok()
}

fn pick_free_port() -> Result<u16, std::io::Error> {
    let listener = TcpListener::bind("127.0.0.1:0")?;
    Ok(listener.local_addr()?.port())
}

fn validate_remote_url(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim().trim_end_matches('/');
    let parsed = Url::parse(trimmed).map_err(|_| String::from("服务地址格式不正确"))?;
    if parsed.scheme() != "http" && parsed.scheme() != "https" {
        return Err("仅支持 http 或 https 服务地址".into());
    }
    Ok(trimmed.to_string())
}

async fn wait_for_health(base_url: &str, timeout: Duration) -> Result<(), String> {
    let client = reqwest::Client::builder()
        .timeout(timeout)
        .build()
        .map_err(|e| e.to_string())?;
    let resp = client
        .get(format!("{base_url}/api/health"))
        .send()
        .await
        .map_err(|e| e.to_string())?;
    if resp.status().is_success() {
        Ok(())
    } else {
        Err(format!("健康检查返回状态码 {}", resp.status()))
    }
}

fn resolve_sidecar_binary() -> Result<PathBuf, String> {
    let exe = std::env::current_exe().map_err(|e| format!("无法获取当前程序路径: {e}"))?;
    let exe_dir = exe
        .parent()
        .ok_or_else(|| String::from("无法定位程序目录"))?;

    let plain_name = if cfg!(windows) { "opsnote.exe" } else { "opsnote" };
    let bundled = exe_dir.join(plain_name);
    if bundled.is_file() {
        return Ok(bundled);
    }

    let triple_name = format!(
        "opsnote-{}{}",
        current_target_triple(),
        if cfg!(windows) { ".exe" } else { "" }
    );
    let candidates = [
        exe_dir.join(&triple_name),
        exe_dir.join("binaries").join(&triple_name),
        PathBuf::from("binaries").join(&triple_name),
    ];
    for candidate in candidates {
        if candidate.is_file() {
            return Ok(candidate);
        }
    }

    Err(format!(
        "未找到核心服务可执行文件 ({plain_name} 或 {triple_name})"
    ))
}

fn current_target_triple() -> &'static str {
    #[cfg(all(target_os = "windows", target_arch = "x86_64"))]
    return "x86_64-pc-windows-msvc";
    #[cfg(all(target_os = "windows", target_arch = "aarch64"))]
    return "aarch64-pc-windows-msvc";
    #[cfg(all(target_os = "linux", target_arch = "x86_64"))]
    return "x86_64-unknown-linux-gnu";
    #[cfg(all(target_os = "linux", target_arch = "aarch64"))]
    return "aarch64-unknown-linux-gnu";
    #[cfg(all(target_os = "macos", target_arch = "x86_64"))]
    return "x86_64-apple-darwin";
    #[cfg(all(target_os = "macos", target_arch = "aarch64"))]
    return "aarch64-apple-darwin";
}

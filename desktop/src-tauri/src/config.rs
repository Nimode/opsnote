use serde::{Deserialize, Serialize};
use std::fs;
use std::path::{Path, PathBuf};
use tauri::{AppHandle, Manager};

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum RunMode {
    LocalSidecar,
    RemoteUrl,
}

impl Default for RunMode {
    fn default() -> Self {
        Self::LocalSidecar
    }
}

pub const DEFAULT_LOCAL_PORT: u16 = 28090;

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct DesktopConfig {
    #[serde(default)]
    pub mode: RunMode,
    #[serde(default)]
    pub remote_url: String,
    #[serde(default = "default_local_port")]
    pub local_port: u16,
    #[serde(default = "default_true")]
    pub minimize_to_tray: bool,
}

fn default_local_port() -> u16 {
    DEFAULT_LOCAL_PORT
}

fn default_true() -> bool {
    true
}

impl Default for DesktopConfig {
    fn default() -> Self {
        Self {
            mode: RunMode::LocalSidecar,
            remote_url: String::from("http://127.0.0.1:8090"),
            local_port: DEFAULT_LOCAL_PORT,
            minimize_to_tray: true,
        }
    }
}

#[derive(Debug, Clone)]
pub struct DesktopPaths {
    pub config_file: PathBuf,
    pub data_dir: PathBuf,
    pub secret_dir: PathBuf,
    pub master_key_file: PathBuf,
    pub logs_dir: PathBuf,
}

impl DesktopPaths {
    pub fn resolve(app: &AppHandle) -> Result<Self, String> {
        if let Some(install_dir) = std::env::current_exe()
            .ok()
            .and_then(|exe| exe.parent().map(|p| p.to_path_buf()))
            .filter(|dir| is_dir_writable(dir))
        {
            let config_dir = install_dir.join("config");
            let data_dir = install_dir.join("data");
            let secret_dir = install_dir.join("secrets");
            let logs_dir = install_dir.join("logs");

            if fs::create_dir_all(&config_dir).is_ok()
                && fs::create_dir_all(&data_dir).is_ok()
                && fs::create_dir_all(&secret_dir).is_ok()
                && fs::create_dir_all(&logs_dir).is_ok()
            {
                return Ok(Self {
                    config_file: config_dir.join("desktop-config.json"),
                    data_dir,
                    master_key_file: secret_dir.join("master.key"),
                    secret_dir,
                    logs_dir,
                });
            }
        }

        let config_dir = app
            .path()
            .app_config_dir()
            .map_err(|e| format!("无法获取配置目录: {e}"))?;
        let local_data_base = app
            .path()
            .app_local_data_dir()
            .map_err(|e| format!("无法获取本地数据目录: {e}"))?;

        let data_dir = local_data_base.join("data");
        let secret_dir = local_data_base.join("secrets");
        let logs_dir = local_data_base.join("logs");

        fs::create_dir_all(&config_dir).map_err(|e| format!("创建配置目录失败: {e}"))?;
        fs::create_dir_all(&data_dir).map_err(|e| format!("创建数据目录失败: {e}"))?;
        fs::create_dir_all(&secret_dir).map_err(|e| format!("创建密钥目录失败: {e}"))?;
        fs::create_dir_all(&logs_dir).map_err(|e| format!("创建日志目录失败: {e}"))?;

        Ok(Self {
            config_file: config_dir.join("desktop-config.json"),
            data_dir,
            master_key_file: secret_dir.join("master.key"),
            secret_dir,
            logs_dir,
        })
    }
}

fn is_dir_writable(dir: &Path) -> bool {
    let probe = dir.join(".opsnote-write-probe");
    match fs::OpenOptions::new()
        .create(true)
        .write(true)
        .truncate(true)
        .open(&probe)
    {
        Ok(_) => {
            let _ = fs::remove_file(&probe);
            true
        }
        Err(_) => false,
    }
}

pub fn load_config(paths: &DesktopPaths) -> DesktopConfig {
    match fs::read_to_string(&paths.config_file) {
        Ok(raw) => {
            let mut cfg: DesktopConfig = serde_json::from_str(&raw).unwrap_or_default();
            if cfg.local_port == 0 {
                cfg.local_port = DEFAULT_LOCAL_PORT;
            }
            if !raw.contains("localPort") {
                let _ = save_config(paths, &cfg);
            }
            cfg
        }
        Err(_) => {
            let cfg = DesktopConfig::default();
            let _ = save_config(paths, &cfg);
            cfg
        }
    }
}

pub fn save_config(paths: &DesktopPaths, cfg: &DesktopConfig) -> Result<(), String> {
    let json = serde_json::to_string_pretty(cfg).map_err(|e| format!("序列化配置失败: {e}"))?;
    fs::write(&paths.config_file, json).map_err(|e| format!("保存配置失败: {e}"))
}

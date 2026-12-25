use crate::config::RunMode;
use crate::sidecar::{RuntimeStatus, SidecarManager};
use crate::tray::TrayMenuState;
use serde::Serialize;
use std::sync::Arc;
use tauri::{AppHandle, State};
use tauri_plugin_opener::OpenerExt;

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DesktopSettings {
    pub mode: RunMode,
    pub remote_url: String,
    pub local_port: u16,
    pub minimize_to_tray: bool,
    pub config_file: String,
    pub anchor_data_dir: String,
    pub active_data_dir: String,
    pub secret_dir: String,
    pub logs_dir: String,
}

#[tauri::command]
pub fn get_runtime_status(manager: State<'_, Arc<SidecarManager>>) -> RuntimeStatus {
    manager.status()
}

#[tauri::command]
pub fn get_desktop_settings(manager: State<'_, Arc<SidecarManager>>) -> DesktopSettings {
    let cfg = manager.config_snapshot();
    let paths = manager.paths();
    let active_data_dir = manager.active_data_dir();
    DesktopSettings {
        mode: cfg.mode,
        remote_url: cfg.remote_url,
        local_port: cfg.local_port,
        minimize_to_tray: cfg.minimize_to_tray,
        config_file: paths.config_file.to_string_lossy().to_string(),
        anchor_data_dir: paths.data_dir.to_string_lossy().to_string(),
        active_data_dir: active_data_dir.to_string_lossy().to_string(),
        secret_dir: paths.secret_dir.to_string_lossy().to_string(),
        logs_dir: paths.logs_dir.to_string_lossy().to_string(),
    }
}

#[tauri::command]
pub fn set_minimize_to_tray(
    manager: State<'_, Arc<SidecarManager>>,
    tray_state: State<'_, TrayMenuState>,
    enabled: bool,
) -> Result<(), String> {
    manager.set_minimize_to_tray(enabled)?;
    let _ = tray_state.0.set_checked(enabled);
    Ok(())
}

#[tauri::command]
pub async fn restart_sidecar(
    app: AppHandle,
    manager: State<'_, Arc<SidecarManager>>,
) -> Result<(), String> {
    let mgr = manager.inner().clone();
    mgr.restart(&app).await;
    Ok(())
}

#[tauri::command]
pub fn open_runtime_dir(
    app: AppHandle,
    manager: State<'_, Arc<SidecarManager>>,
    kind: String,
) -> Result<(), String> {
    let paths = manager.paths();
    let target = match kind.as_str() {
        "data" => manager.active_data_dir(),
        "anchor" => paths.data_dir,
        "secrets" => paths.secret_dir,
        "logs" => paths.logs_dir,
        "config" => paths
            .config_file
            .parent()
            .map(|p| p.to_path_buf())
            .ok_or_else(|| String::from("无法定位配置目录"))?,
        _ => return Err("未知目录类型".into()),
    };
    app.opener()
        .open_path(target.to_string_lossy().to_string(), None::<&str>)
        .map_err(|e| e.to_string())
}

#[tauri::command]
pub async fn switch_mode(
    app: AppHandle,
    manager: State<'_, Arc<SidecarManager>>,
    mode: RunMode,
    remote_url: String,
) -> Result<(), String> {
    let mgr = manager.inner().clone();
    mgr.switch_mode(&app, mode, remote_url).await
}

#[tauri::command]
pub fn quit_app(app: AppHandle, manager: State<'_, Arc<SidecarManager>>) {
    manager.stop_sync();
    app.exit(0);
}

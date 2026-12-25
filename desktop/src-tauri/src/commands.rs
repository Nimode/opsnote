use crate::config::RunMode;
use crate::sidecar::{RuntimeStatus, SidecarManager};
use std::sync::Arc;
use tauri::{AppHandle, State};
use tauri_plugin_opener::OpenerExt;

#[tauri::command]
pub fn get_runtime_status(manager: State<'_, Arc<SidecarManager>>) -> RuntimeStatus {
    manager.status()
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
        "data" => paths.data_dir,
        "secrets" => paths.secret_dir,
        "logs" => paths.logs_dir,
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

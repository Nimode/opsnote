mod commands;
mod config;
mod navigation;
mod process_guard;
mod sidecar;
mod tray;

use config::DesktopPaths;
use navigation::is_allowed_navigation;
use sidecar::SidecarManager;
use std::sync::Arc;
use tauri::webview::NewWindowResponse;
use tauri::{Manager, RunEvent, WebviewUrl, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_opener::OpenerExt;
use tray::{setup_tray, show_main_window};

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            show_main_window(app);
        }))
        .invoke_handler(tauri::generate_handler![
            commands::get_runtime_status,
            commands::get_desktop_settings,
            commands::set_minimize_to_tray,
            commands::restart_sidecar,
            commands::open_runtime_dir,
            commands::switch_mode,
            commands::quit_app,
        ])
        .setup(|app| {
            let paths = DesktopPaths::resolve(app.handle())
                .map_err(|e| std::io::Error::new(std::io::ErrorKind::Other, e))?;
            let manager = Arc::new(SidecarManager::new(paths));
            app.manage(Arc::clone(&manager));

            setup_tray(app.handle(), Arc::clone(&manager))
                .map_err(|e| std::io::Error::new(std::io::ErrorKind::Other, e))?;

            let mgr_nav = Arc::clone(&manager);
            let mgr_new_win = Arc::clone(&manager);
            let app_nav = app.handle().clone();
            let app_new_win = app.handle().clone();

            let window = WebviewWindowBuilder::new(app, "main", WebviewUrl::App("index.html".into()))
                .title("OpsNote 运维手记")
                .decorations(false)
                .inner_size(1280.0, 840.0)
                .min_inner_size(420.0, 540.0)
                .on_navigation(move |url| {
                    let allowed = mgr_nav.allowed_origin();
                    if is_allowed_navigation(url, allowed.as_deref()) {
                        return true;
                    }
                    let _ = app_nav.opener().open_url(url.as_str(), None::<&str>);
                    false
                })
                .on_new_window(move |url, _features| {
                    let allowed = mgr_new_win.allowed_origin();
                    if is_allowed_navigation(&url, allowed.as_deref()) {
                        return NewWindowResponse::Allow;
                    }
                    let _ = app_new_win.opener().open_url(url.as_str(), None::<&str>);
                    NewWindowResponse::Deny
                })
                .build()?;

            let mgr_close = Arc::clone(&manager);
            let win_close = window.clone();
            window.on_window_event(move |event| {
                if let WindowEvent::CloseRequested { api, .. } = event {
                    if mgr_close.minimize_to_tray() {
                        api.prevent_close();
                        let _ = win_close.hide();
                    }
                }
            });

            let app_start = app.handle().clone();
            let mgr_start = Arc::clone(&manager);
            tauri::async_runtime::spawn(async move {
                mgr_start.start_or_connect(&app_start).await;
            });

            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while building OpsNote desktop");

    app.run(|app_handle, event| {
        if let RunEvent::Exit = event {
            if let Some(manager) = app_handle.try_state::<Arc<SidecarManager>>() {
                manager.stop_sync();
            }
        }
    });
}

use crate::sidecar::SidecarManager;
use std::sync::Arc;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Manager};
use tauri_plugin_opener::OpenerExt;

pub fn setup_tray(app: &AppHandle, manager: Arc<SidecarManager>) -> Result<(), String> {
    let open_item = MenuItem::with_id(app, "open", "打开运维手记", true, None::<&str>)
        .map_err(|e| e.to_string())?;
    let restart_item = MenuItem::with_id(app, "restart", "重启核心服务", true, None::<&str>)
        .map_err(|e| e.to_string())?;
    let data_dir_item = MenuItem::with_id(app, "open_data", "打开数据目录", true, None::<&str>)
        .map_err(|e| e.to_string())?;
    let secret_dir_item = MenuItem::with_id(app, "open_secret", "打开主密钥目录", true, None::<&str>)
        .map_err(|e| e.to_string())?;
    let quit_item = MenuItem::with_id(app, "quit", "退出 OpsNote", true, None::<&str>)
        .map_err(|e| e.to_string())?;

    let sep1 = PredefinedMenuItem::separator(app).map_err(|e| e.to_string())?;
    let sep2 = PredefinedMenuItem::separator(app).map_err(|e| e.to_string())?;

    let menu = Menu::with_items(
        app,
        &[
            &open_item,
            &restart_item,
            &sep1,
            &data_dir_item,
            &secret_dir_item,
            &sep2,
            &quit_item,
        ],
    )
    .map_err(|e| e.to_string())?;

    let mut builder = TrayIconBuilder::with_id("main-tray")
        .menu(&menu)
        .tooltip("OpsNote 运维手记")
        .show_menu_on_left_click(false);

    if let Some(icon) = app.default_window_icon().cloned() {
        builder = builder.icon(icon);
    }

    let mgr_for_menu = Arc::clone(&manager);
    builder
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                show_main_window(tray.app_handle());
            }
        })
        .on_menu_event(move |app_handle, event| match event.id().as_ref() {
            "open" => show_main_window(app_handle),
            "restart" => {
                let app_clone = app_handle.clone();
                let mgr = Arc::clone(&mgr_for_menu);
                tauri::async_runtime::spawn(async move {
                    mgr.restart(&app_clone).await;
                });
            }
            "open_data" => {
                let path = mgr_for_menu.paths().data_dir;
                let _ = app_handle.opener().open_path(path.to_string_lossy().to_string(), None::<&str>);
            }
            "open_secret" => {
                let path = mgr_for_menu.paths().secret_dir;
                let _ = app_handle.opener().open_path(path.to_string_lossy().to_string(), None::<&str>);
            }
            "quit" => {
                mgr_for_menu.stop_sync();
                app_handle.exit(0);
            }
            _ => {}
        })
        .build(app)
        .map_err(|e| e.to_string())?;

    Ok(())
}

pub fn show_main_window(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

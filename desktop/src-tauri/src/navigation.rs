use url::Url;

pub fn is_allowed_navigation(url: &Url, allowed_origin: Option<&str>) -> bool {
    match url.scheme() {
        "tauri" | "blob" | "data" | "about" => return true,
        "http" | "https" => {}
        _ => return false,
    }

    if matches!(url.host_str(), Some("tauri.localhost")) {
        return true;
    }

    let Some(origin_raw) = allowed_origin else {
        return false;
    };
    let Ok(origin) = Url::parse(origin_raw) else {
        return false;
    };

    url.scheme() == origin.scheme()
        && url.host_str() == origin.host_str()
        && url.port_or_known_default() == origin.port_or_known_default()
}

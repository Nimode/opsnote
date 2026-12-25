const invoke = window.__TAURI__?.core?.invoke;
const appWindow = window.__TAURI__?.window?.getCurrentWindow?.();

document.getElementById("win-min")?.addEventListener("click", () => appWindow?.minimize());
document.getElementById("win-max")?.addEventListener("click", () => appWindow?.toggleMaximize());
document.getElementById("win-close")?.addEventListener("click", () => appWindow?.close());

const dotEl = document.getElementById("dot");
const statusEl = document.getElementById("status-text");
const actionsEl = document.getElementById("actions");
const remoteBoxEl = document.getElementById("remote-box");
const remoteInputEl = document.getElementById("remote-url");
const logsEl = document.getElementById("logs");

async function refresh() {
  if (!invoke) {
    statusEl.textContent = "请在 Tauri 桌面容器内运行该页面。";
    return;
  }
  try {
    const info = await invoke("get_runtime_status");
    if (info.remoteUrl && !remoteInputEl.value) {
      remoteInputEl.value = info.remoteUrl;
    } else if (!remoteInputEl.value) {
      remoteInputEl.value = "http://127.0.0.1:8090";
    }

    if (info.state === "running" && info.targetUrl) {
      statusEl.textContent = `服务已就绪，正在进入控制台 (${info.targetUrl})…`;
      window.location.replace(info.targetUrl);
      return;
    }

    if (info.state === "failed") {
      dotEl.classList.add("error");
      statusEl.textContent = info.message || "核心服务启动失败";
      actionsEl.classList.remove("hidden");
      remoteBoxEl.classList.remove("hidden");
      if (Array.isArray(info.recentLogs) && info.recentLogs.length > 0) {
        logsEl.textContent = info.recentLogs.join("\n");
        logsEl.classList.remove("hidden");
      }
      return;
    }

    dotEl.classList.remove("error");
    statusEl.textContent = info.message || "正在启动本地核心服务，请稍候…";
    if (info.mode === "remote_url") {
      actionsEl.classList.remove("hidden");
      remoteBoxEl.classList.remove("hidden");
    }
  } catch (err) {
    dotEl.classList.add("error");
    statusEl.textContent = `无法读取桌面宿主状态: ${String(err)}`;
    actionsEl.classList.remove("hidden");
    remoteBoxEl.classList.remove("hidden");
  }
}

document.getElementById("btn-retry").addEventListener("click", async () => {
  await invoke("restart_sidecar");
  setTimeout(refresh, 400);
});
document.getElementById("btn-open-data").addEventListener("click", () => invoke("open_runtime_dir", { kind: "data" }));
document.getElementById("btn-open-secret").addEventListener("click", () => invoke("open_runtime_dir", { kind: "secrets" }));
document.getElementById("btn-open-logs").addEventListener("click", () => invoke("open_runtime_dir", { kind: "logs" }));
document.getElementById("btn-use-remote").addEventListener("click", async () => {
  const url = remoteInputEl.value.trim();
  await invoke("switch_mode", { mode: "remote_url", remoteUrl: url });
  setTimeout(refresh, 300);
});
document.getElementById("btn-use-local").addEventListener("click", async () => {
  await invoke("switch_mode", { mode: "local_sidecar", remoteUrl: remoteInputEl.value.trim() });
  setTimeout(refresh, 300);
});

refresh();
setInterval(refresh, 1000);

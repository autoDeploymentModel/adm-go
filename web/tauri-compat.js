import { Events } from "/wails/runtime.js";
import { dispatch } from "./bridge-commands.js";

async function invoke(cmd, args = {}) {
  try {
    return await dispatch(cmd, args || {});
  } catch (e) {
    const message = e && typeof e === "object" && "message" in e ? String(e.message) : String(e);
    throw message;
  }
}

function listen(event, handler) {
  const off = Events.On(event, (e) => handler({ event, id: 0, payload: e.data }));
  return Promise.resolve(off);
}

const api = { core: { invoke }, event: { listen } };
window.__TAURI__ = api;
window.__TAURI_INTERNALS__ = api;
window.__adm_invoke = invoke;
window.__adm_listen = listen;

// D8：设置页继续复用上游页面结构，但运行时文案显示 Wails 版本。
function patchWailsRuntimeLabel() {
  const value = document.getElementById("v-tauri");
  if (!value) return;
  const label = value.previousElementSibling;
  if (!label) return;
  const text = label.textContent || "";
  if (text.includes("Tauri")) {
    label.textContent = text.replace("Tauri", "Wails");
  }
}

function observeWailsRuntimeLabel() {
  patchWailsRuntimeLabel();
  const root = document.getElementById("view-root");
  if (!root) return;
  new MutationObserver(patchWailsRuntimeLabel).observe(root, { childList: true, subtree: true });
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", observeWailsRuntimeLabel);
} else {
  observeWailsRuntimeLabel();
}

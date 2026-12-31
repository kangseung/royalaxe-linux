(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const state = { devices: [], current: null, snapshot: null, devicesLoading: false, requestSeq: 0 };
  const nodeRe = /^hidraw[0-9]+$/;

  function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
    }[ch]));
  }

  function hex4(n) { return "0x" + Number(n).toString(16).toUpperCase().padStart(4, "0"); }

  async function requestJSON(url) {
    let response;
    try { response = await fetch(url, { cache: "no-store" }); }
    catch (error) { throw new Error("无法连接本地服务：" + error.message); }
    let payload;
    try { payload = await response.json(); }
    catch { throw new Error(`本地服务返回 HTTP ${response.status}`); }
    if (!response.ok) throw new Error(payload.error || `请求失败（HTTP ${response.status}）`);
    return payload;
  }

  let toastTimer;
  function toast(message) {
    const el = $("toast");
    el.textContent = message;
    el.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove("show"), 2200);
  }

  function showOnly(section) {
    $("welcome").hidden = section !== "welcome";
    $("loading").hidden = section !== "loading";
    $("snapshot").hidden = section !== "snapshot";
    $("error-banner").hidden = section !== "error";
  }

  function deviceName(device) {
    if (device.modelHints && device.modelHints.length) return device.modelHints.join(" / ");
    return device.name || "ROYALAXE 配置接口";
  }

  function renderDevices() {
    const list = $("device-list");
    $("device-empty").hidden = state.devices.length !== 0;
    list.innerHTML = state.devices.map((device) => {
      const node = device.node.replace("/dev/", "");
      const stateClass = device.writable ? "" : " locked";
      const stateTitle = device.writable ? "已可读取" : "没有读写权限";
      return `<button class="device-card${state.current === node ? " active" : ""}" type="button" data-node="${escapeHTML(node)}" title="${escapeHTML(stateTitle)}">
        <span class="device-icon" aria-hidden="true">⌨</span>
        <span class="device-copy">
          <strong>${escapeHTML(deviceName(device))}</strong>
          <small>${hex4(device.vendorId)}:${hex4(device.productId)} · ${escapeHTML(device.node)}</small>
        </span>
        <span class="device-state${stateClass}" title="${escapeHTML(stateTitle)}"></span>
      </button>`;
    }).join("");
    list.querySelectorAll("button[data-node]").forEach((button) => {
      button.addEventListener("click", () => selectDevice(button.dataset.node));
    });
  }

  async function refreshDevices(keepSelection = true) {
    if (state.devicesLoading) return;
    state.devicesLoading = true;
    $("rescan").disabled = true;
    try {
      const data = await requestJSON("/api/devices");
      state.devices = data.devices || [];
      renderDevices();
      if (keepSelection && state.current && state.devices.some((d) => d.node === "/dev/" + state.current)) {
        await loadSnapshot(state.current);
        return;
      }
      if (state.devices.length === 1) {
        await selectDevice(state.devices[0].node.replace("/dev/", ""));
      } else {
        state.current = null;
        state.snapshot = null;
        showOnly("welcome");
      }
    } catch (error) {
      showOnly("error");
      $("error-text").textContent = error.message;
    } finally {
      state.devicesLoading = false;
      $("rescan").disabled = false;
    }
  }

  async function selectDevice(node) {
    if (!nodeRe.test(node)) return;
    state.current = node;
    renderDevices();
    await loadSnapshot(node);
  }

  async function loadSnapshot(node) {
    const sequence = ++state.requestSeq;
    showOnly("loading");
    try {
      const snapshot = await requestJSON("/api/snapshot?node=" + encodeURIComponent(node));
      if (sequence !== state.requestSeq) return;
      state.snapshot = snapshot;
      renderSnapshot(snapshot);
      showOnly("snapshot");
    } catch (error) {
      if (sequence !== state.requestSeq) return;
      state.snapshot = null;
      showOnly("error");
      $("error-text").textContent = error.message;
    }
  }

  function stat(label, icon, value, note = "") {
    return `<article class="stat-card">
      <div class="stat-label"><span>${escapeHTML(label)}</span><span aria-hidden="true">${escapeHTML(icon)}</span></div>
      <div class="stat-value">${value}</div>
      ${note ? `<div class="stat-note">${escapeHTML(note)}</div>` : ""}
    </article>`;
  }

  function renderStats(snapshot, device) {
    const cards = [];
    cards.push(stat("固件版本", "⌁", snapshot.firmwareHex ? escapeHTML(snapshot.firmwareHex) : "—", "GET_REV 0x80"));
    if (snapshot.battery) {
      const percent = Math.max(0, Math.min(100, snapshot.battery.percent));
      cards.push(`<article class="stat-card">
        <div class="stat-label"><span>电量</span><span aria-hidden="true">▰</span></div>
        <div class="battery-wrap"><span class="battery-icon"><span class="battery-fill" style="width:${percent}%"></span></span><span class="stat-value">${percent}<span class="stat-unit">%</span></span></div>
        <div class="stat-note">充电状态字节 ${escapeHTML(snapshot.battery.chargingStatus)}</div>
      </article>`);
    } else {
      cards.push(stat("电量", "▰", "—", "未能读取"));
    }
    cards.push(stat("当前配置档", "◈", snapshot.profile !== undefined ? escapeHTML(snapshot.profile) : "—", "GET_PROFILE 0x85"));
    cards.push(stat("回报率", "ϟ", snapshot.reportRateHz ? escapeHTML(snapshot.reportRateHz) + '<span class="stat-unit">Hz</span>' : "—", "GET_REPORT 0x84"));
    $("stat-grid").innerHTML = cards.join("");

    const currentDevice = state.devices.find((d) => d.node === snapshot.path);
    const hints = currentDevice?.modelHints?.join(" / ") || "";
    const title = snapshot.model || (snapshot.modelId !== undefined ? "未收录型号" : "ROYALAXE 键盘");
    $("snapshot-title").textContent = title;
    const modelBits = [];
    if (snapshot.modelId !== undefined) modelBits.push(`型号 ID ${snapshot.modelId}`);
    if (snapshot.internalModel) modelBits.push(snapshot.internalModel);
    if (hints) modelBits.push(`PID 候选 ${hints}`);
    modelBits.push(`${snapshot.path || device?.node || ""} · ${snapshot.capturedAt || ""}`);
    $("snapshot-subtitle").textContent = modelBits.join(" · ");
  }

  function lightCard(kind, light) {
    if (!light) return `<div class="light-empty">没有读到 ${escapeHTML(kind)} 状态</div>`;
    const color = /^#[0-9a-f]{6}$/i.test(light.rgb) ? light.rgb : "#282822";
    return `<article class="light-card" style="--glow:${color}">
      <div class="light-top">
        <span class="swatch" style="--swatch:${color}"></span>
        <div><span class="light-name">${escapeHTML(light.modeName)}</span><span class="light-kind">${escapeHTML(kind)} · ${escapeHTML(light.rgb || "")}</span></div>
      </div>
      <div class="light-metrics">
        <div class="metric"><span>原始模式</span><strong>${escapeHTML(light.mode)}</strong></div>
        <div class="metric"><span>速度</span><strong>${escapeHTML(light.speed)} / 4</strong></div>
        <div class="metric"><span>亮度</span><strong>${escapeHTML(light.brightness)} / 4</strong></div>
      </div>
    </article>`;
  }

  function renderSnapshot(snapshot) {
    const device = state.devices.find((d) => d.node === snapshot.path);
    renderStats(snapshot, device);
    $("lighting-panel").innerHTML = lightCard("主灯效", snapshot.mainLight) + lightCard("侧灯效", snapshot.sideLight);

    const options = snapshot.keyboardOptions;
    if (!options) {
      $("options-panel").innerHTML = '<span class="muted small">未能读到键盘选项。</span>';
    } else {
      const flags = [
        ["锁 Win", options.lockWindows], ["WASD / 方向键互换", options.swapWASD],
        ["关主灯", options.lightOff], ["关侧灯", options.sideLightOff],
        ["Fn 布局", options.fnLayout], ["键盘模式", options.keyboardMode], ["锁键盘", options.lockKeyboard],
      ];
      const chips = flags.map(([name, on]) => `<span class="option-chip${on ? " on" : ""}">${escapeHTML(name)}：${on ? "开" : "关"}</span>`);
      chips.push(`<span class="option-chip">系统模式：${escapeHTML(options.systemMode)}</span>`);
      chips.push(`<span class="option-chip">省电：${escapeHTML(options.powerSaving)}</span>`);
      $("options-panel").innerHTML = chips.join("");
    }

    const issues = snapshot.errors || [];
    $("issues-panel").hidden = issues.length === 0;
    $("issues-list").innerHTML = issues.map((message) => `<li>${escapeHTML(message)}</li>`).join("");
    $("raw-json").textContent = JSON.stringify(snapshot.rawResponses || {}, null, 2);
  }

  function currentExport() {
    if (!state.snapshot) return;
    const blob = new Blob([JSON.stringify(state.snapshot, null, 2) + "\n"], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `royalaxe-${new Date().toISOString().replace(/[:.]/g, "-")}.json`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    toast("已导出只读快照");
  }

  async function copyExport() {
    if (!state.snapshot) return;
    const text = JSON.stringify(state.snapshot, null, 2);
    try {
      await navigator.clipboard.writeText(text);
      toast("只读快照已复制");
    } catch {
      toast("浏览器不允许剪贴板访问，请使用“下载 JSON”");
    }
  }

  $("rescan").addEventListener("click", () => refreshDevices(true));
  $("error-retry").addEventListener("click", () => {
    if (state.current) loadSnapshot(state.current);
    else refreshDevices(false);
  });
  $("download-json").addEventListener("click", currentExport);
  $("copy-json").addEventListener("click", copyExport);

  requestJSON("/api/info").then((info) => {
    $("app-version").textContent = "v" + info.version;
  }).catch(() => {});
  refreshDevices(false);
})();

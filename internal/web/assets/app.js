(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const state = {
    devices: [], current: null, snapshot: null, devicesLoading: false, requestSeq: 0,
    writeEnabled: false, writeBusy: false, screenLibrary: null, screenLibraryLoaded: false,
    screenLibraryLoading: false, screenBusy: false, screenRaf: 0, screenCards: [],
  };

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
    if (state.snapshot && state.snapshot.path === device.node && state.snapshot.model) return state.snapshot.model;
    if (device.name) return device.name;
    if (device.modelHints && device.modelHints.length) return device.modelHints[0] + (device.modelHints.length > 1 ? " 等" : "");
    return "ROYALAXE 配置接口";
  }

  function renderDevices() {
    const list = $("device-list");
    $("device-empty").hidden = state.devices.length !== 0;
    list.innerHTML = state.devices.map((device) => {
      const node = device.node;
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
      if (keepSelection && state.current && state.devices.some((d) => d.node === state.current)) {
        await loadSnapshot(state.current);
        return;
      }
      if (state.devices.length === 1) {
        await selectDevice(state.devices[0].node);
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
    if (!node) return;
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
      resetKeymap();
      renderSnapshot(snapshot);
      showOnly("snapshot");
    } catch (error) {
      if (sequence !== state.requestSeq) return;
      state.snapshot = null;
      showOnly("error");
      $("error-text").textContent = error.message;
    }
  }

  function resetKeymap() {
    $("keymap-summary").textContent = "只读：读取 8 个 64 字节页面，并与已知 XL98 默认矩阵比较。";
    $("keymap-details").hidden = true;
    $("keymap-grid").innerHTML = "";
    $("read-keymap").disabled = false;
  }

  async function loadKeymap() {
    if (!state.snapshot || !state.snapshot.path || $("read-keymap").disabled) return;
    const button = $("read-keymap");
    button.disabled = true;
    $("keymap-summary").textContent = "正在读取键位表（只读，8 个页面）…";
    $("keymap-details").hidden = true;
    try {
      const report = await requestJSON("/api/keymap?node=" + encodeURIComponent(state.snapshot.path));
      let summary = `配置 ${report.profile + 1} · 128 个槽位`;
      if (report.defaultAvailable) {
        summary += report.matchesXL98Default
          ? " · 与 XL98 固件 0x0113 的出厂默认矩阵一致。"
          : ` · 与出厂默认矩阵有 ${report.changedCount} 个槽位不同。`;
      } else {
        summary += " · 此型号/固件没有内嵌默认矩阵，仅显示原始数据。";
      }
      $("keymap-summary").textContent = summary;
      $("keymap-grid").innerHTML = (report.entries || []).map((entry) =>
        `<span class="key-slot${entry.changed ? " changed" : ""}" title="${entry.changed ? "默认 " + escapeHTML(entry.defaultHex) + " → 当前 " + escapeHTML(entry.hex) : "当前 " + escapeHTML(entry.hex)}">#${entry.index} ${escapeHTML(entry.hex)}</span>`
      ).join("");
      $("keymap-details").hidden = false;
    } catch (error) {
      $("keymap-summary").textContent = "键位表读取失败：" + error.message;
    } finally {
      button.disabled = false;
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
    cards.push(stat("配置", "◈", snapshot.profile !== undefined ? escapeHTML(snapshot.profile + 1) : "—",
      snapshot.profile !== undefined ? `Windows UI 配置 ${snapshot.profile + 1} · 原始值 ${snapshot.profile} · GET_PROFILE 0x85` : "GET_PROFILE 0x85"));
    cards.push(stat("回报率", "ϟ", snapshot.reportRateHz ? escapeHTML(snapshot.reportRateHz) + '<span class="stat-unit">Hz</span>' : "—", "GET_REPORT 0x84"));
    $("stat-grid").innerHTML = cards.join("");

    const currentDevice = state.devices.find((d) => d.node === snapshot.path);
    const hints = currentDevice?.modelHints?.join(" / ") || "";
    const title = snapshot.model || (snapshot.modelId !== undefined ? "未收录型号" : "ROYALAXE 键盘");
    $("snapshot-title").textContent = title;
    const modelBits = [];
    if (snapshot.modelId !== undefined) modelBits.push(`型号 ID ${snapshot.modelId}`);
    if (snapshot.internalModel) modelBits.push(snapshot.internalModel);
    if (hints && !snapshot.model) modelBits.push(`PID 候选 ${hints}`);
    modelBits.push(`${snapshot.path || device?.node || ""} · ${snapshot.capturedAt || ""}`);
    $("snapshot-subtitle").textContent = modelBits.join(" · ");
  }

  function lightCard(kind, light, target, writeCapabilities = []) {
    if (!light) return `<div class="light-empty">没有读到 ${escapeHTML(kind)} 状态</div>`;
    const color = /^#[0-9a-f]{6}$/i.test(light.rgb) ? light.rgb : "#282822";
    const targetName = target === "main" ? "主灯" : "侧灯";
    const capabilityPrefix = target === "main" ? "mainLight" : "sideLight";
    const allowBrightnessWrite = writeCapabilities.includes(`${capabilityPrefix}.brightness`);
    const allowSpeedWrite = writeCapabilities.includes(`${capabilityPrefix}.speed`);
    const allowSolidWrite = writeCapabilities.includes(`${capabilityPrefix}.alwaysOn`);
    const allowBreathWrite = writeCapabilities.includes(`${capabilityPrefix}.breath`);
    const brightnessSteps = [[0, "关闭"], [1, "25%"], [2, "50%"], [3, "75%"], [4, "100%"]];
    const brightnessButtons = brightnessSteps.map(([value, label]) => {
      const active = value === light.brightness;
      return `<button type="button" class="brightness-button brightness-step${active ? " active" : ""}" data-target="${target}" data-brightness="${value}" aria-pressed="${active}" aria-label="${targetName}亮度 ${label}"${state.writeBusy ? " disabled" : ""}>${label}</button>`;
    }).join("");
    const editor = allowBrightnessWrite
      ? `<div class="brightness-control"><span><small>已验证写入</small>${targetName}亮度</span><span class="brightness-buttons" role="group" aria-label="${targetName}亮度">${brightnessButtons}</span></div>`
      : "";
    const speedButtons = [4, 3, 2, 1, 0].map((value) => {
      const active = value === light.speed;
      const speedLabel = value === 4 ? "（快）" : value === 0 ? "（慢）" : "";
      return `<button type="button" class="brightness-button${active ? " active" : ""}" data-target="${target}" data-speed="${value}" aria-pressed="${active}" aria-label="${targetName}速度 ${value}${speedLabel}"${state.writeBusy ? " disabled" : ""}>${value}</button>`;
    }).join("");
    const speedEditor = allowSpeedWrite
      ? `<div class="brightness-control"><span><small>已验证写入</small>${targetName}速度</span><span class="speed-axis"><span class="speed-end">快</span><span class="brightness-buttons" role="group" aria-label="${targetName}速度，左快右慢">${speedButtons}</span><span class="speed-end">慢</span></span></div>`
      : "";
    const presetButtons = [
      allowSolidWrite ? `<button id="set-${target}-solid" type="button" class="ghost-button">设为常亮</button>` : "",
      allowBreathWrite ? `<button id="set-${target}-breath" type="button" class="ghost-button">设为呼吸</button>` : "",
    ].join("");
    const presetEditor = allowSolidWrite || allowBreathWrite
      ? `<div class="brightness-control"><span><small>已验证写入</small>${targetName}模式预设</span><span class="solid-controls"><input id="${target}-solid-color" type="color" value="${color}" aria-label="${targetName}模式预设颜色">${presetButtons}</span></div>`
      : "";
    return `<article class="light-card" style="--glow:${color}">
      <div class="light-top">
        <span class="swatch" style="--swatch:${color}"></span>
        <div><span class="light-name">${escapeHTML(light.modeName)}</span><span class="light-kind">${escapeHTML(kind)} · ${escapeHTML(light.rgb || "")}</span></div>
      </div>
      <div class="light-metrics">
        <div class="metric"><span>模式编号</span><strong>${escapeHTML(light.mode)}</strong></div>
        <div class="metric"><span>速度</span><strong>${escapeHTML(light.speed)} / 4</strong></div>
        <div class="metric"><span>亮度</span><strong>${escapeHTML(brightnessLabel(light.brightness))}</strong></div>
        <div class="metric"><span>颜色模式</span><strong>${escapeHTML(colorModeLabel(light.option))}</strong></div>
      </div>
      ${editor}${speedEditor}${presetEditor}
    </article>`;
  }

  function brightnessLabel(value) {
    if (value === 0) return "关闭";
    return `${value * 25}%`;
  }

  function colorModeLabel(option) {
    const low = option & 0x0f;
    if (low === 7) return "单色";
    if (low === 8) return "全彩";
    return `选项 ${option}`;
  }

  function decodeBase64Bytes(base64) {
    const binary = atob(base64 || "");
    const out = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i);
    return out;
  }

  function drawScreenFrame(card, frameIndex) {
    const { anim, bytes, ctx, imageData } = card;
    const pixels = anim.width * anim.height;
    const frameBytes = pixels * 3;
    const offset = (frameIndex % anim.frameCount) * frameBytes;
    if (!bytes || bytes.length < offset + frameBytes || !ctx || !imageData) return;
    const rgba = imageData.data;
    for (let p = 0; p < pixels; p++) {
      const s = offset + p * 3;
      const d = p * 4;
      rgba[d] = bytes[s];
      rgba[d + 1] = bytes[s + 1];
      rgba[d + 2] = bytes[s + 2];
      rgba[d + 3] = 255;
    }
    ctx.putImageData(imageData, 0, 0);
    card.frameIndex = frameIndex % anim.frameCount;
  }

  function stopScreenAnimation() {
    if (state.screenRaf) cancelAnimationFrame(state.screenRaf);
    state.screenRaf = 0;
    state.screenCards = [];
  }

  function startScreenAnimation() {
    const reduceMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduceMotion || state.screenCards.length === 0) return;
    let previous = 0;
    const tick = (now) => {
      if (!previous) previous = now;
      for (const card of state.screenCards) {
        if (card.anim.frameCount <= 1 || card.element.hidden) continue;
        const delay = Math.max(20, Number(card.anim.frameDelayMs) || 100);
        if (now - card.lastDraw >= delay) {
          const steps = Math.floor((now - card.lastDraw) / delay);
          card.lastDraw += steps * delay;
          drawScreenFrame(card, card.frameIndex + steps);
        }
      }
      previous = now;
      if (state.screenCards.length) state.screenRaf = requestAnimationFrame(tick);
    };
    state.screenRaf = requestAnimationFrame(tick);
  }

  function applyScreenFilter() {
    const query = ($("screen-filter").value || "").trim().toLocaleLowerCase();
    let visible = 0;
    for (const card of state.screenCards) {
      const match = !query || card.anim.name.toLocaleLowerCase().includes(query);
      card.element.hidden = !match;
      if (match) visible += 1;
    }
    const total = state.screenLibrary?.animations?.length || 0;
    $("screen-library-meta").textContent = query ? `显示 ${visible} / ${total} 个预设` : `共 ${total} 个预设`;
  }

  function renderScreenLibrary() {
    stopScreenAnimation();
    const lib = state.screenLibrary;
    const empty = $("screen-library-empty");
    const ui = $("screen-library-ui");
    const grid = $("screen-library-grid");
    if (!lib || !lib.available || !Array.isArray(lib.animations)) {
      empty.hidden = false;
      ui.hidden = true;
      grid.innerHTML = "";
      $("screen-library-status").textContent = lib?.error || "未找到屏幕素材库。";
      return;
    }
    empty.hidden = true;
    ui.hidden = false;
    const totalFrames = lib.animations.reduce((sum, a) => sum + a.frameCount, 0);
    $("screen-library-status").textContent = `素材库：${lib.animationCount} 个预设，共 ${totalFrames} 帧 · ${lib.libraryPath}`;
    grid.innerHTML = lib.animations.map((a) => {
      return `<article class="screen-card" data-name="${escapeHTML(a.name)}">
        <div class="screen-card-head">
          <span class="screen-card-title" title="${escapeHTML(a.name)}">${escapeHTML(a.name)}</span>
          <span class="screen-card-meta">${escapeHTML(a.frameCount)} 帧 · ${escapeHTML(a.frameDelayMs)} ms</span>
        </div>
        <canvas width="${a.width}" height="${a.height}" aria-label="${escapeHTML(a.name)} 动画预览"></canvas>
        <div class="screen-card-foot">
          <span>${a.width}×${a.height}</span>
          <button class="ghost-button" type="button" data-screen-apply="${a.index}"${state.writeEnabled ? "" : " disabled title=\"只读模式不会发送屏幕写入\""}>${state.writeEnabled ? "应用" : "需写入模式"}</button>
        </div>
      </article>`;
    }).join("");
    const canvases = grid.querySelectorAll("canvas");
    lib.animations.forEach((a, i) => {
      const element = canvases[i].closest(".screen-card");
      const ctx = canvases[i].getContext("2d");
      const card = {
        anim: a, bytes: decodeBase64Bytes(a.framesBase64), canvas: canvases[i], ctx,
        imageData: ctx.createImageData(a.width, a.height), frameIndex: 0,
        lastDraw: performance.now(), element,
      };
      drawScreenFrame(card, 0);
      state.screenCards.push(card);
    });
    grid.querySelectorAll("[data-screen-apply]").forEach((button) => {
      button.addEventListener("click", () => applyScreenPreset(Number(button.dataset.screenApply)));
    });
    $("screen-filter").value = "";
    applyScreenFilter();
    startScreenAnimation();
  }

  async function loadScreenLibrary(force = false) {
    if (state.screenLibraryLoading) return;
    if (state.screenLibraryLoaded && !force) return;
    state.screenLibraryLoading = true;
    if (!$("screen-library-ui") || $("screen-library-ui").hidden) {
      $("screen-library-status").textContent = "正在读取素材库…";
    }
    try {
      state.screenLibrary = await requestJSON("/api/screen/library");
    } catch (error) {
      state.screenLibrary = { available: false, error: "读取素材库失败：" + error.message };
    } finally {
      state.screenLibraryLoaded = true;
      state.screenLibraryLoading = false;
      renderScreenLibrary();
    }
  }

  function renderScreenControls(snapshot) {
    const effect = snapshot && snapshot.oledEffect;
    const button = $("screen-animation-toggle");
    if (!effect || !state.writeEnabled) {
      button.hidden = true;
      return;
    }
    button.hidden = false;
    button.disabled = state.screenBusy;
    if (effect.mode === 66) button.textContent = "切换为时钟显示";
    else if (effect.mode === 64) button.textContent = "开启动画显示（USER）";
    else button.textContent = "切到 USER 动画显示";
  }

  async function applyScreenPreset(index) {
    if (!state.writeEnabled || !state.snapshot || state.screenBusy) return;
    const animation = state.screenLibrary?.animations?.find((a) => a.index === index);
    if (!animation) return;
    const blocks = animation.frameCount * Math.ceil((animation.width * animation.height * 3) / 56);
    const confirmed = window.confirm(
      `即将把屏幕素材库中的「${animation.name}」上传到键盘：${animation.frameCount} 帧，共 ${blocks} 个 Feature Report。\n\n` +
      "写入后会静默并回读屏幕状态；不会改灯效或键位。当前若不是 USER 动画显示，上传后还需手动开启动画显示。继续？"
    );
    if (!confirmed) return;
    state.screenBusy = true;
    const buttons = document.querySelectorAll("[data-screen-apply], #screen-animation-toggle");
    buttons.forEach((button) => { button.disabled = true; });
    try {
      const response = await fetch("/api/screen/apply", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, index }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `写入失败（HTTP ${response.status}）`);
      state.snapshot = payload.snapshot;
      renderSnapshot(payload.snapshot);
      showOnly("snapshot");
      const note = payload.animationMode ? "已发送并等待稳定，当前为 USER 动画模式。" : "已上传；当前不是 USER 动画模式，点“开启动画显示（USER）”后再显示。";
      toast(`已上传「${animation.name}」：${payload.upload.frames} 帧 / ${payload.upload.blocks} 块。${note}`);
    } catch (error) {
      toast("屏幕上传未确认：" + error.message);
    } finally {
      state.screenBusy = false;
      buttons.forEach((button) => { button.disabled = false; });
      if (state.snapshot) renderScreenControls(state.snapshot);
    }
  }

  async function toggleScreenAnimation() {
    if (!state.writeEnabled || !state.snapshot || !state.snapshot.oledEffect || state.screenBusy) return;
    const effect = state.snapshot.oledEffect;
    const on = effect.mode !== 66;
    const prompt = on
      ? `即将把屏幕切到 USER 动画显示（mode 66），显示已经上传的动画；不会重新上传帧。\n\n继续？`
      : `即将把屏幕切到时钟显示（mode 64），并发送本机当前时间。\n\n继续？`;
    if (!window.confirm(prompt)) return;
    state.screenBusy = true;
    const button = $("screen-animation-toggle");
    button.disabled = true;
    try {
      const response = await fetch("/api/screen/animation", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, on }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `屏幕模式切换失败（HTTP ${response.status}）`);
      state.snapshot = payload;
      renderSnapshot(payload);
      showOnly("snapshot");
      toast(on ? "屏幕已切到 USER 动画显示，并已回读确认。" : "屏幕已切到时钟显示并发送本地时间，已回读确认。");
    } catch (error) {
      toast("屏幕模式切换未确认：" + error.message);
    } finally {
      state.screenBusy = false;
      if (state.snapshot) renderScreenControls(state.snapshot);
    }
  }

  async function importScreenLibrary(file) {
    if (!file || state.screenBusy) return;
    state.screenBusy = true;
    const button = $("screen-import-button");
    button.disabled = true;
    try {
      const response = await fetch("/api/screen/import", {
        method: "POST",
        headers: { "Content-Type": "application/octet-stream", "X-Royalaxe-Import": "confirm" },
        body: file,
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `导入失败（HTTP ${response.status}）`);
      toast(`已导入 ${payload.animationCount} 个预设，共 ${payload.frameCount} 帧。`);
      await loadScreenLibrary(true);
    } catch (error) {
      toast("素材库导入失败：" + error.message);
    } finally {
      state.screenBusy = false;
      button.disabled = false;
      $("screen-import-file").value = "";
    }
  }

  async function quitDesktopClient() {
    if (!window.confirm("关闭 ROYALAXE Linux 本地控制台？\n\n关闭后这个页面将失去连接；需要时重新启动 royalaxe 即可。")) return;
    const button = $("quit-client");
    button.disabled = true;
    try {
      const response = await fetch("/api/quit", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Quit": "confirm" },
        body: "{}",
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `关闭失败（HTTP ${response.status}）`);
      document.title = "ROYALAXE Linux · 已退出";
      document.body.innerHTML = '<main class="shutdown-screen"><div class="brand-mark">R</div><h1>本地控制台已关闭</h1><p>可以关闭这个页面。<br />再次双击 <strong>royalaxe</strong> 即可重新打开。</p></main>';
    } catch (error) {
      button.disabled = false;
      toast("没有关闭：" + error.message);
    }
  }

  function renderSnapshot(snapshot) {
    const device = state.devices.find((d) => d.node === snapshot.path);
    renderDevices();
    renderStats(snapshot, device);
    const capabilities = Array.isArray(snapshot.writeCapabilities) ? snapshot.writeCapabilities : [];
    const writableCapabilities = state.writeEnabled ? capabilities : [];
    const canWrite = writableCapabilities.length > 0;
    $("lighting-panel").innerHTML = lightCard("主灯效", snapshot.mainLight, "main", writableCapabilities) +
      lightCard("侧灯效", snapshot.sideLight, "side", writableCapabilities);
    $("lighting-panel").querySelectorAll("button[data-brightness]").forEach((button) => {
      button.addEventListener("click", () => setBrightness(button.dataset.target, Number(button.dataset.brightness)));
    });
    $("lighting-panel").querySelectorAll("button[data-speed]").forEach((button) => {
      button.addEventListener("click", () => setSpeed(button.dataset.target, Number(button.dataset.speed)));
    });
    $("set-main-solid")?.addEventListener("click", setMainSolid);
    $("set-main-breath")?.addEventListener("click", setMainBreath);
    $("set-side-solid")?.addEventListener("click", setSideSolid);
    $("set-side-breath")?.addEventListener("click", setSideBreath);
    $("snapshot-pill").textContent = canWrite ? "控制台 · 已验证写入" : "只读";

    const screenEffect = snapshot.oledEffect;
    if (screenEffect) {
      $("screen-summary").textContent = `当前屏幕效果：${screenEffect.modeName}（mode ${screenEffect.mode}，value ${screenEffect.value}，option ${screenEffect.option}，RGB ${screenEffect.rgb}）。`;
    } else {
      $("screen-summary").textContent = "未读取到屏幕效果；该 GET 是可选的只读查询。";
    }
    renderScreenControls(snapshot);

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
    toast("已导出设备快照");
  }

  async function copyExport() {
    if (!state.snapshot) return;
    const text = JSON.stringify(state.snapshot, null, 2);
    try {
      await navigator.clipboard.writeText(text);
      toast("设备快照已复制");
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
  $("read-keymap").addEventListener("click", loadKeymap);
  $("screen-animation-toggle").addEventListener("click", toggleScreenAnimation);
  $("screen-import-button").addEventListener("click", () => $("screen-import-file").click());
  $("screen-import-file").addEventListener("change", (event) => {
    importScreenLibrary(event.target.files && event.target.files[0]);
  });
  $("screen-filter").addEventListener("input", applyScreenFilter);
  $("quit-client").addEventListener("click", quitDesktopClient);

  async function setBrightness(target, value) {
    if (!state.writeEnabled || !state.snapshot || state.writeBusy) return;
    const capability = target === "main" ? "mainLight.brightness" : "sideLight.brightness";
    const lightKey = target === "main" ? "mainLight" : "sideLight";
    const targetName = target === "main" ? "主灯" : "侧灯";
    const light = state.snapshot[lightKey];
    if (!Array.isArray(state.snapshot.writeCapabilities) ||
        !state.snapshot.writeCapabilities.includes(capability) ||
        !light || value === light.brightness) return;
    const old = light.brightness;
    const confirmed = window.confirm(
      `即将发送已验证的${targetName}亮度写入：${old} → ${value}。\n\n` +
      "写入后程序会至少 3 秒不发送任何命令，再回读状态。\n不会发送其他写入。继续？"
    );
    if (!confirmed) return;
    state.writeBusy = true;
    $("lighting-panel").querySelectorAll("button[data-brightness]").forEach((button) => { button.disabled = true; });
    try {
      const response = await fetch("/api/light/brightness", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, target, brightness: value }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `写入失败（HTTP ${response.status}）`);
      state.snapshot = payload;
      renderSnapshot(payload);
      showOnly("snapshot");
      toast(`${targetName}亮度已写入并回读确认：${old} → ${value}`);
    } catch (error) {
      toast("写入未确认：" + error.message);
    } finally {
      state.writeBusy = false;
      $("lighting-panel").querySelectorAll("button[data-brightness]").forEach((button) => { button.disabled = false; });
    }
  }

  async function setSpeed(target, value) {
    if (!state.writeEnabled || !state.snapshot || state.writeBusy) return;
    const lightKey = target === "main" ? "mainLight" : "sideLight";
    const targetName = target === "main" ? "主灯" : "侧灯";
    const light = state.snapshot[lightKey];
    if (!Array.isArray(state.snapshot.writeCapabilities) ||
        !state.snapshot.writeCapabilities.includes(lightKey + ".speed") ||
        !light || value === light.speed) return;
    const old = light.speed;
    const confirmed = window.confirm(
      `即将发送已验证的${targetName}速度写入：${old} → ${value}。\n\n` +
      "写入后程序会至少 3 秒不发送任何命令，再回读状态。\n不会发送其他写入。继续？"
    );
    if (!confirmed) return;
    state.writeBusy = true;
    $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed]").forEach((button) => { button.disabled = true; });
    try {
      const response = await fetch("/api/light/speed", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, target, speed: value }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `写入失败（HTTP ${response.status}）`);
      state.snapshot = payload;
      renderSnapshot(payload);
      showOnly("snapshot");
      toast(`${targetName}速度已写入并回读确认：${old} → ${value}`);
    } catch (error) {
      toast("写入未确认：" + error.message);
    } finally {
      state.writeBusy = false;
      $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed]").forEach((button) => { button.disabled = false; });
    }
  }

  async function setMainSolid() {
    if (!state.writeEnabled || !state.snapshot || state.writeBusy || !state.snapshot.mainLight) return;
    if (!Array.isArray(state.snapshot.writeCapabilities) ||
        !state.snapshot.writeCapabilities.includes("mainLight.alwaysOn")) return;
    const colorInput = $("main-solid-color");
    const color = (colorInput?.value || "").toUpperCase();
    if (!/^#[0-9A-F]{6}$/.test(color)) return;
    const confirmed = window.confirm(
      `即将把主灯切换为常亮，颜色 ${color}，亮度 ${state.snapshot.mainLight.brightness}。\n\n` +
      "写入后程序会至少 3 秒不发送任何命令，再回读状态。\n不会发送其他写入。继续？"
    );
    if (!confirmed) return;
    state.writeBusy = true;
    $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid").forEach((button) => { button.disabled = true; });
    try {
      const response = await fetch("/api/light/solid", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, color, brightness: state.snapshot.mainLight.brightness }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `写入失败（HTTP ${response.status}）`);
      state.snapshot = payload;
      renderSnapshot(payload);
      showOnly("snapshot");
      toast(`主灯已设为常亮：${color}`);
    } catch (error) {
      toast("写入未确认：" + error.message);
    } finally {
      state.writeBusy = false;
      $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid").forEach((button) => { button.disabled = false; });
    }
  }

  async function setMainBreath() {
    if (!state.writeEnabled || !state.snapshot || state.writeBusy || !state.snapshot.mainLight) return;
    if (!Array.isArray(state.snapshot.writeCapabilities) ||
        !state.snapshot.writeCapabilities.includes("mainLight.breath")) return;
    const colorInput = $("main-solid-color");
    const color = (colorInput?.value || "").toUpperCase();
    if (!/^#[0-9A-F]{6}$/.test(color)) return;
    const brightness = state.snapshot.mainLight.brightness;
    const speed = state.snapshot.mainLight.speed;
    const confirmed = window.confirm(
      `即将把主灯切换为呼吸，颜色 ${color}，亮度 ${brightness}，速度 ${speed}。\n\n` +
      "写入后程序会至少 3 秒不发送任何命令，再回读状态。\n不会发送其他写入。继续？"
    );
    if (!confirmed) return;
    state.writeBusy = true;
    $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid,#set-main-breath").forEach((button) => { button.disabled = true; });
    try {
      const response = await fetch("/api/light/breath", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, color, brightness }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `写入失败（HTTP ${response.status}）`);
      state.snapshot = payload;
      renderSnapshot(payload);
      showOnly("snapshot");
      toast(`主灯已设为呼吸：${color}`);
    } catch (error) {
      toast("写入未确认：" + error.message);
    } finally {
      state.writeBusy = false;
      $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid,#set-main-breath").forEach((button) => { button.disabled = false; });
    }
  }

  async function setSideSolid() {
    if (!state.writeEnabled || !state.snapshot || state.writeBusy || !state.snapshot.sideLight) return;
    if (!Array.isArray(state.snapshot.writeCapabilities) ||
        !state.snapshot.writeCapabilities.includes("sideLight.alwaysOn")) return;
    const colorInput = $("side-solid-color");
    const color = (colorInput?.value || "").toUpperCase();
    if (!/^#[0-9A-F]{6}$/.test(color)) return;
    const brightness = state.snapshot.sideLight.brightness;
    const confirmed = window.confirm(
      `即将把侧灯切换为常亮，颜色 ${color}，亮度 ${brightness}。\n\n` +
      "写入后程序会至少 3 秒不发送任何命令，再回读状态。\n不会发送其他写入。继续？"
    );
    if (!confirmed) return;
    state.writeBusy = true;
    $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid,#set-main-breath,#set-side-solid").forEach((button) => { button.disabled = true; });
    try {
      const response = await fetch("/api/light/side-solid", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, color, brightness }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `写入失败（HTTP ${response.status}）`);
      state.snapshot = payload;
      renderSnapshot(payload);
      showOnly("snapshot");
      toast(`侧灯已设为常亮：${color}`);
    } catch (error) {
      toast("写入未确认：" + error.message);
    } finally {
      state.writeBusy = false;
      $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid,#set-main-breath,#set-side-solid").forEach((button) => { button.disabled = false; });
    }
  }

  async function setSideBreath() {
    if (!state.writeEnabled || !state.snapshot || state.writeBusy || !state.snapshot.sideLight) return;
    if (!Array.isArray(state.snapshot.writeCapabilities) ||
        !state.snapshot.writeCapabilities.includes("sideLight.breath")) return;
    const colorInput = $("side-solid-color");
    const color = (colorInput?.value || "").toUpperCase();
    if (!/^#[0-9A-F]{6}$/.test(color)) return;
    const brightness = state.snapshot.sideLight.brightness;
    const confirmed = window.confirm(
      `即将把侧灯切换为呼吸（固定已验证速度 2），颜色 ${color}，亮度 ${brightness}。\n\n` +
      "写入后程序会至少 3 秒不发送任何命令，再回读状态。\n不会发送其他写入。继续？"
    );
    if (!confirmed) return;
    state.writeBusy = true;
    $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid,#set-main-breath,#set-side-solid,#set-side-breath").forEach((button) => { button.disabled = true; });
    try {
      const response = await fetch("/api/light/side-breath", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Royalaxe-Write": "confirm" },
        body: JSON.stringify({ node: state.snapshot.path, color, brightness }),
      });
      let payload;
      try { payload = await response.json(); }
      catch { throw new Error(`服务返回 HTTP ${response.status}`); }
      if (!response.ok) throw new Error(payload.error || `写入失败（HTTP ${response.status}）`);
      state.snapshot = payload;
      renderSnapshot(payload);
      showOnly("snapshot");
      toast(`侧灯已设为呼吸：${color}`);
    } catch (error) {
      toast("写入未确认：" + error.message);
    } finally {
      state.writeBusy = false;
      $("lighting-panel").querySelectorAll("button[data-brightness],button[data-speed],#set-main-solid,#set-main-breath,#set-side-solid,#set-side-breath").forEach((button) => { button.disabled = false; });
    }
  }

  requestJSON("/api/info").then((info) => {
    $("app-version").textContent = "v" + info.version;
    state.writeEnabled = Boolean(info.writeEnabled);
    $("mode-pill-text").textContent = state.writeEnabled ? "控制台 · 已验证写入" : "只读预览";
    $("mode-eyebrow").textContent = state.writeEnabled ? "LOCAL CONTROL DECK · VALIDATED WRITES" : "READ-ONLY · FIELD TEST BUILD";
    $("write-mode-note").textContent = state.writeEnabled
      ? "已验证的灯光与屏幕控制已开启；每次写入仍需在界面里确认，且只对 XL98 / 固件 0x0113 生效。"
      : "只读模式：不会发送灯光或屏幕 SET。屏幕素材库仍可导入和预览。";
    $("write-note").textContent = state.writeEnabled
      ? "灯光与屏幕素材库写入已实机验证；改键、宏、自定义画板与刷机仍未开放。"
      : "只读模式：屏幕素材库可导入预览；改键、宏与刷机未开放。";
    if (!state.writeEnabled) {
      $("welcome-copy").textContent = "这是独立编写的 Linux 客户端只读控制台。它通过内核 hidraw 直接读取固件、电量、回报率、配置档和灯效状态；本次启动没有开启灯光或屏幕写入。";
    }
    document.title = state.writeEnabled ? "ROYALAXE Linux · 本地控制台" : "ROYALAXE Linux · 只读仪表盘";
    if (state.snapshot) renderSnapshot(state.snapshot);
    if (state.screenLibraryLoaded) renderScreenLibrary();
    else loadScreenLibrary(false);
  }).catch(() => {});
  loadScreenLibrary(false);
  refreshDevices(false);
})();

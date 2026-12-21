(() => {
  const ALL_RULES = [
    { key: "vendor", label: "업체별 (키워드 자동 분류)" },
    { key: "date", label: "날짜별 (연/월/일)" },
    { key: "category", label: "분야별 (CAD · CAM · CAE · 도면)" },
    { key: "extension", label: "확장자별 (STEP, DWG, NC 등)" },
    { key: "source_folder", label: "기존 하위 폴더 구조 유지" },
  ];

  let ruleState = []; // [{ key, label, enabled }]
  let vendorRules = [];
  let scanResult = null;
  let activeTab = "all";
  let confirmCallback = null;
  let toastTimer = null;
  let latestUndoRunId = null;
  let lastWindowSig = "";

  const $ = (id) => document.getElementById(id);

  function showToast(msg, type = "info") {
    const el = $("toast");
    el.textContent = msg;
    el.className = "toast" + (type === "error" ? " error" : type === "success" ? " success" : "");
    el.classList.remove("hidden");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.add("hidden"), 3400);
  }

  function formatBytes(bytes) {
    if (!bytes || bytes <= 0) return "0 B";
    const units = ["B", "KB", "MB", "GB", "TB"];
    let i = 0;
    let val = bytes;
    while (val >= 1024 && i < units.length - 1) {
      val /= 1024;
      i++;
    }
    return `${val.toFixed(i === 0 ? 0 : val >= 10 ? 1 : 2)} ${units[i]}`;
  }

  function escapeHtml(s) {
    return String(s ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  }

  async function api(url, opts = {}) {
    const res = await fetch(url, {
      headers: { "Content-Type": "application/json" },
      ...opts,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || `요청 실패 (${res.status})`);
    }
    return data;
  }

  function initRuleState(order) {
    const active = Array.isArray(order) ? order : ["vendor", "date", "category"];
    const used = new Set();
    const list = [];
    for (const key of active) {
      const def = ALL_RULES.find((r) => r.key === key);
      if (def && !used.has(key)) {
        list.push({ ...def, enabled: true });
        used.add(key);
      }
    }
    for (const def of ALL_RULES) {
      if (!used.has(def.key)) {
        list.push({ ...def, enabled: false });
      }
    }
    ruleState = list;
    renderRuleList();
  }

  function renderRuleList() {
    const ul = $("ruleOrderList");
    ul.innerHTML = "";
    ruleState.forEach((r, idx) => {
      const li = document.createElement("li");
      li.className = "rule-item" + (r.enabled ? "" : " disabled");
      li.innerHTML = `
        <label>
          <input type="checkbox" ${r.enabled ? "checked" : ""} data-idx="${idx}" />
          <span>${escapeHtml(r.label)}</span>
        </label>
        <div class="rule-move-btns">
          <button type="button" class="icon-btn" data-move="up" data-idx="${idx}" title="위로" ${idx === 0 ? "disabled" : ""}>▲</button>
          <button type="button" class="icon-btn" data-move="down" data-idx="${idx}" title="아래로" ${idx === ruleState.length - 1 ? "disabled" : ""}>▼</button>
        </div>
      `;
      ul.appendChild(li);
    });

    ul.querySelectorAll('input[type="checkbox"]').forEach((cb) => {
      cb.addEventListener("change", (e) => {
        const i = Number(e.target.dataset.idx);
        ruleState[i].enabled = e.target.checked;
        renderRuleList();
        updatePathPreview();
      });
    });

    ul.querySelectorAll("button[data-move]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const i = Number(btn.dataset.idx);
        const dir = btn.dataset.move;
        const j = dir === "up" ? i - 1 : i + 1;
        if (j < 0 || j >= ruleState.length) return;
        const tmp = ruleState[i];
        ruleState[i] = ruleState[j];
        ruleState[j] = tmp;
        renderRuleList();
        updatePathPreview();
      });
    });

    updatePathPreview();
  }

  function updatePathPreview() {
    const base = ($("targetDir").value.trim() || $("sourceDir").value.trim() || "D:\\정리결과").replace(/[\\/]+$/, "");
    const dateFmt = $("dateFormat").value;
    const sampleDate = {
      "YYYY": "2026",
      "YYYY-MM": "2026-12",
      "YYYY/MM": "2026\\12",
      "YYYY-MM-DD": "2026-12-21",
    }[dateFmt] || "2026-12";

    const segs = [base];
    for (const r of ruleState) {
      if (!r.enabled) continue;
      if (r.key === "vendor") segs.push("현대자동차");
      else if (r.key === "date") segs.push(sampleDate);
      else if (r.key === "category") segs.push("CAD");
      else if (r.key === "extension") segs.push("STEP");
      else if (r.key === "source_folder") segs.push("기존폴더");
    }
    segs.push("브라켓_v2.step");
    $("pathPreview").textContent = segs.join("\\");
  }

  function renderVendors() {
    const box = $("vendorList");
    box.innerHTML = "";
    if (!vendorRules.length) {
      box.innerHTML = `<div class="hint">등록된 업체 규칙이 없습니다. "+ 업체 추가"로 추가하세요.</div>`;
      return;
    }
    vendorRules.forEach((v, idx) => {
      const row = document.createElement("div");
      row.className = "vendor-row";
      row.innerHTML = `
        <input type="text" placeholder="업체 폴더명" value="${escapeHtml(v.name)}" data-vidx="${idx}" data-field="name" />
        <input type="text" placeholder="키워드 (쉼표 구분)" value="${escapeHtml((v.keywords || []).join(", "))}" data-vidx="${idx}" data-field="keywords" />
        <button type="button" class="icon-btn danger" data-vdel="${idx}" title="삭제">✕</button>
      `;
      box.appendChild(row);
    });

    box.querySelectorAll("input").forEach((inp) => {
      inp.addEventListener("input", (e) => {
        const i = Number(e.target.dataset.vidx);
        const f = e.target.dataset.field;
        if (f === "name") {
          vendorRules[i].name = e.target.value;
        } else {
          vendorRules[i].keywords = e.target.value
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean);
        }
      });
    });

    box.querySelectorAll("button[data-vdel]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const i = Number(btn.dataset.vdel);
        vendorRules.splice(i, 1);
        renderVendors();
      });
    });
  }

  function applyConfigToUI(cfg) {
    $("sourceDir").value = cfg.sourceDir || "";
    $("targetDir").value = cfg.targetDir || "";
    $("mode").value = cfg.mode || "move";
    $("conflictPolicy").value = cfg.conflictPolicy || "rename";
    $("includeSubdirs").checked = cfg.includeSubdirs !== false;
    $("ignoreHidden").checked = cfg.ignoreHidden !== false;
    $("dateSource").value = cfg.dateSource || "filename_or_mod";
    $("dateFormat").value = cfg.dateFormat || "YYYY-MM";
    $("unknownVendor").value = cfg.unknownVendor || "미분류_업체";
    $("excludeDirs").value = (cfg.excludeDirs || []).join(", ");
    $("vendorFromTopSubdir").checked = cfg.vendorFromTopSubdir !== false;
    $("vendorFromPath").checked = cfg.vendorFromPath !== false;
    $("detectDupes").checked = cfg.detectDupes !== false;
    $("dupeKeep").value = cfg.dupeKeep || "newest";
    $("dupeAction").value = cfg.dupeAction || "quarantine";
    $("detectDummy").checked = cfg.detectDummy !== false;
    $("dummyZeroByte").checked = cfg.dummyZeroByte !== false;
    $("dummyTempLock").checked = cfg.dummyTempLock !== false;
    $("dummyCadBackup").checked = cfg.dummyCadBackup !== false;
    $("dummyCaeInterim").checked = !!cfg.dummyCaeInterim;
    $("dummyOsJunk").checked = cfg.dummyOSJunk !== false;
    $("dummyCustomGlob").value = (cfg.dummyCustomGlob || []).join(", ");
    $("dummyAction").value = cfg.dummyAction || "quarantine";

    vendorRules = (cfg.vendorRules || []).map((v) => ({
      name: v.name || "",
      keywords: Array.isArray(v.keywords) ? [...v.keywords] : [],
    }));
    initRuleState(cfg.ruleOrder);
    renderVendors();
    syncOptionVisibility();
  }

  function collectConfigFromUI() {
    return {
      sourceDir: $("sourceDir").value.trim(),
      targetDir: $("targetDir").value.trim(),
      mode: $("mode").value,
      ruleOrder: ruleState.filter((r) => r.enabled).map((r) => r.key),
      dateSource: $("dateSource").value,
      dateFormat: $("dateFormat").value,
      unknownVendor: $("unknownVendor").value.trim() || "미분류_업체",
      conflictPolicy: $("conflictPolicy").value,
      includeSubdirs: $("includeSubdirs").checked,
      ignoreHidden: $("ignoreHidden").checked,
      excludeDirs: $("excludeDirs").value.split(",").map((s) => s.trim()).filter(Boolean),
      vendorRules: vendorRules
        .map((v) => ({ name: (v.name || "").trim(), keywords: (v.keywords || []).filter(Boolean) }))
        .filter((v) => v.name && v.keywords.length > 0),
      vendorFromTopSubdir: $("vendorFromTopSubdir").checked,
      vendorFromPath: $("vendorFromPath").checked,
      detectDupes: $("detectDupes").checked,
      dupeKeep: $("dupeKeep").value,
      dupeMinBytes: 1,
      dupeAction: $("dupeAction").value,
      detectDummy: $("detectDummy").checked,
      dummyZeroByte: $("dummyZeroByte").checked,
      dummyTempLock: $("dummyTempLock").checked,
      dummyCadBackup: $("dummyCadBackup").checked,
      dummyCaeInterim: $("dummyCaeInterim").checked,
      dummyOSJunk: $("dummyOsJunk").checked,
      dummyCustomGlob: $("dummyCustomGlob").value.split(",").map((s) => s.trim()).filter(Boolean),
      dummyAction: $("dummyAction").value,
    };
  }

  function syncOptionVisibility() {
    $("dupeOptions").style.opacity = $("detectDupes").checked ? "1" : "0.45";
    $("dummyOptions").style.opacity = $("detectDummy").checked ? "1" : "0.45";
  }

  function updateKPIs() {
    if (!scanResult) {
      $("kpiTotal").textContent = "0";
      $("kpiTotalSize").textContent = "0 B";
      $("kpiMove").textContent = "0";
      $("kpiMoveSize").textContent = "0 B";
      $("kpiDupe").textContent = "0";
      $("kpiDupeSize").textContent = "0 B";
      $("kpiDummy").textContent = "0";
      $("kpiDummySize").textContent = "0 B";
      $("kpiReclaim").textContent = "0 B";
      $("kpiDuration").textContent = "대기 중";
      $("tabCountAll").textContent = "0";
      $("tabCountMove").textContent = "0";
      $("tabCountDupe").textContent = "0";
      $("tabCountDummy").textContent = "0";
      $("btnExecute").disabled = true;
      return;
    }
    const s = scanResult.summary;
    $("kpiTotal").textContent = s.totalFiles.toLocaleString();
    $("kpiTotalSize").textContent = formatBytes(s.totalBytes);
    $("kpiMove").textContent = s.moveCount.toLocaleString();
    $("kpiMoveSize").textContent = formatBytes(s.moveBytes);
    $("kpiDupe").textContent = s.duplicateCount.toLocaleString();
    $("kpiDupeSize").textContent = formatBytes(s.duplicateBytes);
    $("kpiDummy").textContent = s.dummyCount.toLocaleString();
    $("kpiDummySize").textContent = formatBytes(s.dummyBytes);
    $("kpiReclaim").textContent = formatBytes(s.reclaimBytes);
    $("kpiDuration").textContent = `스캔 ${s.scanDurationMs}ms`;

    $("tabCountAll").textContent = scanResult.items.length;
    $("tabCountMove").textContent = s.moveCount;
    $("tabCountDupe").textContent = s.duplicateCount;
    $("tabCountDummy").textContent = s.dummyCount;

    const selectedCount = scanResult.items.filter((it) => it.selected && it.type !== "skip").length;
    $("btnExecute").disabled = selectedCount === 0;
    $("btnExecute").textContent = selectedCount > 0 ? `선택 항목 정리 실행 (${selectedCount})` : "선택 항목 정리 실행";
  }

  function getFilteredItems() {
    if (!scanResult) return [];
    const q = $("searchInput").value.trim().toLowerCase();
    return scanResult.items.filter((it) => {
      if (activeTab === "move" && it.type !== "move") return false;
      if (activeTab === "duplicate" && it.type !== "duplicate") return false;
      if (activeTab === "dummy" && it.type !== "dummy") return false;
      if (q) {
        const hay = `${it.fileName} ${it.vendor} ${it.category} ${it.relSourcePath} ${it.relTargetPath || ""} ${it.reason}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }

  function renderTable() {
    const tbody = $("resultTbody");
    if (!scanResult) {
      tbody.innerHTML = `<tr class="empty-row"><td colspan="6">스캔 결과가 여기에 표시됩니다. 실제 파일은 실행 버튼을 누르기 전까지 변경되지 않습니다.</td></tr>`;
      return;
    }
    const items = getFilteredItems();
    if (!items.length) {
      tbody.innerHTML = `<tr class="empty-row"><td colspan="6">조건에 해당하는 파일이 없습니다.</td></tr>`;
      return;
    }

    const typeLabel = {
      move: `<span class="pill pill-move">이동</span>`,
      duplicate: `<span class="pill pill-duplicate">중복</span>`,
      dummy: `<span class="pill pill-dummy">더미</span>`,
      skip: `<span class="pill pill-skip">건너뜀</span>`,
    };

    const modeLabel = $("mode").value === "copy" ? "복사" : "이동";
    typeLabel.move = `<span class="pill pill-move">${modeLabel}</span>`;

    const MAX_RENDER = 500;
    const slice = items.slice(0, MAX_RENDER);
    const rows = slice.map((it) => {
      const checked = it.selected ? "checked" : "";
      const disabled = it.type === "skip" ? "disabled" : "";
      let pathHtml = "";
      if (it.type === "move") {
        pathHtml = `<div class="path-target">→ ${escapeHtml(it.relTargetPath || it.targetPath)}</div><div class="path-reason">${escapeHtml(it.reason)}</div>`;
      } else {
        const actionHint =
          it.type === "duplicate"
            ? $("dupeAction").value === "delete" ? "[영구 삭제]" : "[안전 보관함 이동]"
            : it.type === "dummy"
            ? $("dummyAction").value === "delete" ? "[영구 삭제]" : "[안전 보관함 이동]"
            : "";
        pathHtml = `<div class="path-reason">${escapeHtml(actionHint)} ${escapeHtml(it.reason)}</div>`;
      }
      return `
        <tr>
          <td class="col-check"><input type="checkbox" class="item-cb" data-id="${escapeHtml(it.id)}" ${checked} ${disabled} /></td>
          <td class="col-status">${typeLabel[it.type] || it.type}</td>
          <td class="col-file">
            <div class="file-name">${escapeHtml(it.fileName)}</div>
            <div class="file-sub">${escapeHtml(it.relSourcePath)}</div>
          </td>
          <td class="col-meta">
            <div class="meta-cat">${escapeHtml(it.category)}</div>
            <div class="meta-vendor">${escapeHtml(it.vendor)} · ${escapeHtml(it.dateBucket)}</div>
          </td>
          <td class="col-path">${pathHtml}</td>
          <td class="col-size">${formatBytes(it.size)}</td>
        </tr>
      `;
    });

    if (items.length > MAX_RENDER) {
      rows.push(`<tr class="empty-row"><td colspan="6">성능을 위해 상위 ${MAX_RENDER}개만 표시 중입니다 (전체 ${items.length}개 · 검색으로 좁힐 수 있습니다).</td></tr>`);
    }

    tbody.innerHTML = rows.join("");
    tbody.querySelectorAll(".item-cb").forEach((cb) => {
      cb.addEventListener("change", (e) => {
        const id = e.target.dataset.id;
        const found = scanResult.items.find((x) => x.id === id);
        if (found) found.selected = e.target.checked;
        updateKPIs();
      });
    });
  }

  function syncQuickUndoFromList(list) {
    const latest = Array.isArray(list) ? list.find((m) => m && !m.undone) : null;
    latestUndoRunId = latest ? latest.runId : null;
    const btn = $("btnQuickUndo");
    if (!btn) return;
    btn.disabled = !latestUndoRunId;
    btn.title = latestUndoRunId
      ? `직전 정리 작업(${latestUndoRunId})을 원래 위치로 복원`
      : "복원할 직전 정리 작업이 없습니다.";
  }

  async function refreshQuickUndoState() {
    try {
      const list = await api("/api/history");
      syncQuickUndoFromList(list);
    } catch (_) {
      syncQuickUndoFromList([]);
    }
  }

  async function loadHistory() {
    const listBox = $("historyList");
    listBox.innerHTML = `<div class="hint">실행 기록을 불러오는 중...</div>`;
    try {
      const list = await api("/api/history");
      syncQuickUndoFromList(list);
      if (!list.length) {
        listBox.innerHTML = `<div class="empty-row" style="padding:36px;text-align:center;color:#64748b;">아직 실행된 정리 기록이 없습니다.</div>`;
        return;
      }
      listBox.innerHTML = list
        .map((m) => {
          const dt = new Date(m.timestamp).toLocaleString("ko-KR");
          const status = m.undone ? `<span class="pill pill-skip">복원됨</span>` : `<span class="pill pill-move">완료</span>`;
          return `
            <div class="history-card">
              <div>
                <div class="history-title">${status} &nbsp;${escapeHtml(m.runId)} (${dt})</div>
                <div class="history-meta">
                  성공 ${m.successCount}건 (이동/복사 ${m.movedCount} · 중복 ${m.dupeCount} · 더미 ${m.dummyCount} · 영구삭제 ${m.deletedCount})
                  ${m.failCount ? `· 실패 ${m.failCount}건` : ""}
                  · 빈 폴더 ${m.removedDirs || 0}개 삭제
                </div>
                <div class="history-meta">대상: ${escapeHtml(m.targetDir)}</div>
              </div>
              <div class="history-actions">
                <button class="btn btn-secondary btn-sm" data-open="${escapeHtml(m.targetDir)}">폴더 열기</button>
                ${m.undone ? "" : `<button class="btn btn-primary btn-sm" data-undo="${escapeHtml(m.runId)}">실행 취소(복원)</button>`}
              </div>
            </div>
          `;
        })
        .join("");

      listBox.querySelectorAll("button[data-open]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          try {
            await api("/api/open-folder", {
              method: "POST",
              body: JSON.stringify({ path: btn.dataset.open }),
            });
          } catch (err) {
            showToast(err.message, "error");
          }
        });
      });

      listBox.querySelectorAll("button[data-undo]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const runId = btn.dataset.undo;
          openConfirmModal(
            "실행 취소 및 파일 복원",
            `<p><strong>${escapeHtml(runId)}</strong> 작업으로 이동하거나 안전 보관함으로 옮긴 파일을 원래 위치로 복원합니다.</p>
             <div class="modal-safe">※ 영구 삭제된 파일은 복원할 수 없습니다.</div>`,
            async () => {
              try {
                const res = await api("/api/undo", {
                  method: "POST",
                  body: JSON.stringify({ runId }),
                });
                showToast(`복원 완료: ${res.restoredCount}건 복원, 복사본 ${res.removedCopies}건 제거`, "success");
                loadHistory();
              } catch (err) {
                showToast(err.message, "error");
              }
            }
          );
        });
      });
    } catch (err) {
      listBox.innerHTML = `<div class="hint">${escapeHtml(err.message)}</div>`;
    }
  }

  function openConfirmModal(title, htmlBody, onConfirm, isDanger = false) {
    $("modalTitle").textContent = title;
    $("modalBody").innerHTML = htmlBody;
    const btn = $("btnModalConfirm");
    btn.className = isDanger ? "btn btn-danger" : "btn btn-primary";
    confirmCallback = onConfirm;
    $("confirmModal").classList.remove("hidden");
  }

  function closeModal() {
    $("confirmModal").classList.add("hidden");
    confirmCallback = null;
  }

  async function doScan() {
    const cfg = collectConfigFromUI();
    if (!cfg.sourceDir) {
      showToast("먼저 정리할 원본 폴더를 입력하거나 선택해 주세요.", "error");
      return;
    }
    $("btnScan").disabled = true;
    $("btnScan").textContent = "스캔 중...";
    $("statusText").textContent = "폴더 구조 분석 및 SHA-256 중복 파일 검사 중입니다...";
    try {
      scanResult = await api("/api/scan", {
        method: "POST",
        body: JSON.stringify(cfg),
      });
      if (activeTab === "history") switchTab("all");
      updateKPIs();
      renderTable();
      const s = scanResult.summary;
      $("statusText").innerHTML = `스캔 완료: 총 <strong>${s.totalFiles}개</strong> 파일 (이동 ${s.moveCount} · 중복 ${s.duplicateCount} · 더미 ${s.dummyCount})`;
      if (scanResult.warnings && scanResult.warnings.length) {
        showToast(`스캔 완료 (주의 ${scanResult.warnings.length}건 발생)`, "info");
      } else {
        showToast("미리보기 스캔이 완료되었습니다.", "success");
      }
    } catch (err) {
      showToast(err.message, "error");
      $("statusText").textContent = `스캔 오류: ${err.message}`;
    } finally {
      $("btnScan").disabled = false;
      $("btnScan").textContent = "미리보기 스캔";
    }
  }

  function requestExecute() {
    if (!scanResult) return;
    const selected = scanResult.items.filter((it) => it.selected && it.type !== "skip");
    if (!selected.length) return;

    const cfg = collectConfigFromUI();
    const moveCount = selected.filter((x) => x.type === "move").length;
    const dupeCount = selected.filter((x) => x.type === "duplicate").length;
    const dummyCount = selected.filter((x) => x.type === "dummy").length;
    const hasPermDelete =
      (dupeCount > 0 && cfg.dupeAction === "delete") ||
      (dummyCount > 0 && cfg.dummyAction === "delete");

    const warnHtml = hasPermDelete
      ? `<div class="modal-warn">주의: '영구 삭제' 옵션이 선택되어 있습니다. 삭제된 파일은 복원할 수 없습니다!</div>`
      : `<div class="modal-safe">중복/더미 파일은 <strong>_정리보관함</strong>으로 안전하게 이동되며, 언제든 '실행 기록 / 복원' 탭에서 되돌릴 수 있습니다.</div>`;

    openConfirmModal(
      "선택 항목 정리 실행",
      `<p>선택된 총 <strong>${selected.length}개</strong> 파일에 대해 작업을 실행합니다.</p>
       <ul>
         <li>분류 ${cfg.mode === "copy" ? "복사" : "이동"}: <strong>${moveCount}개</strong></li>
         <li>중복 파일 (${cfg.dupeAction === "delete" ? "영구 삭제" : "안전 보관"}): <strong>${dupeCount}개</strong></li>
         <li>더미 파일 (${cfg.dummyAction === "delete" ? "영구 삭제" : "안전 보관"}): <strong>${dummyCount}개</strong></li>
       </ul>
       ${warnHtml}`,
      async () => {
        $("btnExecute").disabled = true;
        $("statusText").textContent = "파일 정리를 실행하고 있습니다...";
        try {
          const manifest = await api("/api/execute", {
            method: "POST",
            body: JSON.stringify({
              mode: cfg.mode,
              dupeAction: cfg.dupeAction,
              dummyAction: cfg.dummyAction,
              quarantineDir: "",
              conflict: cfg.conflictPolicy,
              cleanEmptyDir: $("cleanEmptyDir").checked,
              sourceDir: scanResult.config.sourceDir,
              targetDir: scanResult.config.targetDir,
              unknownVendor: scanResult.config.unknownVendor || "미분류_업체",
              items: selected,
            }),
          });
          showToast(`정리 완료! 성공 ${manifest.successCount}건 / 실패 ${manifest.failCount}건`, "success");
          $("statusText").innerHTML = `정리 완료 (${manifest.runId}): 성공 <strong>${manifest.successCount}건</strong>, 실패 ${manifest.failCount}건 · 우측 <strong>직전 작업 원상 복구</strong>로 되돌릴 수 있습니다.`;
          scanResult = null;
          updateKPIs();
          refreshQuickUndoState();
          switchTab("history");
        } catch (err) {
          showToast(err.message, "error");
        }
      },
      hasPermDelete
    );
  }

  function switchTab(tab) {
    activeTab = tab;
    document.querySelectorAll(".tab").forEach((el) => {
      el.classList.toggle("active", el.dataset.tab === tab);
    });
    const isHistory = tab === "history";
    $("previewView").classList.toggle("hidden", isHistory);
    $("tableTools").classList.toggle("hidden", isHistory);
    $("historyView").classList.toggle("hidden", !isHistory);
    if (isHistory) loadHistory();
    else renderTable();
  }

  // Event wiring
  async function browseInto(inputId, btnId, title) {
    const btn = $(btnId);
    const origText = btn.textContent;
    btn.disabled = true;
    btn.textContent = "선택 중...";
    try {
      const res = await api("/api/browse", { method: "POST", body: JSON.stringify({ title }) });
      if (res.path) {
        $(inputId).value = res.path;
        updatePathPreview();
      }
    } catch (err) {
      showToast(err.message, "error");
    } finally {
      btn.disabled = false;
      btn.textContent = origText;
    }
  }

  $("btnBrowseSource").addEventListener("click", () => {
    browseInto("sourceDir", "btnBrowseSource", "정리할 원본 폴더를 선택하세요");
  });

  $("btnBrowseTarget").addEventListener("click", () => {
    browseInto("targetDir", "btnBrowseTarget", "저장할 대상 폴더를 선택하세요");
  });

  $("sourceDir").addEventListener("input", updatePathPreview);
  $("targetDir").addEventListener("input", updatePathPreview);
  $("dateFormat").addEventListener("change", updatePathPreview);
  $("detectDupes").addEventListener("change", syncOptionVisibility);
  $("detectDummy").addEventListener("change", syncOptionVisibility);
  $("dupeAction").addEventListener("change", renderTable);
  $("dummyAction").addEventListener("change", renderTable);
  $("mode").addEventListener("change", renderTable);

  $("btnAddVendor").addEventListener("click", () => {
    vendorRules.push({ name: "", keywords: [] });
    renderVendors();
  });

  $("btnSaveConfig").addEventListener("click", async () => {
    try {
      await api("/api/config", { method: "POST", body: JSON.stringify(collectConfigFromUI()) });
      showToast("설정이 config.json에 저장되었습니다.", "success");
    } catch (err) {
      showToast(err.message, "error");
    }
  });

  $("btnResetConfig").addEventListener("click", async () => {
    try {
      const def = await api("/api/config/reset", { method: "POST" });
      applyConfigToUI(def);
      showToast("기본 설정으로 복원되었습니다.", "success");
    } catch (err) {
      showToast(err.message, "error");
    }
  });

  // Track window position/size changes and persist to config.json for the next launch.
  let lastSavedBounds = null;
  let windowSaveTimer = null;

  function getWindowBounds() {
    const rawX = typeof window.screenX === "number" ? window.screenX : window.screenLeft;
    const rawY = typeof window.screenY === "number" ? window.screenY : window.screenTop;
    const x = Math.round(rawX || 0);
    const y = Math.round(rawY || 0);
    const width = Math.round(window.outerWidth || 0);
    const height = Math.round(window.outerHeight || 0);
    if (width < 500 || height < 360) return null;
    if (x <= -10000 || y <= -10000) return null;
    return { x, y, width, height };
  }

  function boundsEqual(a, b) {
    return !!(a && b && a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height);
  }

  function saveWindowBounds(force = false) {
    const b = getWindowBounds();
    if (!b) return;
    if (!force && boundsEqual(b, lastSavedBounds)) return;
    lastSavedBounds = b;
    const payload = JSON.stringify(b);
    if (force && navigator.sendBeacon) {
      try {
        const blob = new Blob([payload], { type: "application/json" });
        if (navigator.sendBeacon("/api/window-state", blob)) return;
      } catch (_) {
        // Fallback to keepalive fetch below
      }
    }
    fetch("/api/window-state", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: payload,
      keepalive: true,
    }).catch(() => {});
  }

  function scheduleSaveWindowBounds() {
    clearTimeout(windowSaveTimer);
    windowSaveTimer = setTimeout(() => saveWindowBounds(false), 300);
  }

  function sendHeartbeat() {
    if (closingSent) return;
    const payload = JSON.stringify({ hidden: document.visibilityState === "hidden" });
    fetch("/api/heartbeat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: payload,
      keepalive: true,
    }).catch(() => {});
  }

  let closingSent = false;
  function notifyWindowClosing() {
    if (closingSent) return;
    closingSent = true;
    const payload = JSON.stringify({ closing: true });
    if (navigator.sendBeacon) {
      try {
        const blob = new Blob([payload], { type: "application/json" });
        if (navigator.sendBeacon("/api/closing", blob)) return;
      } catch (_) {
        // Fallback to keepalive fetch below
      }
    }
    fetch("/api/closing", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: payload,
      keepalive: true,
    }).catch(() => {});
  }

  window.addEventListener("resize", scheduleSaveWindowBounds);
  window.addEventListener("beforeunload", () => {
    saveWindowBounds(true);
    notifyWindowClosing();
  });
  window.addEventListener("pagehide", () => {
    saveWindowBounds(true);
    notifyWindowClosing();
  });
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") saveWindowBounds(true);
    sendHeartbeat();
  });

  $("btnHelp").addEventListener("click", async () => {
    try {
      await api("/api/open-manual", { method: "POST" });
    } catch (err) {
      showToast(err.message, "error");
    }
  });

  $("btnShutdown").addEventListener("click", async () => {
    closingSent = true;
    saveWindowBounds(true);
    try {
      await api("/api/shutdown", { method: "POST" });
      window.close();
      document.body.innerHTML = `<div style="padding:48px;text-align:center;font-family:sans-serif;"><h2>프로그램이 종료되었습니다.</h2><p>이 창을 닫아주세요.</p></div>`;
    } catch (err) {
      window.close();
    }
  });

  $("btnQuickUndo").addEventListener("click", () => {
    if (!latestUndoRunId) return;
    const runId = latestUndoRunId;
    openConfirmModal(
      "직전 작업 원상 복구",
      `<p>가장 최근 실행한 <strong>${escapeHtml(runId)}</strong> 작업으로 이동하거나 안전 보관함으로 옮긴 파일을 원래 위치로 복원합니다.</p>
       <div class="modal-safe">※ 영구 삭제된 파일은 복원할 수 없습니다.</div>`,
      async () => {
        try {
          const res = await api("/api/undo", {
            method: "POST",
            body: JSON.stringify({ runId }),
          });
          showToast(`원상 복구 완료: ${res.restoredCount}건 복원, 복사본 ${res.removedCopies}건 제거`, "success");
          $("statusText").innerHTML = `원상 복구 완료 (${escapeHtml(runId)}): <strong>${res.restoredCount}건</strong> 복원됨`;
          await refreshQuickUndoState();
          if (activeTab === "history") loadHistory();
        } catch (err) {
          showToast(err.message, "error");
        }
      }
    );
  });

  $("btnScan").addEventListener("click", doScan);
  $("btnExecute").addEventListener("click", requestExecute);
  $("searchInput").addEventListener("input", renderTable);

  $("btnSelectAll").addEventListener("click", () => {
    if (!scanResult) return;
    getFilteredItems().forEach((it) => {
      if (it.type !== "skip") it.selected = true;
    });
    renderTable();
    updateKPIs();
  });

  $("btnDeselectAll").addEventListener("click", () => {
    if (!scanResult) return;
    getFilteredItems().forEach((it) => {
      it.selected = false;
    });
    renderTable();
    updateKPIs();
  });

  document.querySelectorAll(".tab").forEach((el) => {
    el.addEventListener("click", () => switchTab(el.dataset.tab));
  });

  $("btnModalCancel").addEventListener("click", closeModal);
  $("confirmModal").addEventListener("click", (e) => {
    if (e.target === $("confirmModal")) closeModal();
  });
  $("btnModalConfirm").addEventListener("click", () => {
    const fn = confirmCallback;
    closeModal();
    if (fn) fn();
  });

  // Boot
  (async () => {
    try {
      const cfg = await api("/api/config");
      applyConfigToUI(cfg);
      lastSavedBounds = getWindowBounds();
      refreshQuickUndoState();
      sendHeartbeat();
      setInterval(() => saveWindowBounds(false), 1000);
      setInterval(sendHeartbeat, 2000);
    } catch (err) {
      showToast("설정 불러오기 실패: " + err.message, "error");
    }
  })();
})();

(() => {
  const DEMO_PRESETS = {
    skill: {
      path: ".agents/skills/architecture-design/SKILL.md",
      code: `---
name: architecture-design
description: Go 后端分层、集中配置与持久化边界检查规范
---

# Architecture Design Checklist
1. 配置统一通过 internal/config 解析与校验
2. 禁止在 handler 层直接拼接 SQL 或透传底层错误
3. 交付前执行 go test ./... && go vet ./...`,
    },
    prompt: {
      path: "prompts/database-migration-review.md",
      code: `# Role: Database Reliability Reviewer

审查以下 SQL 变更并按风险等级输出结论：
- [P0] 是否存在长事务锁表或全表重写风险
- [P1] 新增表与字段是否补齐中文 COMMENT 注释
- [P2] 索引选择性与查询条件是否匹配`,
    },
    workflow: {
      path: "workflows/release-gatekeeper.yaml",
      code: `name: release-gatekeeper
trigger: pull_request
steps:
  - name: static-verify
    run: go test ./... && go vet ./...
  - name: frontend-build
    run: npx tsc --noEmit && npm run build`,
    },
  };

  const ICONS = {
    skill: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>',
    prompt: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg>',
    workflow: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 2L2 7l10 5 10-5-10-5z"/><path d="M2 17l10 5 10-5"/><path d="M2 12l10 5 10-5"/></svg>',
  };

  const state = {
    type: "",
    status: "active",
    query: "",
    page: 1,
    pageSize: 18,
    selectedResource: null,
    lastFocusedEl: null,
  };

  const els = {
    openCmdkBtn: document.getElementById("open-cmdk-btn"),
    heroCmdkBtn: document.getElementById("hero-cmdk-btn"),
    cmdkBackdrop: document.getElementById("cmdk-backdrop"),
    cmdkInput: document.getElementById("cmdk-input"),
    cmdkList: document.getElementById("cmdk-list"),
    openIngestBtn: document.getElementById("open-ingest-btn"),
    heroIngestBtn: document.getElementById("hero-ingest-btn"),
    closeIngestBtn: document.getElementById("close-ingest-btn"),
    ingestBackdrop: document.getElementById("ingest-backdrop"),
    ingestForm: document.getElementById("ingest-form"),
    repoInput: document.getElementById("repo-input"),
    filePathInput: document.getElementById("file-path-input"),
    refInput: document.getElementById("ref-input"),
    limitInput: document.getElementById("limit-input"),
    ingestBtn: document.getElementById("ingest-btn"),
    ingestFeedback: document.getElementById("ingest-feedback"),
    heroSearchInput: document.getElementById("hero-search-input"),
    copyCliBtn: document.getElementById("copy-cli-btn"),
    cliCommand: document.getElementById("cli-command"),
    demoTabs: document.getElementById("demo-tabs"),
    demoFilePath: document.getElementById("demo-file-path"),
    demoCode: document.getElementById("demo-code"),
    demoCopyBtn: document.getElementById("demo-copy-btn"),
    typeTabs: document.getElementById("type-tabs"),
    searchInput: document.getElementById("search-input"),
    statusSelect: document.getElementById("status-select"),
    grid: document.getElementById("resource-grid"),
    listState: document.getElementById("list-state"),
    paginationBar: document.getElementById("pagination-bar"),
    prevPageBtn: document.getElementById("prev-page-btn"),
    nextPageBtn: document.getElementById("next-page-btn"),
    pageInfo: document.getElementById("page-info"),
    countAll: document.getElementById("count-all"),
    countSkill: document.getElementById("count-skill"),
    countPrompt: document.getElementById("count-prompt"),
    countWorkflow: document.getElementById("count-workflow"),
    statTotal: document.getElementById("stat-total"),
    statSkill: document.getElementById("stat-skill"),
    statPrompt: document.getElementById("stat-prompt"),
    statWorkflow: document.getElementById("stat-workflow"),
    barSkill: document.getElementById("bar-skill"),
    barPrompt: document.getElementById("bar-prompt"),
    barWorkflow: document.getElementById("bar-workflow"),
    backdrop: document.getElementById("detail-backdrop"),
    closeDrawerBtn: document.getElementById("close-drawer-btn"),
    detailBadges: document.getElementById("detail-badges"),
    detailTitle: document.getElementById("detail-title"),
    detailDescription: document.getElementById("detail-description"),
    detailTags: document.getElementById("detail-tags"),
    detailVerifyNote: document.getElementById("detail-verify-note"),
    detailMeta: document.getElementById("detail-meta"),
    detailRawMeta: document.getElementById("detail-raw-meta"),
    detailRawContent: document.getElementById("detail-raw-content"),
    detailRawLink: document.getElementById("detail-raw-link"),
    copyRawBtn: document.getElementById("copy-raw-btn"),
    copyRawTopBtn: document.getElementById("copy-raw-top-btn"),
    toast: document.getElementById("toast"),
  };

  let searchTimer = null;
  let toastTimer = null;

  function showToast(msg) {
    els.toast.textContent = msg;
    els.toast.classList.remove("hidden");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      els.toast.classList.add("hidden");
    }, 2400);
  }

  async function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return;
    }
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.left = "-9999px";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    if (!ok) {
      throw new Error("浏览器不支持自动复制");
    }
  }

  async function apiRequest(url, options) {
    const resp = await fetch(url, options);
    const body = await resp.json();
    if (!resp.ok || body.code !== 200) {
      throw new Error(body.message || "请求失败");
    }
    return body.data;
  }

  function isVerified(item) {
    return Boolean(item && (item.verified === true || (item.metadata && item.metadata.verified === true)));
  }

  function createBadge(text, cls) {
    const span = document.createElement("span");
    span.className = "badge " + cls;
    span.textContent = text;
    return span;
  }

  function renderDemo(kind) {
    const preset = DEMO_PRESETS[kind] || DEMO_PRESETS.skill;
    if (els.demoFilePath) els.demoFilePath.textContent = preset.path;
    if (els.demoCode) els.demoCode.textContent = preset.code;
  }

  function updateFacets(facets) {
    const total = Number(facets.total || 0);
    const skill = Number(facets.skill || 0);
    const prompt = Number(facets.prompt || 0);
    const workflow = Number(facets.workflow || 0);
    const denom = Math.max(total, 1);

    els.countAll.textContent = String(total);
    els.countSkill.textContent = String(skill);
    els.countPrompt.textContent = String(prompt);
    els.countWorkflow.textContent = String(workflow);

    if (els.statTotal) els.statTotal.textContent = String(total);
    if (els.statSkill) els.statSkill.textContent = String(skill);
    if (els.statPrompt) els.statPrompt.textContent = String(prompt);
    if (els.statWorkflow) els.statWorkflow.textContent = String(workflow);

    if (els.barSkill) els.barSkill.style.width = Math.round((skill / denom) * 100) + "%";
    if (els.barPrompt) els.barPrompt.style.width = Math.round((prompt / denom) * 100) + "%";
    if (els.barWorkflow) els.barWorkflow.style.width = Math.round((workflow / denom) * 100) + "%";
  }

  function renderResources(result) {
    updateFacets(result.facets || {});
    els.grid.replaceChildren();

    const items = result.items || [];
    if (items.length === 0) {
      els.listState.textContent = "暂无符合条件的资源，可按 ⌘K 或点击「采集仓库」导入 GitHub 仓库。";
      els.listState.classList.remove("hidden");
      els.paginationBar.classList.add("hidden");
      return;
    }

    els.listState.classList.add("hidden");

    for (const item of items) {
      const card = document.createElement("article");
      card.className = "resource-card";

      const head = document.createElement("div");
      head.className = "card-head";

      const identity = document.createElement("div");
      identity.className = "card-identity";

      const squircle = document.createElement("div");
      squircle.className = "app-squircle squircle-" + item.type;
      squircle.setAttribute("aria-hidden", "true");
      squircle.innerHTML = ICONS[item.type] || ICONS.skill;

      const titleWrap = document.createElement("div");
      titleWrap.className = "card-title-wrap";

      const title = document.createElement("h3");
      title.className = "card-title";
      const titleBtn = document.createElement("button");
      titleBtn.type = "button";
      titleBtn.className = "card-title-btn";
      titleBtn.textContent = item.title;
      titleBtn.addEventListener("click", () => openDetail(item.id));
      title.appendChild(titleBtn);

      const subMeta = document.createElement("div");
      subMeta.className = "card-sub-meta";
      subMeta.textContent = item.type.toUpperCase() + " · " + item.status;

      titleWrap.appendChild(title);
      titleWrap.appendChild(subMeta);
      identity.appendChild(squircle);
      identity.appendChild(titleWrap);

      const verified = isVerified(item);
      const verifyBadge = createBadge(
        verified ? "已验证" : "未验证",
        verified ? "badge-verified" : "badge-unverified"
      );

      head.appendChild(identity);
      head.appendChild(verifyBadge);

      const desc = document.createElement("p");
      desc.className = "card-desc";
      desc.textContent = item.description || "暂无摘要说明";

      const verText = item.version.tag
        ? item.version.tag + " (" + item.version.short_sha + ")"
        : item.version.ref + "@" + item.version.short_sha;

      const strip = document.createElement("div");
      strip.className = "card-code-strip";
      const line1 = document.createElement("div");
      line1.className = "strip-line";
      const repoSpan = document.createElement("span");
      repoSpan.className = "strip-repo";
      repoSpan.textContent = item.source.repo;
      line1.appendChild(repoSpan);
      line1.appendChild(document.createTextNode(" · " + verText));

      const line2 = document.createElement("div");
      line2.className = "strip-line";
      line2.textContent = item.source.file_path;

      strip.appendChild(line1);
      strip.appendChild(line2);

      const tagRow = document.createElement("div");
      tagRow.className = "tag-row";
      for (const t of (item.tags || []).slice(0, 4)) {
        const chip = document.createElement("span");
        chip.className = "tag-chip";
        chip.textContent = "#" + t;
        tagRow.appendChild(chip);
      }

      const actions = document.createElement("div");
      actions.className = "card-actions";

      const licLabel = document.createElement("span");
      licLabel.className = "card-license";
      licLabel.textContent = item.license.spdx_id;

      const btnGroup = document.createElement("div");
      btnGroup.className = "card-btn-group";

      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "btn btn-ghost btn-xs";
      copyBtn.textContent = "复制";
      copyBtn.addEventListener("click", async () => {
        try {
          const detail = await apiRequest("/api/v1/resources/" + encodeURIComponent(item.id));
          await copyText(detail.raw_content);
          showToast("已复制「" + item.title + "」原文");
        } catch (err) {
          showToast("复制失败：" + err.message);
        }
      });

      const detailBtn = document.createElement("button");
      detailBtn.type = "button";
      detailBtn.className = "btn btn-light btn-xs";
      detailBtn.textContent = "查看 →";
      detailBtn.addEventListener("click", () => openDetail(item.id));

      btnGroup.appendChild(copyBtn);
      btnGroup.appendChild(detailBtn);
      actions.appendChild(licLabel);
      actions.appendChild(btnGroup);

      card.appendChild(head);
      if (item.cover_image) {
        const cover = document.createElement("div");
        cover.className = "card-cover";
        const img = document.createElement("img");
        img.src = item.cover_image;
        img.alt = item.title + " 效果图";
        img.loading = "lazy";
        cover.appendChild(img);
        card.appendChild(cover);
      }
      card.appendChild(desc);
      card.appendChild(strip);
      card.appendChild(tagRow);
      card.appendChild(actions);

      els.grid.appendChild(card);
    }

    if ((result.total_pages || 0) > 1) {
      els.paginationBar.classList.remove("hidden");
      els.pageInfo.textContent = "第 " + result.page + " / " + result.total_pages + " 页（共 " + result.total + " 条）";
      els.prevPageBtn.disabled = result.page <= 1;
      els.nextPageBtn.disabled = result.page >= result.total_pages;
    } else {
      els.paginationBar.classList.add("hidden");
    }
  }

  async function loadResources() {
    const params = new URLSearchParams();
    if (state.type) params.set("type", state.type);
    if (state.status) params.set("status", state.status);
    if (state.query) params.set("q", state.query);
    params.set("page", String(state.page));
    params.set("page_size", String(state.pageSize));

    try {
      const data = await apiRequest("/api/v1/resources?" + params.toString());
      renderResources(data);
    } catch (err) {
      els.listState.textContent = "加载失败：" + err.message;
      els.listState.classList.remove("hidden");
    }
  }

  function selectType(type) {
    state.type = type;
    state.page = 1;
    for (const tab of els.typeTabs.querySelectorAll(".tab")) {
      const active = (tab.dataset.type || "") === type;
      tab.classList.toggle("active", active);
      tab.setAttribute("aria-selected", String(active));
    }
    loadResources();
  }

  function addMetaItem(container, label, value, href) {
    const box = document.createElement("div");
    box.className = "meta-item";
    const lbl = document.createElement("span");
    lbl.className = "meta-label";
    lbl.textContent = label;
    box.appendChild(lbl);

    if (href) {
      const link = document.createElement("a");
      link.href = href;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.className = "mono";
      link.textContent = value;
      box.appendChild(link);
    } else {
      const val = document.createElement("span");
      val.className = "mono";
      val.textContent = value;
      box.appendChild(val);
    }
    container.appendChild(box);
  }

  async function openDetail(id) {
    try {
      state.lastFocusedEl = document.activeElement;
      const res = await apiRequest("/api/v1/resources/" + encodeURIComponent(id));
      state.selectedResource = res;

      const verified = isVerified(res);
      els.detailBadges.replaceChildren(
        createBadge(res.type.toUpperCase(), "badge-" + res.type),
        createBadge(res.status, "badge-status"),
        createBadge(verified ? "已验证" : "未验证", verified ? "badge-verified" : "badge-unverified")
      );
      els.detailTitle.textContent = res.title;
      els.detailDescription.textContent = res.description || "暂无摘要说明";

      if (els.detailTags) {
        els.detailTags.replaceChildren();
        for (const t of res.tags || []) {
          const chip = document.createElement("span");
          chip.className = "tag-chip";
          chip.textContent = "#" + t;
          els.detailTags.appendChild(chip);
        }
        els.detailTags.classList.toggle("hidden", !(res.tags && res.tags.length));
      }

      if (els.detailVerifyNote) {
        if (verified) {
          els.detailVerifyNote.classList.add("hidden");
        } else {
          els.detailVerifyNote.textContent =
            "验证状态：未验证。该资源来自第三方开源仓库只读采集，未经平台安全执行审计，使用前请核对原始仓库与许可证。";
          els.detailVerifyNote.classList.remove("hidden");
        }
      }

      els.detailMeta.replaceChildren();
      addMetaItem(els.detailMeta, "来源仓库", res.source.repo, res.source.repo_url);
      addMetaItem(els.detailMeta, "仓库路径", res.source.file_path, res.source.blob_url);
      addMetaItem(els.detailMeta, "License (" + res.license.source + ")", res.license.spdx_id + " · " + res.license.name, res.license.url || "");
      addMetaItem(els.detailMeta, "版本锚点", (res.version.tag ? res.version.tag + " · " : "") + res.version.ref + " @ " + res.version.short_sha);
      addMetaItem(els.detailMeta, "Commit SHA", res.source.resolved_commit);
      addMetaItem(els.detailMeta, "识别规则与体积", res.metadata.detector_rule + " · " + res.metadata.line_count + " 行 / " + res.metadata.byte_size + " B");

      if (els.detailRawMeta) {
        els.detailRawMeta.textContent = res.metadata.line_count + " 行 · " + res.metadata.byte_size + " B";
      }

      els.detailRawContent.textContent = res.raw_content;
      els.detailRawLink.href = "/api/v1/resources/" + encodeURIComponent(res.id) + "/raw";
      els.backdrop.classList.remove("hidden");
      els.closeDrawerBtn.focus();
    } catch (err) {
      showToast("读取详情失败：" + err.message);
    }
  }

  function closeDetail() {
    els.backdrop.classList.add("hidden");
    state.selectedResource = null;
    if (state.lastFocusedEl && typeof state.lastFocusedEl.focus === "function") state.lastFocusedEl.focus();
  }

  function openCmdk() {
    state.lastFocusedEl = document.activeElement;
    els.cmdkBackdrop.classList.remove("hidden");
    els.cmdkInput.value = state.query;
    els.cmdkInput.focus();
  }

  function closeCmdk() {
    els.cmdkBackdrop.classList.add("hidden");
  }

  function openIngestModal() {
    closeCmdk();
    state.lastFocusedEl = document.activeElement;
    els.ingestBackdrop.classList.remove("hidden");
    els.repoInput.focus();
  }

  function closeIngestModal() {
    els.ingestBackdrop.classList.add("hidden");
    if (state.lastFocusedEl && typeof state.lastFocusedEl.focus === "function") state.lastFocusedEl.focus();
  }

  function syncQuery(val) {
    state.query = val.trim();
    if (els.searchInput && els.searchInput.value !== val) els.searchInput.value = val;
    if (els.heroSearchInput && els.heroSearchInput.value !== val) els.heroSearchInput.value = val;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      state.page = 1;
      loadResources();
    }, 200);
  }

  if (els.openCmdkBtn) els.openCmdkBtn.addEventListener("click", openCmdk);
  if (els.heroCmdkBtn) els.heroCmdkBtn.addEventListener("click", openCmdk);
  if (els.cmdkBackdrop) {
    els.cmdkBackdrop.addEventListener("click", (e) => {
      if (e.target === els.cmdkBackdrop) closeCmdk();
    });
  }
  if (els.cmdkInput) {
    els.cmdkInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        syncQuery(els.cmdkInput.value);
        closeCmdk();
        document.getElementById("catalog")?.scrollIntoView({ behavior: "smooth" });
      }
    });
  }
  if (els.cmdkList) {
    els.cmdkList.addEventListener("click", (e) => {
      const btn = e.target.closest("button[data-cmd]");
      if (!btn) return;
      const cmd = btn.dataset.cmd || "";
      if (cmd === "ingest") {
        openIngestModal();
      } else if (cmd.startsWith("filter:")) {
        selectType(cmd.slice(7));
        closeCmdk();
        document.getElementById("catalog")?.scrollIntoView({ behavior: "smooth" });
      }
    });
  }

  if (els.openIngestBtn) els.openIngestBtn.addEventListener("click", openIngestModal);
  if (els.heroIngestBtn) els.heroIngestBtn.addEventListener("click", openIngestModal);
  if (els.closeIngestBtn) els.closeIngestBtn.addEventListener("click", closeIngestModal);
  if (els.ingestBackdrop) {
    els.ingestBackdrop.addEventListener("click", (e) => {
      if (e.target === els.ingestBackdrop) closeIngestModal();
    });
  }

  if (els.heroSearchInput) els.heroSearchInput.addEventListener("input", () => syncQuery(els.heroSearchInput.value));
  if (els.searchInput) els.searchInput.addEventListener("input", () => syncQuery(els.searchInput.value));

  if (els.copyCliBtn && els.cliCommand) {
    els.copyCliBtn.addEventListener("click", async () => {
      try {
        await copyText((els.cliCommand.textContent || "").replace(/^\$\s*/, ""));
        showToast("已复制 CLI 命令");
      } catch (err) {
        showToast("复制失败：" + err.message);
      }
    });
  }

  if (els.demoTabs) {
    els.demoTabs.addEventListener("click", (e) => {
      const btn = e.target.closest("button[data-demo]");
      if (!btn) return;
      for (const tab of els.demoTabs.querySelectorAll(".seg-tab")) {
        tab.classList.remove("is-active");
        tab.setAttribute("aria-selected", "false");
      }
      btn.classList.add("is-active");
      btn.setAttribute("aria-selected", "true");
      renderDemo(btn.dataset.demo || "skill");
    });
  }

  if (els.demoCopyBtn) {
    els.demoCopyBtn.addEventListener("click", async () => {
      try {
        await copyText(els.demoCode.textContent || "");
        showToast("已复制演示片段");
      } catch (err) {
        showToast("复制失败：" + err.message);
      }
    });
  }

  els.ingestForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    const repo = els.repoInput.value.trim();
    const ref = els.refInput.value.trim();
    const file_path = els.filePathInput ? els.filePathInput.value.trim() : "";
    const limit = els.limitInput ? Number(els.limitInput.value || 1) : 1;
    if (!repo) return;

    els.ingestBtn.disabled = true;
    els.ingestBtn.textContent = "采集中...";
    els.ingestFeedback.className = "feedback hidden";

    try {
      const data = await apiRequest("/api/v1/ingest/github", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ repo, ref, file_path, limit }),
      });
      const run = data.run;
      els.ingestFeedback.textContent =
        "采集完成（" + run.repo + " @ " + (run.resolved_commit || "").slice(0, 7) +
        "）：识别 " + run.matched_files + " 项，新增 " + run.created_count +
        "，更新 " + run.updated_count + "，未变更 " + run.unchanged_count +
        "，失败 " + run.failed_count + "。";
      els.ingestFeedback.className = "feedback success";
      state.page = 1;
      await loadResources();
    } catch (err) {
      els.ingestFeedback.textContent = "采集失败：" + err.message;
      els.ingestFeedback.className = "feedback error";
    } finally {
      els.ingestBtn.disabled = false;
      els.ingestBtn.textContent = "采集并解析";
    }
  });

  els.typeTabs.addEventListener("click", (e) => {
    const btn = e.target.closest("button[data-type]");
    if (!btn) return;
    selectType(btn.dataset.type || "");
  });

  els.statusSelect.addEventListener("change", () => {
    state.status = els.statusSelect.value;
    state.page = 1;
    loadResources();
  });

  els.prevPageBtn.addEventListener("click", () => {
    if (state.page > 1) { state.page -= 1; loadResources(); }
  });

  els.nextPageBtn.addEventListener("click", () => {
    state.page += 1; loadResources();
  });

  els.closeDrawerBtn.addEventListener("click", closeDetail);
  els.backdrop.addEventListener("click", (e) => {
    if (e.target === els.backdrop) closeDetail();
  });

  document.addEventListener("keydown", (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      if (els.cmdkBackdrop.classList.contains("hidden")) openCmdk();
      else closeCmdk();
      return;
    }
    if (e.key === "Escape") {
      if (!els.backdrop.classList.contains("hidden")) closeDetail();
      else if (!els.cmdkBackdrop.classList.contains("hidden")) closeCmdk();
      else if (!els.ingestBackdrop.classList.contains("hidden")) closeIngestModal();
    }
  });

  async function handleCopySelectedRaw() {
    if (!state.selectedResource) return;
    try {
      await copyText(state.selectedResource.raw_content);
      showToast("已复制完整原文到剪贴板");
    } catch (err) {
      showToast("复制失败：" + err.message);
    }
  }

  els.copyRawBtn.addEventListener("click", handleCopySelectedRaw);
  if (els.copyRawTopBtn) els.copyRawTopBtn.addEventListener("click", handleCopySelectedRaw);

  document.querySelectorAll("button[data-status-target]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      if (!state.selectedResource) return;
      const target = btn.dataset.statusTarget;
      try {
        await apiRequest("/api/v1/resources/" + encodeURIComponent(state.selectedResource.id) + "/status", {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ status: target }),
        });
        showToast("已更新状态为 " + target);
        await openDetail(state.selectedResource.id);
        await loadResources();
      } catch (err) {
        showToast("状态更新失败：" + err.message);
      }
    });
  });

  renderDemo("skill");
  loadResources();
})();

(() => {
  const state = {
    type: "",
    status: "active",
    query: "",
    page: 1,
    pageSize: 18,
    selectedResource: null,
  };

  const els = {
    ingestForm: document.getElementById("ingest-form"),
    repoInput: document.getElementById("repo-input"),
    refInput: document.getElementById("ref-input"),
    ingestBtn: document.getElementById("ingest-btn"),
    ingestFeedback: document.getElementById("ingest-feedback"),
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
    backdrop: document.getElementById("detail-backdrop"),
    closeDrawerBtn: document.getElementById("close-drawer-btn"),
    detailBadges: document.getElementById("detail-badges"),
    detailTitle: document.getElementById("detail-title"),
    detailDescription: document.getElementById("detail-description"),
    detailMeta: document.getElementById("detail-meta"),
    detailRawContent: document.getElementById("detail-raw-content"),
    detailRawLink: document.getElementById("detail-raw-link"),
    copyRawBtn: document.getElementById("copy-raw-btn"),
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

  function createBadge(text, cls) {
    const span = document.createElement("span");
    span.className = "badge " + cls;
    span.textContent = text;
    return span;
  }

  function updateFacets(facets) {
    els.countAll.textContent = String(facets.total || 0);
    els.countSkill.textContent = String(facets.skill || 0);
    els.countPrompt.textContent = String(facets.prompt || 0);
    els.countWorkflow.textContent = String(facets.workflow || 0);
  }

  function renderResources(result) {
    updateFacets(result.facets || {});
    els.grid.replaceChildren();

    const items = result.items || [];
    if (items.length === 0) {
      els.listState.textContent = "暂无符合条件的资源，可在上方输入 GitHub 仓库（如 owner/repo）开始采集。";
      els.listState.classList.remove("hidden");
      els.paginationBar.classList.add("hidden");
      return;
    }

    els.listState.classList.add("hidden");

    for (const item of items) {
      const card = document.createElement("article");
      card.className = "resource-card";

      const top = document.createElement("div");
      top.className = "card-top";
      top.appendChild(createBadge(item.type.toUpperCase(), "badge-" + item.type));
      top.appendChild(createBadge(item.status, "badge-status"));

      const title = document.createElement("h3");
      title.className = "card-title";
      title.textContent = item.title;

      const desc = document.createElement("p");
      desc.className = "card-desc";
      desc.textContent = item.description || "暂无描述";

      const meta = document.createElement("div");
      meta.className = "card-meta";

      const srcLine = document.createElement("span");
      srcLine.className = "mono";
      srcLine.textContent = item.source.repo + " · " + item.source.file_path;

      const verText = item.version.tag
        ? item.version.tag + " (" + item.version.short_sha + ")"
        : item.version.ref + "@" + item.version.short_sha;
      const licLine = document.createElement("span");
      licLine.textContent = "License: " + item.license.spdx_id + " · 版本: " + verText;

      meta.appendChild(srcLine);
      meta.appendChild(licLine);

      const tagRow = document.createElement("div");
      tagRow.className = "tag-row";
      for (const t of (item.tags || []).slice(0, 5)) {
        const chip = document.createElement("span");
        chip.className = "tag-chip";
        chip.textContent = t;
        tagRow.appendChild(chip);
      }

      const actions = document.createElement("div");
      actions.className = "card-actions";

      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "btn btn-xs";
      copyBtn.textContent = "复制原文";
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
      detailBtn.className = "btn btn-xs btn-primary";
      detailBtn.textContent = "查看详情";
      detailBtn.addEventListener("click", () => openDetail(item.id));

      actions.appendChild(copyBtn);
      actions.appendChild(detailBtn);

      card.appendChild(top);
      card.appendChild(title);
      card.appendChild(desc);
      card.appendChild(meta);
      if (tagRow.childElementCount > 0) {
        card.appendChild(tagRow);
      }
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
      const res = await apiRequest("/api/v1/resources/" + encodeURIComponent(id));
      state.selectedResource = res;

      els.detailBadges.replaceChildren(
        createBadge(res.type.toUpperCase(), "badge-" + res.type),
        createBadge(res.status, "badge-status")
      );
      els.detailTitle.textContent = res.title;
      els.detailDescription.textContent = res.description || "暂无描述";

      els.detailMeta.replaceChildren();
      addMetaItem(els.detailMeta, "来源仓库", res.source.repo, res.source.repo_url);
      addMetaItem(els.detailMeta, "仓库路径", res.source.file_path, res.source.blob_url);
      addMetaItem(
        els.detailMeta,
        "License (" + res.license.source + ")",
        res.license.spdx_id + " · " + res.license.name,
        res.license.url || ""
      );
      addMetaItem(
        els.detailMeta,
        "版本锚点",
        (res.version.tag ? res.version.tag + " · " : "") + res.version.ref + " @ " + res.version.short_sha
      );
      addMetaItem(els.detailMeta, "Commit SHA", res.source.resolved_commit);
      addMetaItem(
        els.detailMeta,
        "识别规则与体积",
        res.metadata.detector_rule + " · " + res.metadata.line_count + " 行 / " + res.metadata.byte_size + " B"
      );

      els.detailRawContent.textContent = res.raw_content;
      els.detailRawLink.href = "/api/v1/resources/" + encodeURIComponent(res.id) + "/raw";
      els.backdrop.classList.remove("hidden");
    } catch (err) {
      showToast("读取详情失败：" + err.message);
    }
  }

  function closeDetail() {
    els.backdrop.classList.add("hidden");
    state.selectedResource = null;
  }

  els.ingestForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    const repo = els.repoInput.value.trim();
    const ref = els.refInput.value.trim();
    if (!repo) return;

    els.ingestBtn.disabled = true;
    els.ingestBtn.textContent = "采集中...";
    els.ingestFeedback.className = "feedback hidden";

    try {
      const data = await apiRequest("/api/v1/ingest/github", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ repo, ref }),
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
    for (const tab of els.typeTabs.querySelectorAll(".tab")) {
      tab.classList.remove("active");
    }
    btn.classList.add("active");
    state.type = btn.dataset.type || "";
    state.page = 1;
    loadResources();
  });

  els.searchInput.addEventListener("input", () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      state.query = els.searchInput.value.trim();
      state.page = 1;
      loadResources();
    }, 220);
  });

  els.statusSelect.addEventListener("change", () => {
    state.status = els.statusSelect.value;
    state.page = 1;
    loadResources();
  });

  els.prevPageBtn.addEventListener("click", () => {
    if (state.page > 1) {
      state.page -= 1;
      loadResources();
    }
  });

  els.nextPageBtn.addEventListener("click", () => {
    state.page += 1;
    loadResources();
  });

  els.closeDrawerBtn.addEventListener("click", closeDetail);
  els.backdrop.addEventListener("click", (e) => {
    if (e.target === els.backdrop) closeDetail();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !els.backdrop.classList.contains("hidden")) {
      closeDetail();
    }
  });

  els.copyRawBtn.addEventListener("click", async () => {
    if (!state.selectedResource) return;
    try {
      await copyText(state.selectedResource.raw_content);
      showToast("已复制完整原文到剪贴板");
    } catch (err) {
      showToast("复制失败：" + err.message);
    }
  });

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

  loadResources();
})();

document.addEventListener("DOMContentLoaded", () => {
  // Tab switching logic
  const tabBtns = document.querySelectorAll(".tab-btn");
  const viewSections = document.querySelectorAll(".view-section");

  tabBtns.forEach(btn => {
    btn.addEventListener("click", () => {
      tabBtns.forEach(b => b.classList.remove("active"));
      viewSections.forEach(s => s.classList.remove("active"));

      btn.classList.add("active");
      const target = document.getElementById(`view-${btn.dataset.tab}`);
      if (target) target.classList.add("active");
    });
  });

  // Handle URL hash tab navigation (e.g. #waterfall, #economy, #system)
  if (window.location.hash) {
    const hash = window.location.hash.substring(1);
    const targetBtn = document.querySelector(`.tab-btn[data-tab="${hash}"]`);
    if (targetBtn) targetBtn.click();
  }

  // Subtabs
  const subtabBtns = document.querySelectorAll(".subtab-btn");
  const subpanels = document.querySelectorAll(".subpanel");

  subtabBtns.forEach(btn => {
    btn.addEventListener("click", () => {
      subtabBtns.forEach(b => b.classList.remove("active"));
      subpanels.forEach(p => p.classList.remove("active"));

      btn.classList.add("active");
      const target = document.getElementById(`subpanel-${btn.dataset.subtab}`);
      if (target) target.classList.add("active");
    });
  });

  // Quick Prompt Chips
  const promptChips = document.querySelectorAll(".prompt-chip");
  const queryInput = document.getElementById("query-input");
  promptChips.forEach(chip => {
    chip.addEventListener("click", () => {
      queryInput.value = chip.dataset.query;
      queryInput.focus();
    });
  });

  // Grounding Pipeline Execution
  const form = document.getElementById("grounding-form");
  const btnExecute = document.getElementById("btn-execute");
  const btnText = document.getElementById("btn-text");
  const formatSelect = document.getElementById("citation-format-select");
  const tokenBudgetInput = document.getElementById("token-budget-input");
  const btnExport = document.getElementById("btn-export-report");
  let lastGroundedData = null;

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const query = queryInput.value.trim();
    if (!query) return;

    const format = formatSelect ? formatSelect.value : "footnote";
    const maxTokens = tokenBudgetInput ? parseInt(tokenBudgetInput.value, 10) : 1500;

    btnExecute.disabled = true;
    btnText.innerHTML = '<span class="spinner"></span> Executing Grounding Pipeline...';

    try {
      const res = await fetch("/api/ground", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ query, format, max_tokens: maxTokens })
      });

      if (!res.ok) {
        const err = await res.json();
        alert("Grounding error: " + (err.error || res.statusText));
        return;
      }

      const data = await res.json();
      lastGroundedData = data;
      renderGroundingResults(data);
    } catch (err) {
      alert("Failed to connect to surfgate API: " + err.message);
    } finally {
      btnExecute.disabled = false;
      btnText.textContent = "Execute Grounding Pipeline";
    }
  });

  // Export Report Button
  if (btnExport) {
    btnExport.addEventListener("click", () => {
      if (!lastGroundedData) {
        alert("Please execute a grounding query before exporting.");
        return;
      }
      const query = lastGroundedData.query || "report";
      const ts = lastGroundedData.token_savings || {};
      const wf = lastGroundedData.waterfall || {};

      let md = `# surfgate Grounding Report: ${query}\n\n`;
      md += `**Timestamp:** ${new Date().toISOString()}\n`;
      md += `**Tokens Saved:** ${ts.tokens_saved || 0} (${((1.0 - (ts.compression_ratio || 0)) * 100).toFixed(1)}%)\n`;
      md += `**Internal Processing:** ${(wf.total_internal_ms || 0).toFixed(2)} ms\n\n`;
      md += `## Verified Citations\n\n`;
      (lastGroundedData.citations || []).forEach(c => {
        md += `${c.anchor} [${c.title || c.url}](${c.url})\n> ${c.snippet}\n\n`;
      });
      md += `## Injected Prompt Context\n\n\`\`\`markdown\n${lastGroundedData.prompt_injection || ""}\n\`\`\`\n`;

      const blob = new Blob([md], { type: "text/markdown;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `surfgate-${Date.now()}.md`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
    });
  }

  function renderGroundingResults(data) {
    const ts = data.token_savings || {};
    const wf = data.waterfall || {};

    // 1. Metric Cards
    const rawKB = (ts.raw_web_bytes / 1024).toFixed(1);
    const cleanKB = (ts.clean_markdown_bytes / 1024).toFixed(1);
    const ratioPercent = ts.raw_web_bytes > 0
      ? ((1.0 - (ts.clean_markdown_bytes / ts.raw_web_bytes)) * 100).toFixed(1)
      : "0.0";

    document.getElementById("res-compression").textContent = `${ratioPercent}%`;
    document.getElementById("res-bytes-ratio").textContent = `${cleanKB} KB clean / ${rawKB} KB raw`;
    document.getElementById("res-tokens-saved").textContent = Number(ts.tokens_saved || 0).toLocaleString();
    document.getElementById("res-cost-saved").textContent = `$${(ts.estimated_cost_saved_usd || 0).toFixed(4)} saved`;
    document.getElementById("res-internal-ms").textContent = `${(wf.total_internal_ms || 0).toFixed(2)} ms`;
    document.getElementById("res-sources-count").textContent = `${(data.citations || []).length} sources`;

    // 2. Citations Subtab
    const citationsList = document.getElementById("citations-list");
    if (!data.citations || data.citations.length === 0) {
      citationsList.innerHTML = `<p style="color:var(--text-dim); padding:20px; text-align:center;">No citations generated.</p>`;
    } else {
      citationsList.innerHTML = data.citations.map(c => `
        <div class="citation-card">
          <div class="citation-header">
            <div>
              <span class="citation-anchor">${escapeHtml(c.anchor)}</span>
              <a href="${escapeHtml(c.url)}" target="_blank" rel="noopener noreferrer" class="citation-link">${escapeHtml(c.title || c.url)}</a>
            </div>
          </div>
          <div class="citation-snippet">${escapeHtml(c.snippet)}</div>
        </div>
      `).join("");
    }

    // 3. Prompt Injection Subtab
    document.getElementById("prompt-injection-box").textContent = data.prompt_injection || "// No prompt injection generated.";

    // Side-by-Side Subtab
    const rawPromptEl = document.getElementById("compare-raw-prompt");
    if (rawPromptEl) rawPromptEl.textContent = data.query || queryInput.value;
    const previewEl = document.getElementById("compare-grounded-preview");
    if (previewEl) previewEl.textContent = data.prompt_injection || "No context assembled.";

    // 4. Update Latency Waterfall Tab
    updateWaterfallChart(wf);

    // Refresh telemetry immediately
    fetchTelemetry();
  }

  function updateWaterfallChart(wf) {
    const searchMs = wf.search_dispatch_ms || 0;
    const fetchMs = wf.page_fetch_ms || 0;
    const parseMs = wf.dom_parse_ms || 0;
    const rankMs = wf.bm25_rank_ms || 0;
    const ttftMs = wf.upstream_ttft_ms || 0;
    const totalMs = searchMs + fetchMs + parseMs + rankMs + ttftMs;

    document.getElementById("waterfall-total-badge").textContent = `Total: ${totalMs.toFixed(1)} ms`;
    document.getElementById("wf-search-ms").textContent = `${searchMs.toFixed(1)} ms`;
    document.getElementById("wf-fetch-ms").textContent = `${fetchMs.toFixed(1)} ms`;
    document.getElementById("wf-parse-ms").textContent = `${parseMs.toFixed(2)} ms`;
    document.getElementById("wf-rank-ms").textContent = `${rankMs.toFixed(2)} ms`;
    document.getElementById("wf-ttft-ms").textContent = ttftMs > 0 ? `${ttftMs.toFixed(1)} ms` : "--";

    if (totalMs > 0) {
      document.getElementById("bar-search").style.width = `${Math.min(100, (searchMs / totalMs) * 100)}%`;
      document.getElementById("bar-fetch").style.width = `${Math.min(100, (fetchMs / totalMs) * 100)}%`;
      document.getElementById("bar-parse").style.width = `${Math.max(2, Math.min(100, (parseMs / totalMs) * 100))}%`;
      document.getElementById("bar-rank").style.width = `${Math.max(2, Math.min(100, (rankMs / totalMs) * 100))}%`;
      if (ttftMs > 0) {
        document.getElementById("bar-ttft").style.width = `${Math.min(100, (ttftMs / totalMs) * 100)}%`;
      }
    }

    const internalMs = (parseMs + rankMs).toFixed(2);
    const verdictEl = document.getElementById("wf-internal-verdict");
    if (parseMs + rankMs < 35.0) {
      verdictEl.textContent = `${internalMs} ms (Target: < 35ms) [PASS]`;
      verdictEl.style.color = "var(--accent-emerald)";
    } else {
      verdictEl.textContent = `${internalMs} ms (Target: < 35ms) [SLOW]`;
      verdictEl.style.color = "var(--accent-amber)";
    }
  }

  // Live Telemetry Poller
  async function fetchTelemetry() {
    try {
      const res = await fetch("/api/telemetry");
      if (!res.ok) return;
      const data = await res.json();

      // Header pills
      const memMB = (data.memory_mb || 0).toFixed(1);
      document.getElementById("pill-ram").textContent = `${memMB} MB`;
      const gStats = data.global_stats || {};
      document.getElementById("pill-tokens").textContent = `${Number(gStats.tokens_saved || 0).toLocaleString()} tkn`;
      document.getElementById("pill-uptime").textContent = `${Math.floor(data.uptime_seconds || 0)}s`;

      // Auto-populate latest executed query if empty on initial load
      if (!lastGroundedData && data.recent_requests && data.recent_requests.length > 0) {
        const latest = data.recent_requests[0];
        lastGroundedData = {
          query: latest.query,
          citations: latest.citations,
          prompt_injection: latest.prompt_injection || (latest.citations ? latest.citations.map(c => `${c.anchor} ${c.title}\nURL: ${c.url}`).join("\n\n") : ""),
          token_savings: latest.token_savings,
          waterfall: latest.waterfall
        };
        renderGroundingResults(lastGroundedData);
      }

      // Tab 3: Economy
      document.getElementById("eco-total-reqs").textContent = Number(gStats.total_requests || 0).toLocaleString();
      document.getElementById("eco-raw-bytes").textContent = `${((gStats.raw_bytes_ingested || 0) / 1024).toFixed(1)} KB`;
      document.getElementById("eco-clean-bytes").textContent = `${((gStats.clean_bytes_output || 0) / 1024).toFixed(1)} KB`;
      document.getElementById("eco-tokens-saved").textContent = Number(gStats.tokens_saved || 0).toLocaleString();
      const costSaved = ((gStats.tokens_saved || 0) / 1000000.0) * 5.0;
      document.getElementById("eco-cost-saved").textContent = `$${costSaved.toFixed(4)}`;

      // Tab 4: System & Cache
      document.getElementById("sys-mem-val").textContent = `${memMB} MB`;
      const memPct = Math.min(100, (memMB / 20.0) * 100);
      document.getElementById("sys-mem-bar").style.width = `${memPct}%`;
      if (memMB > 20.0) {
        document.getElementById("sys-mem-bar").style.background = "var(--accent-amber)";
      } else {
        document.getElementById("sys-mem-bar").style.background = "var(--accent-emerald)";
      }
      document.getElementById("sys-ram-val").textContent = `${(data.system_ram_mb || 0).toFixed(1)} MB`;
      document.getElementById("sys-goroutines").textContent = data.goroutines || 0;

      const cStats = data.cache_stats || {};
      document.getElementById("cache-items").textContent = `${cStats.item_count || 0} / ${cStats.max_items || 1000}`;
      document.getElementById("cache-hits-misses").textContent = `${cStats.hits || 0} / ${cStats.misses || 0}`;
      const totalCacheAccess = (cStats.hits || 0) + (cStats.misses || 0);
      const hitRatio = totalCacheAccess > 0 ? ((cStats.hits / totalCacheAccess) * 100).toFixed(1) : "0.0";
      document.getElementById("cache-hit-ratio").textContent = `${hitRatio}%`;
      document.getElementById("cache-evictions").textContent = cStats.evictions || 0;

    } catch (e) {
      console.warn("Telemetry poll error", e);
    }
  }

  // Clear Cache Button
  document.getElementById("btn-clear-cache").addEventListener("click", async () => {
    try {
      await fetch("/api/cache/clear", { method: "POST" });
      fetchTelemetry();
      alert("Document cache cleared successfully.");
    } catch (e) {
      alert("Failed to clear cache: " + e.message);
    }
  });

  // ROI Calculator
  const sliderQueries = document.getElementById("calc-queries");
  const sliderPageSize = document.getElementById("calc-pagesize");
  const labelQueries = document.getElementById("calc-queries-val");
  const labelPageSize = document.getElementById("calc-pagesize-val");
  const labelSavings = document.getElementById("calc-monthly-savings");

  function recalculateROI() {
    const queries = parseInt(sliderQueries.value, 10);
    const pageSizeKB = parseInt(sliderPageSize.value, 10);

    labelQueries.textContent = queries.toLocaleString();
    labelPageSize.textContent = `${pageSizeKB} KB`;

    // Clean markdown is typically ~1.5KB
    const cleanSizeKB = 1.5;
    const savedPerQueryBytes = Math.max(0, (pageSizeKB - cleanSizeKB) * 1024);
    const savedTokensPerQuery = savedPerQueryBytes / 4.0;
    const totalMonthlyTokensSaved = queries * savedTokensPerQuery;
    const monthlyDollarsSaved = (totalMonthlyTokensSaved / 1000000.0) * 5.0; // $5 per M tokens

    labelSavings.textContent = `$${monthlyDollarsSaved.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })} / mo`;
  }

  sliderQueries.addEventListener("input", recalculateROI);
  sliderPageSize.addEventListener("input", recalculateROI);
  recalculateROI();

  // Escape HTML helper
  function escapeHtml(str) {
    if (!str) return "";
    return str.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }

  // Initial poll and recurring poll every 3s
  fetchTelemetry();
  setInterval(fetchTelemetry, 3000);
});

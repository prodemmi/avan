(() => {
	const conditionLabels = {
		failures_in_window: "تعداد خطا در بازه",
		on_error: "خطای ارسال",
		on_timeout: "پایان مهلت پاسخ",
		on_rate_limit: "محدودیت نرخ",
	};
	const kindLabels = {
		start: "شروع مسیر",
		consumer: "مصرف‌کننده",
		group: "گروه مسیریابی",
		provider: "سرویس‌دهنده",
		condition: "شرط",
		retry: "تلاش مجدد",
	};
	const kindIcons = {
		start: "ri-play-circle-line",
		consumer: "ri-inbox-archive-line",
		group: "ri-route-line",
		provider: "ri-send-plane-line",
		condition: "ri-git-branch-line",
		retry: "ri-loop-left-line",
	};
	const liveProviders = new Map();
	const liveGroups = new Map();
	const liveStats = new Map();
	const eventStates = new Map();
	let graphForLive = null;
	let initialLiveLoad = true;

	const numberFa = (value) => Number(value || 0).toLocaleString("fa-IR");
	const escapeHTML = (value) => String(value ?? "").replace(/[&<>"']/g, (char) => ({
		"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
	}[char]));

	function conditionText(node) {
		if (node.condition === "failures_in_window") {
			return `${numberFa(node.failures || 3)} خطا در ${numberFa(node.windowSeconds || 5)} ثانیه`;
		}
		return conditionLabels[node.condition] || conditionLabels.on_error;
	}

	function nodeHTML(node, editable) {
		const kind = node.kind || "provider";
		const subtitle = node.type || kindLabels[kind] || kindLabels.provider;
		let detail = "";
		if (kind === "condition") detail = conditionText(node);
		if (kind === "retry") detail = `${numberFa(node.retries)} تلاش اضافه برای گره بعدی`;
		if (kind === "group" && node.enabled === false) detail = "مسیریابی متوقف است";
		if (kind === "group" && node.enabled !== false) detail = node.type || "مسیریابی فعال";
		if (kind === "start" && !editable) detail = node.type || "گروه فعال";
		if (kind === "consumer") detail = `${numberFa(node.count || 0)} مصرف‌کنندهٔ صف`;
		const stats = !editable && (kind === "provider" || kind === "group")
			? `<div class="lb-node-stats"><span><b data-route-total>۰</b><small>تلاش · ۵ دقیقه</small></span><span><b data-route-success>۰</b><small>موفق · ۵ دقیقه</small></span><span><b data-route-error>۰</b><small>خطا · ۵ دقیقه</small></span><span><b data-route-fallback>۰</b><small>پیام جایگزین · ۵ دقیقه</small></span></div>`
			: "";
		const branches = editable && kind === "condition"
			? `<div class="lb-condition-branches"><span>بله</span><span>خیر</span></div>`
			: "";
		const status = kind === "provider" && node.enabled === false ? "غیرفعال" : "";
		return `<div class="lb-flow-node-card is-${escapeHTML(kind)}">
			<div class="lb-flow-node-heading">
				<span class="lb-flow-node-icon"><i class="${escapeHTML(kindIcons[kind] || kindIcons.provider)}" aria-hidden="true"></i></span>
				<span class="lb-flow-node-copy"><strong>${escapeHTML(node.label || kindLabels[kind] || kindLabels.provider)}</strong><small>${escapeHTML(subtitle)}</small></span>
				${status ? `<span class="lb-flow-node-state">${status}</span>` : ""}
			</div>
			${detail ? `<div class="lb-flow-node-detail" data-node-detail>${escapeHTML(detail)}</div>` : ""}
			${branches}${stats}
		</div>`;
	}

	function drawflowNode(editor, node, idMap, edgeConditions, editable) {
		const inputs = node.kind === "start" || node.kind === "consumer" ? 0 : 1;
		const outputs = node.kind === "condition" ? 2 : 1;
		const data = { ...node, routeId: node.id };
		const id = editor.addNode(
			node.kind || "provider", inputs, outputs, Number(node.x) || 0, Number(node.y) || 0,
			`lb-route-node lb-route-${node.kind || "provider"}`, data, nodeHTML(node, editable),
		);
		idMap.set(String(node.id), String(id));
		return id;
	}

	function buildDrawflow(container, graph, editable) {
		if (!container || !window.Drawflow) return null;
		container.dataset.ready = "1";
		const editor = new Drawflow(container);
		editor.reroute = true;
		editor.reroute_fix_curvature = true;
		editor.curvature = 0.42;
		editor.reroute_curvature = 0.42;
		editor.zoom_min = 0.45;
		editor.zoom_max = 1.35;
		editor.zoom_value = 0.1;
		editor.start();
		const idMap = new Map();
		const edgeConditions = new Map();
		for (const node of graph.nodes || []) drawflowNode(editor, node, idMap, edgeConditions, editable);
		for (const edge of graph.edges || []) {
			const from = idMap.get(String(edge.from));
			const to = idMap.get(String(edge.to));
			if (!from || !to) continue;
			const output = edge.output || "output_1";
			editor.addConnection(from, to, output, "input_1");
			if (edge.condition) edgeConditions.set(`${edge.from}|${output}|${edge.to}`, edge.condition);
			const selector = `.connection.node_out_node-${from}.node_in_node-${to}.${output}`;
			const line = container.querySelector(selector);
			if (line && edge.output === "output_1" && graph.nodes.find((node) => node.id === edge.from)?.kind === "condition") line.classList.add("is-branch-yes");
			if (line && edge.output === "output_2") line.classList.add("is-branch-no");
		}
		editor.editor_mode = editable ? "edit" : "fixed";
		editor.zoom_out();
		if (!editable) editor.zoom_out();
		for (const [routeID, drawflowID] of idMap) {
			const raw = editor.getNodeFromId(drawflowID);
			const element = container.querySelector(`#node-${drawflowID}`);
			if (!element || !raw) continue;
			element.tabIndex = 0;
			element.setAttribute("role", "button");
			element.setAttribute("aria-label", `${kindLabels[raw.data.kind] || kindLabels.provider}: ${raw.data.label || routeID}`);
			if (editable) element.addEventListener("keydown", (event) => {
				if (event.key === "Enter" || event.key === " ") {
					event.preventDefault();
					editor.dispatch("nodeSelected", drawflowID);
				}
			});
		}
		editor._avanIdMap = idMap;
		editor._avanEdgeConditions = edgeConditions;
		editor._avanRouteData = graph;
		return editor;
	}

	function rawNodes(editor) {
		return editor?.export()?.drawflow?.Home?.data || {};
	}

	function routeIdFor(raw) {
		return String(raw?.data?.routeId || raw?.data?.id || "");
	}

	function canonicalGraph(editor) {
		const raw = rawNodes(editor);
		const nodes = Object.values(raw).map((node) => ({
			...node.data,
			id: routeIdFor(node),
			x: Math.round(Number(node.pos_x) || 0),
			y: Math.round(Number(node.pos_y) || 0),
		}));
		const byDrawflowID = raw;
		const edges = [];
		for (const node of Object.values(raw)) {
			for (const [output, slot] of Object.entries(node.outputs || {})) {
				for (const connection of slot.connections || []) {
					const target = byDrawflowID[String(connection.node)];
					if (!target) continue;
					const from = routeIdFor(node);
					const to = routeIdFor(target);
					edges.push({
						from, to, output,
						condition: editor._avanEdgeConditions?.get(`${from}|${output}|${to}`) || "",
					});
				}
			}
		}
		return { nodes, edges };
	}

	function setText(node, selector, value) {
		const element = node?.querySelector(selector);
		if (element) element.textContent = numberFa(value);
	}

	function updateLiveNode(editor, drawflowID, stats, fallbackCount) {
		const element = editor?.container.querySelector(`[id="node-${drawflowID}"]`);
		if (!element) return;
		setText(element, "[data-route-total]", stats?.total_5m ?? stats?.total ?? 0);
		setText(element, "[data-route-success]", stats?.success_5m ?? 0);
		setText(element, "[data-route-error]", stats?.error_5m ?? stats?.errors ?? 0);
		setText(element, "[data-route-fallback]", fallbackCount || 0);
		const card = element.querySelector(".lb-flow-node-card");
		if (card) card.classList.toggle("is-unhealthy", Number(stats?.error_1h || stats?.errors || 0) >= 5 && Number(stats?.error_1h || stats?.errors || 0) / Math.max(1, Number(stats?.total_1h || stats?.total || 0)) >= 0.5);
	}

	function flashNode(editor, drawflowID, outcome) {
		if (!editor || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
		const element = editor.container.querySelector(`[id="node-${drawflowID}"]`);
		if (!element) return;
		element.classList.remove("is-flow-success", "is-flow-error", "is-flow-started");
		element.classList.add("is-pulsing", `is-flow-${outcome || "started"}`);
		window.setTimeout(() => element.classList.remove("is-pulsing", "is-flow-success", "is-flow-error", "is-flow-started"), 900);
	}

	function flashConnection(editor, fromID, toID, outcome) {
		if (!editor || !fromID || !toID || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
		const line = editor.container.querySelector(`.connection.node_out_node-${fromID}.node_in_node-${toID}`);
		if (!line) return;
		line.classList.add(`is-flow-${outcome || "started"}`);
		window.setTimeout(() => line.classList.remove(`is-flow-${outcome || "started"}`), 900);
	}

	function eventTime(event) {
		const date = new Date(event.started_at);
		return Number.isNaN(date.getTime()) ? "" : date.toLocaleTimeString("fa-IR", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
	}

	function renderRequestList(events) {
		const list = document.getElementById("lb-live-requests");
		const count = document.getElementById("lb-request-count");
		if (!list) return;
		list.replaceChildren();
		if (count) count.textContent = numberFa(events.length);
		if (!events.length) {
			const empty = document.createElement("li");
			empty.className = "lb-request-empty";
			empty.textContent = "در انتظار درخواست بعدی";
			list.append(empty);
			return;
		}
		for (const event of events.slice(0, 12)) {
			const item = document.createElement("li");
			item.className = `lb-request-item is-${event.outcome || "started"}${event.is_fallback ? " is-fallback" : ""}`;
			const main = document.createElement("div");
			const provider = document.createElement("strong");
			provider.textContent = event.provider_name || `سرویس‌دهنده ${event.provider_id}`;
			const message = document.createElement("span");
			message.textContent = `پیام ${numberFa(event.message_id)} · ${event.consumer_id === "api" ? "درخواست API" : event.consumer_id || "مصرف‌کننده"}`;
			main.append(provider, message);
			const meta = document.createElement("div");
			meta.className = "lb-request-meta";
			const badge = document.createElement("span");
			badge.className = "lb-request-status";
			badge.textContent = event.outcome === "success" ? "موفق" : event.outcome === "error" ? "خطا" : "در حال ارسال";
			const time = document.createElement("time");
			time.textContent = eventTime(event);
			meta.append(badge, time);
			item.append(main, meta);
			list.append(item);
		}
	}

	function updateLiveMetrics(events) {
		const since = Date.now() - 60000;
		const recent = events.filter((event) => new Date(event.started_at).getTime() >= since);
		const active = events.filter((event) => !event.finished_at && event.outcome === "started").length;
		const fallbacks = recent.filter((event) => event.is_fallback).length;
		const rate = document.getElementById("lb-live-rate");
		const activeCount = document.getElementById("lb-live-active");
		const fallbackCount = document.getElementById("lb-live-fallbacks");
		if (rate) rate.textContent = numberFa(recent.length);
		if (activeCount) activeCount.textContent = numberFa(active);
		if (fallbackCount) fallbackCount.textContent = numberFa(fallbacks);
		const totalsByGroup = new Map();
		for (const [providerID, drawflowID] of liveProviders) {
			const stat = liveStats.get(providerID);
			const fallbackCount = Number(stat?.fallback_messages_5m) || 0;
			updateLiveNode(graphForLive, drawflowID, stat, fallbackCount);
			const raw = graphForLive?.getNodeFromId(drawflowID);
			const groupID = Number(raw?.data?.groupID);
			if (!groupID || !stat) continue;
			const total = totalsByGroup.get(groupID) || { total_5m: 0, success_5m: 0, error_5m: 0, total_1h: 0, success_1h: 0, error_1h: 0, fallback_messages_5m: 0 };
			for (const key of ["total_5m", "success_5m", "error_5m", "total_1h", "success_1h", "error_1h", "fallback_messages_5m"]) total[key] += Number(stat[key]) || 0;
			totalsByGroup.set(groupID, total);
		}
		for (const [groupID, drawflowID] of liveGroups) updateLiveNode(graphForLive, drawflowID, totalsByGroup.get(groupID), totalsByGroup.get(groupID)?.fallback_messages_5m);
	}

	function consumeEvents(events) {
		const status = document.getElementById("lb-live-status");
		const normalized = [...events].sort((a, b) => Number(a.id) - Number(b.id));
		const lastProviderByMessage = new Map();
		for (const event of normalized) {
			const previous = eventStates.get(Number(event.id));
			const providerID = Number(event.provider_id);
			const drawflowID = liveProviders.get(providerID);
			const changed = !previous || previous.outcome !== event.outcome || previous.finished_at !== event.finished_at;
			if (changed && (previous || !initialLiveLoad)) {
				flashNode(graphForLive, drawflowID, event.outcome);
				if (event.is_fallback) flashConnection(graphForLive, liveProviders.get(lastProviderByMessage.get(Number(event.message_id))), drawflowID, event.outcome);
			}
			if (event.outcome === "error" || event.outcome === "success") lastProviderByMessage.set(Number(event.message_id), providerID);
			eventStates.set(Number(event.id), { outcome: event.outcome, finished_at: event.finished_at });
		}
		initialLiveLoad = false;
		renderRequestList(events);
		updateLiveMetrics(events);
		if (status) {
			status.textContent = "زنده · به‌روزرسانی هر ۲ ثانیه";
			status.parentElement?.classList.remove("is-offline");
		}
	}

	async function pollLive() {
		const status = document.getElementById("lb-live-status");
		try {
			const response = await fetch("/dashboard/providers/load-balancing/live", { credentials: "same-origin", cache: "no-store" });
			if (!response.ok) throw new Error("live endpoint failed");
			const payload = await response.json();
			liveStats.clear();
			for (const stat of payload.stats || []) liveStats.set(Number(stat.provider_id), stat);
			consumeEvents(payload.events || []);
		} catch (_error) {
			if (status) {
				status.textContent = "اتصال زنده قطع است";
				status.parentElement?.classList.add("is-offline");
			}
		}
	}

	function initTopology() {
		const canvas = document.getElementById("lb-topology");
		const source = document.getElementById("lb-topology-data");
		if (!canvas || !source || !window.Drawflow || canvas.dataset.ready === "1") return;
		liveProviders.clear();
		liveGroups.clear();
		const graph = buildDrawflow(canvas, JSON.parse(source.textContent), false);
		if (!graph) return;
		graphForLive = graph;
		for (const [routeID, drawflowID] of graph._avanIdMap) {
			const node = graph.getNodeFromId(drawflowID);
			if (node.data.kind === "provider") liveProviders.set(Number(node.data.providerID), drawflowID);
			if (node.data.kind === "group") liveGroups.set(Number(node.data.groupID), drawflowID);
		}
		canvas.addEventListener("dblclick", (event) => {
			const element = event.target.closest(".drawflow-node");
			if (!element) return;
			const node = graph.getNodeFromId(element.id.replace("node-", ""));
			if (node?.data?.kind === "group" && node.data.groupID) {
				window.location.href = `/dashboard/providers/load-balancing/${node.data.groupID}/edit`;
			} else if (node?.data?.kind === "provider" && node.data.providerID) {
				document.getElementById(`lb-provider-${node.data.providerID}`)?.querySelector("button")?.click();
			}
		});
		canvas.addEventListener("keydown", (event) => {
			if (event.key !== "Enter" && event.key !== " ") return;
			const element = event.target.closest(".drawflow-node");
			if (!element) return;
			event.preventDefault();
			const node = graph.getNodeFromId(element.id.replace("node-", ""));
			if (node?.data?.kind === "group" && node.data.groupID) window.location.href = `/dashboard/providers/load-balancing/${node.data.groupID}/edit`;
			if (node?.data?.kind === "provider" && node.data.providerID) document.getElementById(`lb-provider-${node.data.providerID}`)?.querySelector("button")?.click();
		});
		pollLive();
		window.setInterval(pollLive, 2000);
	}

	function inspectorField(labelText, input, helpText) {
		const label = document.createElement("label");
		label.className = "lb-inspector-field";
		const span = document.createElement("span");
		span.textContent = labelText;
		label.append(span, input);
		if (helpText) {
			const help = document.createElement("small");
			help.textContent = helpText;
			label.append(help);
		}
		return label;
	}

	function initBlueprint() {
		const canvas = document.getElementById("lb-blueprint-canvas");
		const source = document.getElementById("lb-blueprint-data");
		const form = canvas?.closest("form");
		if (!canvas || !source || !form || !window.Drawflow || canvas.dataset.ready === "1") return;
		const data = JSON.parse(source.textContent);
		const providerCatalog = new Map((data.providers || []).map((provider) => [Number(provider.id), provider]));
		const editor = buildDrawflow(canvas, data, true);
		if (!editor) return;
		form.classList.add("lb-form-ready");
		const picker = document.getElementById("lb-provider-picker");
		const inspector = document.getElementById("lb-node-inspector");
		let selectedNodeID = null;

		const getNode = (id) => id == null ? null : editor.getNodeFromId(String(id));
		const nodeList = () => Object.entries(rawNodes(editor)).map(([drawID, node]) => ({ drawID, node, data: node.data || {} }));
		const hasProviderNode = (providerID) => nodeList().some(({ data: node }) => node.kind === "provider" && Number(node.providerId) === Number(providerID));
		const refreshPicker = () => {
			const selectedType = Number(form.querySelector('[name="config_type"]')?.value);
			for (const option of picker?.options || []) {
				if (!option.value) continue;
				const provider = providerCatalog.get(Number(option.value));
				option.hidden = !provider || Number(provider.configType) !== selectedType || hasProviderNode(Number(option.value));
			}
		};

		const updateNode = (drawID, changes) => {
			const node = getNode(drawID);
			if (!node) return;
			Object.assign(node.data, changes);
			editor.updateNodeDataFromId(String(drawID), node.data);
			const content = canvas.querySelector(`#node-${drawID} .drawflow_content_node`);
			if (content) content.innerHTML = nodeHTML(node.data, true);
			syncForm();
		};

		const selectField = (values, selected) => {
			const select = document.createElement("select");
			for (const [value, label] of values) {
				const option = document.createElement("option");
				option.value = String(value);
				option.textContent = label;
				select.append(option);
			}
			select.value = String(selected ?? "");
			return select;
		};
		const numberField = (value, min, max) => {
			const input = document.createElement("input");
			input.type = "number";
			input.min = String(min);
			input.max = String(max);
			input.value = String(value);
			return input;
		};

		const showInspector = (drawID) => {
			selectedNodeID = drawID == null ? null : String(drawID);
			inspector.replaceChildren();
			const node = getNode(drawID);
			if (!node) {
				inspector.textContent = "گره‌ای را انتخاب کنید تا جزئیات و رفتار آن را تنظیم کنید.";
				return;
			}
			const d = node.data;
			const heading = document.createElement("strong");
			heading.textContent = d.label || kindLabels[d.kind] || kindLabels.provider;
			const subtitle = document.createElement("span");
			subtitle.className = "lb-inspector-type";
			subtitle.textContent = kindLabels[d.kind] || kindLabels.provider;
			inspector.append(heading, subtitle);
			if (d.kind === "provider") {
				const enabled = document.createElement("input");
				enabled.type = "checkbox";
				enabled.checked = d.enabled !== false;
				enabled.addEventListener("change", () => updateNode(drawID, { enabled: enabled.checked }));
				inspector.append(inspectorField("عضو فعال در گروه", enabled));
			} else if (d.kind === "condition") {
				const condition = selectField(Object.entries(conditionLabels), d.condition || "failures_in_window");
				condition.addEventListener("change", () => {
					updateNode(drawID, { condition: condition.value });
					showInspector(drawID);
				});
				inspector.append(inspectorField("نوع شرط", condition));
				if (d.condition === "failures_in_window" || !d.condition) {
					const providers = nodeList().filter(({ data: item }) => item.kind === "provider").map(({ data: item }) => [item.providerId, item.label]);
					const provider = selectField(providers, d.providerId);
					provider.addEventListener("change", () => updateNode(drawID, { providerId: Number(provider.value) }));
					inspector.append(inspectorField("بررسی خطای کدام سرویس‌دهنده؟", provider));
					const failures = numberField(d.failures || 3, 1, 100);
					failures.addEventListener("change", () => updateNode(drawID, { failures: Math.max(1, Math.min(100, Number(failures.value) || 1)) }));
					inspector.append(inspectorField("تعداد پیام‌های ناموفق", failures));
					const windowSeconds = numberField(d.windowSeconds || 5, 1, 600);
					windowSeconds.addEventListener("change", () => updateNode(drawID, { windowSeconds: Math.max(1, Math.min(600, Number(windowSeconds.value) || 1)) }));
					inspector.append(inspectorField("بازهٔ زمانی (ثانیه)", windowSeconds));
					const hint = document.createElement("p");
					hint.className = "lb-inspector-note";
					hint.textContent = "خروجی بله و خیر را به مسیرهای جداگانه وصل کنید.";
					inspector.append(hint);
				}
			} else if (d.kind === "retry") {
				const retries = numberField(d.retries ?? 2, 0, 10);
				retries.addEventListener("change", () => updateNode(drawID, { retries: Math.max(0, Math.min(10, Number(retries.value) || 0)) }));
				inspector.append(inspectorField("تلاش اضافه برای گره بعدی", retries, "این تعداد پس از تلاش اول انجام می‌شود و از مهلت کل گروه پیروی می‌کند."));
			} else if (d.kind === "start") {
				const note = document.createElement("p");
				note.className = "lb-inspector-note";
				note.textContent = "هر مسیر اجرایی از این گره آغاز می‌شود. آن را به شرط یا سرویس‌دهندهٔ اول وصل کنید.";
				inspector.append(note);
			}
		};

		function syncForm() {
			const graph = canonicalGraph(editor);
			const selectedType = Number(form.querySelector('[name="config_type"]')?.value);
			const allowed = graph.nodes.filter((node) => node.kind === "provider" && Number(providerCatalog.get(Number(node.providerId))?.configType) === selectedType);
			for (const provider of data.providers || []) {
				const id = Number(provider.id);
				const node = allowed.find((candidate) => Number(candidate.providerId) === id);
				const field = (name) => form.querySelector(`[name="${name}_${id}"]`);
				const selected = form.querySelector(`[name="member_${id}"]`);
				if (selected) selected.checked = Boolean(node);
				if (!node) continue;
				const weight = field("weight");
				const order = field("order");
				const enabled = field("enabled");
				const x = field("canvas_x");
				const y = field("canvas_y");
				if (weight) weight.value = String(Math.max(1, Math.min(1000, Number(node.weight) || 1)));
				if (order) order.value = String(Math.max(0, Number(node.order) || 0));
				if (enabled) enabled.checked = node.enabled !== false;
				if (x) x.value = String(node.x);
				if (y) y.value = String(node.y);
			}
			const routeField = form.querySelector("#lb-route-blueprint-json");
			if (routeField) routeField.value = JSON.stringify(graph);
			const legacyField = form.querySelector("#lb-edges-json");
			if (legacyField) legacyField.value = "[]";
			refreshPicker();
			if (selectedNodeID && !getNode(selectedNodeID)) showInspector(null);
		}

		const addRouteNode = (kind, nodeData) => {
			const existing = nodeList().length;
			const routeID = kind === "start" ? "start" : `${kind}:${Date.now()}-${existing}`;
			const item = {
				id: routeID, routeId: routeID, kind, label: nodeData.label || kindLabels[kind],
				x: 340 + (existing % 3) * 260, y: 80 + Math.floor(existing / 3) * 165,
				weight: 1, order: existing, enabled: true, condition: "failures_in_window", failures: 3,
				windowSeconds: 5, retries: 2, ...nodeData,
			};
			const idMap = editor._avanIdMap;
			const id = drawflowNode(editor, item, idMap, editor._avanEdgeConditions, true);
			const element = canvas.querySelector(`#node-${id}`);
			if (element) {
				element.tabIndex = 0;
				element.setAttribute("role", "button");
				element.setAttribute("aria-label", `${kindLabels[kind]}: ${item.label}`);
				element.addEventListener("keydown", (event) => {
					if (event.key === "Enter" || event.key === " ") {
						event.preventDefault();
						editor.dispatch("nodeSelected", id);
					}
				});
			}
			element?.classList.add("selected");
			showInspector(id);
			syncForm();
			return id;
		};

		document.getElementById("lb-provider-add")?.addEventListener("click", () => {
			const id = Number(picker?.value);
			const provider = providerCatalog.get(id);
			if (!provider || hasProviderNode(id)) return;
			const count = nodeList().filter(({ data: item }) => item.kind === "provider").length;
			addRouteNode("provider", {
				id: `provider:${id}`, routeId: `provider:${id}`, providerId: id,
				label: provider.label, type: provider.type, weight: 1, order: count,
				enabled: provider.enabled !== false,
			});
			picker.value = "";
		});
		document.getElementById("lb-condition-add")?.addEventListener("click", () => {
			const firstProvider = nodeList().find(({ data: item }) => item.kind === "provider")?.data;
			if (!firstProvider) {
				window.alert("ابتدا یک گره سرویس‌دهنده اضافه کنید.");
				return;
			}
			const conditionID = addRouteNode("condition", { providerId: Number(firstProvider.providerId), failures: 3, windowSeconds: 5 });
			const graph = canonicalGraph(editor);
			const startEdge = graph.edges.find((edge) => edge.from === "start" && graph.nodes.find((node) => node.id === edge.to)?.kind === "provider");
			if (startEdge) {
				const startID = editor._avanIdMap.get("start");
				const providerID = editor._avanIdMap.get(startEdge.to);
				if (startID && providerID) {
					editor.removeSingleConnection(startID, providerID, startEdge.output, "input_1");
					editor.addConnection(startID, conditionID, "output_1", "input_1");
					editor.addConnection(conditionID, providerID, "output_2", "input_1");
				}
			}
			syncForm();
		});
		document.getElementById("lb-retry-add")?.addEventListener("click", () => addRouteNode("retry", { retries: 2 }));
		document.getElementById("lb-node-remove")?.addEventListener("click", () => {
			if (!selectedNodeID) return;
			if (getNode(selectedNodeID)?.data?.kind === "start") {
				window.alert("گرهٔ شروع مسیر را نمی‌توان حذف کرد.");
				return;
			}
			editor.removeNodeId(selectedNodeID);
			selectedNodeID = null;
			showInspector(null);
			syncForm();
		});
		for (const button of document.querySelectorAll("[data-lb-zoom]")) {
			button.addEventListener("click", () => button.dataset.lbZoom === "in" ? editor.zoom_in() : editor.zoom_out());
		}
		picker?.addEventListener("change", refreshPicker);
		form.querySelector('[name="config_type"]')?.addEventListener("change", () => {
			const selectedType = Number(form.querySelector('[name="config_type"]')?.value);
			for (const { drawID, data: node } of nodeList()) {
				if (node.kind === "provider" && Number(providerCatalog.get(Number(node.providerId))?.configType) !== selectedType) editor.removeNodeId(drawID);
			}
			const validProviders = new Set(nodeList().filter(({ data: node }) => node.kind === "provider").map(({ data: node }) => Number(node.providerId)));
			for (const { drawID, data: node } of nodeList()) {
				if (node.kind === "condition" && node.condition === "failures_in_window" && !validProviders.has(Number(node.providerId))) editor.removeNodeId(drawID);
			}
			showInspector(null);
			syncForm();
		});
		editor.on("nodeSelected", (id) => showInspector(id));
		editor.on("nodeUnselected", () => showInspector(null));
		for (const event of ["nodeMoved", "nodeCreated", "nodeRemoved", "connectionCreated", "connectionRemoved"]) editor.on(event, syncForm);
		form.addEventListener("submit", (event) => {
			syncForm();
			const graph = canonicalGraph(editor);
			const members = graph.nodes.filter((node) => node.kind === "provider");
			if (graph.nodes.length > 100 || graph.edges.length > 300) {
				event.preventDefault();
				window.alert("نقشهٔ مسیر حداکثر می‌تواند ۱۰۰ گره و ۳۰۰ اتصال داشته باشد.");
				return;
			}
			const nodeIDs = new Set(graph.nodes.map((node) => node.id));
			const providerIDs = new Set(members.map((node) => Number(node.providerId)));
			const selectedType = Number(form.querySelector('[name="config_type"]')?.value);
			if (nodeIDs.size !== graph.nodes.length) {
				event.preventDefault();
				window.alert("هر گره باید شناسهٔ یکتا داشته باشد.");
				return;
			}
			if (!members.length || members.length !== providerIDs.size || members.some((node) => {
				const providerID = Number(node.providerId);
				return !Number.isSafeInteger(providerID) || providerID <= 0 || Number(providerCatalog.get(providerID)?.configType) !== selectedType;
			})) {
				event.preventDefault();
				window.alert("سرویس‌دهنده‌ها باید یکتا باشند و دست‌کم یکی به مسیر اضافه شود.");
				return;
			}
			const start = graph.nodes.find((node) => node.kind === "start");
			if (graph.nodes.filter((node) => node.kind === "start").length !== 1 || !start || !graph.edges.some((edge) => edge.from === start.id)) {
				event.preventDefault();
				window.alert("گرهٔ شروع مسیر را به شرط یا سرویس‌دهنده وصل کنید.");
				return;
			}
			if (graph.nodes.some((node) => !node.id || node.id.length > 80 || !["start", "provider", "condition", "retry"].includes(node.kind) ||
				(node.kind === "condition" && (!conditionLabels[node.condition] ||
					(node.condition === "failures_in_window" && (!providerIDs.has(Number(node.providerId)) || !(Number(node.failures) >= 1 && Number(node.failures) <= 100) || !(Number(node.windowSeconds) >= 1 && Number(node.windowSeconds) <= 600))))) ||
				(node.kind === "retry" && !(Number(node.retries) >= 0 && Number(node.retries) <= 10)))) {
				event.preventDefault();
				window.alert("گره‌ها یا سرویس‌دهندهٔ شرط خطا معتبر نیستند.");
				return;
			}
			const conditions = graph.nodes.filter((node) => node.kind === "condition");
			if (conditions.some((node) => !graph.edges.some((edge) => edge.from === node.id && edge.output === "output_1") || !graph.edges.some((edge) => edge.from === node.id && edge.output === "output_2"))) {
				event.preventDefault();
				window.alert("هر دو خروجی بله و خیر شرط را به ادامهٔ مسیر وصل کنید.");
				return;
			}
			const adjacency = new Map(graph.nodes.map((node) => [node.id, []]));
			for (const edge of graph.edges) adjacency.get(edge.from)?.push(edge.to);
			const reachable = new Set();
			const markReachable = (id) => {
				if (reachable.has(id)) return;
				reachable.add(id);
				for (const next of adjacency.get(id) || []) markReachable(next);
			};
			markReachable(start.id);
			if (reachable.size !== graph.nodes.length) {
				event.preventDefault();
				window.alert("همهٔ گره‌ها باید از گرهٔ شروع قابل دسترسی باشند.");
				return;
			}
			const state = new Map();
			const hasCycle = (id) => {
				if (state.get(id) === 1) return true;
				if (state.get(id) === 2) return false;
				state.set(id, 1);
				for (const next of adjacency.get(id) || []) if (hasCycle(next)) return true;
				state.set(id, 2);
				return false;
			};
			if ([...adjacency.keys()].some(hasCycle)) {
				event.preventDefault();
				window.alert("مسیرهای مسیریابی نباید حلقه داشته باشند.");
				return;
			}
			const providerPaths = new Map();
			const reachesProvider = (id) => {
				if (providerPaths.has(id)) return providerPaths.get(id);
				const node = graph.nodes.find((candidate) => candidate.id === id);
				if (node?.kind === "provider") return true;
				const found = (adjacency.get(id) || []).some(reachesProvider);
				providerPaths.set(id, found);
				return found;
			};
			if (graph.nodes.some((node) => node.kind !== "provider" && !reachesProvider(node.id))) {
				event.preventDefault();
				window.alert("هر مسیر شرط و تلاش مجدد باید به یک سرویس‌دهنده برسد.");
			}
		});
		refreshPicker();
		syncForm();
		showInspector(null);
	}

	function init() {
		if (!window.Drawflow) return;
		initTopology();
		initBlueprint();
	}
	window.addEventListener("avan:dashboard-content-loaded", init);
	if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init, { once: true });
	else init();
})();

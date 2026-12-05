(() => {
	const conditionLabels = {
		on_error: "خطای عمومی",
		on_timeout: "پایان مهلت پاسخ",
		on_rate_limit: "محدودیت نرخ",
		always: "پس از هر خطا",
	};
	const conditionValues = Object.keys(conditionLabels);
	const nodesByType = {};
	const providerNodesByID = new Map();
	const liveProviders = new Map();
	const liveGroups = new Map();
	const liveConsumers = new Map();
	const providerCatalog = new Map();
	const eventStates = new Map();
	let graphForLive;
	let liveConsumerNode;
	let selectedNode = null;
	let initialLiveLoad = true;

	const numberFa = (value) => Number(value || 0).toLocaleString("fa-IR");
	const palette = () => {
		const style = getComputedStyle(document.documentElement);
		return {
			primary: style.getPropertyValue("--avan-primary").trim() || "#780C28",
			dark: document.documentElement.classList.contains("dark"),
		};
	};
	const statusColor = (node) => {
		const colors = palette();
		if (node.properties.kind === "consumer") return "#168b7a";
		if (node.properties.kind === "group") return node.properties.enabled === false ? (colors.dark ? "#77717c" : "#9c96a0") : colors.primary;
		if (node.properties.pulseUntil > Date.now()) return "#f5c94e";
		if (node.properties.enabled === false) return colors.dark ? "#77717c" : "#9c96a0";
		if (node.properties.errors > 0 && node.properties.total >= 5 && node.properties.errors / node.properties.total >= 0.5) return "#d54e58";
		return colors.primary;
	};

	function ConsumerNode() {
		this.addOutput("درخواست", "route");
		this.properties = { kind: "consumer", label: "مصرف‌کننده‌های صف", count: 1, requests: 0, active: 0, pulseUntil: 0 };
		this.size = [236, 105];
		this.color = "#168b7a";
		this.bgcolor = "#172a2a";
		this.shape = LiteGraph.ROUND_SHAPE;
	}
	ConsumerNode.title = "مصرف‌کننده";
	ConsumerNode.prototype.onDrawForeground = function (ctx) {
		drawNodeStatus(this, ctx, `${numberFa(this.properties.count)} مصرف‌کننده · ${numberFa(this.properties.requests)} تلاش در دقیقه`);
	};

	function GroupNode() {
		this.addInput("درخواست", "route");
		this.addOutput("مسیر", "route");
		this.properties = { kind: "group", groupID: 0, enabled: true, label: "گروه مسیریابی" };
		this.size = [228, 90];
		this.color = palette().primary;
		this.bgcolor = palette().dark ? "#2a2028" : "#fff8f8";
		this.shape = LiteGraph.ROUND_SHAPE;
	}
	GroupNode.title = "مسیریاب";
	GroupNode.prototype.onDrawForeground = function (ctx) {
		drawNodeStatus(this, ctx, this.properties.enabled ? "مسیریابی فعال" : "مسیریابی متوقف");
	};

	function ProviderNode() {
		this.addInput("درخواست / جایگزین", "route");
		this.addOutput("در صورت خطا", "route");
		this.properties = {
			kind: "provider", providerID: 0, enabled: true, memberEnabled: true, weight: 1,
			condition: "on_error", errors: 0, total: 0, requests: 0, active: 0, pulseUntil: 0,
		};
		this.addWidget("toggle", "عضو فعال", true, (value) => {
			this.properties.memberEnabled = value;
			this.properties.enabled = value && this.properties.providerEnabled !== false;
			this.setDirtyCanvas(true, true);
		});
		this.addWidget("number", "وزن", 1, (value) => {
			this.properties.weight = Math.max(1, Math.min(1000, Number(value) || 1));
		}, { min: 1, max: 1000, step: 1 });
		this.addWidget("combo", "شرط ورودی", "خطای عمومی", (label) => {
			this.properties.condition = conditionValues.find((value) => conditionLabels[value] === label) || "on_error";
		}, { values: Object.values(conditionLabels) });
		this.size = [254, 156];
		this.color = palette().primary;
		this.bgcolor = palette().dark ? "#26242b" : "#ffffff";
		this.shape = LiteGraph.ROUND_SHAPE;
	}
	ProviderNode.title = "سرویس‌دهنده";
	ProviderNode.prototype.onConfigure = function () {
		this.properties = this.properties || {};
		this.properties.kind = "provider";
		const enabled = this.properties.memberEnabled ?? this.properties.enabled ?? true;
		this.properties.memberEnabled = enabled;
		this.properties.enabled = enabled && this.properties.providerEnabled !== false;
		const weight = this.properties.weight || 1;
		const condition = this.properties.condition || "on_error";
		for (const widget of this.widgets || []) {
			if (widget.name === "عضو فعال") widget.value = enabled;
			if (widget.name === "وزن") widget.value = weight;
			if (widget.name === "شرط ورودی") widget.value = conditionLabels[condition] || conditionLabels.on_error;
		}
	};
	ProviderNode.prototype.onWidgetChanged = function (name, value) {
		if (name === "وزن") this.properties.weight = Math.max(1, Math.min(1000, Number(value) || 1));
		if (name === "عضو فعال") {
			this.properties.memberEnabled = Boolean(value);
			this.properties.enabled = Boolean(value) && this.properties.providerEnabled !== false;
		}
		if (name === "شرط ورودی") this.properties.condition = conditionValues.find((key) => conditionLabels[key] === value) || "on_error";
		if (this.graph?.onBlueprintChanged) this.graph.onBlueprintChanged();
	};
	ProviderNode.prototype.onDrawForeground = function (ctx) {
		const p = this.properties;
		const healthText = p.active ? `${numberFa(p.active)} در حال ارسال` : `${numberFa(p.requests)} تلاش در دقیقه`;
		drawNodeStatus(this, ctx, healthText);
	};

	function drawNodeStatus(node, ctx, label) {
		const { dark } = palette();
		const pulse = node.properties.pulseUntil > Date.now();
		ctx.save();
		ctx.direction = "rtl";
		ctx.textAlign = "right";
		ctx.font = "12px IRANSans, Tahoma, sans-serif";
		ctx.fillStyle = dark ? "#c5c0ca" : "#716a74";
		ctx.fillText(label, node.size[0] - 14, node.size[1] - 11);
		if (pulse) {
			const remaining = Math.max(0, node.properties.pulseUntil - Date.now());
			ctx.globalAlpha = Math.min(0.85, remaining / 500);
			ctx.strokeStyle = "#f5c94e";
			ctx.lineWidth = 3;
			ctx.beginPath();
			ctx.roundRect(3, 3, node.size[0] - 6, node.size[1] - 6, 8);
			ctx.stroke();
		}
		ctx.restore();
	}

	function registerNodes() {
		if (!window.LiteGraph || nodesByType.provider) return;
		LiteGraph.registerNodeType("avan/consumer", ConsumerNode);
		LiteGraph.registerNodeType("avan/group", GroupNode);
		LiteGraph.registerNodeType("avan/provider", ProviderNode);
		nodesByType.consumer = true;
		nodesByType.provider = true;
	}

	function createNode(graph, item) {
		const type = item.kind === "consumer" ? "avan/consumer" : item.kind === "group" ? "avan/group" : "avan/provider";
		const node = LiteGraph.createNode(type);
		if (!node) return null;
		node.title = item.label || node.title;
		node.pos = [Number(item.x) || 0, Number(item.y) || 0];
		node.properties = { ...node.properties, ...item };
		if (item.kind === "provider") {
			node.properties.memberEnabled = item.memberEnabled ?? item.enabled ?? true;
			node.properties.providerEnabled = item.providerEnabled ?? true;
			node.properties.enabled = node.properties.memberEnabled && node.properties.providerEnabled;
			node.properties.condition = item.condition || "on_error";
			node.properties.weight = Number(item.weight) || 1;
			if (item.providerID != null) providerNodesByID.set(Number(item.providerID), node);
		} else if (item.kind === "consumer") {
			liveConsumerNode = node;
		}
		graph.add(node);
		if (item.kind === "provider") node.onConfigure?.({});
		node.color = statusColor(node);
		return node;
	}

	function buildGraph(canvas, data, editable) {
		registerNodes();
		if (!canvas || !data || !window.LiteGraph) return null;
		canvas.dir = "rtl";
		const graph = new LGraph();
		const nodeMap = new Map();
		providerNodesByID.clear();
		for (const item of data.nodes || []) {
			const node = createNode(graph, item);
			if (node) nodeMap.set(item.id, node);
		}
		for (const edge of data.edges || []) {
			const from = nodeMap.get(edge.from);
			const to = nodeMap.get(edge.to);
			if (!from || !to) continue;
			const link = from.connect(0, to, 0);
			if (link) link.color = edge.condition === "on_timeout" ? "#d69242" : edge.condition === "on_rate_limit" ? "#7257bd" : "#9b6578";
			if (to.properties.kind === "provider" && edge.condition) {
				to.properties.condition = edge.condition;
				for (const widget of to.widgets || []) {
					if (widget.name === "شرط ورودی") widget.value = conditionLabels[edge.condition] || conditionLabels.on_error;
				}
			}
		}
		const graphCanvas = new LGraphCanvas(canvas, graph, { autoresize: true });
		graphCanvas.background_image = null;
		graphCanvas.read_only = !editable;
		graphCanvas.render_shadows = false;
		graphCanvas.show_info = false;
		graphCanvas.ds.scale = editable ? 0.9 : 0.82;
		graphCanvas.startRendering();
		graphCanvas.resize();
		graph.canvas = graphCanvas;
		graph.nodeMap = nodeMap;
		return graph;
	}

	function initTopology() {
		const canvas = document.getElementById("lb-topology");
		const source = document.getElementById("lb-topology-data");
		if (!canvas || !source || !window.LiteGraph || canvas.dataset.ready === "1") return;
		canvas.dataset.ready = "1";
		liveProviders.clear();
		liveGroups.clear();
		liveConsumers.clear();
		const data = JSON.parse(source.textContent);
		const graph = buildGraph(canvas, data, false);
		if (!graph) return;
		graphForLive = graph;
		for (const node of graph._nodes) {
			if (node.properties.kind === "provider") liveProviders.set(Number(node.properties.providerID), node);
			if (node.properties.kind === "group") liveGroups.set(Number(node.properties.groupID), node);
			if (node.properties.kind === "consumer") liveConsumerNode = node;
		}
		graph.canvas.onNodeDblClicked = (node) => {
			const id = node.properties.groupID;
			if (node.properties.kind === "group" && id) document.getElementById(`lb-edit-${id}`)?.querySelector("button")?.click();
			if (node.properties.kind === "provider" && node.properties.providerID) document.getElementById(`lb-provider-${node.properties.providerID}`)?.querySelector("button")?.click();
		};
		graph.canvas.getCanvas().addEventListener("dblclick", (event) => event.preventDefault());
		startLivePolling();
	}

	function setPulse(node) {
		if (!node) return;
		node.properties.pulseUntil = Date.now() + (window.matchMedia("(prefers-reduced-motion: reduce)").matches ? 120 : 850);
		node.setDirtyCanvas(true, true);
	}

	function ensureLiveConsumer(event, providerNode) {
		const id = event.consumer_id || "worker";
		if (liveConsumers.has(id)) return liveConsumers.get(id);
		const node = LiteGraph.createNode("avan/consumer");
		if (!node) return liveConsumerNode;
		node.title = id === "api" ? "درخواست مستقیم API" : `مصرف‌کننده · ${id}`;
		node.properties = { ...node.properties, kind: "consumer", consumerID: id, count: 1, requests: 0, active: 0 };
		node.pos = [45, 275 + liveConsumers.size * 135];
		graphForLive?.add(node);
		const group = providerNode && liveGroups.get(Number(providerNode.properties.groupID));
		if (group) {
			const slot = group.inputs.length;
			group.addInput(`از ${id}`, "route");
			node.connect(0, group, slot);
		}
		node.color = "#168b7a";
		liveConsumers.set(id, node);
		return node;
	}

	function eventTime(event) {
		const value = event.started_at;
		const date = new Date(value);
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
		for (const node of liveProviders.values()) {
			const nodeEvents = recent.filter((event) => Number(event.provider_id) === Number(node.properties.providerID));
			const allNodeEvents = events.filter((event) => Number(event.provider_id) === Number(node.properties.providerID));
			node.properties.requests = nodeEvents.length;
			node.properties.active = allNodeEvents.filter((event) => !event.finished_at && event.outcome === "started").length;
		node.color = statusColor(node);
			node.setDirtyCanvas(true, true);
		}
		if (liveConsumerNode) {
			liveConsumerNode.properties.requests = recent.length;
			liveConsumerNode.properties.active = active;
			liveConsumerNode.setDirtyCanvas(true, true);
		}
		for (const [consumerID, node] of liveConsumers) {
			const consumerEvents = recent.filter((event) => (event.consumer_id || "worker") === consumerID);
			const allConsumerEvents = events.filter((event) => (event.consumer_id || "worker") === consumerID);
			node.properties.requests = consumerEvents.length;
			node.properties.active = allConsumerEvents.filter((event) => !event.finished_at && event.outcome === "started").length;
			node.setDirtyCanvas(true, true);
		}
	}

	function consumeEvents(events) {
		const status = document.getElementById("lb-live-status");
		const normalized = [...events].sort((a, b) => Number(a.id) - Number(b.id));
		for (const event of normalized) {
			const previous = eventStates.get(Number(event.id));
			const providerNode = liveProviders.get(Number(event.provider_id));
			const consumerNode = ensureLiveConsumer(event, providerNode);
			if (previous && previous.outcome === event.outcome && previous.finished_at === event.finished_at) continue;
			if ((previous || !initialLiveLoad) && (!previous || previous.outcome !== event.outcome || previous.finished_at !== event.finished_at)) {
				setPulse(providerNode);
				setPulse(consumerNode);
				setPulse(liveConsumerNode);
			}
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
			consumeEvents(payload.events || []);
		} catch (_error) {
			if (status) {
				status.textContent = "اتصال زنده قطع است";
				status.parentElement?.classList.add("is-offline");
			}
		}
	}

	function startLivePolling() {
		pollLive();
		window.setInterval(pollLive, 2000);
	}

	function initBlueprint() {
		const canvas = document.getElementById("lb-blueprint-canvas");
		const source = document.getElementById("lb-blueprint-data");
		const form = canvas?.closest("form");
		if (!canvas || !source || !form || !window.LiteGraph || canvas.dataset.ready === "1") return;
		canvas.dataset.ready = "1";
		const data = JSON.parse(source.textContent);
		providerCatalog.clear();
		selectedNode = null;
		for (const provider of data.providers || []) providerCatalog.set(Number(provider.id), provider);
		const graph = buildGraph(canvas, data, true);
		if (!graph) return;
		form.classList.add("lb-form-ready");
		const picker = document.getElementById("lb-provider-picker");
		const inspector = document.getElementById("lb-node-inspector");
		const conditionCodeByLabel = Object.fromEntries(Object.entries(conditionLabels).map(([key, label]) => [label, key]));

		const refreshPicker = () => {
			const selectedType = Number(form.querySelector('[name="config_type"]')?.value);
			for (const option of picker?.options || []) {
				if (!option.value) continue;
				const provider = providerCatalog.get(Number(option.value));
				option.hidden = !provider || Number(provider.configType) !== selectedType || hasProviderNode(Number(option.value));
			}
		};
		const showInspector = (node) => {
			selectedNode = node;
			if (!inspector) return;
			if (!node || node.properties.kind !== "provider") {
				inspector.textContent = "گره سرویس‌دهنده را انتخاب کنید تا وزن و شرط اتصال آن را ویرایش کنید.";
				return;
			}
			const provider = providerCatalog.get(Number(node.properties.providerID));
			const conditionLabel = conditionLabels[node.properties.condition] || conditionLabels.on_error;
			inspector.innerHTML = "";
			const title = document.createElement("strong");
			title.textContent = node.title;
			const type = document.createElement("span");
			type.textContent = provider?.type || "سرویس‌دهنده";
			const help = document.createElement("p");
			help.textContent = `شرط اتصال ورودی: ${conditionLabel}. وزن ${numberFa(node.properties.weight)} در انتخاب بین مسیرهای هم‌شرط اثر دارد.`;
			inspector.append(title, type, help);
		};
		const hasProviderNode = (providerID) => graph._nodes.some((node) => node.properties.kind === "provider" && Number(node.properties.providerID) === providerID);
		const syncForm = () => {
			const providerNodes = graph._nodes.filter((node) => node.properties.kind === "provider");
			const selectedType = Number(form.querySelector('[name="config_type"]')?.value);
			const allowed = providerNodes.filter((node) => Number(providerCatalog.get(Number(node.properties.providerID))?.configType) === selectedType);
			for (const provider of data.providers || []) {
				const id = Number(provider.id);
				const node = allowed.find((candidate) => Number(candidate.properties.providerID) === id);
				const field = (name) => form.querySelector(`[name="${name}_${id}"]`);
				const selected = form.querySelector(`[name="member_${id}"]`);
				if (selected) selected.checked = Boolean(node);
				if (!node) continue;
				const weight = field("weight");
				const order = field("order");
				const enabled = field("enabled");
				const x = field("canvas_x");
				const y = field("canvas_y");
				if (weight) weight.value = String(Math.max(1, Math.min(1000, Number(node.properties.weight) || 1)));
				if (order) order.value = String(Math.max(0, Number(node.properties.fallbackOrder) || 0));
				if (enabled) enabled.checked = node.properties.memberEnabled !== false;
				if (x) x.value = String(Math.round(node.pos[0]));
				if (y) y.value = String(Math.round(node.pos[1]));
			}
			const edges = [];
			for (const link of Object.values(graph.links || {})) {
				const from = graph.getNodeById(link.origin_id);
				const to = graph.getNodeById(link.target_id);
				if (!from || !to || to.properties.kind !== "provider") continue;
				const fromProviderID = from.properties.kind === "provider" ? Number(from.properties.providerID) : null;
				edges.push({
					fromProviderId: fromProviderID,
					toProviderId: Number(to.properties.providerID),
					condition: fromProviderID == null ? "always" : (conditionCodeByLabel[to.properties.condition] || to.properties.condition || "on_error"),
				});
			}
			const edgesField = form.querySelector("#lb-edges-json");
			if (edgesField) edgesField.value = JSON.stringify(edges);
			const count = form.querySelector(".lb-blueprint-count");
			if (count) count.textContent = numberFa(allowed.length);
			refreshPicker();
		};

		const addProvider = () => {
			const id = Number(picker?.value);
			const provider = providerCatalog.get(id);
			if (!provider || hasProviderNode(id)) return;
			const node = LiteGraph.createNode("avan/provider");
			node.title = provider.label;
			node.properties = { ...node.properties, ...provider, kind: "provider", providerID: id, providerEnabled: provider.enabled, memberEnabled: true, enabled: provider.enabled, weight: 1, condition: "on_error", fallbackOrder: graph._nodes.filter((item) => item.properties.kind === "provider").length };
			node.pos = [340 + (graph._nodes.filter((item) => item.properties.kind === "provider").length % 3) * 270, 100 + Math.floor(graph._nodes.filter((item) => item.properties.kind === "provider").length / 3) * 190];
			graph.add(node);
			providerNodesByID.set(id, node);
			graph.canvas.selectNode(node);
			showInspector(node);
			graph.onBlueprintChanged?.();
		};

		document.getElementById("lb-provider-add")?.addEventListener("click", addProvider);
		document.getElementById("lb-node-remove")?.addEventListener("click", () => {
			const node = selectedNode || graph.canvas.selected_nodes && Object.values(graph.canvas.selected_nodes)[0];
			if (!node || node.properties.kind !== "provider") return;
			graph.remove(node);
			selectedNode = null;
			showInspector(null);
			graph.onBlueprintChanged?.();
		});
		picker?.addEventListener("change", refreshPicker);
		form.querySelector('[name="config_type"]')?.addEventListener("change", () => {
			const selectedType = Number(form.querySelector('[name="config_type"]')?.value);
			for (const node of [...graph._nodes]) {
				if (node.properties.kind === "provider" && Number(providerCatalog.get(Number(node.properties.providerID))?.configType) !== selectedType) graph.remove(node);
			}
			showInspector(null);
			graph.onBlueprintChanged?.();
		});
		graph.onBlueprintChanged = syncForm;
		graph.onNodeConnectionChange = syncForm;
		graph.onNodeRemoved = (node) => {
			if (node.properties.kind === "provider") providerNodesByID.delete(Number(node.properties.providerID));
			syncForm();
		};
		graph.canvas.onNodeSelected = showInspector;
		graph.canvas.onNodeMoved = syncForm;
		form.addEventListener("submit", (event) => {
			syncForm();
			const members = graph._nodes.filter((node) => node.properties.kind === "provider");
			if (!members.length) {
				event.preventDefault();
				window.alert("حداقل یک سرویس‌دهنده را به نقشه اضافه کنید.");
				return;
			}
			const adjacency = new Map(members.map((node) => [Number(node.properties.providerID), []]));
			for (const link of Object.values(graph.links || {})) {
				const from = graph.getNodeById(link.origin_id);
				const to = graph.getNodeById(link.target_id);
				if (from?.properties.kind === "provider" && to?.properties.kind === "provider") {
					adjacency.get(Number(from.properties.providerID))?.push(Number(to.properties.providerID));
				}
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
				window.alert("مسیرهای جایگزین نباید حلقه داشته باشند. اتصال‌های چرخه‌ای را حذف کنید.");
			}
		});
		refreshPicker();
		syncForm();
	}

	function init() {
		if (!window.LiteGraph) return;
		initTopology();
		initBlueprint();
	}
	window.addEventListener("avan:dashboard-content-loaded", init);
	if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init, { once: true });
	else init();
})();

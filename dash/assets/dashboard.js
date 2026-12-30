const pathParts = window.location.pathname.split("/");
const containerName = decodeURIComponent(pathParts.pop());

const DASH = "–";
const $ = (id) => document.getElementById(id);

// ---------- helpers ----------

function el(tag, content, className) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (content instanceof Node) node.append(content);
    else if (content !== undefined) node.textContent = content;
    return node;
}

function text(value) {
    return value === undefined || value === null || value === "" ? DASH : String(value);
}

function yesNo(value) {
    return value ? "yes" : "no";
}

function list(items, mono) {
    if (!items?.length) return DASH;
    const ul = el("ul", undefined, "plain");
    for (const item of items) {
        ul.append(el("li", item, mono ? "mono" : undefined));
    }
    return ul;
}

// rows: [label, value][]; falsy rows are skipped so rows can be conditional
function renderRows(id, rows) {
    const nodes = [];
    for (const row of rows) {
        if (!row) continue;
        const [label, value] = row;
        nodes.push(el("dt", label), el("dd", value instanceof Node ? value : text(value)));
    }
    $(id).replaceChildren(...nodes);
}

function fmtDuration(totalSeconds) {
    if (!Number.isFinite(totalSeconds) || totalSeconds < 0) return DASH;
    let s = Math.floor(totalSeconds);
    const d = Math.floor(s / 86400); s %= 86400;
    const h = Math.floor(s / 3600);  s %= 3600;
    const m = Math.floor(s / 60);    s %= 60;
    if (d) return `${d}d ${h}h ${m}m`;
    if (h) return `${h}h ${m}m`;
    if (m) return `${m}m ${s}s`;
    return `${s}s`;
}

function fmtSeconds(seconds) {
    if (!Number.isFinite(seconds)) return DASH;
    return seconds < 60 ? `${seconds.toFixed(1)} s` : fmtDuration(seconds);
}

// cgroup cpu.max style: "<quota|max> <period>"
function fmtCpuLimit(raw) {
    if (!raw) return DASH;
    const [quota, period] = raw.split(" ");
    if (quota === "max") return "unlimited";
    const cores = Number(quota) / Number(period);
    if (!Number.isFinite(cores)) return raw;
    return `${+cores.toFixed(2)} ${cores === 1 ? "core" : "cores"}`;
}

const PROC_STATES = {
    R: "running", S: "sleeping", D: "disk sleep", Z: "zombie",
    T: "stopped", t: "tracing stop", I: "idle",
};

function fmtState(code) {
    const ch = typeof code === "number" ? String.fromCharCode(code) : String(code ?? "");
    return PROC_STATES[ch] ? `${PROC_STATES[ch]} (${ch})` : text(ch);
}

function connectionsTable(conns) {
    if (!conns?.length) return el("p", "No open connections", "muted");

    const head = el("tr");
    for (const h of ["State", "Proto", "Local address", "Remote address"]) {
        head.append(el("th", h));
    }

    const body = el("tbody");
    for (const c of conns) {
        const tr = el("tr");
        tr.append(
            el("td", c.state),
            el("td", c.proto),
            el("td", c.local_addr, "mono"),
            el("td", c.remote_addr, "mono"),
        );
        body.append(tr);
    }

    const table = el("table");
    table.append(el("thead", head), body);
    return table;
}

function setStatus(message, isError) {
    const status = $("status");
    status.textContent = message;
    status.classList.toggle("error", Boolean(isError));
}

// ---------- rendering ----------

function render(data) {
    const info = data.container_spec ?? {};
    const spec = info.containerSpec ?? {};
    const proc = info.process ?? {};
    const cpu = data.cpu ?? {};
    const mem = data.memory ?? {};
    const net = data.network ?? {};
    const ports = info.network?.ports ?? [];

    let now = Date.parse(data.timestamp);
    if (Number.isNaN(now)) now = Date.now();
    const uptime = info.started ? now / 1000 - info.started : NaN;

    // header
    $("contName").textContent = text(data.name);
    $("cpu").textContent = `CPU ${text(cpu.usage_percent)}`;
    $("memory").textContent = `Memory ${text(mem.current)}`;

    renderRows("process", [
        ["PID", data.pid],
        ["Parent PID", proc.ppid],
        ["State", fmtState(proc.state)],
        ["Threads", proc.num_threads],
        ["Started", info.started ? new Date(info.started * 1000).toLocaleString() : DASH],
        ["Uptime", fmtDuration(uptime)],
        ["Cgroup", el("span", text(data.cgroup), "mono")],
    ]);

    renderRows("cpuStats", [
        ["Usage", cpu.usage_percent],
        ["Limit", fmtCpuLimit(spec.cpu)],
        ["CPU time", fmtSeconds(cpu.usage_usec / 1e6)],
        [
            "Throttled",
            cpu.nr_throttled === undefined
                ? DASH
                : `${cpu.nr_throttled} times (${((cpu.throttled_usec ?? 0) / 1e6).toFixed(1)} s total)`,
        ],
    ]);

    renderRows("memStats", [
        ["Current", mem.current],
        ["Limit", mem.max],
    ]);

    renderRows("network", [
        ["IP", info.network?.IP],
        ["Ports", list(ports.map((p) => `${p.hostPort}:${p.containerPort}`), true)],
        ["Received", `${text(net.received_per_second)} (${text(net.received_total)} total)`],
        ["Sent", `${text(net.sent_per_second)} (${text(net.sent_total)} total)`],
        ["Connections", net.total_connections],
    ]);

    $("connections").replaceChildren(connectionsTable(net.connections));

    // environment is intentionally not shown (may contain secrets)
    renderRows("config", [
        ["Command", list(spec.command, true)],
        ["Volumes", list(spec.volumes, true)],
        ["Run as nobody", yesNo(spec.nobody)],
        spec["static-ip"] && ["Static IP", spec["static-ip"]],
        spec.resolv && ["resolv.conf", spec.resolv],
    ]);

    setStatus(`Live · updated ${new Date(now).toLocaleTimeString()}`);
}

// ---------- live updates ----------

const events = new EventSource(
    "/api/cont/" + encodeURIComponent(containerName)
);

events.onmessage = function (event) {
    let data;
    try {
        data = JSON.parse(event.data);
    } catch (err) {
        console.error("Invalid stats payload:", err);
        return;
    }
    render(data);
    $("dashboard").hidden = false;
};

events.onerror = function () {
    console.error("Connection interrupted. Reconnecting...");
    setStatus("Connection interrupted. Reconnecting…", true);
};

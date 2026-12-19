function messageRow(text) {
    const td = document.createElement("td");
    td.colSpan = 2;
    td.textContent = text;
    const tr = document.createElement("tr");
    tr.append(td);
    return tr;
}

async function loadContainers() {
    const body = document.getElementById("containers");

    try {
        const res = await fetch("/api/cont");
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const conts = await res.json();

        if (conts.length === 0) {
            body.replaceChildren(messageRow("No containers"));
            return;
        }

        const rows = conts.map((cont) => {
            const a = document.createElement("a");
            a.href = `/cont/${encodeURIComponent(cont.name)}`;
            a.textContent = cont.name;
            const nameCell = document.createElement("td");
            nameCell.append(a);

            const statusCell = document.createElement("td");
            statusCell.textContent = cont.status;
            statusCell.className = `status-${cont.status.split(" ")[0]}`;

            const tr = document.createElement("tr");
            tr.append(nameCell, statusCell);
            return tr;
        });
        body.replaceChildren(...rows);
    } catch (err) {
        body.replaceChildren(messageRow(`Could not load containers: ${err.message}`));
    }
}

loadContainers();
const pathParts = window.location.pathname.split("/");
const containerName = decodeURIComponent(pathParts.pop());

const events = new EventSource(
    "/api/cont/" + encodeURIComponent(containerName)
);

const output = document.getElementById("stats");
const cont = document.getElementById("contName");
const cpu = document.getElementById("cpu");
const mem = document.getElementById("memory");

events.onmessage = function(event) {
    const data = JSON.parse(event.data);
    output.textContent = JSON.stringify(data, null, 2);
    cont.textContent = data.name;
    cpu.textContent = data.cpu.usage_percent;
    mem.textContent = data.memory.current;
};

events.onerror = function() {
    console.error("Connection interrupted. Reconnecting...");
};
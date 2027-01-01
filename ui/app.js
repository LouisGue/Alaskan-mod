"use strict";

const picker = document.querySelector("#instance");
const status = document.querySelector("#status");
const quit = document.querySelector("#quit");
const actions = [...document.querySelectorAll("[data-action]")];
let busy = false;
let closed = false;

function controls() {
  picker.disabled = busy || closed || !picker.value && picker.options.length === 0;
  for (const button of actions) {
    button.disabled = busy || closed || !picker.value;
  }
  quit.disabled = busy || closed;
}

function announce(message, error = false) {
  status.textContent = message;
  status.classList.toggle("error", error);
}

async function request(path, data) {
  const options = data === undefined ? {} : {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify(data)
  };
  const result = await fetch(path, options);
  const payload = await result.json();
  if (!result.ok) throw new Error(payload.error || "Opération indisponible");
  return payload;
}

async function perform(action) {
  if (busy || closed || !picker.value) return;
  busy = true;
  controls();
  announce({
    check: "Recherche de la dernière version sur GitHub…",
    update: "Vérification et téléchargement de la mise à jour…",
    play: "Vérification du mod avant le lancement…",
    offline: "Lancement de la version installée…"
  }[action]);
  try {
    const result = await request("api/action", {instance: picker.value, action});
    announce(result.message);
  } catch (error) {
    announce(error.message, true);
  } finally {
    busy = false;
    controls();
  }
}

async function start() {
  try {
    const data = await request("api/instances");
    picker.replaceChildren(new Option("Choisir une instance", ""));
    for (const game of data.instances) {
      picker.add(new Option(`${game.name} · ${game.minecraft} (${game.id})`, game.id));
    }
    picker.value = data.selected;
    controls();
    if (picker.value) await perform("check");
    else announce(data.instances.length ? "Choisis ton instance Fabric." : "Crée ou importe une instance Fabric dans PrismLauncher.");
  } catch (error) {
    announce(error.message, true);
    picker.replaceChildren();
    controls();
  }
}

picker.addEventListener("change", () => { controls(); void perform("check"); });
for (const button of actions) {
  button.addEventListener("click", () => { void perform(button.dataset.action); });
}
quit.addEventListener("click", async () => {
  try {
    await request("api/quit", {});
    closed = true;
    controls();
    announce("Launcher fermé. Tu peux fermer cet onglet.");
  } catch (error) {
    announce(error.message, true);
  }
});
void start();

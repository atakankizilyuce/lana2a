const demo = document.querySelector("figure");
const controls = demo.querySelector(".controls");
const toggle = controls.querySelector(".toggle");
const steps = [...controls.querySelectorAll(".steps button")];
const rows = [...demo.querySelectorAll("[data-step]")];
const motion = matchMedia("(prefers-reduced-motion: reduce)");
let current = 0;
let timer;
let playing = !motion.matches;

function select(index) {
  current = index;
  for (const [step, button] of steps.entries()) {
    button.setAttribute("aria-pressed", String(step === index));
  }
  for (const row of rows) {
    row.classList.toggle("current", row.dataset.step === String(index));
  }
  for (const terminal of demo.querySelectorAll(".terminal")) {
    terminal.classList.toggle("focus", Boolean(terminal.querySelector(".current")));
  }
}

function update() {
  clearInterval(timer);
  const active = playing && !document.hidden;
  demo.classList.toggle("playing", active);
  toggle.setAttribute("aria-label", playing ? "Pause demo" : "Play demo");
  toggle.querySelector("use").setAttribute("href", playing ? "#pause" : "#play");
  if (active) timer = setInterval(() => select((current + 1) % steps.length), 2700);
}

steps.forEach((button, index) => button.addEventListener("click", () => {
  playing = false;
  select(index);
  update();
}));
toggle.addEventListener("click", () => {
  playing = !playing;
  update();
});
document.addEventListener("visibilitychange", update);
motion.addEventListener("change", () => {
  if (motion.matches) playing = false;
  update();
});
controls.hidden = false;
select(0);
update();

const copy = document.querySelector(".copy");
const code = document.querySelector("code");
const clients = document.querySelector(".clients");
const clientButtons = clients.querySelectorAll("button");
const statusMessage = document.querySelector('[role="status"]');
const copyIcon = copy.querySelector("use");

clients.hidden = false;
for (const choice of clientButtons) {
  choice.addEventListener("click", () => {
    for (const button of clientButtons) {
      button.setAttribute("aria-pressed", String(button === choice));
    }
    code.querySelector("strong").textContent = choice.value;
    copyIcon.setAttribute("href", "#copy");
    statusMessage.textContent = "";
  });
}

copy.hidden = false;
copy.addEventListener("click", async () => {
  const command = code.textContent;
  try {
    await navigator.clipboard.writeText(command);
    if (code.textContent !== command) return;
    statusMessage.textContent = "Install command copied.";
    copyIcon.setAttribute("href", "#check");
    setTimeout(() => copyIcon.setAttribute("href", "#copy"), 1800);
  } catch {
    const range = new Range();
    range.selectNodeContents(code);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
    statusMessage.textContent = "Clipboard unavailable. Copy the selected command manually.";
  }
});

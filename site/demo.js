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
if (navigator.clipboard) {
  copy.hidden = false;
  copy.addEventListener("click", async () => {
    const status = document.querySelector('[role="status"]');
    try {
      await navigator.clipboard.writeText(code.textContent);
      status.textContent = "Clone command copied.";
      const icon = copy.querySelector("use");
      icon.setAttribute("href", "#check");
      setTimeout(() => icon.setAttribute("href", "#copy"), 1800);
    } catch {
      const range = new Range();
      range.selectNodeContents(code);
      getSelection().removeAllRanges();
      getSelection().addRange(range);
      status.textContent = "Clipboard unavailable. Copy the selected command manually.";
    }
  });
}

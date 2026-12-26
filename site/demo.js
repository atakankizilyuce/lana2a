const labels = JSON.parse(document.querySelector('#demo-text').textContent);
const hero = document.querySelector('.hero');
const figure = document.querySelector('figure');
const toggle = document.querySelector('.toggle');
const motion = matchMedia('(prefers-reduced-motion: reduce)');
let playing = !motion.matches;

function updateMotion() {
  figure.classList.toggle('paused', !playing || document.hidden);
  toggle.setAttribute('aria-label', playing ? labels.pause : labels.play);
  toggle.querySelector('use').setAttribute('href', playing ? '#pause' : '#play');
}

toggle.hidden = false;
toggle.addEventListener('click', () => {
  playing = !playing;
  figure.classList.toggle('manual', playing);
  updateMotion();
});
motion.addEventListener('change', () => {
  playing = !motion.matches;
  figure.classList.remove('manual');
  updateMotion();
});
document.addEventListener('visibilitychange', updateMotion);
updateMotion();

const intro = document.querySelector('#intro');
const example = document.querySelector('#example');
const start = document.querySelector('.try');
const yes = document.querySelector('#yes');
const no = document.querySelector('#no');
const title = document.querySelector('#question');
const pairs = document.querySelector('.pairs');
const clientNames = { codex: 'Codex CLI', claude: 'Claude Code' };
const languageLink = document.querySelector('.languages a:not([aria-current])');
let index = 0;
let declined = false;

function selectPair(button) {
  for (const choice of pairs.children) {
    choice.setAttribute('aria-pressed', String(choice === button));
  }
  figure.dataset.pair = button.value;
  const target = new URL(languageLink.href);
  target.searchParams.set('pair', button.value);
  languageLink.href = target.href;
  if (!example.hidden) render(declined, false);
}

const requested = new URLSearchParams(location.search).get('pair');
for (const choice of pairs.children) {
  choice.addEventListener('click', () => selectPair(choice));
  if (choice.value === requested) selectPair(choice);
}
pairs.hidden = false;

function render(rejected = false, moveFocus = true) {
  declined = rejected;
  const [sender, receiver] = figure.dataset.pair.split('-');
  const [heading, context, next, stopped] = labels.steps[index].map(line =>
    line.replaceAll('{sender}', clientNames[sender]).replaceAll('{receiver}', clientNames[receiver]));
  const total = labels.steps.length - 1;
  const done = rejected || index === total;
  const peer = index === 1 || index === 2 ? 'bob' : 'alice';
  hero.dataset.peer = rejected ? 'declined' : peer;
  title.textContent = rejected ? labels.declined : heading;
  document.querySelector('#context').textContent = rejected ? stopped : context;
  document.querySelector('#stage').textContent = done ? labels.complete : labels.progress + ' · ' + (index + 1) + ' / ' + total;
  const message = document.querySelector('#message');
  message.textContent = index < 2 ? labels.question : labels.answer;
  message.hidden = rejected;
  yes.textContent = done ? labels.again : next;
  no.textContent = done ? labels.close : labels.decline;
  yes.onclick = () => {
    index = done ? 0 : index + 1;
    render();
  };
  no.onclick = done ? closeDemo : () => render(true);
  if (moveFocus) title.focus({ preventScroll: true });
}
function closeDemo() {
  delete hero.dataset.peer;
  example.hidden = true;
  intro.hidden = false;
  start.focus({ preventScroll: true });
}
start.hidden = false;
start.onclick = () => {
  intro.hidden = true;
  example.hidden = false;
  index = 0;
  render();
};
document.querySelector('#exit').onclick = closeDemo;
example.addEventListener('keydown', event => {
  if (event.key === 'Escape') closeDemo();
});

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
    statusMessage.textContent = labels.copied;
    copyIcon.setAttribute("href", "#check");
    setTimeout(() => copyIcon.setAttribute("href", "#copy"), 1800);
  } catch {
    const range = new Range();
    range.selectNodeContents(code);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
    statusMessage.textContent = labels.manual;
  }
});

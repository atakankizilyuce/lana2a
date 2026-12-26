const hero = document.querySelector('.hero');
const figure = document.querySelector('figure');
const toggle = document.querySelector('.toggle');
const motion = matchMedia('(prefers-reduced-motion: reduce)');
let playing = !motion.matches;

function updateMotion() {
  figure.classList.toggle('paused', !playing || document.hidden);
  toggle.setAttribute('aria-label', playing ? 'Pause animation' : 'Play animation');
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
const question = 'What does checkout return for an expired cart?';
const reply = '410 Gone. Start a new cart.';
const steps = [
  ['alice', 'Send to Bob?', 'You’re Alice in Codex CLI. Review the question before it leaves your computer.', question, 'Send question'],
  ['bob', 'Let Claude read it?', 'Now you’re Bob. You can review the message before your model sees it.', question, 'Allow reading'],
  ['bob', 'Send this reply?', 'Claude Code has drafted an answer. Check the exact text before sending it to Alice.', reply, 'Send reply'],
  ['alice', 'Read the answer?', 'Back on Alice’s computer, you decide if Codex can read Bob’s reply.', reply, 'Allow reading'],
  ['alice', 'Answer received', 'Codex can now use the reply in Alice’s original project.', reply, 'Try again'],
];
const stopped = [
  'The question stayed on Alice’s computer.',
  'Claude never saw the question. Alice receives a decline.',
  'The draft stayed with Bob. He can ask Claude for a revision.',
  'Codex never saw the reply.',
];
let index = 0;
function render(rejected = false) {
  const [peer, heading, context, text, next] = steps[index];
  const done = rejected || index === steps.length - 1;
  hero.dataset.peer = rejected ? 'declined' : peer;
  title.textContent = rejected ? 'Declined' : heading;
  document.querySelector('#context').textContent = rejected ? stopped[index] : context;
  document.querySelector('#stage').textContent = done ? 'Demo complete' : 'Local demo · ' + (index + 1) + ' / 4';
  const message = document.querySelector('#message');
  message.textContent = text;
  message.hidden = rejected;
  yes.textContent = rejected ? 'Try again' : next;
  no.textContent = done ? 'Close demo' : 'Decline';
  yes.onclick = () => {
    index = done ? 0 : index + 1;
    render();
  };
  no.onclick = done ? closeDemo : () => render(true);
  title.focus({ preventScroll: true });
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

// Tiny local fixture. No network or accounts are needed.
export function shortcutCount(waiting) {
  return waiting > 0 ? waiting : 0;
}

export function needsDivider(unread) {
  return unread > 0;
}

export function recordRead(sent, id) {
  if (sent.has(id)) return false;
  sent.add(id);
  return true;
}

export function chatPage() {
  return `<style>article { height: 160px; overflow: auto } p { height: 48px }</style>
    <article>
      <p>Yesterday</p><hr aria-label="Unread">
      <p>Breakfast</p><p>Walk</p><p>Lunch</p><p>Train</p>
    </article>
    <button id="incoming">Simulate arrival</button>
    <button id="jump" hidden>Jump to latest</button>
    <script>{
      const thread = document.querySelector('article');
      const sent = new Set();
      const jump = document.querySelector('#jump');
      document.querySelector('#incoming').onclick = () => {
        const message = document.createElement('p');
        message.textContent = 'Dinner at seven';
        thread.append(message);
        jump.hidden = !(${shortcutCount})(1);
      };
      jump.onclick = () => {
        thread.lastElementChild.scrollIntoView();
        (${recordRead})(sent, 'dinner');
        if (!(${needsDivider})(0)) thread.querySelector('hr').remove();
      };
    }</script>`;
}

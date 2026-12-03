/* Keyboard and screen-reader fixes on top of the Material theme (checked by website/tools/a11y).
 *
 * Narrow screens (and a desktop browser zoomed to 400%): the navigation moves into a drawer
 * that the theme opens with a <label> the keyboard cannot reach, while the links of the closed
 * drawer still take focus off-screen. Here the label becomes a real button (Enter and Space
 * open it, Escape closes it), and the closed drawer is inert.
 *
 * Animated screenshots get a pause button.
 *
 * The same file is used by the Korean docs (website/ko/assets/a11y.js): keep both identical. */
(function () {
  var ko = document.documentElement.lang === 'ko';
  var drawer = document.getElementById('__drawer');
  var button = document.querySelector('label.md-header__button[for="__drawer"]');
  var sidebar = document.querySelector('.md-sidebar--primary');

  if (drawer && button && sidebar) {
    var isDrawer = function () { return getComputedStyle(button).display !== 'none'; };
    var sync = function () {
      var narrow = isDrawer();
      button.setAttribute('aria-expanded', String(drawer.checked));
      // Closed drawer: not focusable and not announced. Wide screens: a normal sidebar.
      sidebar.inert = narrow && !drawer.checked;
    };
    var toggle = function (open) {
      if (drawer.checked === open) return;
      drawer.checked = open;
      drawer.dispatchEvent(new Event('change', { bubbles: true }));
      sync();
      if (open) {
        // Once the drawer has slid in, move focus to the first entry that is on screen
        // (entries of the levels above and below the current one are parked outside).
        setTimeout(function () {
          var items = sidebar.querySelectorAll('a[href], label[tabindex="0"]');
          for (var i = 0; i < items.length; i++) {
            var r = items[i].getBoundingClientRect();
            if (r.width > 0 && r.height > 0 && r.left >= 0 && r.right <= window.innerWidth) { items[i].focus(); return; }
          }
        }, 300);
      } else {
        button.focus();
      }
    };

    button.setAttribute('role', 'button');
    button.setAttribute('tabindex', '0');
    button.setAttribute('aria-label', ko ? '내비게이션 메뉴' : 'Navigation menu');
    if (!sidebar.id) sidebar.id = '__sidebar';
    button.setAttribute('aria-controls', sidebar.id);

    button.addEventListener('keydown', function (e) {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      e.preventDefault();
      e.stopPropagation();   // the theme's own key handler would toggle it a second time
      toggle(!drawer.checked);
    });
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && drawer.checked && isDrawer()) toggle(false);
    });
    drawer.addEventListener('change', sync);
    window.addEventListener('resize', sync);
    // The theme also closes the drawer itself (after a click on a link) without an event.
    window.addEventListener('hashchange', sync);
    document.addEventListener('focusin', sync);
    sync();
  }

  // Animated screenshots loop for longer than five seconds: give them a pause button, and
  // start paused for visitors who ask for reduced motion (WCAG 2.2.2).
  var reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  Array.prototype.forEach.call(document.querySelectorAll('.md-typeset img[src$=".gif"]'), function (img) {
    var still = null;
    var btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'gif-toggle';
    var label = function () {
      btn.textContent = still ? (ko ? '애니메이션 재생' : 'Play animation') : (ko ? '애니메이션 일시정지' : 'Pause animation');
    };
    var pause = function () {
      if (still || !img.naturalWidth) return;
      still = document.createElement('canvas');
      still.width = img.naturalWidth;
      still.height = img.naturalHeight;
      still.getContext('2d').drawImage(img, 0, 0);
      still.className = img.className + ' gif-still';
      still.setAttribute('role', 'img');
      still.setAttribute('aria-label', img.alt);
      img.style.display = 'none';
      img.parentNode.insertBefore(still, img);
      label();
    };
    var play = function () {
      if (!still) return;
      still.remove();
      still = null;
      img.style.display = '';
      label();
    };
    btn.addEventListener('click', function () { if (still) play(); else pause(); });
    label();
    img.insertAdjacentElement('afterend', btn);
    if (reduce) {
      if (img.complete) pause(); else img.addEventListener('load', pause);
    }
  });
})();

(function () {
  'use strict';

  var OS = {
    macos: {
      name: 'macOS',
      cmd: 'curl -fsSL https://agentcity.dev/install.sh | sh',
      real: false,
      note: 'Shell installer, the same as Linux. agentcity.dev isn\u2019t confirmed as AgentCity\u2019s domain yet, so use the Go install below for now.'
    },
    linux: {
      name: 'Linux',
      cmd: 'curl -fsSL https://agentcity.dev/install.sh | sh',
      real: false,
      note: 'Shell installer from the plan. agentcity.dev isn\u2019t confirmed as AgentCity\u2019s domain yet, so use the Go install below for now.'
    },
    windows: {
      name: 'Windows',
      cmd: 'go install github.com/fortune710/agentcity/cmd/agentcity@latest',
      real: true,
      note: 'Go install, from the README. There\u2019s no Windows installer script yet.'
    }
  };
  var ORDER = ['macos', 'linux', 'windows'];
  var reduceMotion = matchMedia('(prefers-reduced-motion: reduce)');
  var live = document.getElementById('live');
  var current = 'macos';
  var cmdEpoch = 0;

  function announce(msg) { if (live) { live.textContent = ''; setTimeout(function () { live.textContent = msg; }, 30); } }

  function persistOS(os) {
    try { localStorage.setItem('agentcity-os', os); } catch (err) {}
  }

  // Insert <wbr> after single "/" (not "//"). Avoid regex look-behind (Safari <16.4 parse error).
  function applySlashWrap(code) {
    if (!code) return;
    var text = code.textContent;
    if (!text || text.indexOf('/') === -1) return;
    var frag = document.createDocumentFragment();
    var start = 0;
    for (var i = 0; i < text.length; i++) {
      if (text.charAt(i) !== '/') continue;
      if (text.charAt(i + 1) === '/') continue;
      frag.appendChild(document.createTextNode(text.slice(start, i + 1)));
      frag.appendChild(document.createElement('wbr'));
      start = i + 1;
    }
    if (start === 0) return;
    if (start < text.length) frag.appendChild(document.createTextNode(text.slice(start)));
    while (code.firstChild) code.removeChild(code.firstChild);
    code.appendChild(frag);
  }

  function setCommandText(code, cmd) {
    code.textContent = cmd;
    code.classList.remove('swap');
    applySlashWrap(code);
  }

  // OS icons (simple monochrome glyphs drawn inline)
  var ICONS = {
    macos: 'url("data:image/svg+xml;utf8,<svg xmlns=%22http://www.w3.org/2000/svg%22 viewBox=%220 0 24 24%22><path d=%22M16.4 12.7c0-2.3 1.9-3.4 2-3.5-1.1-1.6-2.8-1.8-3.4-1.8-1.4-.1-2.8.9-3.5.9s-1.8-.8-3-.8c-1.6 0-3 .9-3.8 2.3-1.6 2.8-.4 7 1.2 9.3.8 1.1 1.7 2.4 2.9 2.3 1.2 0 1.6-.7 3-.7s1.8.7 3 .7 2-1.1 2.8-2.2c.9-1.3 1.2-2.5 1.3-2.6-.1 0-2.5-1-2.5-3.9zM14.1 5.9c.6-.8 1.1-1.9 1-3-.9 0-2.1.6-2.7 1.4-.6.7-1.1 1.8-1 2.9 1 .1 2.1-.5 2.7-1.3z%22/></svg>")',
    linux: 'url("data:image/svg+xml;utf8,<svg xmlns=%22http://www.w3.org/2000/svg%22 viewBox=%220 0 24 24%22><path d=%22M12 2c-2.5 0-4 1.9-4 4.3v2.2c0 .9-.4 1.7-1 2.6-1.2 1.7-2.3 3.6-2.3 5.4 0 .8.4 1.3.9 1.6-.6.5-1.4.9-1.4 1.7 0 1.3 2.3 2.2 4.3 2.2.6 0 1-.3 1.6-.3h3.8c.6 0 1 .3 1.6.3 2 0 4.3-.9 4.3-2.2 0-.8-.8-1.2-1.4-1.7.5-.3.9-.8.9-1.6 0-1.8-1.1-3.7-2.3-5.4-.6-.9-1-1.7-1-2.6V6.3C16 3.9 14.5 2 12 2zm-1.6 3.2c.5 0 .9.5.9 1.1s-.4 1.1-.9 1.1-.9-.5-.9-1.1.4-1.1.9-1.1zm3.2 0c.5 0 .9.5.9 1.1s-.4 1.1-.9 1.1-.9-.5-.9-1.1.4-1.1.9-1.1zM12 8c.9 0 2 .5 2 1 0 .4-1.3 1.3-2 1.3S10 9.4 10 9c0-.5 1.1-1 2-1z%22/></svg>")',
    windows: 'url("data:image/svg+xml;utf8,<svg xmlns=%22http://www.w3.org/2000/svg%22 viewBox=%220 0 24 24%22><path d=%22M3 5.5l7.5-1v7H3v-6zm8.5-1.2L21 3v8.5h-9.5V4.3zM3 12.5h7.5v7L3 18.5v-6zm8.5 0H21V21l-9.5-1.3v-7.2z%22/></svg>")'
  };
  function setIcon(el, os) { if (el) el.style.setProperty('--m', ICONS[os]); }
  document.querySelectorAll('[data-ico]').forEach(function (el) { setIcon(el, el.getAttribute('data-ico')); });

  function applyOS(os, announceIt) {
    if (!OS[os]) return;
    current = os;
    var info = OS[os];
    cmdEpoch += 1;
    var epoch = cmdEpoch;
    document.querySelectorAll('[data-os-group]').forEach(function (group) {
      var code = group.querySelector('[data-os-cmd]');
      if (code) {
        if (code.textContent === info.cmd) {
          code.classList.remove('swap');
          applySlashWrap(code);
        } else if (reduceMotion.matches) {
          setCommandText(code, info.cmd);
        } else {
          code.classList.add('swap');
          setTimeout(function () {
            if (epoch !== cmdEpoch) return;
            setCommandText(code, info.cmd);
          }, 160);
        }
      }
      var st = group.parentElement.querySelector('[data-os-status]') || group.querySelector('[data-os-status]');
      var nt = group.parentElement.querySelector('[data-os-note]') || group.querySelector('[data-os-note]');
      if (st) { st.textContent = info.real ? 'Available' : 'Placeholder'; st.dataset.real = String(info.real); }
      if (nt) nt.textContent = info.note;
    });
    var name = document.querySelector('[data-os-name]');
    if (name) name.textContent = info.name;
    setIcon(document.querySelector('[data-os-icon]'), os);
    document.querySelectorAll('#os-menu [role="option"]').forEach(function (li) { li.setAttribute('aria-selected', String(li.dataset.os === os)); });
    document.querySelectorAll('[data-os-tab]').forEach(function (t) {
      var on = t.dataset.osTab === os;
      t.setAttribute('aria-selected', String(on));
      t.tabIndex = on ? 0 : -1;
    });
    var panel = document.getElementById('panel-os');
    if (panel) panel.setAttribute('aria-labelledby', 'tab-' + os);
    if (announceIt) {
      announce(info.name + ' selected. Install command: ' + info.cmd);
      persistOS(os);
    }
  }

  // Dropdown
  var btn = document.getElementById('os-button');
  var menu = document.getElementById('os-menu');
  var options = Array.prototype.slice.call(menu.querySelectorAll('[role="option"]'));
  var activeIdx = 0;
  function openMenu() {
    menu.hidden = false;
    btn.setAttribute('aria-expanded', 'true');
    activeIdx = Math.max(0, ORDER.indexOf(current));
    highlight();
  }
  function closeMenu(focusBtn) {
    menu.hidden = true;
    btn.setAttribute('aria-expanded', 'false');
    btn.removeAttribute('aria-activedescendant');
    if (focusBtn) btn.focus();
  }
  function highlight() {
    options.forEach(function (o, i) { o.classList.toggle('active', i === activeIdx); });
    // Combobox pattern: aria-activedescendant belongs on the focused control (#os-button).
    btn.setAttribute('aria-activedescendant', options[activeIdx].id);
  }
  options.forEach(function (o, i) {
    o.id = 'os-opt-' + o.dataset.os;
    o.addEventListener('click', function () { applyOS(o.dataset.os, true); closeMenu(true); });
    o.addEventListener('mousemove', function () { activeIdx = i; highlight(); });
  });
  btn.addEventListener('click', function () { menu.hidden ? openMenu() : closeMenu(false); });
  btn.addEventListener('keydown', function (e) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      if (menu.hidden) {
        // Opening keystroke must not reach the document handler (which would select+close).
        e.stopPropagation();
        openMenu();
      }
    }
  });
  document.addEventListener('keydown', function (e) {
    if (menu.hidden) return;
    if (e.key === 'Escape') { e.preventDefault(); closeMenu(true); }
    else if (e.key === 'ArrowDown') { e.preventDefault(); activeIdx = (activeIdx + 1) % options.length; highlight(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); activeIdx = (activeIdx - 1 + options.length) % options.length; highlight(); }
    else if (e.key === 'Home') { e.preventDefault(); activeIdx = 0; highlight(); }
    else if (e.key === 'End') { e.preventDefault(); activeIdx = options.length - 1; highlight(); }
    else if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); applyOS(options[activeIdx].dataset.os, true); closeMenu(true); }
    else if (e.key === 'Tab') { closeMenu(false); }
  });
  document.addEventListener('click', function (e) {
    if (!menu.hidden && !menu.contains(e.target) && !btn.contains(e.target)) closeMenu(false);
  });

  // Tabs
  var tabs = Array.prototype.slice.call(document.querySelectorAll('[data-os-tab]'));
  tabs.forEach(function (t, i) {
    t.addEventListener('click', function () { applyOS(t.dataset.osTab, true); });
    t.addEventListener('keydown', function (e) {
      var n = null;
      if (e.key === 'ArrowRight') n = (i + 1) % tabs.length;
      if (e.key === 'ArrowLeft') n = (i - 1 + tabs.length) % tabs.length;
      if (e.key === 'Home') n = 0;
      if (e.key === 'End') n = tabs.length - 1;
      if (n !== null) { e.preventDefault(); applyOS(tabs[n].dataset.osTab, true); tabs[n].focus(); }
    });
  });

  // Copy
  function fallbackCopy(text) {
    var ta = document.createElement('textarea');
    ta.value = text; ta.setAttribute('readonly', '');
    ta.style.position = 'fixed'; ta.style.opacity = '0';
    document.body.appendChild(ta); ta.select();
    var ok = false;
    try { ok = document.execCommand('copy'); } catch (e) {}
    document.body.removeChild(ta);
    return ok;
  }
  document.querySelectorAll('[data-copy]').forEach(function (b) {
    var timer = null;
    b.addEventListener('click', function () {
      var text = b.dataset.copyText;
      if (!text) {
        var group = b.closest('.code, .inline-code');
        var code = group && group.querySelector('code');
        text = code ? code.textContent.trim() : '';
      }
      var done = function () {
        b.classList.add('copied');
        b.setAttribute('aria-label', 'Copied');
        announce('Copied: ' + text);
        clearTimeout(timer);
        timer = setTimeout(function () { b.classList.remove('copied'); b.setAttribute('aria-label', b.dataset.label || 'Copy command'); }, 1800);
      };
      b.dataset.label = b.dataset.label || b.getAttribute('aria-label');
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(done, function () { if (fallbackCopy(text)) done(); });
      } else if (fallbackCopy(text)) done();
    });
  });

  // Theme
  var toggle = document.getElementById('theme-toggle');
  function syncToggle() {
    var dark = document.documentElement.dataset.theme === 'dark';
    toggle.setAttribute('aria-label', dark ? 'Switch to light theme' : 'Switch to dark theme');
  }
  toggle.addEventListener('click', function () {
    var next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
    document.documentElement.dataset.theme = next;
    try { localStorage.setItem('agentcity-theme', next); } catch (e) {}
    syncToggle();
  });
  syncToggle();

  // Placeholder footer links
  document.querySelectorAll('[data-placeholder]').forEach(function (a) {
    a.title = a.dataset.placeholder + ' page coming soon';
    a.addEventListener('click', function (e) { e.preventDefault(); announce(a.dataset.placeholder + ' page is coming soon.'); });
  });

  // Scroll reveal
  var reveals = document.querySelectorAll('.reveal');
  if (reduceMotion.matches || !('IntersectionObserver' in window)) {
    reveals.forEach(function (el) { el.classList.add('in'); });
  } else {
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (en) { if (en.isIntersecting) { en.target.classList.add('in'); io.unobserve(en.target); } });
    }, { rootMargin: '0px 0px -8% 0px', threshold: 0.08 });
    reveals.forEach(function (el, i) { el.style.transitionDelay = (Math.min(i % 4, 3) * 60) + 'ms'; io.observe(el); });
  }

  // macOS is the default, as on the reference download page; a saved choice wins.
  // User selections (clicks and keyboard) persist inside applyOS when announceIt is true.
  // applyOS → setCommandText also (re)applies slash <wbr> wrap hints after each OS swap.
  var saved = null;
  try { saved = localStorage.getItem('agentcity-os'); } catch (e) {}
  applyOS(OS[saved] ? saved : 'macos', false);
  document.querySelectorAll('.code code, .inline-code code').forEach(applySlashWrap);
})();

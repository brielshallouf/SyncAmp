// Usage: node capture.js <port> <token> <state: attention|healthy> <outfile>
// Renders the UI exactly as the desktop app shows it: with the bridge the app injects
// (window.syncampStart), so there is no sign-in screen and no sign-out button.
const { chromium } = require('playwright');
const [port, token, state, out] = process.argv.slice(2);
(async () => {
  const b = await chromium.launch();
  // 400 px wide = the real window size (the page is full-bleed below 440 px).
  const ctx = await b.newContext({ viewport: { width: 400, height: 700 }, deviceScaleFactor: 2,
    colorScheme: state === 'healthy' ? 'dark' : 'light' });
  await ctx.addInitScript(({ token }) => {
    window.syncampStart = (id, method, path, body) => {
      const headers = {};
      if (path !== '/api/summary') headers.Authorization = 'Bearer ' + token;
      if (body) headers['Content-Type'] = 'application/json';
      fetch(path, { method, headers, body: body || undefined })
        .then(r => r.text().then(t => window.syncampDone(id, r.status, t)));
    };
  }, { token });
  const p = await ctx.newPage();
  await p.goto(`http://127.0.0.1:${port}/`);
  await p.waitForTimeout(1500);
  if (state === 'attention') { await p.click('.row:has(b:text-is("Photos"))'); await p.waitForTimeout(400); }
  await p.mouse.move(0, 0); await p.waitForTimeout(150); // no stray hover highlight
  await p.screenshot({ path: out, fullPage: true });
  await b.close();
})();

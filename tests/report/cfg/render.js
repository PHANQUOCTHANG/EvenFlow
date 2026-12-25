const { chromium } = require(process.argv[2]);
const fs = require('fs'), path = require('path');
(async () => {
  const b = await chromium.launch({ args: ['--disable-lcd-text'] });
  const p = await b.newPage({ viewport: { width: 2400, height: 1200 }, deviceScaleFactor: 2 });
  for (const name of ['createhold', 'pollinterval']) {
    const src = fs.readFileSync(path.join(__dirname, name + '.mmd'), 'utf8');
    await p.setContent(`<html><body style="margin:0;background:#fff"><pre class="mermaid">${src.replace(/</g,'&lt;')}</pre>
      <script src="https://cdn.jsdelivr.net/npm/mermaid@10/dist/mermaid.min.js"></script>
      <script>mermaid.initialize({startOnLoad:true, theme:'neutral', flowchart:{curve:'basis', nodeSpacing:30, rankSpacing:28, useMaxWidth:false}, themeVariables:{fontFamily:'Times New Roman', fontSize:'22px'}});</script></body></html>`);
    await p.waitForSelector('pre.mermaid svg', { timeout: 30000 });
    await p.locator('pre.mermaid svg').screenshot({ path: path.join(__dirname, 'cfg_' + name + '.png') });
  }
  await b.close(); console.log('ok');
})().catch(e => { console.error(e); process.exit(1); });

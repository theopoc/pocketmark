import assert from 'node:assert/strict';

// The library search docks into the workspace header on disposable bookmarks.
export async function searchDockJourney(library) {
  const base = new URL(library.url()).origin;
  const created = [];
  for (let i = 1; i <= 24; i++) {
    const title = i === 24 ? 'Dock needle' : `Dock fixture ${i}`;
    const response = await library.request.post(`${base}/api/links`, { data: { title, url: `http://127.0.0.1/e2e-dock-${i}` } });
    assert.equal(response.status(), 201);
    created.push((await response.json()).id);
  }
  const storageState = await library.context().storageState();
  try {
    for (const { width, pinned } of [{ width: 1280 }, { width: 1024, pinned: true }, { width: 768 }, { width: 390 }, { width: 320 }]) {
      const label = `${width}px${pinned ? ' with pinned navigation' : ''}`;
      const page = await library.context().browser().newPage({ storageState, viewport: { width, height: 720 }, reducedMotion: 'reduce' });
      try {
        if (pinned) await page.addInitScript(() => localStorage.setItem('pocketmark-sidebar', 'fixed'));
        await page.goto(`${base}/?sort=title`);
        // The route restores its scroll position one frame after the results arrive.
        const settled = async () => {
          await page.locator('#bookmark-grid[aria-busy="false"]').waitFor();
          await page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))));
        };
        await settled();
        const docked = expected => page.waitForFunction(expected => document.getElementById('app-view').classList.contains('search-docked') === expected, expected);
        const scroll = async top => { await page.evaluate(top => window.scrollTo(0, top), top); };
        await docked(false);
        assert.equal(await page.locator('#topbar-add').isVisible(), false, `${label}: the header has no second Add button at the top`);

        await scroll(700);
        await docked(true);
        const layout = await page.evaluate(() => {
          const box = node => { const { left, right, top, bottom } = node.getBoundingClientRect(); return { left, right, top, bottom }; };
          return { header: box(document.querySelector('#main-content > .topbar')), search: box(document.querySelector('.library-toolbar .search-box')),
            controls: [...document.querySelectorAll('#main-content > .topbar button')].filter(node => node.checkVisibility({ visibilityProperty: true })).map(node => ({ id: node.id, ...box(node) })),
            overflow: document.documentElement.scrollWidth > innerWidth };
        });
        assert.equal(layout.header.top, 0, `${label}: the header stays in view`);
        assert.ok(layout.search.top >= 0 && layout.search.bottom <= layout.header.bottom, `${label}: the search fits in the header: ${JSON.stringify(layout)}`);
        assert.ok(layout.search.right - layout.search.left >= 180, `${label}: the docked search stays usable`);
        assert.ok(layout.controls.some(({ id }) => id === 'open-navigation') && layout.controls.some(({ id }) => id === 'topbar-add'), `${label}: navigation and Add are reachable`);
        for (const control of layout.controls) assert.ok(control.right <= layout.search.left || control.left >= layout.search.right, `${label}: the search covers ${JSON.stringify(control)}`);
        assert.equal(layout.overflow, false, `${label}: no horizontal overflow`);

        assert.equal(await page.locator('#main-content > .topbar').evaluate(node => getComputedStyle(node).borderBottomWidth), '1px', `${label}: a rule separates the header from the list in every theme`);

        const before = await page.evaluate(() => scrollY);
        await page.locator('#topbar-add').focus();
        await page.keyboard.press('Tab');
        assert.equal(await page.evaluate(() => document.activeElement.id), 'search', `${label}: Tab goes from the header to its docked search`);
        await page.keyboard.press('Shift+Tab');
        assert.equal(await page.evaluate(() => document.activeElement.id), 'topbar-add', `${label}: Shift+Tab returns to the header`);
        assert.equal(await page.evaluate(() => scrollY), before, `${label}: tabbing through the header keeps the reading position`);
        await page.keyboard.press('/');
        assert.equal(await page.evaluate(() => document.activeElement.id), 'search');
        assert.equal(await page.evaluate(() => scrollY), before, `${label}: the shortcut keeps the reading position`);
        await page.keyboard.type('Dock');
        await page.waitForURL(url => url.searchParams.get('q') === 'Dock');
        await settled();
        await page.keyboard.type(' needle');
        await page.waitForURL(url => url.searchParams.get('q') === 'Dock needle');
        await page.waitForFunction(() => document.querySelectorAll('.bookmark-card').length === 1);
        await settled();
        const results = await page.evaluate(() => ({ docked: document.getElementById('app-view').classList.contains('search-docked'), focus: document.activeElement.id,
          card: document.querySelector('.bookmark-card').getBoundingClientRect().top, header: document.querySelector('#main-content > .topbar').getBoundingClientRect().bottom }));
        assert.deepEqual([results.docked, results.focus], [true, 'search'], `${label}: a single result keeps the search docked and focused`);
        assert.ok(results.card >= results.header && results.card < 500, `${label}: the first result is visible: ${JSON.stringify(results)}`);

        assert.ok(await page.evaluate(() => history.state.pocketmarkScroll > 0), `${label}: refining a docked search remembers its position`);

        await page.locator('#topbar-add').click();
        await page.locator('#bookmark-dialog').waitFor({ state: 'visible' });
        await page.keyboard.press('Escape');
        await page.locator('#bookmark-dialog').waitFor({ state: 'hidden' });

        await page.locator('#search').fill('');
        await page.waitForFunction(() => document.querySelectorAll('.bookmark-card').length > 10);
        await scroll(700);
        await docked(true);
        const hidden = await page.evaluate(() => {
          const header = document.querySelector('#main-content > .topbar').getBoundingClientRect().bottom;
          const titles = [...document.querySelectorAll('.card-title button')];
          const target = titles.findLast(node => node.getBoundingClientRect().top < header);
          target.focus();
          return target.getBoundingClientRect().top >= header;
        });
        assert.equal(hidden, true, `${label}: keyboard focus is never hidden behind the header`);

        await scroll(0);
        await docked(false);
        assert.equal(await page.locator('#library-view').evaluate(node => node.style.minHeight), '', `${label}: the reserved space is released at the top`);
        await scroll(700);
        await docked(true);
        await page.evaluate(() => document.getElementById('all-tags').click());
        await page.locator('#tags-view').waitFor({ state: 'visible' });
        await docked(false);
        await page.goBack();
        await page.locator('#library-view').waitFor({ state: 'visible' });
        await docked(true);
      } finally {
        await page.close();
      }
    }
  } finally {
    for (const id of created) assert.equal((await library.request.delete(`${base}/api/links/${id}`)).status(), 200);
  }
}

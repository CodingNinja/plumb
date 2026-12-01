// Plumb's glue around the bundled mermaid.min.js. Runs inside the offscreen page only (APP_DESIGN §10.3). Everything
// it needs arrives as arguments of one call; it loads nothing and the page's network is blocked anyway.
(function () {
  'use strict';

  function firstLine(message) {
    var text = String(message || '').trim();
    var line = text.split('\n')[0].trim();
    return line.length > 0 ? line : 'unknown error';
  }

  // Renders `source` with the DS theme in `config` and lays the SVG at the page origin at its natural size, so the
  // caller can crop a PDF to exactly its box. Returns JSON: {ok, width, height} or {ok: false, message}.
  async function render(source, cssVariables, configJSON) {
    var out = document.getElementById('plumb-out');
    try {
      document.getElementById('plumb-vars').textContent = ':root {\n' + cssVariables + '\n}';
      out.replaceChildren();
      var config = JSON.parse(configJSON);
      config.startOnLoad = false;
      config.securityLevel = 'strict';
      config.suppressErrorRendering = true;
      config.logLevel = 'fatal';
      mermaid.initialize(config);
      var result = await mermaid.render('plumb-diagram', source);
      out.innerHTML = result.svg;
      var svg = out.querySelector('svg');
      if (!svg) {
        return JSON.stringify({ ok: false, message: 'the renderer produced no SVG' });
      }
      var box = svg.viewBox && svg.viewBox.baseVal;
      var width = box && box.width > 0 ? box.width : svg.getBoundingClientRect().width;
      var height = box && box.height > 0 ? box.height : svg.getBoundingClientRect().height;
      if (!(width > 0 && height > 0)) {
        return JSON.stringify({ ok: false, message: 'the diagram has no size' });
      }
      svg.setAttribute('width', String(width));
      svg.setAttribute('height', String(height));
      svg.style.maxWidth = 'none';
      svg.style.width = width + 'px';
      svg.style.height = height + 'px';
      svg.style.backgroundColor = 'transparent';
      window.scrollTo(0, 0);
      var rect = svg.getBoundingClientRect();
      return JSON.stringify({ ok: true, width: rect.width, height: rect.height });
    } catch (error) {
      var stray = document.getElementById('dplumb-diagram');
      if (stray) {
        stray.remove();
      }
      out.replaceChildren();
      return JSON.stringify({ ok: false, message: firstLine(error && error.message ? error.message : error) });
    }
  }

  window.plumbMermaid = { render: render };
})();

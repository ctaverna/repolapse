// Saving the show.

// No word in the air, no name half faded (R3.5).
const atRest = ({ sim }) => !sim || (sim.words.every((q) => sim.clock - q.time >= 3.2) && [...sim.walkers.values()].every((w) => !(w.labelFade % 1)));

function createCapture(page) {
  let canvas, ctx;
  // A new view, playing. Gives WebGL 2, and a processor that draws it.
  async function begin(width, height) {
    page.stopped = true;
    if (document.fonts) await Promise.all([...document.fonts].map((face) => face.load().catch(() => {})));
    page.pointer = page.hover = null;
    page.capture = { width, height };
    ctx = (canvas = new OffscreenCanvas(width, height)).getContext('2d');
    ctx.imageSmoothingQuality = 'high';
    page.views = {};
    page.view = null;
    page.show(page.settings.view);
    page.view.play();
    page.resize();
    const gl = page.light?.gl;
    const info = gl?.getExtension('WEBGL_debug_renderer_info');
    return { webgl2: !!gl, software: !!info && /swiftshader|llvmpipe|software/i.test(gl.getParameter(info.UNMASKED_RENDERER_WEBGL)) };
  }

  // Steps, a drawing, the picture (a data address), and whether the show ended, text at rest.
  async function frame(steps, type) {
    while (steps-- > 0) page.step();
    page.render();
    ctx.drawImage(page.lightsOn ? page.picture : page.plain, 0, 0, canvas.width, canvas.height);
    ctx.drawImage(page.text.canvas, 0, 0);
    const reader = new FileReader();
    reader.readAsDataURL(await canvas.convertToBlob({ type: 'image/' + type, quality: 1 }));
    await new Promise((done) => reader.addEventListener('load', done));
    return { data: reader.result, finished: page.view.finished && atRest(page.view) };
  }

  // 3 s before an interval (none: the end), steps undrawn; the text settles. No play after the last.
  function goTo(position) {
    const { view } = page;
    const toEnd = position == null;
    const target = clamp(position ?? 1e9, 0, view.intervals - 1);
    const seconds = view.secondsAt(target);
    const from = view.positionAt(seconds - 3);
    if (from > 0) view.seek(from), view.play();
    const limit = (seconds + 120) * STEPS_PER_SECOND;
    let steps = 0;
    for (; steps < limit && !(toEnd ? view.finished : view.position >= target); steps++) page.step();
    for (let i = 10; i--; ) page.drawText();
    for (; toEnd && steps < limit && !atRest(view); steps++) page.step(), page.drawText();
    return { steps, reached: steps < limit };
  }

  return { begin, frame, goTo };
}

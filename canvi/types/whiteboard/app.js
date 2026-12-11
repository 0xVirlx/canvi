// Whiteboard: notes, boxes, text and arrows on a pan-and-zoom surface. Every
// shape is one document in the `shapes` collection, so several people can
// move things at once and an agent draws with `canvi doc`.
(async () => {
  const $ = id => document.getElementById(id)
  const [db, user] = await Promise.all(['db', 'user'].map(n => claude.use(n)))
  if (!db) return void document.body.append('Open this whiteboard in Canvi.')
  const view = $('view'), world = $('world'), col = db.collection('shapes')
  const can = ['interact', 'edit', 'owner'].includes((await user.me()).role)
  const shapes = new Map(), els = new Map() // id -> data, id -> element
  let zoom = 1, px = 40, py = 40, sel = null, from = null, busy = null, space = false
  const hint = t => ($('hint').textContent = t || (can ? 'Drag to move, double-click to write. Space+drag or the middle button to pan, Ctrl+scroll to zoom.' : 'View only'))

  function draw() {
    world.style.transform = `translate(${px}px,${py}px) scale(${zoom})`
    for (const [id, el] of els) if (!shapes.has(id)) { el.remove(); els.delete(id) }
    for (const [id, s] of shapes) {
      if (s.kind === 'arrow' || id === busy) continue
      let el = els.get(id)
      if (!el) { el = document.createElement('div'); wire(id, el); world.append(el); els.set(id, el) }
      el.className = `shape ${s.kind} ${s.fill || (s.kind === 'box' ? 'white' : 'yellow')}${id === sel ? ' sel' : ''}${id === from ? ' from' : ''}`
      Object.assign(el.style, { left: s.x + 'px', top: s.y + 'px', width: (s.w || 180) + 'px', height: s.h ? s.h + 'px' : '' })
      if (el.textContent !== (s.text || '')) el.textContent = s.text || ''
    }
    arrows()
  }
  // An arrow runs between two shapes, from edge to edge.
  function arrows() {
    const box = id => { const e = els.get(id); return e && { x: e.offsetLeft, y: e.offsetTop, w: e.offsetWidth, h: e.offsetHeight } }
    const mid = b => [b.x + b.w / 2, b.y + b.h / 2]
    const edge = (b, [tx, ty]) => {
      const [cx, cy] = mid(b), dx = tx - cx, dy = ty - cy, k = Math.min(b.w / 2 / Math.abs(dx || 1e-9), b.h / 2 / Math.abs(dy || 1e-9))
      return [cx + dx * k, cy + dy * k]
    }
    $('lines').replaceChildren(...[...shapes].flatMap(([id, s]) => {
      const a = s.kind === 'arrow' && box(s.from), b = a && box(s.to)
      if (!b) return []
      const [x1, y1] = edge(a, mid(b)), [x2, y2] = edge(b, mid(a)), line = document.createElementNS('http://www.w3.org/2000/svg', 'line')
      for (const [k, v] of Object.entries({ x1, y1, x2, y2, 'marker-end': 'url(#head)', class: id === sel ? 'sel' : '' })) line.setAttribute(k, v)
      line.onpointerdown = e => { e.stopPropagation(); select(id) }
      return [line]
    }))
  }
  const select = id => { sel = id; hint(); draw() }

  // A drag of a shape, or of its corner, by its button: it captures the pointer
  // so the up it is owed arrives wherever the button is released, it stops on
  // pointercancel, on a lost capture and on the window losing focus, it ignores
  // every pointer but the one that started it, and a move whose buttons no
  // longer hold the button it began with ends it. A drag that cannot be stuck.
  function wire(id, el) {
    el.onpointerdown = e => {
      if (el.isContentEditable || e.button) return // typing, or a right press, is not a drag
      e.stopPropagation()
      const s = shapes.get(id), pid = e.pointerId, x0 = e.clientX, y0 = e.clientY, ox = s.x, oy = s.y, w0 = el.offsetWidth, h0 = el.offsetHeight
      const corner = id === sel && e.offsetX > w0 - 16 && e.offsetY > h0 - 16
      let moved = false, live = true
      try { view.setPointerCapture(pid) } catch {}
      const move = m => {
        if (m.pointerId !== pid) return // another finger, or another mouse, is not this drag
        if (m.pointerType === 'mouse' && (m.buttons & 1) === 0) return stop() // the button came up unseen
        const dx = (m.clientX - x0) / zoom, dy = (m.clientY - y0) / zoom
        if (!can || (!moved && Math.hypot(dx, dy) * zoom < 4)) return
        moved = true
        busy = id
        if (corner) Object.assign(el.style, { width: (s.w = Math.max(60, Math.round(w0 + dx))) + 'px', height: (s.h = Math.max(30, Math.round(h0 + dy))) + 'px' })
        else Object.assign(el.style, { left: (s.x = Math.round(ox + dx)) + 'px', top: (s.y = Math.round(oy + dy)) + 'px' })
        arrows()
      }
      const up = m => {
        if (m.pointerId !== pid) return
        stop()
        busy = null
        if (moved) col.doc(id).update(corner ? { w: s.w, h: s.h } : { x: s.x, y: s.y })
        else if (from && from !== id) { col.add({ kind: 'arrow', from, to: id }); from = null; select(id) }
        else select(id)
      }
      const stop = () => {
        if (!live) return
        live = false
        removeEventListener('pointermove', move)
        removeEventListener('pointerup', up)
        removeEventListener('pointercancel', up)
        removeEventListener('lostpointercapture', up)
        removeEventListener('blur', stop)
        try { view.releasePointerCapture(pid) } catch {}
      }
      addEventListener('pointermove', move)
      addEventListener('pointerup', up)
      addEventListener('pointercancel', up)
      addEventListener('lostpointercapture', up)
      addEventListener('blur', stop)
    }
    el.ondblclick = () => {
      if (!can) return
      busy = id
      el.contentEditable = 'plaintext-only'
      el.focus()
      el.onblur = () => { el.removeAttribute('contenteditable'); busy = null; col.doc(id).update({ text: el.innerText.trim() }) }
    }
  }

  // ---- toolbar and keys
  const remove = () => {
    if (!can || !sel) return
    for (const [id, s] of shapes) if (id === sel || s.from === sel || s.to === sel) col.doc(id).delete()
    select(null)
  }
  for (const b of document.querySelectorAll('[data-add]')) b.onclick = () => col.add({
    kind: b.dataset.add, text: b.dataset.add === 'text' ? 'Text' : '', fill: b.dataset.add === 'note' ? $('fill').value : 'white',
    x: Math.round((view.clientWidth / 2 - px) / zoom - 90 + shapes.size % 5 * 24), y: Math.round((view.clientHeight / 2 - py) / zoom - 50 + shapes.size % 5 * 24), w: 180,
  })
  $('arrow').onclick = () => { from = shapes.get(sel)?.kind !== 'arrow' && sel; hint(from ? 'Now click the shape the arrow points to.' : 'Select a shape first, then press Arrow.'); draw() }
  $('fill').onchange = e => sel && shapes.get(sel)?.kind !== 'arrow' && col.doc(sel).update({ fill: e.target.value })
  $('del').onclick = remove
  $('fit').onclick = fit
  for (const id of ['arrow', 'fill', 'del']) $(id).hidden = !can
  for (const b of document.querySelectorAll('[data-add]')) b.hidden = !can
  addEventListener('keydown', e => {
    if (e.target.isContentEditable) return void (e.key === 'Escape' && e.target.blur())
    if (/^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return // a field keeps its own Backspace
    if (e.key === ' ') { // held down, it turns the left button into a hand
      e.preventDefault()
      if (space) return
      return void ((space = true), view.classList.add('grab'))
    }
    if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); remove(); return }
    if (e.key === 'Escape') { from = null; select(null) }
  })
  const release = () => space && ((space = false), view.classList.remove('grab'))
  addEventListener('keyup', e => e.key === ' ' && release())
  addEventListener('blur', release) // a window switched away from must not keep the hand down

  // ---- view: pan and zoom
  // Every number the board is drawn from is kept finite and inside the range
  // that can be looked at, so no fit and no wheel can leave it blank.
  const clampZoom = z => Math.min(4, Math.max(0.05, Number.isFinite(z) ? z : 1))
  function fit() {
    const bs = [...els.values()].map(e => [e.offsetLeft, e.offsetTop, e.offsetLeft + e.offsetWidth, e.offsetTop + e.offsetHeight])
    if (!bs.length) return
    const x0 = Math.min(...bs.map(b => b[0])), y0 = Math.min(...bs.map(b => b[1])), x1 = Math.max(...bs.map(b => b[2])), y1 = Math.max(...bs.map(b => b[3]))
    const room = [view.clientWidth - 80, view.clientHeight - 80]
    if (!(room[0] > 0) || !(room[1] > 0)) return // the view has no size yet: nothing to fit into
    const dx = Math.max(1, x1 - x0), dy = Math.max(1, y1 - y0) // one shape, or one point, still has an extent
    zoom = clampZoom(Math.min(1, room[0] / dx, room[1] / dy))
    px = (view.clientWidth - dx * zoom) / 2 - x0 * zoom
    py = (view.clientHeight - dy * zoom) / 2 - y0 * zoom
    draw()
  }
  const zoomBy = (k, cx = view.clientWidth / 2, cy = view.clientHeight / 2) => {
    const z0 = clampZoom(zoom), step = Number.isFinite(k) && k > 0 ? k : 1
    const z = clampZoom(z0 * step), ex = Number.isFinite(cx) ? cx : view.clientWidth / 2, ey = Number.isFinite(cy) ? cy : view.clientHeight / 2
    px = ex - (ex - px) * (z / z0)
    py = ey - (ey - py) * (z / z0)
    zoom = z
    draw()
  }
  view.addEventListener('wheel', e => {
    e.preventDefault()
    if (e.ctrlKey || e.metaKey) {
      // Pinch, or Ctrl and the wheel: what is under the pointer stays under it.
      const r = view.getBoundingClientRect()
      return zoomBy(Math.exp(-e.deltaY * 0.002), e.clientX - r.left, e.clientY - r.top)
    }
    // Shift turns the wheel into the other axis, as it does on a design canvas;
    // a trackpad's own sideways delta is added to it.
    px -= e.deltaX + (e.shiftKey ? e.deltaY : 0)
    py -= e.shiftKey ? 0 : e.deltaY
    draw()
  }, { passive: false })
  // Two fingers anywhere on the canvas move and scale it, as on a map. While
  // they are down, nothing under them is dragged.
  const fingers = new Map()
  let grip, pinched
  view.addEventListener('pointerdown', e => e.pointerType === 'touch' && (fingers.set(e.pointerId, e), fingers.size === 2 && (pinched = true), (grip = null)), true)
  addEventListener('pointermove', e => {
    if (!fingers.has(e.pointerId)) return
    fingers.set(e.pointerId, e)
    if (pinched) e.stopPropagation()
    if (fingers.size !== 2) return
    const [a, b] = [...fingers.values()], r = view.getBoundingClientRect()
    const now = { d: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY) || 1, x: (a.clientX + b.clientX) / 2 - r.left, y: (a.clientY + b.clientY) / 2 - r.top }
    if (grip) { px += now.x - grip.x; py += now.y - grip.y; zoomBy(now.d / grip.d, now.x, now.y) }
    grip = now
  }, true)
  for (const t of ['pointerup', 'pointercancel']) addEventListener(t, e => { fingers.delete(e.pointerId); grip = null; pinched &&= fingers.size > 0 }, true)
  canvi.pictures = () => [view] // Save takes the board as it stands
  // A hand on the board: the middle button, Space with the left button, or the
  // left button on the empty surface. It runs before a shape can turn the same
  // press into a drag, it takes the pointer so its up always arrives, and it
  // ends on pointercancel, on a lost capture, on a window losing focus, on
  // another pointer, and on a move whose buttons say the button is already up.
  let stopPan = null // the pan in progress, torn down before another can start
  view.addEventListener('pointerdown', e => {
    const hand = e.button === 1 || (e.button === 0 && space)
    const bg = e.button === 0 && (e.target === view || e.target === world) // the empty board
    if (!hand && !bg) return // a right button pans nothing: its menu would swallow the up
    e.preventDefault() // a pan is not a text selection
    if (hand) e.stopPropagation() // the hand takes precedence over a shape under it
    stopPan?.()
    const pid = e.pointerId, want = e.button === 1 ? 4 : 1 // the button mask this pan lives on
    const x0 = e.clientX - px, y0 = e.clientY - py
    let live = true
    try { view.setPointerCapture(pid) } catch {}
    view.classList.add('panning')
    const move = m => {
      if (m.pointerId !== pid) return
      if (m.pointerType === 'mouse' && (m.buttons & want) === 0) return finish() // the up came unseen
      px = m.clientX - x0
      py = m.clientY - y0
      draw()
    }
    const finish = () => {
      if (!live) return
      live = false
      if (stopPan === finish) stopPan = null
      removeEventListener('pointermove', move)
      removeEventListener('pointerup', up)
      removeEventListener('pointercancel', up)
      removeEventListener('lostpointercapture', up)
      removeEventListener('blur', finish)
      try { view.releasePointerCapture(pid) } catch {}
      view.classList.remove('panning')
    }
    const up = m => m.pointerId === pid && finish()
    stopPan = finish
    addEventListener('pointermove', move)
    addEventListener('pointerup', up)
    addEventListener('pointercancel', up)
    addEventListener('lostpointercapture', up)
    addEventListener('blur', finish) // a window switched away from must not keep the hand down
    from = null
    if (!hand) select(null)
  }, true)
  // A native drag of a link or an image would take the pointer away from the
  // board, and the pan it started would never see its up.
  view.addEventListener('dragstart', e => e.preventDefault())
  view.addEventListener('auxclick', e => e.button === 1 && e.preventDefault())
  // The board follows the window it is in: a turned phone, or a drawer that
  // opens, redraws it at the size it now has.
  new ResizeObserver(() => draw()).observe(view)

  hint()
  let first = true
  col.onSnapshot(s => {
    shapes.clear()
    for (const d of s.docs) shapes.set(d.id, d.data())
    draw()
    if (first && shapes.size) { first = false; fit() }
  })
})()

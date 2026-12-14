// Design canvas: artboards laid out on a pan-and-zoom surface, edited in place.
//
// The content is plain files under project/: canvas.json (where each artboard
// sits, plus notes) and one HTML fragment per artboard. This editor is itself
// just a page. It reads those files, lets a person change them, and writes
// them back as a new version through the artifact capability. An agent
// changes the same files with `canvi publish`; both sides merge by file.

(async () => {
  const $ = (tag, props = {}, ...kids) => {
    const el = Object.assign(document.createElement(tag), props)
    el.append(...kids.flat().filter(k => k != null && k !== false))
    return el
  }
  const [art, db, user] = await Promise.all(['artifact', 'db', 'user'].map(n => claude.use(n)))
  if (!art) return void document.body.append('Open this canvas in Canvi to use the editor.')
  document.head.append($('base', { href: 'project/' })) // artboard URLs resolve inside project/

  const view = document.getElementById('view'), world = document.getElementById('world')
  const panel = document.getElementById('panel'), pickBox = document.getElementById('pick'), statusEl = document.getElementById('status')
  const bar = document.getElementById('bar'), mPrev = document.getElementById('m-prev'), mNext = document.getElementById('m-next'), mPos = document.getElementById('m-pos')
  const mMore = document.getElementById('m-more'), mMenu = document.getElementById('m-menu'), mStatus = document.getElementById('m-status'), mList = document.getElementById('m-list')
  const me = await user.me(), canEdit = me.canEdit
  const norm = o => JSON.stringify(o, null, 1)

  // Geometry in canvas.json is data, not a promise. A file written by hand or by
  // an agent can leave a field out, write a number as text, or put a single note
  // where the map of notes belongs (the deck this was found on does exactly
  // that). Every value the view measures is coerced here first, so no file can
  // turn a position, a size or the zoom into NaN.
  const finite = (v, d = 0) => { const n = typeof v === 'string' && !v.trim() ? NaN : Number(v); return Number.isFinite(n) ? n : d }
  const NOTE_W = 220, MIN_ZOOM = 0.02, MAX_ZOOM = 4 // 0.02 shows a forty-slide deck whole on a phone
  const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, finite(v, lo)))

  const FRAMES = ['none', 'browser', 'iphone']
  const cleanBoard = f => {
    const o = f && typeof f === 'object' ? f : {}, out = { ...o }
    out.x = finite(o.x)
    out.y = finite(o.y)
    out.w = Math.max(1, finite(o.w, deck ? 1280 : 640))
    out.h = Math.max(1, finite(o.h, deck ? 720 : 400))
    if (o.title != null) out.title = String(o.title)
    // A device frame is decoration drawn around the artboard (`browser` or
    // `iphone`); it never changes x, y, w or h, so a file that writes nonsense
    // here gets the plain artboard rather than a broken one.
    if (o.frame != null) { const frame = String(o.frame).trim().toLowerCase(); out.frame = FRAMES.includes(frame) ? frame : 'none' }
    return out
  }
  const cleanNote = n => {
    const o = n && typeof n === 'object' ? n : {}, out = { ...o }
    out.x = finite(o.x)
    out.y = finite(o.y)
    out.w = Math.max(1, finite(o.w, NOTE_W))
    out.s = Math.max(0.01, finite(o.s, 1))
    out.text = o.text == null ? '' : String(o.text)
    return out
  }
  // A map of notes keyed by an id. Read leniently: when none of its values is an
  // object, the whole thing is one note written in the map's place and is kept
  // as n1; a value that is not a note at all is dropped.
  const cleanNotes = notes => {
    if (!notes || typeof notes !== 'object' || Array.isArray(notes)) return {}
    const flat = k => !notes[k] || typeof notes[k] !== 'object' || Array.isArray(notes[k])
    if (Object.keys(notes).length && Object.keys(notes).every(flat)) return { n1: cleanNote(notes) }
    const out = {}
    for (const [id, n] of Object.entries(notes)) if (!flat(id)) out[id] = cleanNote(n)
    return out
  }
  // A whole index, with every artboard and note in it safe to measure, and an
  // order that holds each artboard exactly once.
  const clean = index => {
    const src = index && typeof index === 'object' ? index : {}, boards = {}, order = []
    for (const [name, f] of Object.entries(src.boards && typeof src.boards === 'object' ? src.boards : {}))
      if (typeof name === 'string' && name) boards[name] = cleanBoard(f)
    for (const name of Array.isArray(src.order) ? src.order : []) if (boards[name] && !order.includes(name)) order.push(name)
    for (const name of Object.keys(boards)) if (!order.includes(name)) order.push(name)
    return { ...src, title: src.title == null ? '' : String(src.title), boards, order, notes: cleanNotes(src.notes) }
  }
  // Fixes the object the editor already holds, rather than a copy of it: a panel
  // field writes into that object, and it must not be thrown away by a layout.
  const inPlace = (o, fix) => Object.assign(o && typeof o === 'object' ? o : {}, fix(o))
  const text = path => fetch(path, { cache: 'no-store' }).then(r => (r.ok ? r.text() : null))
  const status = s => ((statusEl.textContent = s), (mStatus.textContent = s))
  const BASE = ':host{display:block;background:#fff;color:#111;font:16px/1.4 system-ui,sans-serif;text-align:left;overflow:hidden}'
  const PLAY = '<svg viewBox="0 0 16 16" width="1em" height="1em" aria-hidden="true"><path d="M4.5 2.8v10.4L13 8z" fill="currentColor"/></svg>'
  const SMALL = 120, TINY = 48 // on-screen widths, in px: below SMALL a canvas opens on its first artboard; below TINY an artboard shows no name
  const BLANK = '<div style="padding: 32px; display: flex; flex-direction: column; gap: 12px">\n<h1 style="margin: 0; font-size: 32px">Heading</h1>\n<p style="margin: 0">A line of text.</p>\n</div>\n'
  // The ten tokens a canvas starts from when it has no project/tokens.css. They
  // match the design-systems/ vocabulary and are only written on purpose.
  const TOKENS = [
    ['--bg', '#ffffff'], ['--fg', '#111111'], ['--surface', '#f4f4f2'],
    ['--muted', '#666666'], ['--accent', '#e11d48'], ['--on-accent', '#ffffff'],
    ['--border', '#e5e5e3'], ['--radius', '8px'],
    ['--font-body', 'Inter, system-ui, sans-serif'], ['--font-display', 'Inter, system-ui, sans-serif'],
  ]
  const DEFAULT_TOKENS = ':host {\n' + TOKENS.map(([n, v]) => `  ${n}: ${v};`).join('\n') + '\n}\n'

  let index, base, version
  const boards = new Map() // file name -> { el, label, host, root, pre, post, hash, dirty, rev }
  const removed = new Set()
  let sel = null, selBoard = null, selNote = null, editing = null
  // project/tokens.css, kept exactly like an artboard: the source as it stands,
  // the hash of the version last seen on the server, whether there are edits
  // that have not been saved, and a counter that says whether an edit landed
  // while a save was in flight.
  let tokensSrc = '', tokensHash = null, tokensDirty = false, tokensRev = 0, tokWarn = ''
  let tokensOpen = false, designNotes = null, notesOpen = false, rawOpen = false, playRoot = null
  let deck = false, zoom = 1, px = 60, py = 80, undo = [], redo = [], timer, writing = false
  let at = 0 // which artboard the stepper is on, as an index into order
  let space = false, panned = 0 // space held grabs the canvas; panned remembers when a drag was a pan
  const KEPT = 50 // how many steps back a person can go

  // ---- files <-> DOM

  // mount renders one artboard's source into its own shadow root, so its
  // styles cannot touch other artboards or the editor. A claude.ai artboard
  // (<x-dc> template inside a full page) is accepted too: its markup is
  // edited, its wrapper and <helmet> are kept as they are.
  function mount(name, src) {
    let b = boards.get(name)
    if (!b) {
      b = { name: $('span'), host: $('div', { className: 'surface' }), rev: 0 }
      b.label = $('div', { className: 'label' }, b.name, $('button', { className: 'go', title: 'Play from here', ariaLabel: 'Play from here', onpointerdown: e => !space && e.stopPropagation(), onclick: () => !space && playFrom(name), innerHTML: PLAY }))
      b.el = $('div', { className: 'board' }, b.label, b.host)
      b.root = b.host.attachShadow({ mode: 'open' })
      world.append(b.el)
      boards.set(name, b)
      wire(name, b)
    }
    const m = src.match(/^([\s\S]*?<x-dc>)([\s\S]*)(<\/x-dc>[\s\S]*)$/i)
    let body = src, fixed = ''
    b.pre = b.post = ''
    if (m) {
      const h = m[2].match(/^\s*<helmet>([\s\S]*?)<\/helmet>/i)
      b.pre = m[1] + (h ? h[0] : '')
      b.post = m[3]
      body = m[2].slice(h ? h[0].length : 0)
      fixed = h ? `<span data-fixed hidden>${h[1].replace(/(^|[\s,}])body(?=[\s,{.:])/g, '$1:host')}</span>` : ''
    }
    b.root.innerHTML = `<style data-fixed>${BASE}</style>${fixed}${body}`
    paintTokens(b.root) // tokens first, so an artboard's own styles still win
    for (const l of b.root.querySelectorAll('link[href^="https://fonts.googleapis.com/"]')) // fonts only register at document level
      if (!document.head.querySelector(`link[href="${l.href}"]`)) document.head.append(l.cloneNode())
    return b
  }

  // ---- tokens.css
  //
  // project/tokens.css is the design system's custom properties, in one :host
  // block. It reaches every artboard through a <style data-fixed data-tokens> in
  // its shadow root, so the editor's own styles and the artboard's styles stay
  // apart. It is built with textContent, never by pasting CSS into a template
  // string: a token value is data, and data must not become markup. data-fixed
  // means serialize() drops it, so it can never be saved into an artboard.
  function paintTokens(root) {
    const el = root.querySelector('style[data-tokens]')
    if (!tokensSrc) return void el?.remove()
    if (el) { if (el.textContent !== tokensSrc) el.textContent = tokensSrc; return }
    const style = document.createElement('style'),
      base = root.querySelector('style[data-fixed]')
    style.setAttribute('data-fixed', '')
    style.setAttribute('data-tokens', '')
    style.textContent = tokensSrc
    root.insertBefore(style, base ? base.nextSibling : root.firstChild)
  }

  // Repaint tokens in every mounted artboard and in Play, in place: no remount,
  // so a tweak never loses the selection, the caret or a scroll position.
  function applyTokens() {
    for (const [, b] of boards) paintTokens(b.root)
    if (playRoot) paintTokens(playRoot)
  }

  // The :host block of tokens.css, as offsets into the file. Everything the panel
  // reads and writes lives here, so media queries, comments and any other rule
  // are never touched.
  function hostBlock(src) {
    const m = /(?:^|[\s,;{}]):host(?:\([^)]*\))?\s*\{/.exec(src)
    if (!m) return null
    const bodyStart = m.index + m[0].length, bodyEnd = src.indexOf('}', bodyStart)
    if (bodyEnd < 0) return null
    return { bodyStart, bodyEnd, body: src.slice(bodyStart, bodyEnd) }
  }

  // The `--name: value` declarations of that block, each with where it sits in
  // the file, so an edit can replace exactly one of them. Comments are skipped
  // and a value may hold commas, parentheses or slashes (a font stack, a shadow).
  function declarations(body, offset) {
    const out = []
    let i = 0, start = 0
    const take = end => {
      const raw = body.slice(start, end), lead = /^\s*/.exec(raw)[0]
      // The trailing whitespace is captured apart, so a declaration ends where
      // its value ends: what follows a last line without a semicolon is put back.
      const m = /^(--[A-Za-z0-9_-]+)\s*:\s*([\s\S]*?)(\s*)$/.exec(raw.slice(lead.length))
      if (m) out.push({ name: m[1], value: m[2], lead, from: offset + start, to: offset + start + lead.length + m[0].length - m[3].length })
    }
    while (i < body.length) {
      const c = body[i]
      if (c === '/' && body[i + 1] === '*') {
        const e = body.indexOf('*/', i + 2), j = e < 0 ? body.length : e + 2
        // A comment standing between two declarations belongs to neither: the
        // next one starts after it, so writing a value never eats the comment.
        if (!body.slice(start, i).trim()) start = j
        i = j
        continue
      }
      if (c === '(') { // a value's own parentheses never end a declaration
        let d = 1, j = i + 1
        while (j < body.length && d) { if (body[j] === '(') d++; else if (body[j] === ')') d--; j++ }
        i = j
        continue
      }
      i++
      if (c === ';') { take(i - 1); start = i }
    }
    take(body.length)
    return out
  }

  const tokensOf = () => {
    const hb = hostBlock(tokensSrc)
    return hb ? declarations(hb.body, hb.bodyStart) : []
  }
  const tokenValue = name => tokensOf().find(d => d.name === name)?.value ?? ''

  // Writes one token, and only that one: the file keeps its comments, its other
  // rules and the rest of its formatting.
  function setToken(name, raw) {
    const value = String(raw == null ? '' : raw).trim()
    const hb = hostBlock(tokensSrc)
    if (!hb) return void (tokensSrc = `:host {\n  ${name}: ${value};\n}\n` + tokensSrc)
    const decl = declarations(hb.body, hb.bodyStart).find(d => d.name === name)
    // The tail starts on the declaration's own `;`, which is replaced with the
    // one this line ends in: no token ever ends up with two of them.
    if (decl) return void (tokensSrc = tokensSrc.slice(0, decl.from) + decl.lead + name + ': ' + value + ';' + tokensSrc.slice(decl.to).replace(/^\s*;/, ''))
    // Not there yet: it becomes the block's last line.
    const cut = hb.bodyEnd
    tokensSrc = tokensSrc.slice(0, cut).replace(/\s*$/, '') + `\n  ${name}: ${value};\n` + tokensSrc.slice(cut)
  }

  function serialize(name) {
    const b = boards.get(name), t = document.createElement('template')
    t.innerHTML = b.root.innerHTML
    t.content.querySelectorAll('[data-fixed]').forEach(n => n.remove())
    t.content.querySelectorAll('[contenteditable]').forEach(n => n.removeAttribute('contenteditable'))
    return b.pre + t.innerHTML + b.post
  }

  function layout() {
    zoom = clamp(zoom, MIN_ZOOM, MAX_ZOOM)
    px = finite(px)
    py = finite(py)
    for (const [name, b] of boards) {
      if (!index.boards[name]) { b.el.remove(); boards.delete(name); continue }
      const f = inPlace((index.boards[name] = index.boards[name] || {}), cleanBoard)
      const { x, y, w, h } = f
      Object.assign(b.el.style, { left: x + 'px', top: y + 'px', zIndex: index.order.indexOf(name) })
      Object.assign(b.host.style, { width: w + 'px', height: h + 'px' })
      // The frame is drawn around the host by CSS and never sizes it: `.surface`
      // keeps its width and height, so #pick, the drag, the pan, the zoom and
      // the PNG/PDF export all measure exactly what they measured before.
      b.el.classList.toggle('frame-browser', f.frame === 'browser')
      b.el.classList.toggle('frame-iphone', f.frame === 'iphone')
      b.name.textContent = f.title || name.replace(/(\.dc)?\.html$/, '')
      b.w = w
    }
    world.querySelectorAll('.note').forEach(n => n.remove())
    for (const id of Object.keys(index.notes)) {
      const n = inPlace((index.notes[id] = index.notes[id] || {}), cleanNote)
      const el = $('div', { className: 'note ' + (n.kind === 'title1' ? 'title1' : 'sticky ' + (n.fill || 'yellow')), textContent: n.text })
      Object.assign(el.style, { left: n.x + 'px', top: n.y + 'px', width: n.kind === 'title1' ? '' : n.w + 'px', transform: `scale(${n.s})` })
      el.onpointerdown = e => drag(e, n, () => select(null, null, id))
      el.ondblclick = () => canEdit && type(el, () => change(() => (n.text = el.innerText)))
      el.dataset.id = id
      world.append(el)
    }
    stepper()
    document.title = index.title || 'Design'
    applyTransform()
  }

  // Where the world sits, and what the bar says about it. Panning and zooming
  // change nothing about the artboards themselves, so they never rebuild one:
  // a pan is a transform, not a layout.
  function applyTransform() {
    // What the toolbar reads is the zoom the view has, coerced and clamped here,
    // so it can never say NaN%, 0% or a negative at any point in a session.
    zoom = clamp(zoom, MIN_ZOOM, MAX_ZOOM)
    px = finite(px)
    py = finite(py)
    world.style.transform = `translate(${px}px,${py}px) scale(${zoom})`
    world.style.setProperty('--z', zoom) // labels keep their size on screen at any zoom
    document.getElementById('zoom').textContent = Math.round(zoom * 100) + '%'
    for (const [, b] of boards) if (b.w) b.el.classList.toggle('tiny', b.w * zoom < TINY) // too small on screen to hold a name
    outline()
  }

  async function load() {
    const info = await art.info()
    version = info.version
    deck = info.type === 'slides' // a deck is a canvas whose artboards are slides, in order
    index = clean({ title: info.title, boards: {}, order: [], notes: {}, ...JSON.parse((await text('canvas.json')) || '{}') })
    if (!index.title) index.title = info.title
    base = norm(index)
    // tokens.css is read before the first artboard is mounted, so the very first
    // paint already has the design system in it. Only fetch optional files that
    // actually exist in this version to avoid needless 404s.
    const has = p => !!info.files['project/' + p]
    const [tok, design, brief] = await Promise.all([
      has('tokens.css') ? text('tokens.css') : null,
      has('DESIGN.md') ? text('DESIGN.md') : null,
      has('BRIEF.md') ? text('BRIEF.md') : null,
    ])
    tokensSrc = tok || ''
    tokensHash = info.files['project/tokens.css']?.hash || null
    tokensDirty = false
    tokensRev = 0
    if (design || brief) designNotes = { name: design ? 'DESIGN.md' : 'BRIEF.md', text: design || brief }
    const srcs = await Promise.all(index.order.map(name => text(name)))
    index.order.forEach((name, i) => (mount(name, srcs[i] || BLANK).hash = info.files['project/' + name]?.hash))
    layout()
    open()
  }

  // ---- saving

  // Every write is pinned to the version this editor last saw. If someone
  // else (a person, or an agent) published in between, the write is refused,
  // the editor merges, and tries again.
  let chain = Promise.resolve()
  const queue = fn => (chain = chain.then(fn).catch(e => status('Not saved: ' + e.message)))

  // A step back is the index as it was and, when one artboard changed, that
  // artboard's markup. Tokens ride along in every step: they are one short
  // string, and Ctrl+Z undoes a token change exactly as it undoes an artboard
  // one, Ctrl+Shift+Z redoes it. A new edit is where the way forward forks
  // again, so the redo trail is dropped; the past is capped so a long session
  // cannot grow without end.
  function remember(step) {
    undo.push(step)
    if (undo.length > KEPT) undo.shift()
    redo.length = 0
  }
  function change(fn, name) {
    if (!canEdit) return
    remember(here(name))
    fn()
    touch(name)
  }
  function restore(step) {
    index = clean(JSON.parse(step.index))
    if (step.name && boards.has(step.name)) boards.get(step.name).root.innerHTML = step.html
    if (typeof step.tokens === 'string' && step.tokens !== tokensSrc) { // only token edits carry tokens, so undoing an artboard never overwrites remote tokens
      tokensSrc = step.tokens
      tokWarn = ''
      tokensDirty = true
      tokensRev++
    }
    applyTokens() // a restored artboard came back with the shadow root it had
    select(null)
    touch(step.name)
  }
  const here = (name, withTokens = false) => ({ index: norm(index), name, html: name && boards.get(name)?.root.innerHTML, ...(withTokens ? { tokens: tokensSrc } : {}) })
  function undoStep() {
    if (!undo.length) return
    const step = undo.pop()
    redo.push(here(step.name, typeof step.tokens === 'string'))
    if (redo.length > KEPT) redo.shift()
    restore(step)
  }
  function redoStep() {
    if (!redo.length) return
    const step = redo.pop()
    undo.push(here(step.name, typeof step.tokens === 'string'))
    if (undo.length > KEPT) undo.shift()
    restore(step)
  }
  function touch(name) {
    const b = name && boards.get(name)
    if (b) { b.dirty = true; b.rev++ }
    layout()
    props()
    status('Unsaved changes')
    clearTimeout(timer)
    timer = setTimeout(() => ((timer = null), queue(save)), 700)
  }

  async function save() {
    const files = {}, revs = new Map()
    for (const [name, b] of boards) if (b.dirty) { files['project/' + name] = serialize(name); revs.set(name, b.rev) }
    for (const name of removed) files['project/' + name] = null
    const tokRev = tokensRev
    const writeTok = tokensDirty && !tokWarn
    if (writeTok) files['project/tokens.css'] = tokensSrc
    const idx = norm(index)
    if (idx !== base) files['project/canvas.json'] = idx
    if (!Object.keys(files).length) return status(tokWarn || 'Saved · v' + version)
    status('Saving…')
    writing = true
    try {
      const r = await art.write(files, { base: version })
      version = r.version
      base = idx
      removed.clear()
      for (const [name, rev] of revs) {
        const b = boards.get(name)
        if (!b) continue
        b.hash = r.files['project/' + name]?.hash
        b.dirty = b.rev !== rev
      }
      if (writeTok) { tokensHash = r.files?.['project/tokens.css']?.hash ?? tokensHash; tokensDirty = tokensRev !== tokRev }
      // A warning about tokens changed elsewhere stands until a token is edited
      // again: the bar must not look settled while someone else's file is what
      // would be saved next.
      status(tokWarn || 'Saved · v' + version)
    } catch (e) {
      if (e.code !== 'conflict') throw e
      await merge()
      return save()
    } finally {
      writing = false
    }
  }

  // merge brings in the live version. Artboards merge by file: one changed
  // only upstream is reloaded, one changed only here is kept, and one changed
  // on both sides keeps theirs in place with mine saved beside it. The index
  // merges by key against the last common version.
  async function merge() {
    const info = await art.info(), theirs = clean({ boards: {}, order: [], notes: {}, ...JSON.parse((await text('canvas.json')) || '{}') }), was = JSON.parse(base)
    for (const part of ['boards', 'notes']) {
      const out = { ...theirs[part] }
      for (const k of new Set([...Object.keys(index[part]), ...Object.keys(was[part] || {})])) {
        const mine = index[part][k]
        if (norm(mine) !== norm(was[part]?.[k])) mine === undefined ? delete out[k] : (out[k] = mine)
      }
      index[part] = out
    }
    if (index.title === was.title) index.title = theirs.title
    index = clean({ ...index, order: [...theirs.order, ...index.order] })
    base = norm({ ...index, ...theirs })
    for (const name of [...index.order]) {
      const b = boards.get(name), hash = info.files['project/' + name]?.hash
      if (!hash || (b && b.hash === hash)) continue
      if (b?.dirty) {
        const copy = fresh(name.replace(/(\.dc)?\.html$/, '-mine')), f = index.boards[name]
        index.boards[copy] = { ...f, y: f.y + f.h + 120, title: (f.title || name) + ' (my edit)' }
        index.order.push(copy)
        mount(copy, serialize(name)).dirty = true
      }
      Object.assign(mount(name, (await text(name)) || BLANK), { hash, dirty: false })
    }
    version = info.version
    // tokens.css merges as one file. One changed only upstream is taken as it
    // is; one changed on both sides keeps local edits in place and holds saving
    // tokens (via tokWarn) until the person edits a token again or reloads, so
    // neither side is silently lost or overwritten.
    const tokHash = info.files['project/tokens.css']?.hash || null
    if (tokHash !== tokensHash) {
      tokensHash = tokHash
      if (tokensDirty) {
        tokWarn = 'Tokens changed remotely — reload to take theirs or edit to save yours'
      } else {
        tokensSrc = (await text('tokens.css')) || ''
        tokensRev = 0
        applyTokens()
      }
    }
    select(null)
    layout()
  }

  art.onVersion(ev => queue(async () => {
    if (ev.data.head <= version) return
    await merge()
    await save()
  }))

  // ---- selection and editing

  function select(el, name, note) {
    if (editing) editing.blur()
    if (el || name || note) tokensOpen = false // pointing at something else is leaving the tokens panel
    sel = el || null
    selBoard = name || null
    selNote = note || null
    if (name && index?.order.includes(name)) at = index.order.indexOf(name)
    stepper()
    props()
    clearTimeout(select.t) // tell the agent what the person is pointing at
    if (db && name) select.t = setTimeout(() => db.doc(`users/${me.id}/view`).set({ board: name, tag: sel?.tagName.toLowerCase() || null, text: (sel?.innerText || '').slice(0, 200) }).catch(() => {}), 500)
    outline()
  }

  function type(el, done) {
    editing = el
    el.contentEditable = 'plaintext-only'
    el.focus()
    el.oninput = outline // the box around it follows the words as they grow
    el.onblur = () => {
      el.removeAttribute('contenteditable')
      el.oninput = null
      el.onblur = editing = null
      done()
    }
  }

  function wire(name, b) {
    b.label.onpointerdown = e => drag(e, index.boards[name], () => select(null, name))
    b.host.addEventListener('click', e => {
      e.preventDefault() // a link must never navigate the editor away
      const path = e.composedPath(), el = path[0].nodeType === 1 ? path[0] : path[1]
      const link = path.find(n => n.tagName === 'A')?.getAttribute('href')
      if (!canEdit) return void playFrom(name) // a viewer clicks a wireframe to play it
      if (Date.now() - panned > 200 && editing !== el) select(el === b.host ? null : el, name) // the click a pan leaves behind is not a selection
    })
    b.host.addEventListener('dblclick', e => {
      const el = e.composedPath()[0]
      if (!canEdit || el === b.host || el.nodeType !== 1 || el.tagName === 'IMG') return
      remember({ index: norm(index), name, html: b.root.innerHTML })
      type(el, () => touch(name))
    })
  }

  // Clearing a selection that a drag started before this one left behind. The
  // artboards are shadow roots with selections of their own.
  const unselect = () => {
    for (const root of [document, ...[...boards.values()].map(b => b.root)])
      try { root.getSelection?.()?.removeAllRanges?.() } catch {}
  }

  // drag moves one artboard or one note by its label, or by the note itself.
  // Like a pan, it must end when its button does, wherever the button is
  // released: it captures the pointer, it stops on pointercancel, on a lost
  // capture, on the window losing focus, and on a move whose buttons say the
  // button is already up. A drag that could not get stuck is what stops the
  // editor with "drag mode" on until the next click.
  function drag(e, pos, onClick) {
    if (e.button || editing || space) return // space is the canvas's hand, not the artboard's
    e.stopPropagation()
    e.preventDefault() // a label or a note is dragged, never text-selected
    const pid = e.pointerId, x0 = e.clientX, y0 = e.clientY, ox = finite(pos.x), oy = finite(pos.y)
    let moved = false, live = true
    try { view.setPointerCapture(pid) } catch {}
    const move = m => {
      if (m.pointerId !== pid) return // another finger, or another mouse, is not this drag
      if (m.pointerType === 'mouse' && (m.buttons & 1) === 0) return stop() // the button came up unseen
      if (!canEdit || (!moved && Math.hypot(m.clientX - x0, m.clientY - y0) < 4)) return
      if (!moved) remember({ index: norm(index) })
      moved = true
      pos.x = Math.round(ox + (m.clientX - x0) / zoom)
      pos.y = Math.round(oy + (m.clientY - y0) / zoom)
      layout()
    }
    const up = m => {
      if (m.pointerId !== pid) return
      stop()
      moved ? touch() : onClick()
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
    addEventListener('blur', stop) // a window switched away from must not leave the note stuck to the pointer
  }

  const fresh = stem => {
    let n = 1, name = stem + '.html'
    while (index.boards[name]) name = `${stem}-${++n}.html`
    return name
  }
  function addBoard() {
    const right = Math.max(0, ...Object.values(index.boards).map(f => { const b = cleanBoard(f); return b.x + b.w + 80 }))
    const name = fresh(deck ? 'Slide' : 'Board'), like = cleanBoard(index.boards[selBoard || index.order.at(-1)] || {})
    change(() => {
      index.boards[name] = { x: right, y: 0, w: like.w, h: like.h }
      index.order.push(name)
      mount(name, BLANK)
    }, undefined)
    boards.get(name).dirty = true
    select(null, name)
    focus(name)
  }
  function addNote() {
    const id = 'n' + Date.now().toString(36)
    // A note is added at the size it reads at on screen, however far out the canvas is zoomed.
    change(() => (index.notes[id] = { x: Math.round((80 - px) / zoom), y: Math.round((80 - py) / zoom), w: 220, s: Math.max(1, +(1.25 / zoom).toFixed(1)), text: 'Note', fill: 'yellow' }))
    select(null, null, id)
  }
  function insert(html) {
    if (!selBoard) return status('Select an artboard or an element first')
    const b = boards.get(selBoard), into = sel && !['IMG', 'P', 'H1', 'H2', 'H3', 'SPAN', 'A', 'BUTTON'].includes(sel.tagName) ? sel : sel?.parentNode || b.root
    change(() => {
      const t = document.createElement('template')
      t.innerHTML = html
      const el = t.content.firstElementChild
      into.append(el)
      sel = el
    }, selBoard)
  }
  async function upload(file, done) {
    const name = 'img/' + file.name.replace(/[^A-Za-z0-9.-]+/g, '-')
    status('Uploading ' + file.name + '…')
    let wrote = false
    await queue(async () => {
      const bytes = new Uint8Array(await file.arrayBuffer())
      let bin = ''
      for (let i = 0; i < bytes.length; i += 32768) bin += String.fromCharCode(...bytes.subarray(i, i + 32768))
      const r = await art.write({ ['project/' + name]: { base64: btoa(bin) } }, { base: version })
      version = r.version
      wrote = true
    })
    if (wrote) done(name) // an image that never arrived is never put on the artboard
  }

  // ---- the properties panel

  const field = (label, value, set, type = 'text') => $('label', { className: 'field' }, $('span', { textContent: label }), $('input', { type, value: value ?? '', onchange: e => set(e.target.value) }))
  const button = (label, onclick) => $('button', { textContent: label, onclick })
  const STYLES = [['Color', 'color'], ['Background', 'background'], ['Font size', 'fontSize'], ['Weight', 'fontWeight'], ['Padding', 'padding'], ['Gap', 'gap'], ['Radius', 'borderRadius'], ['Width', 'width'], ['Height', 'height']]

  function props() {
    if (tokensOpen && canEdit) return tokenProps()
    const kids = []
    const f = selBoard && index.boards[selBoard], n = selNote && index.notes[selNote]
    if (!canEdit) kids.push($('p', { textContent: 'You can view this canvas. Click a link in an artboard to follow it.' }))
    else if (sel) {
      const edit = fn => change(fn, selBoard)
      kids.push($('h4', { textContent: `<${sel.tagName.toLowerCase()}> in ${f?.title || selBoard}` }),
        $('div', { className: 'row' }, button('Edit text', () => sel.tagName !== 'IMG' && (remember({ index: norm(index), name: selBoard, html: boards.get(selBoard).root.innerHTML }), type(sel, () => touch(selBoard)))),
          button('Parent', () => sel.parentElement && select(sel.parentElement, selBoard))),
        sel.tagName === 'A' && $('label', { className: 'field' }, $('span', { textContent: 'Links to' }), $('select', { onchange: e => edit(() => sel.setAttribute('href', e.target.value)) },
          [sel.getAttribute('href') || '', ...index.order].map(o => $('option', { value: o, textContent: o || '(nothing)', selected: o === sel.getAttribute('href') })))),
        sel.tagName === 'IMG' && [field('Image', sel.getAttribute('src'), v => edit(() => sel.setAttribute('src', v))),
          $('input', { type: 'file', accept: 'image/*', onchange: e => e.target.files[0] && upload(e.target.files[0], src => edit(() => sel.setAttribute('src', src))) }),
          field('Description', sel.alt, v => edit(() => (sel.alt = v)))],
        STYLES.map(([label, prop]) => field(label, sel.style[prop], v => edit(() => (sel.style[prop] = v)))),
        $('label', { className: 'field tall' }, $('span', { textContent: 'Style' }), $('textarea', { value: sel.getAttribute('style') || '', rows: 4, onchange: e => edit(() => sel.setAttribute('style', e.target.value)) })),
        $('div', { className: 'row' }, button('Earlier', () => sel.previousElementSibling && edit(() => sel.previousElementSibling.before(sel))),
          button('Later', () => sel.nextElementSibling && edit(() => sel.nextElementSibling.after(sel))),
          button('Duplicate', () => edit(() => sel.after(sel.cloneNode(true)))),
          button('Delete', del)))
    } else if (f) {
      kids.push($('h4', { textContent: 'Artboard ' + selBoard }),
        field('Title', f.title, v => change(() => (f.title = v))),
        field('Width', f.w, v => change(() => (f.w = Math.max(40, +v || f.w))), 'number'),
        field('Height', f.h, v => change(() => (f.h = Math.max(40, +v || f.h))), 'number'),
        // The frame is drawn around the artboard by CSS and is not part of its
        // size, so switching it changes nothing a person has positioned.
        $('label', { className: 'field' }, $('span', { textContent: 'Frame' }),
          $('select', { onchange: e => change(() => (e.target.value === 'none' ? delete f.frame : (f.frame = e.target.value))) },
            [['none', 'None'], ['browser', 'Browser'], ['iphone', 'iPhone']].map(([v, l]) =>
              $('option', { value: v, textContent: l, selected: (f.frame || 'none') === v })))),
        $('div', { className: 'row' }, button('Show', () => focus(selBoard)), button('Play', () => playFrom(selBoard)), button('Delete artboard', del)))
    } else if (n) {
      kids.push($('h4', { textContent: 'Note' }),
        $('label', { className: 'field' }, $('span', { textContent: 'Kind' }), $('select', { onchange: e => change(() => (e.target.value ? (n.kind = 'title1') : delete n.kind)) },
          $('option', { value: '', textContent: 'Sticky', selected: !n.kind }), $('option', { value: 'title1', textContent: 'Row title', selected: n.kind === 'title1' }))),
        !n.kind && $('label', { className: 'field' }, $('span', { textContent: 'Colour' }), $('select', { onchange: e => change(() => (n.fill = e.target.value)) },
          ['yellow', 'gray', 'blue', 'green', 'pink'].map(c => $('option', { value: c, textContent: c, selected: c === (n.fill || 'yellow') })))),
        field('Size', n.s || 1, v => change(() => (n.s = Math.min(40, Math.max(.5, +v || 1)))), 'number'),
        $('p', { textContent: 'Double-click the note to edit its text.' }), button('Delete note', del))
    } else {
      kids.push($('h4', { textContent: 'Canvas' }), field('Title', index.title, v => change(() => (index.title = v))),
        $('p', { textContent: 'Click an element to select it, double-click to edit its text. Drag an artboard by its name. Scroll to pan, Shift+scroll to go sideways, Space+drag or the middle button to pan from anywhere, Ctrl+scroll or two fingers to zoom. ← and → step through the artboards, 0 shows them all.' }))
    }
    if (canEdit && selBoard) kids.push($('h4', { textContent: 'Add' }), $('div', { className: 'row' },
      button('Text', () => insert('<p style="margin: 0">Text</p>')),
      button('Box', () => insert('<div style="padding: 16px; border-radius: 8px; background: #eeeeee">Box</div>')),
      button('Link', () => insert('<a href="" style="color: inherit">Link</a>')),
      button('Image', () => insert('<img src="" alt="" style="max-width: 100%">'))))
    // A phone shows the panel at the bottom: its first line puts it away again.
    kids.unshift($('button', { className: 'close', 'aria-label': 'Close the panel', title: 'Close', textContent: '✕', onclick: () => select(null) }))
    panel.replaceChildren(...kids.flat().filter(Boolean))
  }

  function del() {
    if (sel) change(() => { const next = sel.parentElement; sel.remove(); sel = next }, selBoard)
    else if (selBoard && confirm(`Delete the artboard ${selBoard}?`)) {
      const name = selBoard
      change(() => {
        delete index.boards[name]
        index.order = index.order.filter(o => o !== name)
        removed.add(name)
      })
      select(null)
    } else if (selNote) { const id = selNote; change(() => delete index.notes[id]); select(null) }
  }

  // ---- the tokens panel

  // One token, one control. Where the file was when the tweak began is what a
  // single Ctrl+Z goes back to, however many input events a colour picker or a
  // slider sends on the way: the change is applied as it happens (the artboard
  // shows the colour while it is being picked), and letting go commits one undo
  // step and one save.
  function tweak(name) {
    let before = null
    const apply = v => {
      if (!canEdit) return
      const was = tokensSrc
      if (before == null) before = was
      setToken(name, v)
      if (tokensSrc === was) return
      tokWarn = ''
      tokensDirty = true
      tokensRev++
      applyTokens()
    }
    const done = v => {
      if (v != null) apply(v)
      const from = before
      before = null
      if (from == null || tokensSrc === from) return
      remember({ index: norm(index), tokens: from })
      touch()
    }
    return { apply, done }
  }
  const HEX = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i
  const hex6 = v => (/#[0-9a-f]{3}$/i.test(v) ? '#' + v.slice(1).split('').map(c => c + c).join('') : v).toLowerCase()

  // A colour gets a swatch and a hex box, a px/rem measure a slider and a number,
  // anything else a plain text box: the control says what kind of value it is.
  function tokenControls(name, value) {
    const v = String(value).trim()
    if (HEX.test(v)) {
      const t = tweak(name), hex = $('input', { type: 'text', value: v, className: 'hex', spellcheck: false })
      const swatch = $('input', { type: 'color', value: hex6(v), className: 'swatch', title: name })
      hex.oninput = () => { if (!HEX.test(hex.value.trim())) return; swatch.value = hex6(hex.value.trim()); t.apply(hex.value.trim()) }
      hex.onchange = () => (HEX.test(hex.value.trim()) ? t.done() : (hex.value = tokenValue(name))) // a half-typed hex never reaches the file
      swatch.oninput = () => ((hex.value = swatch.value), t.apply(swatch.value))
      swatch.onchange = () => t.done()
      return $('div', { className: 'row nowrap' }, swatch, hex)
    }
    const m = /^(-?\d*\.?\d+)(px|rem)$/i.exec(v)
    if (m) {
      const t = tweak(name), unit = m[2].toLowerCase(), n = parseFloat(m[1]), step = unit === 'px' ? 1 : 0.25
      // The slider runs 0–32 as a design medium does, and stretches to reach a
      // value that is already larger, so opening the panel never lies about it.
      const range = $('input', { type: 'range', min: 0, max: Math.max(32, Math.ceil(n)), step, value: n, className: 'range', title: name })
      const num = $('input', { type: 'number', min: 0, step, value: n, className: 'num' })
      const put = k => ((range.value = Math.min(k, +range.max)), (num.value = k), t.apply(k + unit))
      range.oninput = () => put(+range.value)
      range.onchange = () => t.done()
      num.oninput = () => put(Math.max(0, +num.value || 0))
      num.onchange = () => t.done()
      return $('div', { className: 'row nowrap' }, range, num)
    }
    const t = tweak(name)
    return $('input', { type: 'text', value: v, spellcheck: false, oninput: e => t.apply(e.target.value), onchange: () => t.done() })
  }
  const tokenRow = (name, value) => $('label', { className: 'field tok' },
    $('span', { className: 'n', textContent: name.replace(/^--/, ''), title: name }), tokenControls(name, value))

  // The ten defaults, on purpose: either the file does not exist yet, or its
  // :host block holds no token. Both are one click, one undo step, one save.
  function seedTokens() {
    if (!canEdit) return
    const was = tokensSrc
    if (!hostBlock(tokensSrc)) tokensSrc = DEFAULT_TOKENS + tokensSrc
    for (const [n, v] of TOKENS) if (!tokenValue(n)) setToken(n, v)
    if (tokensSrc === was) return
    tokWarn = ''
    tokensDirty = true
    tokensRev++
    applyTokens()
    remember({ index: norm(index), tokens: was })
    touch()
    props()
  }

  function tokenProps() {
    const kids = [$('h4', { textContent: 'Design tokens' })], decls = tokensOf()
    if (!tokensSrc) kids.push(
      $('p', { textContent: 'This canvas has no project/tokens.css. Ten common tokens are ready to start from; every artboard picks them up the moment they exist.' }),
      $('div', { className: 'row' }, button('Create tokens.css', seedTokens)),
      $('div', { className: 'toks' }, TOKENS.map(([n, v]) => $('div', { className: 'tok flat' },
        $('span', { className: 'n', textContent: n.replace(/^--/, '') }), $('span', { className: 'v', textContent: v })))))
    else if (!decls.length) kids.push(
      $('p', { textContent: 'tokens.css holds no --token in its :host block to edit here.' }),
      $('div', { className: 'row' }, button('Add the ten defaults', seedTokens)))
    else kids.push($('div', { className: 'toks' }, decls.map(d => tokenRow(d.name, d.value))))
    // The whole file, for what a panel of tokens cannot say: a media query, a
    // comment, a fourth colour. Edited here it is the same edit, with the same undo.
    kids.push($('details', { open: rawOpen, ontoggle: e => (rawOpen = e.target.open) },
      $('summary', { textContent: 'Raw CSS' }),
      $('textarea', {
        rows: 10, spellcheck: false, value: tokensSrc,
        onchange: e => {
          const was = tokensSrc
          if (e.target.value === was) return
          tokensSrc = e.target.value
          tokWarn = ''
          tokensDirty = true
          tokensRev++
          applyTokens()
          remember({ index: norm(index), tokens: was })
          touch()
        },
      })))
    // DESIGN.md or BRIEF.md, when the canvas has one, folded away: the reasoning
    // behind the tokens, without a second screen of text over the canvas.
    if (designNotes) kids.push($('details', { className: 'notes', open: notesOpen, ontoggle: e => (notesOpen = e.target.open) },
      $('summary', { textContent: 'Design notes · ' + designNotes.name }),
      $('pre', { textContent: designNotes.text.slice(0, 8000) })))
    kids.unshift($('button', {
      className: 'close', 'aria-label': 'Close the panel', title: 'Close', textContent: '✕',
      onclick: () => ((tokensOpen = false), select(null), props()),
    }))
    panel.replaceChildren(...kids.filter(Boolean))
  }

  // ---- view: pan, zoom, keys

  function fit(names = index.order) {
    const fs = names.map(n => index.boards[n]).filter(Boolean).map(cleanBoard)
    if (names === index.order) for (const n of Object.values(index.notes)) {
      const note = cleanNote(n) // never measured raw: a note's text and scale are data too
      fs.push({ x: note.x, y: note.y, w: (note.kind ? note.text.length * 40 : note.w) * note.s, h: (note.kind ? 72 : 120) * note.s })
    }
    if (!fs.length) return
    const x0 = Math.min(...fs.map(f => f.x)), y0 = Math.min(...fs.map(f => f.y)) - 30
    const x1 = Math.max(...fs.map(f => f.x + f.w)), y1 = Math.max(...fs.map(f => f.y + f.h))
    const pad = view.clientWidth <= 720 ? 24 : 80
    const room = [view.clientWidth - pad, view.clientHeight - pad]
    // The view can be measured before it has a size: an editor still hidden, the
    // first layout inside a frame. There is nothing to fit into then, so the
    // scale is left alone and open() runs again once the view is measured.
    if (!(room[0] > 0) || !(room[1] > 0)) return
    const dx = Math.max(1, x1 - x0), dy = Math.max(1, y1 - y0) // a single artboard, or one point, still has an extent
    zoom = Math.min(1, Math.max(MIN_ZOOM, Math.min(room[0] / dx, room[1] / dy)))
    px = (view.clientWidth - dx * zoom) / 2 - x0 * zoom
    py = (view.clientHeight - dy * zoom) / 2 - y0 * zoom
    layout()
  }
  const focus = name => fit([name])
  // The bar carries a stepper whenever there is more than one artboard: a phone
  // shows one at a time, and a wide screen showing seventeen slides needs to
  // reach any of them without hunting with the mouse. The number is also the
  // way to anywhere: it opens the list of them all.
  function stepper() {
    const order = index?.order || [], n = order.length, word = deck ? 'Slide' : 'Artboard'
    bar.classList.toggle('multi', n > 1)
    at = Math.min(Math.max(at, 0), Math.max(0, n - 1))
    mPos.textContent = n ? `${at + 1} / ${n}` : ''
    mPos.title = n > 1 ? `${word} ${at + 1} of ${n}: jump to another` : ''
    mPrev.disabled = at <= 0
    mNext.disabled = at >= n - 1
    if (mList.hidden) return
    mList.replaceChildren(...rows()) // an open list follows a step made anywhere else
    mList.querySelector('.on')?.scrollIntoView({ block: 'nearest' })
  }
  function jump(d) {
    const to = Math.min(index.order.length - 1, Math.max(0, at + Math.round(finite(d))))
    if (to === at) return
    at = to
    focus(index.order[to])
    stepper()
  }
  const rows = () => index.order.map((name, i) => $('button', {
    className: i === at ? 'on' : '', title: `${deck ? 'Slide' : 'Artboard'} ${i + 1}`,
    onclick: () => (list(false), jump(i - at)),
  }, $('span', { className: 'n', textContent: String(i + 1) }),
    $('span', { className: 't', textContent: index.boards[name].title || name.replace(/(\.dc)?\.html$/, '') })))
  // The list of artboards, numbered and named, under the stepper's number. It is
  // placed against the button and fixed to the screen, so the bar's own
  // scrolling can never clip it.
  function list(on) {
    mList.hidden = !on
    mPos.setAttribute('aria-expanded', String(on))
    if (!on) return
    mList.replaceChildren(...rows())
    const r = mPos.getBoundingClientRect(), h = mList.offsetHeight, w = mList.offsetWidth
    // Under the number it belongs to, and inside the window whatever the window
    // is: a short viewport gets a shorter list rather than one cut off the bottom.
    Object.assign(mList.style, {
      left: Math.max(8, Math.min(r.left, innerWidth - w - 8)) + 'px',
      top: Math.max(8, Math.min(r.bottom + 6, innerHeight - h - 8)) + 'px',
      maxHeight: Math.max(120, innerHeight - 16) + 'px',
    })
    mList.querySelector('.on')?.scrollIntoView({ block: 'nearest' })
  }
  // A canvas opens showing everything. When that would leave the artboards too
  // small to read (a long deck, a phone), it opens on the first one instead.
  // Until the person moves the view it follows the screen: a turned phone,
  // or a panel that opens, shows the same thing at the new size.
  let opened
  function open() {
    fit()
    const narrow = view.clientWidth <= 720, order = index.order
    const name = narrow && order.length > 1 ? order[Math.min(at, order.length - 1)] : order[0]
    const first = index.boards[name]
    if (first && ((narrow && order.length > 1) || first.w * zoom < SMALL)) focus(name)
    opened = [zoom, px, py].join()
  }
  new ResizeObserver(() => opened === [zoom, px, py].join() && open()).observe(view)
  const zoomBy = (k, cx = view.clientWidth / 2, cy = view.clientHeight / 2) => {
    const z0 = clamp(zoom, MIN_ZOOM, MAX_ZOOM), step = finite(k, 1) > 0 ? finite(k, 1) : 1
    const z = clamp(z0 * step, MIN_ZOOM, MAX_ZOOM), ex = finite(cx, view.clientWidth / 2), ey = finite(cy, view.clientHeight / 2)
    px = ex - (ex - finite(px)) * (z / z0)
    py = ey - (ey - finite(py)) * (z / z0)
    zoom = z
    applyTransform()
  }
  view.addEventListener('wheel', e => {
    e.preventDefault()
    if (e.ctrlKey || e.metaKey) {
      // e.offsetX is measured from whatever the wheel is over, which may be an
      // element inside a slide: the pivot must be a point in the view.
      const r = view.getBoundingClientRect()
      return zoomBy(Math.exp(-finite(e.deltaY) * 0.002), e.clientX - r.left, e.clientY - r.top)
    }
    // Shift turns the wheel into the other axis, so a mouse can travel along a
    // deck; a trackpad's own sideways delta arrives as deltaX and is added to it.
    px = finite(px) - finite(e.deltaX) - (e.shiftKey ? finite(e.deltaY) : 0)
    py = finite(py) - (e.shiftKey ? 0 : finite(e.deltaY))
    applyTransform()
  }, { passive: false })
  // A hand anywhere in the view: the empty background, a middle-button drag, or a
  // left-button drag with space held. The last two start on a slide as well,
  // which is what makes a wide deck feel like paper instead of a form.
  //
  // It runs in the capture phase, before a label or a note can turn the same
  // press into a drag, and it stops the press from doing anything a browser
  // does with a press of its own: a pan is not a text selection, and the sweep
  // of a hand across a deck must not paint every slide blue on the way.
  //
  // And it always ends: it captures the pointer, so a button released outside
  // the page still delivers its up; it stops on pointercancel, on a lost
  // capture and on the window losing focus; it ignores every pointer that is
  // not the one that started it; and on a move whose buttons no longer hold the
  // button it started with it ends itself. A pan that cannot be stuck is the
  // whole point: a hand left on until the next click is the bug this fixes.
  let stopPan = null // the pan in progress, torn down before another can start
  view.addEventListener('pointerdown', e => {
    const hand = e.button === 1 || (e.button === 0 && space)
    const bg = e.button === 0 && (e.target === view || e.target === world) // a primary press on the empty canvas
    if (!hand && !bg) return // a right button pans nothing: its menu would swallow the up
    e.preventDefault()
    if (hand) e.stopPropagation() // the hand takes precedence over a label or a note under it
    stopPan?.() // one pan at a time, whatever state the last one was left in
    const pid = e.pointerId, want = e.button === 1 ? 4 : 1 // the button mask this pan lives on
    const x0 = finite(e.clientX) - finite(px), y0 = finite(e.clientY) - finite(py)
    let live = true
    try { view.setPointerCapture(pid) } catch {}
    view.classList.add('panning')
    unselect()
    const move = m => {
      if (m.pointerId !== pid) return
      if (m.pointerType === 'mouse' && (m.buttons & want) === 0) return finish() // the up was lost: the buttons are the truth
      panned = Date.now()
      px = finite(m.clientX, x0) - x0
      py = finite(m.clientY, y0) - y0
      applyTransform()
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
    if (!hand) select(null)
  }, true)
  // A press on the background that ends over a link is a pan that began and
  // ended in one place: no middle-click paste, no link opened behind it.
  view.addEventListener('auxclick', e => e.button === 1 && e.preventDefault())
  // A native drag of a link or an image would take the pointer away from the
  // canvas, and the pan it started would never see its up.
  view.addEventListener('dragstart', e => e.preventDefault())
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
  // What Save takes: the selected artboard, or else the canvas as it stands. A
  // PDF with nothing selected holds every artboard, one to a page.
  canvi.pictures = kind => (selBoard ? [boards.get(selBoard).host] : kind === 'pdf' ? index.order.map(n => boards.get(n).host) : [view])
  addEventListener('keydown', e => {
    if (editing) return void (e.key === 'Escape' && editing.blur())
    if (e.key === 'Escape' && !mList.hidden) return list(false)
    if (e.key === 'Escape' && !mMenu.hidden) return tools(false)
    if (/INPUT|TEXTAREA|SELECT/.test(e.target.tagName)) return
    if (cur) {
      if (e.key === 'Escape') return stop()
      if (e.key === 'Backspace') return back()
      return void step(/^(ArrowRight|ArrowDown|PageDown| )$/.test(e.key) ? 1 : /^(ArrowLeft|ArrowUp|PageUp)$/.test(e.key) ? -1 : 0)
    }
    if (e.key === ' ') { // held down, it turns the left button into a hand
      e.preventDefault()
      if (space) return
      return void ((space = true), view.classList.add('grab'))
    }
    if (!e.ctrlKey && !e.metaKey && !e.altKey) { // ← → step the artboards, 0 shows them all
      if (e.key === 'ArrowRight' || e.key === 'PageDown') return e.preventDefault(), jump(1)
      if (e.key === 'ArrowLeft' || e.key === 'PageUp') return e.preventDefault(), jump(-1)
      if (e.key === '0') return e.preventDefault(), fit()
    }
    if (e.key === 'Escape') select(sel?.parentElement, sel?.parentElement && selBoard)
    if ((e.key === 'Delete' || e.key === 'Backspace') && canEdit) del()
    // Undo is Ctrl/⌘+Z, redo is Ctrl/⌘+Shift+Z or Ctrl+Y: the two ways a person
    // reaches for it.
    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      const key = e.key.toLowerCase()
      if (key === 'z') return e.preventDefault(), e.shiftKey ? redoStep() : undoStep()
      if (key === 'y') return e.preventDefault(), redoStep()
    }
  })
  const release = () => space && ((space = false), view.classList.remove('grab'))
  addEventListener('keyup', e => e.key === ' ' && release())
  addEventListener('blur', release) // a window switched away from must not keep the hand down
  // The outline follows the selection through pans, zooms and edits. It is drawn
  // when one of those moves it, not sixty times a second while nothing does.
  function outline() {
    const b = selBoard && boards.get(selBoard), noteEl = selNote && world.querySelector(`[data-id="${selNote}"]`)
    const target = sel?.isConnected ? sel : b?.host || noteEl
    pickBox.hidden = !target
    if (!target) return
    const r = target.getBoundingClientRect(), v = view.getBoundingClientRect()
    Object.assign(pickBox.style, { left: r.left - v.left + 'px', top: r.top - v.top + 'px', width: r.width + 'px', height: r.height + 'px' })
  }
  addEventListener('resize', outline) // a turned phone, or a drawer that opened
  addEventListener('scroll', outline, true) // a scrolled panel can move what it frames

  // ---- Play: one artboard at a time, filling the screen, its links clickable,
  // as a prototype. Started from an artboard's ▶, from Play (the selected
  // artboard, else the first), or by a viewer clicking any artboard.
  const player = document.getElementById('player'), stage = document.getElementById('stage')
  let cur = null, trail = [], shownHost = null
  function playFrom(name) {
    if (!boards.has(name)) return
    if (editing) editing.blur()
    trail = []
    cur = null
    player.hidden = false
    document.body.classList.add('playing')
    if (deck) document.documentElement.requestFullscreen?.().catch(() => {})
    show(name)
  }
  function stop() {
    cur = null
    playRoot = null
    player.hidden = true
    document.body.classList.remove('playing')
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {})
  }
  function show(name, going = 'on') {
    if (going === 'on' && cur && cur !== name) trail.push(cur)
    cur = name
    // The shadow root sits directly on .frame (clipped), while an outer wrapper
    // draws any device frame (browser chrome, phone bezel) outside it.
    const host = $('div', { className: 'frame' }), wrap = $('div', { className: 'pframe-wrap' }, host)
    const f = index.boards[name], root = host.attachShadow({ mode: 'open' })
    root.innerHTML = boards.get(name).root.innerHTML + `<style data-fixed>:host(.hint) a[href]{outline:2px solid rgba(70,120,255,.85);outline-offset:2px;border-radius:2px}</style>`
    root.querySelectorAll('style[data-tokens]').forEach(n => n.remove()) // the presentation repaints from the live file below
    root.querySelectorAll('[contenteditable]').forEach(n => n.removeAttribute('contenteditable'))
    paintTokens(root)
    playRoot = root
    wrap.classList.toggle('frame-browser', f.frame === 'browser')
    wrap.classList.toggle('frame-iphone', f.frame === 'iphone')
    host.addEventListener('click', e => {
      e.preventDefault()
      const href = e.composedPath().find(n => n.tagName === 'A')?.getAttribute('href')
      const to = href && href.replace(/^\.\//, '').split('#')[0]
      if (to && boards.has(to)) return show(to)
      if (href && /^https?:/.test(href)) return void open(href, '_blank', 'noopener')
      host.classList.remove('hint') // like Figma: a click on nothing shows where the links are
      void host.offsetWidth
      host.classList.add('hint')
      clearTimeout(show.t)
      show.t = setTimeout(() => host.classList.remove('hint'), 700)
    })
    stage.replaceChildren(wrap)
    shownHost = wrap
    place()
    const i = index.order.indexOf(name)
    document.getElementById('p-title').textContent = index.boards[name].title || name.replace(/(\.dc)?\.html$/, '')
    document.getElementById('p-count').textContent = `${i + 1} / ${index.order.length}`
    document.getElementById('p-back').disabled = !trail.length
    document.getElementById('p-prev').disabled = i <= 0
    document.getElementById('p-next').disabled = i >= index.order.length - 1
  }
  function place() { // the artboard at the largest size that fits, centred
    if (!cur || !shownHost) return
    const f = index.boards[cur], pad = innerWidth <= 720 ? 0 : 32
    // A frame is drawn outside the artboard, so what it takes has to come off
    // the fit too: a phone presenting a phone must not cut its own bezel open.
    const bezel = f.frame === 'iphone' ? 40 : f.frame === 'browser' ? 28 : 0
    const k = Math.max(0.05, Math.min((stage.clientWidth - pad * 2 - bezel) / f.w, (stage.clientHeight - pad * 2 - bezel) / f.h))
    Object.assign(shownHost.style, { width: f.w + 'px', height: f.h + 'px', transform: `translate(-50%,-50%) scale(${k})` })
  }
  const back = () => trail.length && show(trail.pop(), 'back')
  const step = d => {
    const i = index.order.indexOf(cur), to = index.order[Math.min(index.order.length - 1, Math.max(0, i + d))]
    if (d && to !== cur) show(to)
  }
  { // a swipe sideways steps, as on a phone's photo viewer
    let x0 = null
    stage.addEventListener('pointerdown', e => (x0 = e.clientX))
    stage.addEventListener('pointerup', e => {
      const dx = x0 == null ? 0 : e.clientX - x0
      x0 = null
      if (Math.abs(dx) > 60) step(dx < 0 ? 1 : -1)
    })
  }
  document.getElementById('p-close').onclick = stop
  document.getElementById('p-back').onclick = back
  document.getElementById('p-prev').onclick = () => step(-1)
  document.getElementById('p-next').onclick = () => step(1)
  addEventListener('resize', place) // going full screen, or turning a phone
  document.addEventListener('fullscreenchange', () => !document.fullscreenElement && deck && cur && stop())
  document.getElementById('add-board').onclick = addBoard
  document.getElementById('add-note').onclick = addNote
  // Tokens is a mode of the panel, not a selection: it clears what was selected
  // and shows the design system instead. Hidden in view-only mode, where nothing
  // in it could be changed.
  const openTokens = () => (select(null), (tokensOpen = true), props())
  document.getElementById('tokens').onclick = openTokens
  document.getElementById('m-tokens').onclick = openTokens
  document.getElementById('fit').onclick = () => fit()
  document.getElementById('in').onclick = () => zoomBy(1.25)
  document.getElementById('out').onclick = () => zoomBy(0.8)
  // On a phone the bar keeps only the stepper, Play, Fit and this: what does
  // not fit lives behind the +, one tap away.
  const tools = on => {
    mMenu.hidden = !on
    mMore.setAttribute('aria-expanded', String(on))
    mMore.textContent = on ? '✕' : '+'
  }
  mMore.onclick = e => (e.stopPropagation(), tools(mMenu.hidden))
  mMenu.addEventListener('click', e => e.target.closest('button:not(.keep)') && tools(false))
  addEventListener('pointerdown', e => mMenu.hidden || e.composedPath().includes(mMenu) || e.composedPath().includes(mMore) || tools(false), true)
  mPrev.onclick = () => jump(-1)
  mNext.onclick = () => jump(1)
  mPos.onclick = () => list(mList.hidden)
  addEventListener('pointerdown', e => { // a tap anywhere else puts the list away
    const path = e.composedPath()
    if (!mList.hidden && !path.includes(mList) && !path.includes(mPos)) list(false)
  }, true)
  document.getElementById('m-add-board').onclick = addBoard
  document.getElementById('m-add-note').onclick = addNote
  document.getElementById('m-out').onclick = () => zoomBy(0.8)
  document.getElementById('m-in').onclick = () => zoomBy(1.25)
  const playBtn = document.getElementById('play')
  // A phone plays the artboard it is showing; a wide canvas plays the same one
  // it always did.
  playBtn.onclick = () => playFrom(selBoard || (view.clientWidth <= 720 && index.order[at]) || index.order[0])
  document.body.classList.toggle('readonly', !canEdit)
  // A right press on the canvas is the browser's menu, which belongs to the page
  // being made, not to the editor around it. What is being typed in keeps its own.
  view.addEventListener('contextmenu', e => {
    if (e.composedPath().some(n => n.isContentEditable)) return
    e.preventDefault()
  })
  // Writing that has not reached the server yet must not be lost by closing the
  // tab: the debounce and the write in flight both keep the page warned.
  addEventListener('beforeunload', e => {
    if (!timer && !writing) return
    e.preventDefault()
    e.returnValue = ''
  })

  await load()
  if (deck) {
    document.getElementById('add-board').textContent = 'Add slide'
    document.getElementById('m-add-board').textContent = 'Add slide'
    playBtn.textContent = 'Present'
  }
  props()
  status(canEdit ? 'Saved · v' + version : 'View only · v' + version)
})()

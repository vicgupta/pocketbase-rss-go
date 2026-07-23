import PocketBase from "https://cdn.jsdelivr.net/npm/pocketbase@0.25.2/+esm"

const pb = new PocketBase(location.origin)
pb.autoCancellation(false)

const $ = (id) => document.getElementById(id)

const authView = $("authView")
const readerView = $("readerView")
const userBar = $("userBar")
const authError = $("authError")
const feedList = $("feedList")
const itemList = $("itemList")
const itemsTitle = $("itemsTitle")
const itemsCount = $("itemsCount")
const feedMsg = $("feedMsg")

let feeds = []
let activeFeedId = ""
let filterMode = "unread"

function showMsg(el, text, kind) {
  el.textContent = text || ""
  el.classList.remove("ok", "err")
  if (kind) el.classList.add(kind)
}

function fmtDate(s) {
  if (!s) return ""
  const d = new Date(s)
  if (isNaN(d)) return s
  return d.toLocaleString(undefined, {
    month: "short", day: "numeric", hour: "2-digit", minute: "2-digit",
  })
}

function escapeHtml(s) {
  return String(s ?? "")
    .replace(/&/g, "&amp;").replace(/</g, "&lt;")
    .replace(/>/g, "&gt;").replace(/"/g, "&quot;")
}
function escapeAttr(s) {
  return escapeHtml(s).replace(/'/g, "&#39;")
}

function setAuthed(on) {
  authView.classList.toggle("hidden", on)
  readerView.classList.toggle("hidden", !on)
  userBar.classList.toggle("hidden", !on)
  if (on) {
    userBar.innerHTML = `
      <span>${escapeHtml(pb.authStore.record?.email || "user")}</span>
      <button type="button" class="ghost small" id="logoutBtn">Log out</button>`
    $("logoutBtn").onclick = async () => {
      await teardownRealtime()
      pb.authStore.clear()
      setAuthed(false)
    }
  }
}

$("authForm").onsubmit = async (e) => {
  e.preventDefault()
  authError.textContent = ""
  try {
    await pb.collection("users").authWithPassword($("email").value.trim(), $("password").value)
    await bootReader()
  } catch (err) {
    authError.textContent = err?.message || "Login failed"
  }
}

$("signupBtn").onclick = async () => {
  authError.textContent = ""
  const email = $("email").value.trim()
  const password = $("password").value
  try {
    await pb.collection("users").create({ email, password, passwordConfirm: password })
    await pb.collection("users").authWithPassword(email, password)
    await bootReader()
  } catch (err) {
    authError.textContent = err?.message || "Sign up failed"
  }
}

async function loadFeeds() {
  feeds = await pb.collection("feeds").getFullList({ sort: "title" })
  renderFeeds()
}

function renderFeeds() {
  const bits = [
    `<button type="button" class="feed-item ${!activeFeedId ? "active" : ""}" data-id="">
      <span class="body">All feeds<span class="meta">${feeds.length} subscribed</span></span>
    </button>`,
  ]
  for (const f of feeds) {
    bits.push(`
      <div class="feed-item ${activeFeedId === f.id ? "active" : ""}" data-id="${f.id}">
        <button type="button" class="body" data-select="${f.id}" style="all:unset;cursor:pointer;display:block;width:100%">
          ${escapeHtml(f.title || f.url)}
          <span class="meta">${f.last_error ? "⚠ " + escapeHtml(f.last_error) : escapeHtml(f.url)}</span>
        </button>
        <button type="button" class="ghost small del" data-del="${f.id}" title="Remove">✕</button>
      </div>`)
  }
  feedList.innerHTML = bits.join("")
  feedList.querySelectorAll("[data-id='']").forEach((btn) => {
    btn.onclick = () => { activeFeedId = ""; renderFeeds(); loadItems() }
  })
  feedList.querySelectorAll("[data-select]").forEach((btn) => {
    btn.onclick = () => { activeFeedId = btn.dataset.select; renderFeeds(); loadItems() }
  })
  feedList.querySelectorAll("[data-del]").forEach((btn) => {
    btn.onclick = async (ev) => {
      ev.stopPropagation()
      if (!confirm("Remove this feed?")) return
      try {
        await pb.send(`/api/rss/feeds/${btn.dataset.del}`, { method: "DELETE" })
        if (activeFeedId === btn.dataset.del) activeFeedId = ""
        await loadFeeds()
        await loadItems()
      } catch (err) {
        showMsg(feedMsg, err?.message || "Delete failed", "err")
      }
    }
  })
}

function itemFilter() {
  const parts = []
  if (filterMode === "unread") parts.push("is_read = false")
  if (activeFeedId) parts.push(`feed = "${activeFeedId}"`)
  return parts.join(" && ")
}

async function loadItems() {
  itemsTitle.textContent = filterMode === "unread" ? "Unread" : "All items"
  if (activeFeedId) {
    const f = feeds.find((x) => x.id === activeFeedId)
    if (f) itemsTitle.textContent += ` · ${f.title}`
  }
  const filter = itemFilter()
  const rows = await pb.collection("items").getList(1, 80, {
    filter: filter || undefined,
    sort: "-published,-created",
    expand: "feed",
  })
  itemsCount.textContent = `${rows.items.length}${rows.totalItems > rows.items.length ? "+" : ""} items`
  renderItems(rows.items)
}

function renderItems(items) {
  if (!items.length) {
    itemList.innerHTML = `<p class="empty">No articles yet. Add a feed or hit Refresh.</p>`
    return
  }
  itemList.innerHTML = items.map((it) => {
    const feedName = it.expand?.feed?.title || ""
    return `
      <article class="card ${it.is_read ? "read" : ""}">
        <h3><a href="${escapeAttr(it.link)}" target="_blank" rel="noopener">${escapeHtml(it.title)}</a></h3>
        ${it.summary ? `<p class="summary">${escapeHtml(it.summary)}</p>` : ""}
        <div class="foot">
          <span>${escapeHtml(feedName)} · ${fmtDate(it.published || it.created)}</span>
          <button type="button" class="ghost small toggle-read" data-id="${it.id}" data-read="${it.is_read}">
            ${it.is_read ? "Mark unread" : "Mark read"}
          </button>
        </div>
      </article>`
  }).join("")

  itemList.querySelectorAll(".toggle-read").forEach((btn) => {
    btn.onclick = async () => {
      const next = btn.dataset.read !== "true"
      await pb.collection("items").update(btn.dataset.id, { is_read: next })
      await loadItems()
    }
  })
}

$("addFeedForm").onsubmit = async (e) => {
  e.preventDefault()
  const url = $("feedUrl").value.trim()
  showMsg(feedMsg, "Fetching feed…")
  try {
    const res = await pb.send("/api/rss/subscribe", { method: "POST", body: { url } })
    $("feedUrl").value = ""
    const n = res?.result?.created ?? 0
    showMsg(feedMsg, `Added “${res?.feed?.title || url}” (${n} items)`, "ok")
    await loadFeeds()
    await loadItems()
  } catch (err) {
    showMsg(feedMsg, err?.message || "Could not add feed", "err")
  }
}

$("refreshBtn").onclick = async () => {
  showMsg(feedMsg, "Refreshing…")
  $("refreshBtn").disabled = true
  try {
    const body = activeFeedId ? { feedId: activeFeedId } : {}
    const res = await pb.send("/api/rss/refresh", { method: "POST", body })
    const n = (res.results || []).reduce((a, r) => a + (r.created || 0), 0)
    const fails = (res.results || []).filter((r) => !r.ok).length
    showMsg(feedMsg, `Done — ${n} new${fails ? `, ${fails} error(s)` : ""}`, fails ? "err" : "ok")
    await loadFeeds()
    await loadItems()
  } catch (err) {
    showMsg(feedMsg, err?.message || "Refresh failed", "err")
  } finally {
    $("refreshBtn").disabled = false
  }
}

function setFilter(mode) {
  filterMode = mode
  $("filterUnread").classList.toggle("active", mode === "unread")
  $("filterAll").classList.toggle("active", mode === "all")
  loadItems()
}
$("filterUnread").onclick = () => setFilter("unread")
$("filterAll").onclick = () => setFilter("all")

async function setupRealtime() {
  await teardownRealtime()
  await pb.collection("items").subscribe("*", () => loadItems())
}
async function teardownRealtime() {
  try { await pb.collection("items").unsubscribe() } catch (_) {}
}

async function bootReader() {
  setAuthed(true)
  await loadFeeds()
  await loadItems()
  await setupRealtime()
}

if (pb.authStore.isValid) {
  bootReader().catch(() => { pb.authStore.clear(); setAuthed(false) })
} else {
  setAuthed(false)
}

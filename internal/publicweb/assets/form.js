// Pengisi formulir publik. Tanpa pustaka supaya ringan di HP.
// Bagian logika (flow, match, empty) adalah kembaran internal/forms/logic.go;
// keduanya diuji dengan kasus yang sama di internal/forms/logic_js_test.go.
(function (root) {
  "use strict";

  const LAYOUT = ["heading", "description", "divider", "image", "info"];
  const MULTI = ["checkbox", "multi_select"];
  const GRID = ["choice_grid", "checkbox_grid"];

  function empty(v) {
    if (v === undefined || v === null || v === false) return true;
    if (typeof v === "string") return v.trim() === "";
    if (Array.isArray(v)) return v.length === 0;
    if (typeof v === "object") return Object.values(v).every(empty);
    return false;
  }
  const str = (v) => (typeof v === "string" ? v.trim() : typeof v === "number" || typeof v === "boolean" ? String(v) : "");
  function list(v) {
    if (Array.isArray(v)) return v.map(str).filter(Boolean);
    return str(v) ? [str(v)] : [];
  }
  const same = (a, b) => a.toLowerCase() === b.toLowerCase();
  const numeric = (s) => s !== "" && !isNaN(Number(s));

  function test(t, v) {
    const l = list(v);
    const want = str(t.value);
    const has = (s) => l.some((x) => same(x, s));
    switch (t.op) {
      case "is_empty":
        return empty(v);
      case "is_not_empty":
        return !empty(v);
      case "equals":
        return l.length === 1 && has(want);
      case "not_equals":
        return !(l.length === 1 && has(want));
      case "contains":
      case "not_contains": {
        const found = has(want) || (typeof v === "string" && str(v).toLowerCase().includes(want.toLowerCase()));
        return found === (t.op === "contains");
      }
      case "greater_than":
      case "less_than": {
        if (l.length !== 1) return false;
        const [a, b] = numeric(l[0]) && numeric(want) ? [Number(l[0]), Number(want)] : [l[0], want];
        return t.op === "greater_than" ? a > b : a < b;
      }
      case "in_list":
      case "not_in_list":
        return list(t.value).some(has) === (t.op === "in_list");
    }
    return false;
  }
  function match(c, answers) {
    if (!c.tests || !c.tests.length) return false;
    return c.any ? c.tests.some((t) => test(t, answers[t.field])) : c.tests.every((t) => test(t, answers[t.field]));
  }
  function flow(def, answers) {
    const rules = def.logic || [];
    const seen = {};
    const out = { sections: [], visible: {} };
    const hidden = (target) => {
      let hasShow = false;
      let show = false;
      for (const r of rules) {
        if (r.target !== target) continue;
        if (r.action === "show") {
          hasShow = true;
          show = show || match(r.when, seen);
        } else if ((r.action === "hide" || r.action === "skip") && match(r.when, seen)) return true;
      }
      return hasShow && !show;
    };
    for (let i = 0; i < def.sections.length; ) {
      const s = def.sections[i];
      let next = i + 1;
      if (!hidden(s.id)) {
        out.sections.push(s.id);
        for (const f of s.fields) {
          if (hidden(f.id)) continue;
          out.visible[f.id] = true;
          if (f.id in answers) seen[f.id] = answers[f.id];
        }
        for (const r of rules) {
          if (r.from !== s.id || !match(r.when, seen)) continue;
          if (r.action === "end") return out;
          const j = def.sections.findIndex((x) => x.id === r.target);
          if (j > i) next = j;
          break;
        }
      }
      i = next;
    }
    return out;
  }

  // Pemeriksaan cepat di HP pengisi; server memeriksa ulang semuanya.
  function problem(f, v, kept) {
    if (LAYOUT.includes(f.type) || f.type === "hidden") return "";
    if (empty(v)) {
      if (!f.required || kept) return "";
      return f.type === "consent" ? "Persetujuan ini wajib dicentang." : "Wajib diisi.";
    }
    const own = (m) => f.message || m;
    if (typeof v === "string" && ["short_text", "long_text", "email", "phone", "whatsapp", "url"].includes(f.type)) {
      const n = Array.from(v.trim()).length;
      if (f.max_length && n > f.max_length) return own(`Maksimal ${f.max_length} huruf.`);
      if (n < (f.min_length || 0)) return own(`Minimal ${f.min_length} huruf.`);
      if (f.type === "email" && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v.trim())) return own("Alamat email tidak valid.");
      if (["phone", "whatsapp"].includes(f.type)) {
        const d = v.replace(/\D/g, "");
        if (d.length < 9 || d.length > 16) return own("Nomor tidak valid. Contoh: 0812 3456 7890.");
      }
    }
    if (f.type === "number") {
      const n = Number(String(v).replace(",", "."));
      if (isNaN(n)) return own("Isi dengan angka.");
      if (f.min != null && n < f.min) return own(`Minimal ${f.min}.`);
      if (f.max != null && n > f.max) return own(`Maksimal ${f.max}.`);
    }
    if (MULTI.includes(f.type)) {
      if (v.length < (f.min_select || 0)) return own(`Pilih minimal ${f.min_select}.`);
      if (f.max_select && v.length > f.max_select) return own(`Pilih maksimal ${f.max_select}.`);
    }
    if (GRID.includes(f.type) && f.required && f.rows.some((r) => empty(v[r.id]))) return own("Setiap baris wajib dijawab.");
    if (["date", "datetime"].includes(f.type)) {
      const day = v.slice(0, 10);
      if (f.min_date && day < f.min_date) return own(`Paling awal ${f.min_date}.`);
      if (f.max_date && day > f.max_date) return own(`Paling akhir ${f.max_date}.`);
    }
    return "";
  }

  if (typeof module !== "undefined" && module.exports) {
    module.exports = { flow, match, empty, problem };
    return;
  }

  // ---- Tampilan ----

  const data = JSON.parse(document.getElementById("form-data").textContent);
  const def = data.definition;
  const app = document.getElementById("form");
  const base = location.pathname.replace(/\/$/, "");
  const doneKey = "formulir-terisi:" + base;
  const answers = {};
  const errors = {};
  const nodes = {}; // id isian → { box, error }
  let at = 0;
  let busy = false;
  let uploading = 0;

  function h(tag, attrs, ...kids) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === undefined || v === null || v === false) continue;
      if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else if (k === "value" || k === "checked") el[k] = v;
      else el.setAttribute(k, v === true ? "" : v);
    }
    for (const kid of kids.flat()) if (kid !== null && kid !== undefined && kid !== false) el.append(kid);
    return el;
  }

  const all = def.sections.flatMap((s) => s.fields);
  for (const f of all) {
    if (LAYOUT.includes(f.type)) continue;
    const v = f.id in data.values ? data.values[f.id] : f.default;
    if (!empty(v)) answers[f.id] = v;
  }
  // Isian tersembunyi boleh diisi dari alamat, mis. ?kota=Bandung.
  const query = new URLSearchParams(location.search);
  for (const f of all) if (f.type === "hidden" && query.get(f.id)) answers[f.id] = query.get(f.id).slice(0, 500);

  function set(f, v) {
    if (empty(v)) delete answers[f.id];
    else answers[f.id] = v;
    if (errors[f.id]) {
      errors[f.id] = problem(f, answers[f.id], data.masked[f.id]);
      showError(f.id);
    }
    refresh();
  }

  // refresh menyesuaikan yang tampil tanpa membuat ulang isian, supaya kursor
  // dan papan ketik HP tidak terganggu.
  function refresh() {
    const fl = flow(def, answers);
    for (const [id, n] of Object.entries(nodes)) n.box.hidden = !fl.visible[id];
    const bar = document.getElementById("progress");
    if (bar) {
      const part = Math.round(((at + 1) / fl.sections.length) * 100);
      bar.firstChild.style.width = part + "%";
      bar.setAttribute("aria-valuenow", String(part));
    }
    const next = document.getElementById("next");
    if (next && !busy) next.textContent = at >= fl.sections.length - 1 ? (data.editing ? "Simpan perubahan" : "Kirim") : "Lanjut";
  }

  function showError(id) {
    const n = nodes[id];
    if (!n) return;
    n.error.textContent = errors[id] || "";
    n.error.hidden = !errors[id];
    n.box.classList.toggle("bad", !!errors[id]);
    for (const el of n.box.querySelectorAll("input,select,textarea")) el.setAttribute("aria-invalid", errors[id] ? "true" : "false");
  }

  const INPUT = { short_text: "text", number: "text", email: "email", phone: "tel", whatsapp: "tel", url: "url", date: "date", time: "time", datetime: "datetime-local" };
  const AUTO = { email: "email", phone: "tel", whatsapp: "tel", url: "url" };

  function choices(f, multi) {
    const cur = answers[f.id];
    const inputs = [];
    const items = f.options.map((o) => {
      const input = h("input", {
        type: multi ? "checkbox" : "radio",
        name: f.id,
        value: o.id,
        checked: multi ? (cur || []).includes(o.id) : cur === o.id,
        onchange: () => {
          if (!multi) return set(f, o.id);
          set(f, inputs.filter((i) => i.checked).map((i) => i.value));
        },
      });
      inputs.push(input);
      return h("label", { class: "opt" }, input, h("span", {}, o.label));
    });
    if (!multi && !f.required) {
      items.push(
        h("button", {
          type: "button",
          class: "clear",
          onclick: () => {
            inputs.forEach((i) => (i.checked = false));
            set(f, null);
          },
        }, "Hapus pilihan"),
      );
    }
    return h("div", { class: "opts" }, items);
  }

  function grid(f) {
    const multi = f.type === "checkbox_grid";
    const cur = Object.assign({}, answers[f.id]);
    const rows = f.rows.map((r) =>
      h("fieldset", { class: "row" }, h("legend", {}, r.label), h("div", { class: "cells" },
        f.options.map((o) => {
          const on = multi ? (cur[r.id] || []).includes(o.id) : cur[r.id] === o.id;
          return h("label", { class: "cell" }, h("input", {
            type: multi ? "checkbox" : "radio", name: f.id + ":" + r.id, value: o.id, checked: on,
            onchange: (e) => {
              if (multi) {
                const now = (cur[r.id] || []).filter((x) => x !== o.id);
                cur[r.id] = e.target.checked ? now.concat(o.id) : now;
              } else cur[r.id] = o.id;
              set(f, Object.assign({}, cur));
            },
          }), h("span", {}, o.label));
        }))));
    return h("div", { class: "grid" }, rows);
  }

  function points(f) {
    const star = f.type === "rating";
    const box = h("div", { class: star ? "stars" : "scale" });
    const inputs = [];
    const paint = () => inputs.forEach((i) => i.parentNode.classList.toggle("on", star ? answers[f.id] >= Number(i.value) : answers[f.id] === Number(i.value)));
    for (let n = f.min; n <= f.max; n++) {
      const input = h("input", { type: "radio", name: f.id, value: String(n), checked: answers[f.id] === n, onchange: () => { set(f, n); paint(); } });
      inputs.push(input);
      box.append(h("label", {}, input, h("span", { "aria-hidden": star ? "true" : null }, star ? "★" : String(n)), star && h("span", { class: "sr" }, n + " dari " + f.max)));
    }
    paint();
    return h("div", {}, box, (f.min_label || f.max_label) && h("div", { class: "ends" }, h("span", {}, f.min_label || ""), h("span", {}, f.max_label || "")));
  }

  function file(f, id) {
    const types = f.file_types && f.file_types.length ? f.file_types : ["jpg", "png", "pdf"];
    const status = h("p", { class: "hint", role: "status" }, data.files[f.id] ? "Terlampir: " + data.files[f.id] : `${types.join(", ").toUpperCase()}, maksimal ${f.max_file_mb} MB.`);
    const input = h("input", {
      id, type: "file", accept: types.map((t) => ({ jpg: "image/jpeg", png: "image/png", pdf: "application/pdf" })[t]).join(","),
      onchange: async () => {
        const picked = input.files[0];
        if (!picked) return;
        const fail = (m) => {
          errors[f.id] = m;
          showError(f.id);
          input.value = "";
        };
        if (picked.size > f.max_file_mb * 1048576) return fail(`File terlalu besar (maksimal ${f.max_file_mb} MB).`);
        const body = new FormData();
        body.set("field", f.id);
        body.set("file", picked, picked.name);
        status.textContent = "Mengunggah…";
        uploading++;
        try {
          const r = await fetch(base + "/upload", { method: "POST", body });
          const out = await r.json();
          if (!r.ok) throw out.error;
          errors[f.id] = "";
          showError(f.id);
          data.files[f.id] = out.name; // tetap tampil kalau bagian ini dibuka lagi
          set(f, out.id);
          status.textContent = "Terlampir: " + out.name;
          formError("");
        } catch (e) {
          // File yang sudah terunggah sebelumnya masih terlampir.
          status.textContent = data.files[f.id] ? "Terlampir: " + data.files[f.id] : "Belum ada file.";
          fail(typeof e === "string" ? e : "Gagal mengunggah. Cek koneksi internet lalu coba lagi.");
        } finally {
          uploading--;
        }
      },
    });
    return h("div", {}, input, status);
  }

  function control(f, id, desc) {
    const cur = answers[f.id];
    const common = { id, "aria-describedby": desc, "aria-required": f.required ? "true" : null, placeholder: f.placeholder };
    if (f.type === "long_text") return h("textarea", Object.assign({ rows: 4, value: cur || "", oninput: (e) => set(f, e.target.value) }, common));
    if (f.type === "dropdown") {
      const el = h("select", Object.assign({ onchange: (e) => set(f, e.target.value) }, common), h("option", { value: "" }, f.placeholder || "Pilih"), f.options.map((o) => h("option", { value: o.id }, o.label)));
      el.value = cur || "";
      return el;
    }
    if (f.type === "multiple_choice") return choices(f, false);
    if (MULTI.includes(f.type)) return choices(f, true);
    if (GRID.includes(f.type)) return grid(f);
    if (f.type === "scale" || f.type === "rating") return points(f);
    if (f.type === "file") return file(f, id);
    const kept = data.masked[f.id];
    return h("div", {}, h("input", Object.assign({
      type: INPUT[f.type] || "text", inputmode: f.type === "number" ? "decimal" : null, autocomplete: AUTO[f.type],
      min: f.min_date ? f.min_date + (f.type === "datetime" ? "T00:00" : "") : null, max: f.max_date ? f.max_date + (f.type === "datetime" ? "T23:59" : "") : null,
      value: cur === undefined ? "" : String(cur), oninput: (e) => set(f, e.target.value),
    }, common)), kept && h("p", { class: "hint" }, `Tersimpan: ${kept}. Kosongkan kalau sudah benar.`));
  }

  function field(f) {
    if (f.type === "hidden") return null;
    let box;
    const error = h("p", { class: "error", id: "e-" + f.id, hidden: true });
    if (f.type === "divider") box = h("hr");
    else if (f.type === "heading") box = h("div", { class: "field" }, h("h3", {}, f.label), f.description && h("p", { class: "desc" }, f.description));
    else if (f.type === "description" || f.type === "info") box = h("div", { class: "field" + (f.type === "info" ? " info" : "") }, f.label && h("p", {}, f.label), f.description && h("p", { class: "desc" }, f.description));
    else if (f.type === "image") box = h("figure", { class: "field" }, h("img", { src: f.image_url, alt: f.label || "", loading: "lazy" }), f.description && h("figcaption", { class: "desc" }, f.description));
    else {
      const id = "i-" + f.id;
      const desc = f.description ? "d-" + f.id : null;
      const ids = [desc, error.id].filter(Boolean).join(" ");
      const star = f.required && h("span", { class: "req", title: "Wajib diisi" }, " *");
      const note = f.description && h("p", { class: "desc", id: desc }, f.description);
      const group = ["multiple_choice", "scale", "rating"].concat(MULTI, GRID).includes(f.type);
      if (f.type === "consent") {
        box = h("div", { class: "field" }, h("label", { class: "opt" }, h("input", { id, type: "checkbox", checked: answers[f.id] === true, "aria-describedby": ids, onchange: (e) => set(f, e.target.checked) }), h("span", {}, f.label, star)), note, error);
      } else if (group) {
        box = h("fieldset", { class: "field", "aria-describedby": ids }, h("legend", {}, f.label, star), note, control(f, id, ids), error);
      } else {
        box = h("div", { class: "field" }, h("label", { class: "label", for: id }, f.label, star), note, control(f, id, ids), error);
      }
    }
    nodes[f.id] = { box, error };
    return box;
  }

  function render(focus) {
    const fl = flow(def, answers);
    at = Math.min(at, fl.sections.length - 1);
    const index = def.sections.findIndex((s) => s.id === fl.sections[at]);
    const s = def.sections[index];
    for (const k of Object.keys(nodes)) delete nodes[k];
    const many = def.sections.length > 1;
    const title = s.title && h("h2", { tabindex: "-1" }, many && def.show_section_number ? `${at + 1}. ${s.title}` : s.title);
    const form = h("form", { novalidate: true, onsubmit: submit },
      many && def.show_progress && h("div", { id: "progress", class: "progress", role: "progressbar", "aria-label": "Kemajuan", "aria-valuemin": "0", "aria-valuemax": "100" }, h("div")),
      title, s.description && h("p", { class: "desc" }, s.description),
      s.fields.map(field),
      h("label", { class: "trap", "aria-hidden": "true" }, "Jangan diisi", h("input", { id: "website_url", tabindex: "-1", autocomplete: "off" })),
      h("p", { class: "error", id: "form-error", role: "alert", hidden: true }),
      h("div", { class: "nav" },
        at > 0 && h("button", { type: "button", class: "back", onclick: () => { at--; render(true); } }, "Kembali"),
        h("button", { type: "submit", class: "primary", id: "next" }, "Lanjut")));
    app.replaceChildren(form);
    for (const id of Object.keys(errors)) showError(id);
    refresh();
    if (focus) {
      window.scrollTo(0, 0);
      const target = title || form.querySelector("input,select,textarea");
      if (target) target.focus({ preventScroll: true });
    }
  }

  function focusFirst(ids) {
    const n = ids.map((id) => nodes[id]).find(Boolean);
    if (!n) return;
    n.box.scrollIntoView({ block: "center" });
    const el = n.box.querySelector("input,select,textarea");
    if (el) el.focus({ preventScroll: true });
  }

  function formError(m) {
    const el = document.getElementById("form-error");
    el.textContent = m;
    el.hidden = !m;
  }

  async function submit(e) {
    e.preventDefault();
    if (busy) return;
    formError("");
    const fl = flow(def, answers);
    const s = def.sections.find((x) => x.id === fl.sections[at]);
    const bad = [];
    for (const f of s.fields) {
      if (!fl.visible[f.id]) continue;
      errors[f.id] = problem(f, answers[f.id], data.masked[f.id]);
      showError(f.id);
      if (errors[f.id]) bad.push(f.id);
    }
    if (bad.length) return focusFirst(bad);
    if (at < fl.sections.length - 1) {
      at++;
      return render(true);
    }
    if (data.preview) return formError("Ini hanya pratinjau; jawaban tidak dikirim.");
    // Tanpa ini, file yang belum selesai diunggah hilang tanpa pemberitahuan.
    if (uploading) return formError("File masih diunggah. Tunggu sampai selesai, lalu kirim lagi.");
    busy = true;
    const button = document.getElementById("next");
    button.disabled = true;
    button.textContent = "Mengirim…";
    try {
      const r = await fetch(base, {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ answers, key: data.key, stamp: data.stamp, website_url: document.getElementById("website_url").value, channel: query.get("utm_source") || query.get("src") || "" }),
      });
      const out = await r.json().catch(() => ({}));
      if (r.ok) return finish(out);
      if (out.fields) {
        Object.assign(errors, out.fields);
        const first = fl.sections.findIndex((id) => def.sections.find((x) => x.id === id).fields.some((f) => out.fields[f.id]));
        if (first >= 0 && first !== at) {
          at = first;
          render(false);
        }
        for (const id of Object.keys(out.fields)) showError(id);
        focusFirst(Object.keys(out.fields));
        return formError("Ada jawaban yang perlu diperbaiki.");
      }
      formError(out.error || "Gagal mengirim. Coba lagi.");
    } catch {
      formError("Tidak ada koneksi. Jawaban Anda masih ada di halaman ini; coba kirim lagi.");
    } finally {
      busy = false;
      const b = document.getElementById("next");
      if (b) {
        b.disabled = false;
        refresh();
      }
    }
  }

  function finish(out) {
    try {
      if (data.once) localStorage.setItem(doneKey, "1");
    } catch { /* penyimpanan browser dimatikan */ }
    if (out.redirect_url) return location.assign(out.redirect_url);
    const head = document.getElementById("head");
    if (head) head.hidden = true;
    const h2 = h("h2", { tabindex: "-1" }, data.editing ? "Tersimpan" : "Terkirim");
    app.replaceChildren(h("div", { class: "done" }, h2, h("p", {}, out.message),
      out.edit_token && h("p", { class: "desc" }, h("a", { href: location.pathname.split("/").slice(0, 3).join("/") + "/" + out.edit_token }, "Ubah jawaban"), ". Simpan link ini; hanya Anda yang memilikinya.")));
    h2.focus();
    window.scrollTo(0, 0);
  }

  let done = false;
  try {
    done = data.once && localStorage.getItem(doneKey) === "1";
  } catch { /* sama seperti di atas */ }
  if (done) app.replaceChildren(h("div", { class: "done" }, h("h2", {}, "Sudah diisi"), h("p", {}, "Formulir ini sudah pernah diisi dari perangkat ini. Terima kasih.")));
  else render(false);
  // Mesin pratinjau link tidak menjalankan skrip, jadi ini menandai orang.
  if (!data.preview) fetch(base + "/seen", { method: "POST" }).catch(() => {});
})(this);

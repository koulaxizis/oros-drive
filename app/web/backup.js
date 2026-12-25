// orOS Drive settings page: Back up to a disk (BACKUP-1). Plain JS, no
// build; every value from the app goes in through textContent.
"use strict";

Object.assign(T.en, {
  bkTitle: "Back up to a disk",
  bkText: "Dated copies of folders of this computer on a disk you plug in: daily, or each time the disk is plugged in. Each copy holds only what changed; files that did not change take no extra space where the disk allows (NTFS, ext4, APFS). The newest copies stay; your folders are never changed. The copies are plain folders, readable on any computer.",
  bkNew: "Set up a backup", bkDest: "Folder on the backup disk", bkDestNote: "Plug the disk in first. orOS Drive marks it, so it never writes to another disk by mistake.",
  bkFolders: "Folders to back up", bkAddFolder: "Add another folder…", bkWhen: "When", bkDaily: "Once a day, while the disk is plugged in", bkPlugged: "Each time the disk is plugged in",
  bkKeep: "Copies to keep", bkNone: "No backups yet.", bkNoFolders: "Choose at least one folder.",
  bkNow: "Back up now", bkStop: "Stop", bkCopies: "Copies", bkChange: "Change", bkRemove: "Remove",
  bkRemoveAsk: "Remove this backup setting? The copies on the disk stay.",
  bkRunning: "Backing up {f}: {n} files, {s}…", bkAway: "The disk is not plugged in.", bkHere: "The disk is plugged in.",
  bkLast: "Last copy {t}.", bkNever: "No copy yet.", bkResult: "{n} files, {s} written.", bkLinked: "{l} unchanged files take no extra space.",
  bkRemoved: "{n} older copies were removed (keeping {k}).", bkSkipped: "{n} files could not be read and were left out",
  bkDaySum: "Once a day · keeps {k}", bkPlugSum: "When plugged in · keeps {k}",
  "backup-not-here": "The disk was not plugged in, so nothing was written.",
  "backup-no-room": "The disk is full (at least 512 MB stay free). This copy was not kept; the older copies are there.",
  "backup-stopped": "Stopped. Nothing of this copy was kept; the older copies are there.",
  "backup-busy": "A backup is running. Wait until it finishes.",
  "backup-same-disk": "This disk already has a backup setting. Change that one instead.",
  "backup-no-snapshot": "This copy is not on the disk any more.",
  bkCopiesNone: "No complete copies on the disk yet.", bkCopyLine: "{t} · {n} files · {s}",
  bkOpen: "Open", bkRestoreFolder: "Restore “{f}”", bkFind: "Find a file in this copy", bkRestore: "Restore",
  bkRestoreAsk: "Copy “{f}” from this backup next to the original folder? Nothing is overwritten.",
  bkRestored: "Restored to {p}", bkMore: "{n} more: type more of the name.", bkSaved: "Saved.",
  bkCache: "Skip cache folders", bkCacheNote: "Leaves out folders named cache, .cache, node_modules, __pycache__ and .tmp. The programs that made them rebuild them.",
  bkChecking: "Checking the copies: {n} of {m}…", bkChecked: "Checked ✓ All {n} copies match the originals.",
  bkBad: "{n} copies did not match when read back from the disk; they are copied again next time. Check the disk if this keeps happening",
  bkCaches: "{n} cache folders were left out."
});
Object.assign(T.el, {
  bkTitle: "Αντίγραφο σε δίσκο",
  bkText: "Αντίγραφα με ημερομηνία από φακέλους αυτού του υπολογιστή σε έναν δίσκο που συνδέεις: μία φορά τη μέρα ή κάθε φορά που συνδέεται ο δίσκος. Κάθε αντίγραφο γράφει μόνο ό,τι άλλαξε· τα αρχεία που δεν άλλαξαν δεν πιάνουν επιπλέον χώρο όπου το επιτρέπει ο δίσκος (NTFS, ext4, APFS). Μένουν τα νεότερα αντίγραφα· οι φάκελοί σου δεν αλλάζουν ποτέ. Τα αντίγραφα είναι απλοί φάκελοι, που διαβάζονται σε κάθε υπολογιστή.",
  bkNew: "Ρύθμιση αντιγράφου", bkDest: "Φάκελος στον δίσκο αντιγράφων", bkDestNote: "Σύνδεσε πρώτα τον δίσκο. Το orOS Drive τον σημαδεύει, ώστε να μη γράψει ποτέ κατά λάθος σε άλλον δίσκο.",
  bkFolders: "Φάκελοι για αντίγραφο", bkAddFolder: "Πρόσθεσε άλλον φάκελο…", bkWhen: "Πότε", bkDaily: "Μία φορά τη μέρα, όσο ο δίσκος είναι συνδεδεμένος", bkPlugged: "Κάθε φορά που συνδέεται ο δίσκος",
  bkKeep: "Πόσα αντίγραφα μένουν", bkNone: "Δεν υπάρχουν ακόμα αντίγραφα.", bkNoFolders: "Διάλεξε τουλάχιστον έναν φάκελο.",
  bkNow: "Αντίγραφο τώρα", bkStop: "Διακοπή", bkCopies: "Αντίγραφα", bkChange: "Αλλαγή", bkRemove: "Αφαίρεση",
  bkRemoveAsk: "Να αφαιρεθεί αυτή η ρύθμιση; Τα αντίγραφα στον δίσκο μένουν.",
  bkRunning: "Αντίγραφο του {f}: {n} αρχεία, {s}…", bkAway: "Ο δίσκος δεν είναι συνδεδεμένος.", bkHere: "Ο δίσκος είναι συνδεδεμένος.",
  bkLast: "Τελευταίο αντίγραφο {t}.", bkNever: "Κανένα αντίγραφο ακόμα.", bkResult: "{n} αρχεία, γράφτηκαν {s}.", bkLinked: "{l} αρχεία που δεν άλλαξαν δεν πιάνουν επιπλέον χώρο.",
  bkRemoved: "Αφαιρέθηκαν {n} παλαιότερα αντίγραφα (μένουν {k}).", bkSkipped: "{n} αρχεία δεν διαβάστηκαν και έμειναν έξω",
  bkDaySum: "Μία φορά τη μέρα · μένουν {k}", bkPlugSum: "Με τη σύνδεση · μένουν {k}",
  "backup-not-here": "Ο δίσκος δεν ήταν συνδεδεμένος, οπότε δεν γράφτηκε τίποτα.",
  "backup-no-room": "Ο δίσκος γέμισε (μένουν πάντα τουλάχιστον 512 MB ελεύθερα). Αυτό το αντίγραφο δεν κρατήθηκε· τα παλαιότερα είναι εκεί.",
  "backup-stopped": "Διακόπηκε. Δεν κρατήθηκε τίποτα από αυτό το αντίγραφο· τα παλαιότερα είναι εκεί.",
  "backup-busy": "Τρέχει ένα αντίγραφο. Περίμενε να τελειώσει.",
  "backup-same-disk": "Αυτός ο δίσκος έχει ήδη ρύθμιση αντιγράφου. Άλλαξε εκείνη.",
  "backup-no-snapshot": "Αυτό το αντίγραφο δεν υπάρχει πια στον δίσκο.",
  bkCopiesNone: "Δεν υπάρχουν ακόμα ολοκληρωμένα αντίγραφα στον δίσκο.", bkCopyLine: "{t} · {n} αρχεία · {s}",
  bkOpen: "Άνοιγμα", bkRestoreFolder: "Επαναφορά «{f}»", bkFind: "Βρες ένα αρχείο σε αυτό το αντίγραφο", bkRestore: "Επαναφορά",
  bkRestoreAsk: "Να αντιγραφεί το «{f}» από αυτό το αντίγραφο δίπλα στον αρχικό φάκελο; Δεν αντικαθίσταται τίποτα.",
  bkRestored: "Επαναφέρθηκε στο {p}", bkMore: "Άλλα {n}: γράψε περισσότερο από το όνομα.", bkSaved: "Αποθηκεύτηκε.",
  bkCache: "Παράλειψη φακέλων cache", bkCacheNote: "Αφήνει έξω φακέλους με όνομα cache, .cache, node_modules, __pycache__ και .tmp. Τους ξαναφτιάχνουν τα προγράμματα που τους έφτιαξαν.",
  bkChecking: "Έλεγχος αντιγράφων: {n} από {m}…", bkChecked: "Ελέγχθηκε ✓ Και τα {n} αντίγραφα ταιριάζουν με τα πρωτότυπα.",
  bkBad: "{n} αντίγραφα δεν ταίριαξαν όταν διαβάστηκαν ξανά από τον δίσκο· αντιγράφονται ξανά την επόμενη φορά. Έλεγξε τον δίσκο αν αυτό επαναλαμβάνεται",
  bkCaches: "{n} φάκελοι cache έμειναν έξω."
});

(function () {
  var editId = null, formFolders = [], bkKey = "", openCopies = {}, progEl = {};

  function bkErr(m) { return /^backup-[a-z-]+$/.test(m || "") && T.en[m] ? t(m) : (m || ""); }
  function sz(n) { var v = size(n || 0); return lang === "el" ? v.replace(".", ",") : v; }
  function btn(text, cls, fn) {
    var b = el("button", "btn small" + (cls ? " " + cls : ""), text);
    b.type = "button";
    b.onclick = fn;
    return b;
  }
  function stamp(snap) {
    var d = new Date(snap.when);
    return isNaN(d) ? snap.name : d.toLocaleString(lang === "el" ? "el-GR" : undefined);
  }

  function progressText(st) {
    var p = st.progress || {};
    if (p.checking) return t("bkChecking", { n: p.checked || 0, m: p.files || 0 });
    return t("bkRunning", { f: p.folder || "…", n: p.files || 0, s: sz(p.bytes) });
  }

  // The copies of one backup, with restore.
  function copies(b, box) {
    box.textContent = "";
    api("backups/list?id=" + encodeURIComponent(b.id)).then(function (list) {
      box.textContent = "";
      if (!list.length) { box.appendChild(el("p", "note", t("bkCopiesNone"))); return; }
      list.forEach(function (snap) {
        var d = el("details", "files");
        d.open = openCopies[b.id] === snap.name;
        var sum = el("summary", "", t("bkCopyLine", { t: stamp(snap), n: snap.files, s: sz(snap.bytes) }));
        d.appendChild(sum);
        d.ontoggle = function () { if (d.open) openCopies[b.id] = snap.name; };
        var row = el("div", "row wrap");
        row.appendChild(btn(t("bkOpen"), "", function () {
          api("backups/open", { id: b.id, snap: snap.name }).catch(function (e) { msg("bk-msg", bkErr(e.message), true); });
        }));
        (snap.folders || []).forEach(function (f) {
          row.appendChild(btn(t("bkRestoreFolder", { f: f.label }), "", function () {
            if (!confirm(t("bkRestoreAsk", { f: f.label }))) return;
            restore(b.id, snap.name, f.label, "");
          }));
        });
        d.appendChild(row);
        var find = el("input");
        find.type = "search";
        find.placeholder = t("bkFind");
        find.setAttribute("aria-label", t("bkFind"));
        var ul = el("ul", "events");
        var timer = null;
        find.oninput = function () {
          clearTimeout(timer);
          timer = setTimeout(function () {
            var q = find.value.trim();
            ul.textContent = "";
            if (!q) return;
            api("backups/files?id=" + encodeURIComponent(b.id) + "&snap=" + encodeURIComponent(snap.name) + "&q=" + encodeURIComponent(q)).then(function (r) {
              ul.textContent = "";
              r.files.forEach(function (f) {
                var li = el("li", "bk-file");
                li.appendChild(el("span", "", f.f + "/" + f.p + " · " + sz(f.s)));
                li.appendChild(btn(t("bkRestore"), "", function () { restore(b.id, snap.name, f.f, f.p); }));
                ul.appendChild(li);
              });
              if (r.total > r.files.length) ul.appendChild(el("li", "note", t("bkMore", { n: r.total - r.files.length })));
            }).catch(function (e) { msg("bk-msg", bkErr(e.message), true); });
          }, 250);
        };
        d.appendChild(find);
        d.appendChild(ul);
        box.appendChild(d);
      });
    }).catch(function (e) { box.appendChild(el("p", "note bad", bkErr(e.message))); });
  }

  function restore(id, snap, folder, path) {
    api("backups/restore", { id: id, snap: snap, folder: folder, path: path })
      .then(function (r) { msg("bk-msg", t("bkRestored", { p: r.to })); })
      .catch(function (e) { msg("bk-msg", bkErr(e.message), true); });
  }

  function renderBackups() {
    var list = state.settings.backups || [], states = state.backups || {};
    var key = lang + JSON.stringify(list) + JSON.stringify(Object.keys(states).map(function (id) {
      var s = states[id];
      return [id, s.here, s.running, s.result && s.result.snapshot];
    }));
    if (key !== bkKey) {
      bkKey = key;
      var ul = $("bk-list");
      ul.textContent = "";
      progEl = {};
      if (!list.length) ul.appendChild(el("li", "note", t("bkNone")));
      list.forEach(function (b) {
        var st = states[b.id] || {};
        var li = el("li", "folder");
        li.appendChild(el("div", "name", b.dest));
        li.appendChild(el("div", "path", (b.folders || []).join(" · ")));
        li.appendChild(el("div", "path", t(b.when === "plugged" ? "bkPlugSum" : "bkDaySum", { k: b.keep || 7 })));
        var line = el("div", "state " + (st.here ? "ok" : "warn"), st.here ? t("bkHere") : t("bkAway"));
        li.appendChild(line);
        var prog = el("div", "state");
        prog.hidden = !st.running;
        progEl[b.id] = prog;
        li.appendChild(prog);
        if (!st.running) {
          li.appendChild(el("div", "state", b.last ? t("bkLast", { t: when(new Date(b.last).toISOString()) }) : t("bkNever")));
          if (b.err) li.appendChild(el("div", "state bad", bkErr(b.err)));
          var r = st.result;
          if (r && r.snapshot === b.snap) {
            li.appendChild(el("div", "state", t("bkResult", { n: r.files, s: sz(r.copied) }) + (r.linked ? " " + t("bkLinked", { l: r.linked }) : "")));
            if (r.removed && r.removed.length) li.appendChild(el("div", "state", t("bkRemoved", { n: r.removed.length, k: b.keep || 7 })));
            if (r.skipped && r.skipped.length) li.appendChild(list2(t("bkSkipped", { n: r.skipped.length }), r.skipped));
            if (r.bad && r.bad.length) li.appendChild(list2(t("bkBad", { n: r.bad.length }), r.bad));
            else if (r.checked) li.appendChild(el("div", "state ok", t("bkChecked", { n: r.checked })));
            if (r.caches) li.appendChild(el("div", "state", t("bkCaches", { n: r.caches })));
          }
        }
        var row = el("div", "row wrap");
        if (st.running) {
          row.appendChild(btn(t("bkStop"), "danger", function () { api("backups/stop", { id: b.id }).then(refresh); }));
        } else {
          var now = btn(t("bkNow"), "primary", function () {
            now.disabled = true;
            api("backups/run", { id: b.id }).then(refresh).catch(function (e) { now.disabled = false; msg("bk-msg", bkErr(e.message), true); });
          });
          now.disabled = !st.here;
          row.appendChild(now);
        }
        var box = el("div");
        var cp = btn(t("bkCopies"), "", function () {
          if (openCopies[b.id] !== undefined) { delete openCopies[b.id]; box.textContent = ""; return; }
          openCopies[b.id] = "";
          copies(b, box);
        });
        cp.disabled = !st.here;
        row.appendChild(cp);
        row.appendChild(btn(t("bkChange"), "", function () { openForm(b); }));
        row.appendChild(btn(t("bkRemove"), "danger", function () {
          if (confirm(t("bkRemoveAsk"))) api("backups/remove", { id: b.id }).then(refresh);
        }));
        li.appendChild(row);
        li.appendChild(box);
        if (openCopies[b.id] !== undefined && st.here) copies(b, box);
        ul.appendChild(li);
      });
    }
    list.forEach(function (b) {
      var st = states[b.id] || {}, p = progEl[b.id];
      if (p && st.running) p.textContent = progressText(st);
    });
  }
  window.renderBackups = renderBackups;

  function list2(title, items) {
    var d = el("details", "files");
    d.appendChild(el("summary", "", title));
    var ul = el("ul");
    items.forEach(function (p) { ul.appendChild(el("li", "", p)); });
    d.appendChild(ul);
    return d;
  }

  // The form: the mirrored folders are offered, others come from the picker.
  function drawFolders() {
    var box = $("bk-folder-list");
    box.textContent = "";
    formFolders.forEach(function (f) {
      var l = el("label", "check");
      var cb = el("input");
      cb.type = "checkbox";
      cb.checked = f.on;
      cb.onchange = function () { f.on = cb.checked; };
      l.appendChild(cb);
      l.appendChild(el("span", "", f.path));
      box.appendChild(l);
    });
  }
  function openForm(b) {
    editId = b ? b.id : null;
    var chosen = (b && b.folders) || [];
    formFolders = [];
    var seen = {};
    function add(p, on) {
      var k = p.toLowerCase();
      if (seen[k]) { if (on) formFolders.forEach(function (f) { if (f.path.toLowerCase() === k) f.on = true; }); return; }
      seen[k] = true;
      formFolders.push({ path: p, on: on });
    }
    chosen.forEach(function (p) { add(p, true); });
    (state.settings.folders || []).forEach(function (p) { add(p.local, false); });
    drawFolders();
    $("bk-dest").value = b ? b.dest : "";
    $("bk-when").value = b && b.when === "plugged" ? "plugged" : "daily";
    $("bk-keep").value = b ? (b.keep || 7) : 7;
    $("bk-cache").checked = !!(b && b.skipCache);
    msg("bk-form-msg", "");
    $("form-bk").hidden = false;
    $("btn-bk-new").hidden = true;
    $("bk-dest").focus();
  }
  function closeForm() {
    $("form-bk").hidden = true;
    $("btn-bk-new").hidden = false;
    editId = null;
  }

  document.addEventListener("DOMContentLoaded", function () {
    $("btn-bk-new").onclick = function () { openForm(null); };
    $("btn-bk-cancel").onclick = closeForm;
    $("btn-bk-dest").onclick = function () {
      pickDone = function (p) { $("bk-dest").value = p; };
      showPicker($("bk-dest").value);
    };
    $("btn-bk-folder").onclick = function () {
      pickDone = function (p) {
        if (!formFolders.some(function (f) { return f.path.toLowerCase() === p.toLowerCase(); })) formFolders.push({ path: p, on: true });
        else formFolders.forEach(function (f) { if (f.path.toLowerCase() === p.toLowerCase()) f.on = true; });
        drawFolders();
      };
      showPicker("");
    };
    $("form-bk").onsubmit = function (ev) {
      ev.preventDefault();
      var folders = formFolders.filter(function (f) { return f.on; }).map(function (f) { return f.path; });
      if (!folders.length) { msg("bk-form-msg", t("bkNoFolders"), true); return; }
      api("backups/save", {
        id: editId || "", dest: $("bk-dest").value, folders: folders,
        keep: parseInt($("bk-keep").value, 10) || 7, when: $("bk-when").value, skipCache: $("bk-cache").checked
      }).then(function () { closeForm(); msg("bk-msg", t("bkSaved")); bkKey = ""; refresh(); })
        .catch(function (e) { msg("bk-form-msg", bkErr(e.message), true); });
    };
  });
})();

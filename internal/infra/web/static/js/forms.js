document.addEventListener("click", event => {
    const button = event.target.closest("[data-reveal]");
    if (!button) {
        return;
    }
    const input = document.getElementById(button.dataset.reveal);
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    button.textContent = show ? button.dataset.hide : button.dataset.show;
    button.setAttribute("aria-pressed", String(show));
});

const confirmDialog = document.getElementById("confirm-dialog");
let pendingConfirm = null;

document.addEventListener("submit", event => {
    const form = event.target;
    const message = form.dataset.confirm;
    if (!message) {
        return;
    }
    if (form.dataset.confirmed === "true") {
        delete form.dataset.confirmed;
        return;
    }
    event.preventDefault();
    if (!confirmDialog?.showModal) {
        if (window.confirm(message)) {
            form.dataset.confirmed = "true";
            form.requestSubmit(event.submitter ?? undefined);
        }
        return;
    }
    pendingConfirm = {form, submitter: event.submitter};
    document.getElementById("confirm-dialog-title").textContent = message;
    confirmDialog.returnValue = "";
    confirmDialog.showModal();
});

confirmDialog?.addEventListener("close", () => {
    const pending = pendingConfirm;
    pendingConfirm = null;
    if (!pending || confirmDialog.returnValue !== "ok") {
        return;
    }
    pending.form.dataset.confirmed = "true";
    if (pending.submitter) {
        pending.form.requestSubmit(pending.submitter);
    } else {
        pending.form.requestSubmit();
    }
});

const isMine = (item, checkbox) => {
    if (item.dataset.mine !== undefined) {
        return item.dataset.mine === "true";
    }
    return checkbox ? checkbox.checked : true;
};

const capitalize = value => value.charAt(0).toUpperCase() + value.slice(1);

const fold = value => value.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();

function applyFilters() {
    const search = document.querySelector("[data-filter-search]");
    const onlySelected = document.querySelector("[data-filter-selected]");
    const selects = [...document.querySelectorAll("[data-filter-select]")].filter(select => select.value !== "");
    const scope = document.querySelector("[data-filter-scope]");
    if (!search || !scope) {
        return;
    }
    const terms = fold(search.value).split(/\s+/).filter(Boolean);
    let visible = 0;
    scope.querySelectorAll("[data-filter-group]").forEach(group => {
        let groupVisible = 0;
        group.querySelectorAll("[data-filter-item]").forEach(item => {
            const text = item.dataset.foldedText ??= fold(item.dataset.filterText);
            const checkbox = item.querySelector("input[type=checkbox]");
            const show = terms.every(term => text.includes(term))
                && !(onlySelected?.checked && !isMine(item, checkbox))
                && selects.every(select => item.dataset["filter" + capitalize(select.dataset.filterSelect)] === select.value);
            item.hidden = !show;
            groupVisible += show ? 1 : 0;
        });
        group.hidden = groupVisible === 0;
        visible += groupVisible;
    });
    const empty = scope.querySelector("[data-filter-empty]");
    if (empty) {
        empty.hidden = visible > 0;
    }
}

function updateSelectedCount() {
    const counter = document.querySelector("[data-selected-count]");
    const scope = document.querySelector("[data-filter-scope]");
    if (counter && scope) {
        const owned = scope.querySelectorAll("[data-owned]").length;
        counter.textContent = String(scope.querySelectorAll("input[type=checkbox]:checked").length + owned);
    }
}

document.addEventListener("input", event => {
    if (event.target.matches("[data-filter-search]")) {
        applyFilters();
    }
});

document.addEventListener("change", event => {
    if (event.target.matches("[data-filter-selected], [data-filter-select]")) {
        applyFilters();
    }
    if (event.target.closest("[data-filter-scope]") && event.target.type === "checkbox") {
        updateSelectedCount();
    }
});

applyFilters();

const uploadMessage = async (response, fallback) => {
    try {
        const body = await response.json();
        return body.error || fallback;
    } catch {
        return fallback;
    }
};

const showUploaded = target => {
    const url = new URL(target, window.location.href);
    if (url.pathname + url.search !== window.location.pathname + window.location.search) {
        window.location.assign(url);
        return;
    }
    window.location.hash = url.hash;
    window.location.reload();
};

async function uploadOneByOne(form) {
    const input = form.querySelector("input[type=file]");
    const button = form.querySelector("button[type=submit]");
    const status = form.querySelector("[data-upload-status]");
    const files = [...input.files];
    const errors = [];
    status.classList.remove("text-danger");
    input.disabled = true;
    button.disabled = true;
    for (const [index, file] of files.entries()) {
        status.textContent = form.dataset.progress.replace("{n}", String(index + 1)).replace("{total}", String(files.length));
        errors.push(...await uploadFile(form, input, file));
    }
    if (errors.length === 0) {
        showUploaded(form.dataset.done);
        return;
    }
    status.classList.add("text-danger");
    status.replaceChildren(...errors.map(message => {
        const line = document.createElement("span");
        line.className = "d-block";
        line.textContent = message;
        return line;
    }));
    if (errors.length < files.length) {
        const link = document.createElement("a");
        link.href = form.dataset.done;
        link.textContent = form.dataset.showSaved;
        link.addEventListener("click", event => {
            event.preventDefault();
            showUploaded(form.dataset.done);
        });
        status.append(form.dataset.partial + " ", link);
    }
    input.disabled = false;
    button.disabled = false;
}

async function uploadFile(form, input, file) {
    if (file.size > Number(form.dataset.maxBytes)) {
        return ["«" + file.name + "»: " + form.dataset.tooLarge];
    }
    const body = new FormData();
    body.append(input.name, file, file.name);
    try {
        const response = await fetch(form.action, {method: "POST", body, headers: {"X-Requested-With": "fetch"}, credentials: "same-origin"});
        return response.ok ? [] : [await uploadMessage(response, "«" + file.name + "»: " + form.dataset.failed)];
    } catch {
        return ["«" + file.name + "»: " + form.dataset.failed];
    }
}

document.addEventListener("submit", event => {
    const form = event.target;
    if (event.defaultPrevented || !form.matches("[data-upload]") || !window.fetch) {
        return;
    }
    const input = form.querySelector("input[type=file]");
    if (!input || input.files.length === 0) {
        return;
    }
    event.preventDefault();
    uploadOneByOne(form);
});

document.addEventListener("change", event => {
    const form = event.target.closest("form[data-autosubmit]");
    if (form && event.target.matches("select")) {
        form.requestSubmit();
    }
});

document.querySelectorAll("[data-autosubmit-button]").forEach(button => {
    button.hidden = true;
});

function showDoseHint(row) {
    const option = row.querySelector("select[name=product]")?.selectedOptions[0];
    const hint = row.querySelector("[data-dose-hint]");
    if (hint) {
        hint.textContent = option?.value && option.dataset.dose ? hint.dataset.doseHint.replace("%s", option.dataset.dose) : "";
    }
}

function syncApplicationProduct(form, row) {
    showDoseHint(row);
    const option = row.querySelector("select[name=product]")?.selectedOptions[0];
    const method = form.querySelector("select[name=method]");
    const methods = (option?.dataset.methods || "").split(" ").filter(Boolean);
    const current = ["fertigation", "bottle"].includes(method?.value) ? "watering" : method?.value;
    if (option?.value && method && methods.length > 0 && !methods.includes(current)) {
        method.value = methods[0];
    }
}

function syncProductButtons(fieldset) {
    const rows = fieldset.querySelectorAll("[data-product-row]");
    fieldset.querySelector("[data-add-product]").hidden = rows.length >= Number(fieldset.dataset.max);
    rows.forEach((row, index) => {
        row.querySelector("[data-remove-product]").hidden = rows.length === 1;
        row.querySelector("select[name=product]").required = index === 0;
    });
}

function addProductRow(fieldset) {
    const rows = fieldset.querySelectorAll("[data-product-row]");
    const last = rows[rows.length - 1];
    const row = last.cloneNode(true);
    const index = String(Number(fieldset.dataset.next || rows.length));
    fieldset.dataset.next = String(Number(index) + 1);
    row.querySelectorAll("[id]").forEach(element => {
        element.id = element.id.replace(/-\d+$/, "-" + index);
    });
    row.querySelectorAll("label[for]").forEach(label => {
        label.htmlFor = label.htmlFor.replace(/-\d+$/, "-" + index);
    });
    row.querySelectorAll("[aria-describedby]").forEach(element => {
        element.setAttribute("aria-describedby", element.getAttribute("aria-describedby").replace(/-\d+$/, "-" + index));
    });
    const select = row.querySelector("select[name=product]");
    select.querySelectorAll("option").forEach(option => {
        option.selected = option.value === "";
    });
    row.querySelector("input[name=dose]").value = "";
    showDoseHint(row);
    last.after(row);
    syncProductButtons(fieldset);
    select.focus();
}

document.addEventListener("change", event => {
    const form = event.target.closest("form[data-application-form]");
    const row = event.target.closest("[data-product-row]");
    if (form && row && event.target.matches("select[name=product]")) {
        syncApplicationProduct(form, row);
    }
});

document.addEventListener("click", event => {
    const fieldset = event.target.closest("[data-products]");
    if (!fieldset) {
        return;
    }
    if (event.target.closest("[data-add-product]")) {
        addProductRow(fieldset);
        return;
    }
    const remove = event.target.closest("[data-remove-product]");
    if (remove && fieldset.querySelectorAll("[data-product-row]").length > 1) {
        remove.closest("[data-product-row]").remove();
        syncProductButtons(fieldset);
        fieldset.querySelector("select[name=product]").focus();
    }
});

document.querySelectorAll("[data-products]").forEach(fieldset => {
    fieldset.querySelectorAll("[data-product-row]").forEach(showDoseHint);
    syncProductButtons(fieldset);
});

const fill = (template, ...args) => {
    let next = 0;
    return template.replace(/%(?:\[(\d)\])?[sd]/g, (_, index) => String(args[index ? Number(index) - 1 : next++]));
};

function repeatDate(fieldset) {
    const value = document.getElementById(fieldset.dataset.repeatDate)?.value;
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value || "");
    if (!match) {
        return null;
    }
    const date = new Date(Date.UTC(Number(match[1]), Number(match[2]) - 1, Number(match[3])));
    const weekday = date.getUTCDay();
    const day = date.getUTCDate();
    const inWeek = new Date(date.getTime() + 7 * 86400000);
    const names = fieldset.dataset.weekdays.split("|");
    const ordinals = fieldset.dataset.ordinals.split("|");
    const months = fieldset.dataset.months.split("|");
    return {
        weekday, day, name: names[weekday], ordinal: ordinals[Math.min(Math.floor((day - 1) / 7), 3)],
        date: fill(fieldset.dataset.dayMonth, day, months[date.getUTCMonth()]),
        nth: day <= 28, last: inWeek.getUTCMonth() !== date.getUTCMonth(),
    };
}

const presetArgs = {
    weekly: d => [d.name], biweekly: d => [d.name], monthly_last: d => [d.name],
    monthly_day: d => [d.day], monthly_weekday: d => [d.ordinal, d.name], yearly: d => [d.date],
};

const monthArgs = {day: d => [d.day], weekday: d => [d.ordinal, d.name], last_weekday: d => [d.name]};

function relabelRepeat(fieldset) {
    const d = repeatDate(fieldset);
    if (!d) {
        return;
    }
    const preset = fieldset.querySelector("[data-repeat-preset]");
    [...preset.options].forEach(option => {
        const args = presetArgs[option.value];
        if (args) {
            option.textContent = fill(option.dataset.template, ...args(d));
        }
        const unavailable = (option.value === "monthly_weekday" && !d.nth) || (option.value === "monthly_last" && !d.last);
        option.hidden = unavailable;
        option.disabled = unavailable;
    });
    if (preset.selectedOptions[0]?.disabled) {
        preset.value = "monthly_day";
    }
    fieldset.querySelectorAll("[data-month-mode]").forEach(row => {
        const mode = row.dataset.monthMode;
        const label = row.querySelector("label");
        label.textContent = fill(label.dataset.template, ...monthArgs[mode](d));
        const unavailable = (mode === "weekday" && !d.nth) || (mode === "last_weekday" && !d.last);
        row.hidden = unavailable;
        const radio = row.querySelector("input");
        radio.disabled = unavailable;
        if (unavailable && radio.checked) {
            fieldset.querySelector("[data-month-mode=day] input").checked = true;
        }
    });
    const checked = fieldset.querySelectorAll("input[name=weekdays]:checked");
    if (checked.length <= 1) {
        fieldset.querySelectorAll("input[name=weekdays]").forEach(box => {
            box.checked = Number(box.value) === d.weekday;
        });
    }
}

function syncRepeat(fieldset) {
    const preset = fieldset.querySelector("[data-repeat-preset]");
    const custom = fieldset.querySelector("[data-repeat-custom]");
    if (!preset || !custom) {
        return;
    }
    custom.hidden = preset.value !== "custom";
    const unit = fieldset.querySelector("[data-repeat-unit]").value;
    const ends = fieldset.querySelector("input[name=ends]:checked")?.value;
    fieldset.querySelectorAll("[data-repeat-for]").forEach(group => {
        group.hidden = group.dataset.repeatFor !== unit || (unit === "week" && ends === "season");
    });
    fieldset.querySelector("input[name=ends_on]").disabled = ends !== "on";
    fieldset.querySelector("input[name=count]").disabled = ends !== "after";
    fieldset.querySelector("input[name=season_end]").disabled = ends !== "season";
}

document.querySelectorAll("[data-repeat]").forEach(fieldset => {
    syncRepeat(fieldset);
    const date = document.getElementById(fieldset.dataset.repeatDate);
    date?.addEventListener("change", () => relabelRepeat(fieldset));
});

document.addEventListener("change", event => {
    const fieldset = event.target.closest("[data-repeat]");
    if (fieldset) {
        syncRepeat(fieldset);
    }
});

document.querySelectorAll("[data-check-all]").forEach(all => {
    const box = all.querySelector("input");
    const items = [...all.closest("fieldset").querySelectorAll("input[name=species]")];
    const sync = () => {
        const checked = items.filter(item => item.checked).length;
        box.checked = checked === items.length;
        box.indeterminate = checked > 0 && checked < items.length;
    };
    box.addEventListener("change", () => {
        items.forEach(item => {
            item.checked = box.checked;
        });
    });
    items.forEach(item => item.addEventListener("change", sync));
    sync();
    all.hidden = false;
});

const ratePattern = /^(\d+(?:[.,]\d+)?)\s*(ml|g)\s*\/\s*l$/i;
const amountPattern = /^(\d+(?:[.,]\d+)?)\s*(ml|g)$/i;

const parseQuantity = value => {
    const number = Number(String(value).trim().replace(",", "."));
    return Number.isFinite(number) && number > 0 ? number : null;
};

const formatQuantity = (locale, value) => {
    const text = String(Math.round(value * 10) / 10);
    return locale === "en" ? text : text.replace(".", ",");
};

function recipeItems(form, pattern = ratePattern) {
    const items = [];
    for (const row of form.querySelectorAll("[data-product-row]")) {
        const option = row.querySelector("select[name=product]")?.selectedOptions[0];
        if (!option?.value) {
            continue;
        }
        const match = row.querySelector("input[name=dose]").value.trim().match(pattern);
        if (!match) {
            return null;
        }
        items.push({name: option.textContent.trim(), rate: Number(match[1].replace(",", ".")), unit: match[2].toLowerCase()});
    }
    return items.length > 0 ? items : null;
}

function showRecipe(box, items, water, mix) {
    const locale = box.dataset.locale;
    const liquid = items.filter(item => item.unit === "ml");
    const used = liquid.reduce((sum, item) => sum + item.rate * water, 0);
    box.classList.remove("text-danger");
    if (used > mix + 1e-9) {
        const separately = items.length > 1 && liquid.every(item => item.rate * water <= mix + 1e-9);
        const rate = liquid.reduce((sum, item) => sum + item.rate, 0);
        box.classList.add("text-danger");
        box.textContent = fill(separately ? box.dataset.separately : box.dataset.tooMuch, formatQuantity(locale, mix / water), formatQuantity(locale, rate));
        return;
    }
    const title = document.createElement("p");
    title.className = "bk-recipe-title";
    title.textContent = fill(box.dataset.title, formatQuantity(locale, mix), formatQuantity(locale, water));
    const list = document.createElement("ul");
    const line = (label, amount, unit) => {
        const entry = document.createElement("li");
        const strong = document.createElement("strong");
        strong.textContent = formatQuantity(locale, amount) + " " + unit;
        entry.append(label + ": ", strong);
        list.append(entry);
    };
    items.forEach(item => line(item.name, item.rate * water, item.unit));
    line(box.dataset.water, Math.max(mix - used, 0), "ml");
    box.replaceChildren(title, list);
}

function syncDosing(form) {
    const fieldset = form.querySelector("[data-dosing]");
    if (!fieldset) {
        return;
    }
    fieldset.hidden = form.querySelector("select[name=method]")?.value !== "fertigation";
    const box = fieldset.querySelector("[data-recipe]");
    if (fieldset.hidden || !box) {
        return;
    }
    const water = parseQuantity(fieldset.querySelector("[data-dosing-water]").value);
    const mix = parseQuantity(fieldset.querySelector("[data-dosing-mix]").value);
    const items = recipeItems(form);
    if (!water || !mix || !items) {
        box.classList.remove("text-danger");
        box.textContent = box.dataset.pending;
        return;
    }
    showRecipe(box, items, water, mix);
}

function showBottle(box, items, bottle) {
    const locale = box.dataset.locale;
    const used = items.filter(item => item.unit === "ml").reduce((sum, item) => sum + item.rate, 0);
    box.classList.remove("text-danger");
    if (used > bottle + 1e-9) {
        box.classList.add("text-danger");
        box.textContent = fill(box.dataset.tooMuch, formatQuantity(locale, used), formatQuantity(locale, bottle));
        return;
    }
    const title = document.createElement("p");
    title.className = "bk-recipe-title";
    title.textContent = fill(box.dataset.title, formatQuantity(locale, bottle));
    const list = document.createElement("ul");
    const line = (label, amount, unit) => {
        const entry = document.createElement("li");
        const strong = document.createElement("strong");
        strong.textContent = formatQuantity(locale, amount) + " " + unit;
        entry.append(label + ": ", strong);
        list.append(entry);
    };
    items.forEach(item => line(item.name, item.rate, item.unit));
    line(box.dataset.water, Math.max(bottle - used, 0), "ml");
    box.replaceChildren(title, list);
}

function syncBottle(form) {
    const fieldset = form.querySelector("[data-bottle]");
    if (!fieldset) {
        return;
    }
    const method = form.querySelector("select[name=method]");
    fieldset.hidden = method ? method.value !== "bottle" : false;
    const box = fieldset.querySelector("[data-recipe]");
    if (fieldset.hidden || !box) {
        return;
    }
    const bottle = parseQuantity(fieldset.querySelector("[data-bottle-ml]").value);
    const items = recipeItems(form, amountPattern);
    if (!bottle || !items) {
        box.classList.remove("text-danger");
        box.textContent = box.dataset.pending;
        return;
    }
    showBottle(box, items, bottle);
}

function syncRecipes(form) {
    syncDosing(form);
    syncBottle(form);
}

["input", "change"].forEach(type => {
    document.addEventListener(type, event => {
        const form = event.target.closest("form[data-application-form]");
        if (form) {
            syncRecipes(form);
        }
    });
});

document.addEventListener("click", event => {
    const form = event.target.closest("form[data-application-form]");
    if (form && event.target.closest("[data-add-product], [data-remove-product]")) {
        syncRecipes(form);
    }
});

document.querySelectorAll("form[data-application-form]").forEach(syncRecipes);

document.addEventListener("change", event => {
    const select = event.target.closest("select[data-auto-submit]");
    if (select) {
        select.form.requestSubmit();
    }
});

document.querySelectorAll("[data-auto-submit-button]").forEach(button => {
    button.hidden = true;
});

document.querySelectorAll("[data-tree-picker]").forEach(picker => {
    const form = picker.closest("form");
    const submit = form.querySelector("[data-tree-submit]") ?? form.querySelector("button[type=submit]");
    const none = form.querySelector("[data-tree-none]");
    const trees = [...picker.querySelectorAll("input[name=trees]")];
    const sync = () => {
        picker.querySelectorAll("fieldset").forEach(group => {
            const box = group.querySelector("[data-check-group]");
            const items = [...group.querySelectorAll("input[name=trees]")];
            const checked = items.filter(item => item.checked).length;
            box.checked = checked === items.length;
            box.indeterminate = checked > 0 && checked < items.length;
        });
        if ("treesOptional" in picker.dataset) {
            return;
        }
        const empty = !trees.some(item => item.checked);
        submit.disabled = empty;
        if (none) {
            none.hidden = !empty;
        }
    };
    picker.querySelectorAll("[data-check-group]").forEach(box => box.addEventListener("change", () => {
        box.closest("fieldset").querySelectorAll("input[name=trees]").forEach(item => {
            item.checked = box.checked;
        });
        sync();
    }));
    trees.forEach(item => item.addEventListener("change", sync));
    sync();
});

document.addEventListener("click", event => {
    const opener = event.target.closest("[data-dialog-open]");
    const dialog = opener && document.getElementById(opener.dataset.dialogOpen);
    if (dialog?.showModal) {
        event.preventDefault();
        dialog.showModal();
        return;
    }
    const closer = event.target.closest("[data-dialog-close]");
    if (closer) {
        closer.closest("dialog")?.close();
    }
});

document.querySelectorAll("dialog.bk-dialog").forEach(dialog => {
    dialog.addEventListener("click", event => {
        if (event.target === dialog) {
            dialog.close();
        }
    });
});

document.querySelectorAll("[data-upload-tree]").forEach(select => {
    const form = select.closest("form");
    const sync = () => form.setAttribute("action", form.dataset.action.replace("{tree}", select.value));
    form.querySelector("[data-upload-tree-field]").hidden = false;
    select.addEventListener("change", sync);
    sync();
});

document.querySelectorAll("[data-diagnosis-problem]").forEach(select => {
    const free = select.closest("form").querySelector("[data-diagnosis-free]");
    const sync = () => {
        free.hidden = select.value !== "";
    };
    select.addEventListener("change", sync);
    sync();
});

document.querySelectorAll("[data-tabs]").forEach(nav => {
    const tabs = [...nav.querySelectorAll("a[href^='#']")];
    const panels = tabs.map(tab => document.getElementById(tab.hash.slice(1)));
    const show = id => {
        const current = tabs.find(tab => tab.hash === "#" + id) ?? tabs.find(tab => tab.hash === "#" + nav.dataset.default) ?? tabs[0];
        tabs.forEach((tab, i) => {
            const active = tab === current;
            tab.classList.toggle("active", active);
            if (active) {
                tab.setAttribute("aria-current", "page");
            } else {
                tab.removeAttribute("aria-current");
            }
            panels[i].hidden = !active;
        });
    };
    nav.addEventListener("click", event => {
        const tab = event.target.closest("a[href^='#']");
        if (!tab) {
            return;
        }
        event.preventDefault();
        history.replaceState(null, "", tab.hash);
        show(tab.hash.slice(1));
    });
    window.addEventListener("hashchange", () => show(location.hash.slice(1)));
    show(location.hash.slice(1));
});

document.addEventListener("submit", event => {
    const form = event.target;
    if (event.defaultPrevented || form.dataset.busy === undefined) {
        return;
    }
    form.querySelectorAll("button[type=submit]").forEach(button => {
        button.disabled = true;
    });
    const status = form.querySelector("[data-busy-status]");
    if (status) {
        status.textContent = form.dataset.busy;
    }
});

window.addEventListener("pageshow", event => {
    if (!event.persisted) {
        return;
    }
    document.querySelectorAll("form[data-busy] button[type=submit]").forEach(button => {
        button.disabled = false;
    });
    document.querySelectorAll("form[data-busy] [data-busy-status]").forEach(status => {
        status.textContent = "";
    });
});

document.querySelectorAll("[data-rule-species]").forEach(fieldset => {
    const all = fieldset.querySelector("[data-all-species]");
    const sync = () => {
        fieldset.querySelector("[data-species-list]").hidden = all.checked;
    };
    all.addEventListener("change", sync);
    sync();
});

document.querySelectorAll("[data-rule-problem]").forEach(field => {
    const trigger = field.closest("form").querySelector("[name=trigger]");
    const sync = () => {
        field.hidden = trigger.value !== "disease";
    };
    trigger.addEventListener("change", sync);
    sync();
});

document.querySelectorAll("[data-replaced]").forEach(item => {
    const form = item.closest("form");
    const date = form.querySelector("[name=applied_on]");
    const skip = item.querySelector("[data-replaced-skip]");
    const left = item.querySelector("[data-replaced-left]");
    const trees = [...item.querySelectorAll("[data-tree]")];
    const sync = () => {
        const treated = new Set([...form.querySelectorAll("[name=trees]:checked")].map(box => box.value));
        const pending = trees.filter(tree => !treated.has(tree.dataset.tree));
        const near = Math.abs(Date.parse(date.value) - Date.parse(item.dataset.due)) <= 7 * 86400000;
        const offered = near && pending.length < trees.length;
        skip.hidden = !offered || pending.length > 0;
        skip.querySelector("input").disabled = skip.hidden;
        left.hidden = !offered || pending.length === 0;
        item.hidden = !offered;
        left.querySelector("[data-replaced-names]").textContent = pending.map(tree => tree.textContent).join(", ");
        const query = new URLSearchParams(pending.map(tree => ["tree", tree.dataset.tree]));
        left.querySelector("[data-replaced-link]").setAttribute("href", `${item.dataset.href}?${query}#actions-title`);
    };
    form.addEventListener("change", sync);
    sync();
});

document.querySelectorAll("[data-backup-test]").forEach(button => {
    const form = button.form;
    const result = form.querySelector("[data-backup-result]");
    button.addEventListener("click", async event => {
        event.preventDefault();
        button.disabled = true;
        result.className = "";
        result.textContent = button.dataset.testing;
        try {
            const response = await fetch(button.formAction, {
                method: "POST",
                headers: {"X-Requested-With": "fetch"},
                body: new URLSearchParams(new FormData(form)),
            });
            const answer = await response.json();
            result.className = answer.ok ? "alert alert-success" : "alert alert-danger";
            result.textContent = answer.message;
        } catch {
            result.className = "alert alert-danger";
            result.textContent = button.dataset.failed;
        } finally {
            button.disabled = false;
        }
    });
});

document.querySelectorAll("[data-reload]").forEach(link => {
    link.addEventListener("click", event => {
        event.preventDefault();
        location.reload();
    });
});

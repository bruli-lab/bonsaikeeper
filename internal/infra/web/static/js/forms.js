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

document.addEventListener("submit", event => {
    const message = event.target.dataset.confirm;
    if (message && !window.confirm(message)) {
        event.preventDefault();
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
        window.location.assign(form.dataset.done);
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

function syncApplicationProduct(form) {
    const option = form.querySelector("select[name=product]")?.selectedOptions[0];
    const hint = form.querySelector("[data-dose-hint]");
    if (!option || !option.value || !hint) {
        return;
    }
    hint.textContent = option.dataset.dose ? hint.dataset.doseHint.replace("%s", option.dataset.dose) : "";
    const method = form.querySelector("select[name=method]");
    const methods = (option.dataset.methods || "").split(" ").filter(Boolean);
    if (method && methods.length > 0 && !methods.includes(method.value)) {
        method.value = methods[0];
    }
}

document.addEventListener("change", event => {
    const form = event.target.closest("form[data-application-form]");
    if (form && event.target.matches("select[name=product]")) {
        syncApplicationProduct(form);
    }
});

document.querySelectorAll("form[data-application-form]").forEach(form => {
    const hint = form.querySelector("[data-dose-hint]");
    const option = form.querySelector("select[name=product]")?.selectedOptions[0];
    if (hint && option?.value && option.dataset.dose) {
        hint.textContent = hint.dataset.doseHint.replace("%s", option.dataset.dose);
    }
});

function syncRepeat(fieldset) {
    const unit = fieldset.querySelector("[data-repeat-unit]");
    const every = fieldset.querySelector("[data-repeat-every]");
    if (unit && every) {
        every.hidden = unit.value === "once";
    }
}

document.querySelectorAll("[data-repeat]").forEach(syncRepeat);

document.addEventListener("change", event => {
    const fieldset = event.target.closest("[data-repeat]");
    if (fieldset && event.target.matches("[data-repeat-unit]")) {
        syncRepeat(fieldset);
    }
});

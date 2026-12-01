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

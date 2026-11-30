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

const galleryRoot = document.querySelector("[data-gallery]");

if (galleryRoot && window.PhotoSwipeLightbox && window.PhotoSwipe) {
    const texts = galleryRoot.dataset;
    const lightbox = new window.PhotoSwipeLightbox({
        gallery: galleryRoot,
        children: "a[data-pswp-src]",
        pswpModule: window.PhotoSwipe,
        bgOpacity: 1,
        showHideAnimationType: "fade",
        closeTitle: texts.close,
        zoomTitle: texts.zoom,
        arrowPrevTitle: texts.prev,
        arrowNextTitle: texts.next,
        errorMsg: texts.error,
    });

    lightbox.addFilter("itemData", itemData => {
        const link = itemData.element;
        if (link) {
            itemData.alt = link.querySelector("img")?.alt ?? "";
            itemData.date = link.dataset.date;
            itemData.caption = link.dataset.caption;
            itemData.details = link.href;
        }
        return itemData;
    });

    lightbox.on("uiRegister", () => {
        lightbox.pswp.ui.registerElement({
            name: "details",
            order: 8,
            isButton: true,
            tagName: "a",
            title: texts.details,
            ariaLabel: texts.details,
            onInit: (element, pswp) => {
                const icon = document.createElement("i");
                icon.className = "bi bi-pencil";
                icon.setAttribute("aria-hidden", "true");
                const label = document.createElement("span");
                label.textContent = texts.details;
                element.replaceChildren(icon, label);
                pswp.on("change", () => {
                    element.href = pswp.currSlide.data.details;
                });
            },
        });
        lightbox.pswp.ui.registerElement({
            name: "caption",
            order: 9,
            isButton: false,
            appendTo: "root",
            onInit: (element, pswp) => {
                element.classList.add("bk-pswp-caption");
                pswp.on("change", () => {
                    const data = pswp.currSlide.data;
                    const date = document.createElement("strong");
                    date.textContent = data.date ?? "";
                    element.replaceChildren(date);
                    if (data.caption) {
                        const caption = document.createElement("span");
                        caption.textContent = data.caption;
                        element.append(caption);
                    }
                });
            },
        });
    });

    lightbox.init();

    document.querySelectorAll("[data-gallery-open]").forEach(trigger => {
        trigger.addEventListener("click", event => {
            const links = [...galleryRoot.querySelectorAll("a[data-pswp-src]")];
            const index = links.findIndex(link => link.dataset.photo === trigger.dataset.galleryOpen);
            if (index < 0 || event.metaKey || event.ctrlKey || event.shiftKey) {
                return;
            }
            event.preventDefault();
            lightbox.loadAndOpen(index, {gallery: galleryRoot});
        });
    });
}

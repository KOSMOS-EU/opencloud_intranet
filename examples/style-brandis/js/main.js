// OpenCloud Portal - Brandis Intranet JavaScript

document.addEventListener('DOMContentLoaded', function() {
    initMobileNav();
    initSidebarTree();
    initSmoothScroll();
});

// Mobile Navigation
function initMobileNav() {
    const toggle = document.querySelector('.nav-toggle');
    const nav = document.querySelector('.main-nav-inner');

    if (toggle && nav) {
        toggle.addEventListener('click', function() {
            nav.classList.toggle('open');
            const isOpen = nav.classList.contains('open');
            toggle.setAttribute('aria-expanded', isOpen);
            toggle.textContent = isOpen ? '✕ Schließen' : '☰ Menü';
        });
    }
}

// Sidebar Tree Navigation
function initSidebarTree() {
    const items = document.querySelectorAll('.sidebar-nav .nav-item.has-children');

    items.forEach(function(item) {
        const link = item.querySelector(':scope > a');
        if (!link) return;

        // Click on arrow area toggles, click on text navigates
        link.addEventListener('click', function(e) {
            const rect = link.getBoundingClientRect();
            const clickX = e.clientX - rect.left;

            // If clicking in the first 20px (arrow area), toggle
            if (clickX < 20) {
                e.preventDefault();
                item.classList.toggle('open');
            }
        });
    });

    // Auto-expand path to active item
    const activeItems = document.querySelectorAll('.sidebar-nav .nav-item.active');
    activeItems.forEach(function(item) {
        let parent = item.parentElement;
        while (parent) {
            if (parent.classList && parent.classList.contains('nav-item')) {
                parent.classList.add('open');
            }
            parent = parent.parentElement;
        }
        if (item.classList.contains('has-children')) {
            item.classList.add('open');
        }
    });
}

// Smooth Scroll for TOC links
function initSmoothScroll() {
    document.querySelectorAll('.toc a[href^="#"], a[href^="#"]').forEach(function(anchor) {
        anchor.addEventListener('click', function(e) {
            const targetId = this.getAttribute('href').slice(1);
            const target = document.getElementById(targetId);

            if (target) {
                e.preventDefault();
                const headerHeight = document.querySelector('.site-header')?.offsetHeight || 0;
                const navHeight = document.querySelector('.main-nav')?.offsetHeight || 0;
                const offset = headerHeight + navHeight + 20;

                window.scrollTo({
                    top: target.offsetTop - offset,
                    behavior: 'smooth'
                });

                history.pushState(null, null, '#' + targetId);
            }
        });
    });
}

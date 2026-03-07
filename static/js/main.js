// OpenCloud Portal - Main JavaScript

// Generate TOC from headings
document.addEventListener('DOMContentLoaded', function() {
    const tocContainer = document.querySelector('.toc-content');
    if (!tocContainer) return;

    const headings = document.querySelectorAll('article h2, article h3');
    if (headings.length === 0) {
        document.querySelector('.toc')?.remove();
        return;
    }

    const ul = document.createElement('ul');
    headings.forEach(function(h) {
        const li = document.createElement('li');
        li.style.marginLeft = h.tagName === 'H3' ? '1rem' : '0';
        const a = document.createElement('a');
        a.href = '#' + h.id;
        a.textContent = h.textContent;
        li.appendChild(a);
        ul.appendChild(li);
    });
    tocContainer.appendChild(ul);
});

import { describe, expect, it } from 'vitest';
import { renderStructuredText } from './text-viewer';

describe('structured text rendering', () => {
    it('sanitizes rendered markdown', () => {
        const html = renderStructuredText({
            mode: 'markdown',
            source: '# Hello\n\n<script>alert(1)</script>\n[bad](javascript:alert(1))',
        });

        expect(html).toContain('<h1');
        expect(html).toContain('Hello');
        expect(html).not.toContain('<script');
        expect(html).not.toContain('href="javascript:');
    });

    it('keeps links on allowed schemes and drops ones that name another host without a scheme', () => {
        const html = renderStructuredText({
            mode: 'markdown',
            source: '[site](https://example.com/a) [doc](/docs/readme.md) [up](../notes.md) [host](//elsewhere.example/x)',
        });
        const links = Array.from(new DOMParser().parseFromString(html, 'text/html').querySelectorAll('a'));

        expect(links.map((link) => link.getAttribute('href'))).toEqual([
            'https://example.com/a',
            '/docs/readme.md',
            '../notes.md',
            null,
        ]);
        expect(links[0].getAttribute('target')).toBe('_blank');
        expect(html).not.toContain('elsewhere.example');
    });

    it('renders highlighted structured code with stable classes', () => {
        const html = renderStructuredText({
            mode: 'code',
            language: 'json',
            source: '{"name":"tdrive"}',
        });

        expect(html).toContain('hljs');
        expect(html).toContain('language-json');
        expect(html).toContain('tdrive');
    });
});

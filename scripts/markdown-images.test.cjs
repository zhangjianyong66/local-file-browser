const assert = require('node:assert/strict');
const test = require('node:test');
const { imageSource, isImagePath } = require('../web/markdown-images.js');

test('image sources distinguish server-resolved wiki paths from ordinary relative images', () => {
 const path = 'vault/图片/概念 100%.png';
 const marked = `/api/media?${new URLSearchParams({ path })}`;
 assert.equal(imageSource(marked, 'vault/docs/note.md', true), marked);
 assert.equal(new URL(imageSource('../图片/概念%20100%25.png', 'vault/docs/note.md'), 'http://localhost').searchParams.get('path'), path);
 assert.equal(imageSource('https://example.test/a.png', 'note.md'), 'https://example.test/a.png');
 for (const reference of ['/markdown.html?path=a', '//evil.test/api/media?path=a', 'https://evil.test/api/media?path=a', 'javascript:bad']) assert.equal(imageSource(reference, 'note.md', true), '');
 for (const reference of ['../../secret.png', 'javascript:bad', 'a%2fb.png']) assert.equal(imageSource(reference, 'docs/note.md'), '');
});

test('image attachment matching leaves non-image links alone', () => {
 for (const path of ['图.PNG', 'a.jpg', 'a.jpeg', 'a.svg', 'a.webp', 'a.avif', 'a.gif']) assert.equal(isImagePath(path), true);
 for (const path of ['note.md', 'video.mp4', 'archive.png.zip']) assert.equal(isImagePath(path), false);
});

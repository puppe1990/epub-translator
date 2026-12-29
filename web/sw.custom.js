PRECACHE.push(
  "/static/css/shell.css",
  "/static/css/upload.css",
  "/static/css/book.css",
  "/static/css/workspace.css",
  "/static/css/forms.css",
  "/static/js/workspace.js",
  "/static/manifest.webmanifest?v=2",
  "/static/icons/icon-192.png?v=2",
  "/static/icons/icon-512.png?v=2",
  "/static/icons/icon-512-maskable.png?v=2",
  "/static/icons/apple-touch-icon.png?v=2",
  "/static/favicon.svg?v=2",
  "/static/favicon.ico?v=2",
  "/static/favicon-32.png?v=2"
);

self.amarraSwFetchBefore = (event, request, url) =>
  /\/books\/\d+\/(download|pdf)$/.test(url.pathname);

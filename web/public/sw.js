// Shows notifications while the website is closed. It stores nothing and answers no requests.
self.addEventListener("push", (event) => {
  const m = event.data ? event.data.json() : {};
  event.waitUntil(self.registration.showNotification(m.title || "Motor Town Fleet", { body: m.body, tag: m.tag, icon: "/icon.svg", data: { path: m.path } }));
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const path = String((event.notification.data && event.notification.data.path) || "/");
  const url = new URL(path, self.location.origin);
  if (url.origin !== self.location.origin) return;
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then(async (pages) => {
      const page = pages[0];
      if (!page) return self.clients.openWindow(url.href);
      await page.focus();
      // A page that the worker does not control cannot be moved, so a new one is opened.
      return page.navigate(url.href).catch(() => self.clients.openWindow(url.href));
    }),
  );
});

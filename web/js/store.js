// Keeps the two stock files in this browser, so that the next update, or the way back to stock, does not ask for them again. They go nowhere else.

const open = () => new Promise((resolve, reject) => {
  const asked = indexedDB.open('g90-refit', 1);
  asked.onupgradeneeded = () => asked.result.createObjectStore('stock');
  asked.onsuccess = () => resolve(asked.result);
  asked.onerror = () => reject(asked.error);
});
const ask = async (mode, what) => {
  const db = await open();
  try {
    return await new Promise((resolve, reject) => {
      const asked = what(db.transaction('stock', mode).objectStore('stock'));
      asked.onsuccess = () => resolve(asked.result);
      asked.onerror = () => reject(asked.error);
    });
  } finally {
    db.close();
  }
};

/** Without storage, as in some private windows, nothing is kept, and that is all. */
export const keep = (unit, bytes) => ask('readwrite', store => store.put(bytes, unit)).catch(() => {});
export const kept = unit => ask('readonly', store => store.get(unit)).catch(() => undefined);

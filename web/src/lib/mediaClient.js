// Frontier client media compressor, direct-to-R2 presigned uploader, and IndexedDB offline queue.

const QUEUE_DB_NAME = 'selvedge-media-queue';
const QUEUE_STORE = 'pending_uploads';

/**
 * Normalize product/folder name for fuzzy matching (strips trailing punctuation/whitespace).
 * @param {string} s
 * @returns {string}
 */
export function normalizeMediaKey(s) {
  return (s || '')
    .toLowerCase()
    .replace(/['’"®™]/g, '')
    .replace(/[^a-z0-9]+/g, ' ')
    .trim();
}

/**
 * Parse view angle from a Drive/upload filename.
 * @param {string} filename
 * @returns {'hero'|'front'|'back'|'side_1'|'side_2'|'detail'}
 */
export function parseAngleFromName(filename) {
  const lower = (filename || '').toLowerCase();
  if (/\bback\b/.test(lower)) return 'back';
  if (/\bside\s*2\b/.test(lower)) return 'side_2';
  if (/\bside\s*1?\b/.test(lower)) return 'side_1';
  if (/\bfront\b/.test(lower)) return 'front';
  if (/\bdetail\b/.test(lower)) return 'detail';
  return 'hero';
}

/**
 * Compress browser image File/Blob to WebP before upload (shrinks 5-12MB camera shots to ~100KB).
 * Non-image files (PDF, audio, etc.) are returned unchanged.
 * @param {File|Blob} file
 * @param {{ maxDim?: number, quality?: number }} [opts]
 * @returns {Promise<{ blob: Blob, width: number, height: number, converted: boolean }>}
 */
export async function compressImageToWebP(file, opts = {}) {
  const type = (file?.type || '').toLowerCase();
  if (!type.startsWith('image/') || type === 'image/svg+xml' || type === 'image/gif') {
    return { blob: file, width: 0, height: 0, converted: false };
  }
  if (typeof createImageBitmap !== 'function') {
    return { blob: file, width: 0, height: 0, converted: false };
  }

  const maxDim = opts.maxDim || 1600;
  const quality = opts.quality || 0.84;

  try {
    const bitmap = await createImageBitmap(file);
    let w = bitmap.width;
    let h = bitmap.height;
    if (w > maxDim || h > maxDim) {
      const scale = Math.min(maxDim / w, maxDim / h);
      w = Math.max(1, Math.round(w * scale));
      h = Math.max(1, Math.round(h * scale));
    }

    let outBlob = null;
    if (typeof OffscreenCanvas !== 'undefined') {
      const canvas = new OffscreenCanvas(w, h);
      const ctx = canvas.getContext('2d');
      ctx.drawImage(bitmap, 0, 0, w, h);
      outBlob = await canvas.convertToBlob({ type: 'image/webp', quality });
    } else if (typeof document !== 'undefined') {
      const canvas = document.createElement('canvas');
      canvas.width = w;
      canvas.height = h;
      const ctx = canvas.getContext('2d');
      ctx.drawImage(bitmap, 0, 0, w, h);
      outBlob = await new Promise(resolve => canvas.toBlob(resolve, 'image/webp', quality));
    }
    bitmap.close?.();

    if (outBlob && outBlob.size > 0) {
      return { blob: outBlob, width: w, height: h, converted: true };
    }
  } catch {
    // Fallback cleanly to original file
  }
  return { blob: file, width: 0, height: 0, converted: false };
}

/**
 * Compute hex SHA-256 for content-addressed deduplication.
 * @param {Blob} blob
 * @returns {Promise<string>}
 */
export async function sha256Blob(blob) {
  if (typeof crypto === 'undefined' || !crypto.subtle) {
    return `local_${Date.now()}_${blob.size || 0}`;
  }
  const buf = await blob.arrayBuffer();
  const digest = await crypto.subtle.digest('SHA-256', buf);
  return Array.from(new Uint8Array(digest)).map(b => b.toString(16).padStart(2, '0')).join('');
}

function openQueueDB() {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === 'undefined') {
      reject(new Error('IndexedDB unavailable'));
      return;
    }
    const req = indexedDB.open(QUEUE_DB_NAME, 1);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(QUEUE_STORE)) {
        db.createObjectStore(QUEUE_STORE, { keyPath: 'id' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function enqueueOfflineUpload(entry) {
  const db = await openQueueDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(QUEUE_STORE, 'readwrite');
    tx.objectStore(QUEUE_STORE).put(entry);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

export async function replayOfflineMediaQueue() {
  if (typeof indexedDB === 'undefined' || (typeof navigator !== 'undefined' && navigator.onLine === false)) {
    return 0;
  }
  const db = await openQueueDB();
  const items = await new Promise((resolve, reject) => {
    const tx = db.transaction(QUEUE_STORE, 'readonly');
    const req = tx.objectStore(QUEUE_STORE).getAll();
    req.onsuccess = () => resolve(req.result || []);
    req.onerror = () => reject(req.error);
  });

  let synced = 0;
  for (const item of items) {
    try {
      const file = new File([item.blob], item.filename, { type: item.contentType || 'image/webp' });
      await uploadBlobDirectOrProxy(file, item.meta || {}, item.width || 0, item.height || 0);
      const delTx = db.transaction(QUEUE_STORE, 'readwrite');
      delTx.objectStore(QUEUE_STORE).delete(item.id);
      synced++;
    } catch {
      // Stop on first network failure and retry next online event
      break;
    }
  }
  return synced;
}

async function uploadBlobDirectOrProxy(uploadFile, opts = {}, width = 0, height = 0) {
  const filename = uploadFile.name || 'upload.webp';
  const contentType = uploadFile.type || 'application/octet-stream';
  const sha = await sha256Blob(uploadFile);

  let finalURL = '';
  let storageMode = '';

  // 1. Try direct-to-R2 presigned PUT (bypasses 4.5MB serverless body limit)
  try {
    const preRes = await fetch('/api/media/presign', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ filename, contentType, sha256: sha })
    });
    if (preRes.ok) {
      const preJson = await preRes.json();
      if (preJson.direct && preJson.uploadUrl) {
        const putRes = await fetch(preJson.uploadUrl, {
          method: preJson.method || 'PUT',
          headers: preJson.headers || { 'Content-Type': contentType },
          body: uploadFile
        });
        if (!putRes.ok) {
          throw new Error(`Direct object upload failed (HTTP ${putRes.status})`);
        }
        finalURL = preJson.publicUrl;
        storageMode = preJson.storage || 'cloudflare-r2';
      }
    }
  } catch (err) {
    // Only fall back to /api/upload if presign wasn't used; if PUT failed on network, bubble up
    if (finalURL === '' && typeof navigator !== 'undefined' && navigator.onLine === false) {
      throw err;
    }
  }

  // 2. Standard /api/upload fallback (Vercel Blob / Local Disk)
  if (!finalURL) {
    const formData = new FormData();
    formData.append('file', uploadFile);
    const res = await fetch('/api/upload', { method: 'POST', body: formData });
    const ct = res.headers.get('content-type') || '';
    if (!ct.includes('application/json')) {
      if (res.status === 413) throw new Error('File exceeds maximum serverless upload size (4 MB limit)');
      throw new Error(`File upload failed (HTTP ${res.status})`);
    }
    const json = await res.json();
    if (!res.ok || json.success === false) {
      throw new Error(json.error || 'File upload failed');
    }
    finalURL = json.url;
    storageMode = json.storage || '';
  }

  // 3. Register metadata in media_assets (+ product_media_links if productId/masterItemId passed)
  if (opts.productId || opts.masterItemId || opts.registerAsset) {
    await fetch('/api/media/register', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        sha256: sha,
        mimeType: contentType,
        width,
        height,
        sizeBytes: uploadFile.size,
        urlOrig: finalURL,
        url1200: finalURL,
        url240: finalURL,
        storage: storageMode,
        productId: opts.productId || '',
        masterItemId: opts.masterItemId || '',
        gender: opts.gender || '',
        colorName: opts.colorName || '',
        angle: opts.angle || parseAngleFromName(filename)
      })
    }).catch(() => {});
  }

  return {
    success: true,
    url: finalURL,
    filename,
    size: uploadFile.size,
    contentType,
    storage: storageMode,
    sha256: sha
  };
}

/**
 * Smart edge-ready upload: compresses images to WebP, uses direct presigned R2 PUT when configured,
 * and queues in IndexedDB when factory floor Wi-Fi is offline.
 * @param {File} file
 * @param {Record<string, any>} [opts]
 */
export async function uploadMediaSmart(file, opts = {}) {
  const { blob, width, height, converted } = await compressImageToWebP(file, {
    maxDim: opts.maxDim || 1600,
    quality: opts.quality || 0.84
  });

  const outName = converted
    ? (file.name || 'photo').replace(/\.[^.]+$/, '') + '.webp'
    : (file.name || 'upload.bin');
  const uploadFile = converted
    ? new File([blob], outName, { type: 'image/webp' })
    : file;

  if (typeof navigator !== 'undefined' && navigator.onLine === false) {
    await enqueueOfflineUpload({
      id: `q_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
      filename: outName,
      contentType: uploadFile.type,
      blob: uploadFile,
      width,
      height,
      meta: opts,
      createdAt: Date.now()
    });
    return {
      success: true,
      queuedOffline: true,
      url: URL.createObjectURL(uploadFile),
      filename: outName,
      size: uploadFile.size,
      contentType: uploadFile.type,
      storage: 'offline-queue'
    };
  }

  return uploadBlobDirectOrProxy(uploadFile, opts, width, height);
}

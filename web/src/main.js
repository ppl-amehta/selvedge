import './app.css';
import { mount } from 'svelte';
import App from './App.svelte';
import { replayOfflineMediaQueue } from './lib/mediaClient.js';

if (typeof window !== 'undefined') {
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('/sw.js').catch(() => {});
  }
  window.addEventListener('online', () => {
    replayOfflineMediaQueue().catch(() => {});
  });
  replayOfflineMediaQueue().catch(() => {});
}

const app = mount(App, {
  target: document.getElementById('app'),
});

export default app;

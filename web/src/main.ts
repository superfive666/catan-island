import "./style.css";
import { apkUrl, fetchRelease, formatSize } from "./release";

/** Wires the download button and fills in the release line; the page works without JavaScript too. */
async function main(): Promise<void> {
  const button = document.querySelector<HTMLAnchorElement>("#download");
  const meta = document.querySelector<HTMLElement>("#release");
  if (!button || !meta) return;
  button.href = apkUrl(import.meta.env.VITE_APK_URL);
  const release = await fetchRelease(fetch);
  meta.textContent = release
    ? `Version ${release.version_name} · ${formatSize(release.size_bytes)} · Android 8+`
    : "Android 8+ · release coming soon";
}

void main();

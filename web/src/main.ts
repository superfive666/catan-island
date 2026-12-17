import "./style.css";
import { apkUrl, fetchRelease, releaseLine } from "./release";

/** Wires the download button, the release line and the SHA-256 fingerprint; the page works without JavaScript too. */
async function main(): Promise<void> {
  const button = document.querySelector<HTMLAnchorElement>("#download");
  const meta = document.querySelector<HTMLElement>("#release");
  if (!button || !meta) return;
  button.href = apkUrl(import.meta.env.VITE_APK_URL);
  const release = await fetchRelease(fetch);
  meta.textContent = releaseLine(release);
  const sha = document.querySelector<HTMLElement>("#apk-sha");
  if (release && sha?.parentElement) {
    sha.textContent = release.sha256;
    sha.parentElement.hidden = false;
  }
}

void main();

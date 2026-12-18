#!/usr/bin/env python3
"""Headless GUI smoke test for SOLAKAKA SM809 Pro Control.

Requirements:
  * a built ./solakaka-sm809pro binary
  * geckodriver on PATH (or set GECKODRIVER=/path/to/geckodriver)
  * Firefox installed (headless)

The application is started in its explicit --mock mode so the test never opens
hardware. It exercises the UI through WebDriver and does not require Selenium or
other non-stdlib Python packages.

This is a developer check of the user interface. It is not a physical hardware
test, and its mock transfers are not evidence about a real mouse.
"""

from __future__ import annotations

import base64
import json
import os
import pathlib
import queue
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[1]
APP = ROOT / "solakaka-sm809pro"


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def http_json(method: str, url: str, body=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(url, data=data, method=method, headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=30) as r:
        out = r.read()
        return json.loads(out) if out else {}


class Driver:
    def __init__(self, port: int):
        self.base = f"http://127.0.0.1:{port}"
        self.session_id = None

    def call(self, method: str, path: str, body=None, timeout=60):
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request(self.base + path, data=data, method=method, headers={"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=timeout) as r:
            out = r.read()
            return json.loads(out) if out else {}

    def start(self, home: str):
        caps = {
            "capabilities": {
                "alwaysMatch": {
                    "browserName": "firefox",
                    "moz:firefoxOptions": {
                        "args": ["-headless", "--width", "1280", "--height", "900"],
                        "env": {"HOME": home, "XDG_RUNTIME_DIR": home},
                    },
                }
            }
        }
        s = self.call("POST", "/session", caps)
        self.session_id = s["value"]["sessionId"]

    def close(self):
        if self.session_id:
            try:
                self.call("DELETE", f"/session/{self.session_id}")
            except Exception:
                pass
            self.session_id = None

    def execute(self, script: str, args=None):
        r = self.call("POST", f"/session/{self.session_id}/execute/sync", {"script": script, "args": args or []})
        return r.get("value")

    def execute_async(self, script: str, args=None):
        r = self.call("POST", f"/session/{self.session_id}/execute/async", {"script": script, "args": args or []})
        return r.get("value")

    def navigate(self, url: str):
        self.call("POST", f"/session/{self.session_id}/url", {"url": url})

    def click(self, selector: str):
        ok = self.execute("var e=document.querySelector(arguments[0]); if(!e) return false; e.click(); return true;", [selector])
        if not ok:
            raise AssertionError(f"element not found: {selector}")

    def wait(self, script: str, timeout=15):
        end = time.time() + timeout
        last = None
        while time.time() < end:
            try:
                last = self.execute(script)
                if last:
                    return last
            except Exception as e:
                last = e
            time.sleep(0.25)
        raise AssertionError(f"timed out waiting for {script!r}; last={last!r}")

    def text(self, selector: str) -> str:
        return self.execute("var e=document.querySelector(arguments[0]); return e ? e.innerText : '';", [selector]) or ""

    def screenshot(self, path: pathlib.Path):
        r = self.call("GET", f"/session/{self.session_id}/screenshot")
        path.write_bytes(base64.b64decode(r["value"]))


def start_app(tmp: pathlib.Path):
    env = os.environ.copy()
    env["XDG_CONFIG_HOME"] = str(tmp / "config")
    env["XDG_STATE_HOME"] = str(tmp / "state")
    env["XDG_DATA_HOME"] = str(tmp / "data")
    env["XDG_RUNTIME_DIR"] = str(tmp / "runtime")
    for k in ("config", "state", "data", "runtime"):
        (tmp / k).mkdir(parents=True, exist_ok=True)
    proc = subprocess.Popen(
        [str(APP), "--serve", "--mock"],
        cwd=str(ROOT), env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
        bufsize=1,
    )
    lines: "queue.Queue[str]" = queue.Queue()

    def reader():
        assert proc.stdout is not None
        for line in proc.stdout:
            lines.put(line)

    threading.Thread(target=reader, daemon=True).start()
    deadline = time.time() + 25
    url = None
    while time.time() < deadline:
        try:
            line = lines.get(timeout=0.3)
        except queue.Empty:
            if proc.poll() is not None:
                break
            continue
        if "--- UI:" in line or "UI: http://" in line:
            for token in line.replace("SOLAKAKA SM809 Pro Control UI:", "").split():
                if token.startswith("http://"):
                    url = token.strip()
                    break
            if url:
                break
    if not url:
        proc.terminate()
        raise RuntimeError("the mock UI URL was not printed; build ./solakaka-sm809pro first and run as a desktop user")
    return proc, url


def main() -> int:
    if not APP.exists():
        print(f"Missing {APP}. Build it with: go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro", file=sys.stderr)
        return 2
    if os.geteuid() == 0:
        print("Run this UI test as a normal desktop user; the application itself refuses root.", file=sys.stderr)
        return 2
    gecko = os.environ.get("GECKODRIVER") or shutil.which("geckodriver")
    if not gecko:
        print("geckodriver was not found. Install it or set GECKODRIVER=/path/to/geckodriver.", file=sys.stderr)
        return 2
    if not shutil.which("firefox"):
        print("firefox was not found on PATH.", file=sys.stderr)
        return 2

    tmp = pathlib.Path(tempfile.mkdtemp(prefix="sm809pro-ui-"))
    app_proc = None
    geo_proc = None
    driver = None
    try:
        app_proc, url = start_app(tmp)
        port = free_port()
        geo_proc = subprocess.Popen([gecko, "--port", str(port), "--log", "fatal"], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        deadline = time.time() + 15
        while time.time() < deadline:
            try:
                http_json("GET", f"http://127.0.0.1:{port}/status")
                break
            except Exception:
                time.sleep(0.2)
        else:
            raise RuntimeError("geckodriver did not become ready")

        driver = Driver(port)
        driver.start(str(tmp / "firefox-home"))
        driver.navigate(url)
        driver.wait("return document.querySelectorAll('#tabs button').length === 5")
        labels = driver.execute("return Array.from(document.querySelectorAll('#tabs button')).map(b => b.textContent.trim());")
        for want in ("Profiles", "Keys", "Performance", "Lighting", "Device"):
            if want not in labels:
                raise AssertionError(f"navigation is missing {want}: {labels}")

        # Keys page: local photo, every physical marker, selectable slot.
        driver.click('[data-tab="keys"]')
        driver.wait("return !!document.querySelector('.mouse-photo') && document.querySelector('.mouse-photo').complete && document.querySelector('.mouse-photo').naturalWidth === 1024")
        if driver.execute("return document.querySelectorAll('.mouse-hotspot').length;") != 18:
            raise AssertionError("Keys page does not render 18 hotspots")
        if driver.execute("return document.querySelectorAll('.button-tile').length;") != 18:
            raise AssertionError("Keys page does not render 18 button tiles")
        driver.click('[data-slot="0"]')
        driver.wait("return document.querySelector('#mouseSelection').innerText.indexOf('Button 1') >= 0")
        driver.click('[data-group="macro"]')
        driver.click('#newMacroForButton')
        driver.wait("return !!document.querySelector('#macSave')")
        driver.click('#macSave')
        driver.wait("return document.querySelector('#mouseSelection').innerText.indexOf('Macro:') >= 0")

        # Locked primary button.
        driver.click('[data-slot="11"]')
        driver.wait("return document.querySelector('#assignPanel').innerText.indexOf('locked') >= 0")
        driver.click('[data-slot="0"]')

        # Theme switch through the real settings UI.
        driver.click('#settingsBtn')
        driver.wait("return !!document.querySelector('#themeSel')")
        driver.execute("var e=document.querySelector('#themeSel'); e.value='dark'; e.dispatchEvent(new Event('change'));")
        driver.wait("return document.documentElement.dataset.theme === 'dark'")
        driver.click('#modalBox [data-r="close"]')

        # Save local profile and perform the explicit mock apply through the UI.
        driver.click('#pbSave')
        driver.wait("var s=document.querySelector('#pbSave'), a=document.querySelector('#pbApply'); return s && s.disabled && a && !a.disabled")
        driver.click('#pbApply')
        driver.wait("return document.querySelector('#toast').innerText.indexOf('Demo:') >= 0", timeout=20)

        # Performance page: power-down is a fixed dropdown and LOD is gone.
        driver.click('[data-tab="performance"]')
        driver.wait("return !!document.querySelector('#powerDown')")
        sleep_labels = driver.execute(
            "return Array.from(document.querySelectorAll('#powerDown option')).map(o => o.textContent.trim());"
        )
        want_sleep = ["20 minutes", "10 minutes", "8 minutes", "5 minutes",
                      "4 minutes", "3 minutes", "2 minutes", "1 minute"]
        if sleep_labels != want_sleep:
            raise AssertionError(f"power-down options = {sleep_labels}, want {want_sleep}")
        if driver.execute("return !!document.querySelector('#lod')"):
            raise AssertionError("the removed LOD control is still rendered")
        driver.execute("var e=document.querySelector('#powerDown'); e.value='10'; e.dispatchEvent(new Event('change'));")
        driver.wait("return document.querySelector('#powerDown').value === '10'")

        # Device page: normal users see connection status and actions, not
        # protocol diagnostics or reverse-engineering notes.
        driver.click('[data-tab="device"]')
        driver.wait("return document.querySelector('#view').innerText.indexOf('Connection status') >= 0")
        device_text = driver.text("#view")
        for forbidden in ("feature report", "report descriptor", "compatibility gate", "PID group", "IAP"):
            if forbidden.lower() in device_text.lower():
                raise AssertionError(f"Device page exposes protocol diagnostics: {forbidden!r}")

        # Responsive check: no document-level horizontal overflow at 820 px.
        driver.call("POST", f"/session/{driver.session_id}/window/rect", {"width": 820, "height": 720})
        time.sleep(0.4)
        metrics = driver.execute("return {doc: document.documentElement.scrollWidth, win: window.innerWidth};")
        if metrics["doc"] > metrics["win"]:
            raise AssertionError(f"document overflows horizontally at 820px: {metrics}")
        driver.screenshot(tmp / "ui-smoke.png")
        print("UI smoke test passed (mock mode; no hardware was addressed).")
        return 0
    finally:
        if driver:
            driver.close()
        for proc in (geo_proc, app_proc):
            if proc and proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    proc.kill()
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    raise SystemExit(main())

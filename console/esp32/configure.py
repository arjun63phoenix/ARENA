"""Generate an untracked firmware header from the local provisioning environment."""
import json
import os
from pathlib import Path
from urllib.parse import urlparse

url = urlparse(os.environ["CONSOLE_URL"])
if url.scheme != "https" or not url.hostname or url.username or url.path or url.query or url.fragment:
    raise ValueError("CONSOLE_URL must be an HTTPS origin without trailing slash")
if len(os.environ["DEVICE_TOKEN"]) < 32:
    raise ValueError("short device token")
values = {name: os.environ[name] for name in ("WIFI_SSID", "WIFI_PASSWORD", "DEVICE_TOKEN", "CONSOLE_URL")}
values["ROOT_CA"] = Path(os.environ["CA_FILE"]).read_text()
if not all(values.values()) or "BEGIN CERTIFICATE" not in values["ROOT_CA"]:
    raise ValueError("missing Wi-Fi or certificate configuration")
os.umask(0o077)
Path("src/config.h").write_text("".join(
    f"constexpr char {name}[] = {json.dumps(value, ensure_ascii=False)};\n"
    for name, value in values.items()))

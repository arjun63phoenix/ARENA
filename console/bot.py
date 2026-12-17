"""Telegram long polling for a single authorized private chat."""
import json
import os
import re
import time
import urllib.error
import urllib.request

from labclient import api


def telegram(method, **data):
    url = f'https://api.telegram.org/bot{os.environ["TELEGRAM_TOKEN"]}/{method}'
    req = urllib.request.Request(url, json.dumps(data).encode(), {"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=12) as response:
        result = json.load(response)
    if not result["ok"]:
        raise RuntimeError("Telegram API rejected request")
    return result["result"]


def summary(s):
    up = sum(n["up"] and not n["paused"] for n in s["nodes"])
    risk = "unknown" if s["risk"] < 0 else f'{s["risk"]:.0%}'
    return (f'{up}/3 up | leader {s["leader"]} term {s["term"]} | '
            f'{s["latency_ms"]:.1f} ms | risk {risk}\n'
            f'{s["scenario"]} {"running" if s["running"] else s["verdict"]}\n{s["alert"]}')


def command(message, chat):
    source = message.get("chat", {})
    if source.get("type") != "private" or source.get("id") != chat:
        return None
    text = message.get("text", "").strip()
    if text == "/status":
        return summary(api("status"))
    if re.fullmatch(r"/run [a-z0-9_-]{1,40}", text):
        return "Started " + api("run", {"scenario": text.split()[1]})["id"]
    return "Use /status or /run failover"


def main():
    chat = int(os.environ["TELEGRAM_CHAT_ID"])
    if chat <= 0 or not os.environ["TELEGRAM_TOKEN"]:
        raise ValueError("private chat ID and token required")
    offset, last = 0, None
    while True:
        try:
            updates = telegram("getUpdates", offset=offset, timeout=1, allowed_updates=["message"])
            for update in updates:
                offset = update["update_id"] + 1
                try:
                    reply = command(update.get("message", {}), chat)
                except urllib.error.HTTPError as exc:
                    reply = f"Controller rejected request ({exc.code})"
                if reply:
                    telegram("sendMessage", chat_id=chat, text=reply)
            state = api("status")
            fingerprint = (state["term"], state["leader"], state["alert"], state["verdict"],
                           tuple(n["up"] and not n["paused"] for n in state["nodes"]))
            if fingerprint != last:
                telegram("sendMessage", chat_id=chat, text=summary(state))
                last = fingerprint
        except (OSError, RuntimeError, ValueError) as exc:
            # Telegram URLs contain the token. Never log the URL.
            print("Bot transport error", type(exc).__name__, flush=True)
            time.sleep(5)


if __name__ == "__main__":
    main()
